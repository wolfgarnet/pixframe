// Package imagefs reads container images from files: archives as docker
// save and podman save write them, and OCI image layouts, in a folder or
// a tar, gzipped or not. It reads each layer's entries once, keeping
// where their contents are rather than the contents, applies whiteouts,
// and gives the files of the whole image, of each layer, and of the
// image up to a layer, as trees of nodes and as fs.FS. It marks what
// each layer added, modified and deleted.
//
// It knows nothing of the window: imagefs/browser shows what it reads.
package imagefs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"runtime"
	"slices"
	"sort"
	"strings"
	"time"
)

// Options say which image to read and how. Image picks one of several in
// a source, by a tag ("shop:1.0") or its ID or the ID's start; the first
// when left out. Platform picks one of several platforms
// ("linux/arm64"); left out, the machine's, else the first. TempDir is
// where a gzipped source is unpacked; the system's when empty. Progress,
// when set, is told the bytes read of the total as layers are read; it
// is called from the goroutine Load runs on.
type Options struct {
	Image    string                        `json:"image,omitempty"`
	Platform string                        `json:"platform,omitempty"`
	TempDir  string                        `json:"tempDir,omitempty"`
	Progress func(read int64, total int64) `json:"-"`
}

// Ref is an image a source holds: Name is its first tag, or its ID's
// start when it has none; Platform as "linux/amd64"; ID the digest of its
// config, as engines give it; Size its layers' bytes as stored.
type Ref struct {
	Name     string
	Tags     []string
	Platform string
	ID       string
	Size     int64
	Layers   int
}

// Config is an image's settings, as its config gives them.
type Config struct {
	Created      time.Time
	Author       string
	OS           string
	Architecture string
	Variant      string
	User         string
	WorkingDir   string
	Env          []string
	Entrypoint   []string
	Cmd          []string
	ExposedPorts []string
	Volumes      []string
	Labels       map[string]string
	StopSignal   string
	History      []Step
}

// Step is a step of an image's history. Layer is the layer it made, or
// -1 for a step that made none, as ENV.
type Step struct {
	Created   time.Time
	CreatedBy string
	Author    string
	Comment   string
	Layer     int
}

// rawConfig is a config as OCI writes it.
type rawConfig struct {
	Created      time.Time `json:"created"`
	Author       string    `json:"author"`
	Architecture string    `json:"architecture"`
	OS           string    `json:"os"`
	Variant      string    `json:"variant"`
	Config       struct {
		User         string              `json:"User"`
		WorkingDir   string              `json:"WorkingDir"`
		Env          []string            `json:"Env"`
		Entrypoint   []string            `json:"Entrypoint"`
		Cmd          []string            `json:"Cmd"`
		ExposedPorts map[string]struct{} `json:"ExposedPorts"`
		Volumes      map[string]struct{} `json:"Volumes"`
		Labels       map[string]string   `json:"Labels"`
		StopSignal   string              `json:"StopSignal"`
	} `json:"config"`
	RootFS struct {
		DiffIDs []string `json:"diff_ids"`
	} `json:"rootfs"`
	History []struct {
		Created    time.Time `json:"created"`
		CreatedBy  string    `json:"created_by"`
		Author     string    `json:"author"`
		Comment    string    `json:"comment"`
		EmptyLayer bool      `json:"empty_layer"`
	} `json:"history"`
}

func keys(set map[string]struct{}) []string {
	var result []string
	for key := range set {
		result = append(result, key)
	}
	sort.Strings(result)
	return result
}

// Image is an image read: what it is, its config, its layers, bottom
// first, and its files. Close it when done: its source stays open, as
// files are read from it when asked for.
type Image struct {
	Ref
	Config Config
	Layers []*Layer

	root   *Node
	source store
}

// List gives the images a source holds.
func List(source string, options Options) ([]Ref, error) {
	opened, err := openStore(source, options.TempDir)
	if err != nil {
		return nil, err
	}
	defer opened.close()
	found, err := candidates(opened)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	refs := make([]Ref, len(found))
	for index, item := range found {
		refs[index] = item.ref(opened)
	}
	return refs, nil
}

// pick is the candidate the options name.
func pick(found []candidate, options Options, source string) (candidate, error) {
	if len(found) == 0 {
		return candidate{}, fmt.Errorf("%s holds no image", source)
	}
	matching := found
	if options.Image != "" {
		matching = nil
		wanted := strings.TrimPrefix(options.Image, "sha256:")
		for _, item := range found {
			if slices.Contains(item.tags, options.Image) || (len(wanted) >= 4 && strings.HasPrefix(strings.TrimPrefix(item.id, "sha256:"), wanted)) {
				matching = append(matching, item)
			}
		}
		if len(matching) == 0 {
			var names []string
			for _, item := range found {
				names = append(names, item.nameForList())
			}
			return candidate{}, fmt.Errorf("%s has no image %q; it has %s", source, options.Image, strings.Join(names, ", "))
		}
	}
	platform := options.Platform
	if platform == "" {
		platform = "linux/" + runtime.GOARCH
	}
	for _, item := range matching {
		if item.platform == platform || strings.HasPrefix(item.platform, platform+"/") {
			return item, nil
		}
	}
	if options.Platform != "" {
		var platforms []string
		for _, item := range matching {
			platforms = append(platforms, item.platform)
		}
		return candidate{}, fmt.Errorf("%s has no image for %s; it has %s", source, options.Platform, strings.Join(platforms, ", "))
	}
	return matching[0], nil
}

func (item candidate) nameForList() string {
	if len(item.tags) > 0 {
		return item.tags[0] + " (" + item.platform + ")"
	}
	return shortID(item.id) + " (" + item.platform + ")"
}

// Load reads an image from a source: its config, and each layer's
// entries. It can take a while for a big image; cancel the context to
// stop it.
func Load(ctx context.Context, source string, options Options) (*Image, error) {
	opened, err := openStore(source, options.TempDir)
	if err != nil {
		return nil, err
	}
	image, err := load(ctx, opened, source, options)
	if err != nil {
		opened.close()
		return nil, err
	}
	return image, nil
}

func load(ctx context.Context, opened store, source string, options Options) (*Image, error) {
	found, err := candidates(opened)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", source, err)
	}
	chosen, err := pick(found, options, source)
	if err != nil {
		return nil, err
	}
	image := &Image{Ref: chosen.ref(opened), source: opened}
	var raw rawConfig
	if err := readJSON(opened, chosen.config, &raw); err != nil {
		return nil, fmt.Errorf("%s, the config: %w", source, err)
	}
	image.Config = Config{
		Created: raw.Created, Author: raw.Author, OS: raw.OS, Architecture: raw.Architecture, Variant: raw.Variant,
		User: raw.Config.User, WorkingDir: raw.Config.WorkingDir, Env: raw.Config.Env, Entrypoint: raw.Config.Entrypoint,
		Cmd: raw.Config.Cmd, ExposedPorts: keys(raw.Config.ExposedPorts), Volumes: keys(raw.Config.Volumes),
		Labels: raw.Config.Labels, StopSignal: raw.Config.StopSignal,
	}
	if len(raw.RootFS.DiffIDs) > 0 && len(raw.RootFS.DiffIDs) != len(chosen.layers) {
		return nil, fmt.Errorf("%s: the config names %d layers, the manifest %d", source, len(raw.RootFS.DiffIDs), len(chosen.layers))
	}
	var totalBytes int64
	for index, place := range chosen.layers {
		blob, err := opened.open(place.name)
		if err != nil {
			return nil, fmt.Errorf("%s, layer %d: %w", source, index+1, err)
		}
		layer := &Layer{Index: index, Digest: place.digest, Size: blob.Size(), blob: blob}
		if index < len(raw.RootFS.DiffIDs) {
			layer.DiffID = raw.RootFS.DiffIDs[index]
		}
		image.Layers = append(image.Layers, layer)
		totalBytes += blob.Size()
	}
	layerAt := 0
	for _, step := range raw.History {
		made := Step{Created: step.Created, CreatedBy: step.CreatedBy, Author: step.Author, Comment: step.Comment, Layer: -1}
		if !step.EmptyLayer && layerAt < len(image.Layers) {
			made.Layer = layerAt
			layer := image.Layers[layerAt]
			layer.Command, layer.Comment, layer.Created = step.CreatedBy, step.Comment, step.Created
			layerAt++
		}
		image.Config.History = append(image.Config.History, made)
	}

	var read int64
	progress := func(more int64) {
		read += more
		if options.Progress != nil {
			options.Progress(read, totalBytes)
		}
	}
	root := newNode(rootEntry(), nil)
	for _, layer := range image.Layers {
		if err := readLayer(ctx, layer, progress); err != nil {
			return nil, fmt.Errorf("%s, layer %d (%s): %w", source, layer.Index+1, shortID(layer.Digest), err)
		}
		// A hard link to a file of a layer below.
		for _, entry := range layer.entries {
			if entry.Kind == HardLink && entry.linked == nil {
				if target := root.Lookup(entry.Target); target != nil {
					entry.linked = target.Entry
					entry.Size = target.Entry.content().Size
				}
			}
		}
		below := copyTree(root, nil)
		layer.deletions = apply(root, layer, true)
		layer.root = layerTree(layer, below)
		for _, entry := range layer.entries {
			if entry.Kind == Folder && entry.Change == Unchanged {
				continue
			}
			switch entry.Change {
			case Added:
				layer.Added++
			case Modified:
				layer.Modified++
			}
		}
		layer.Deleted = len(layer.deletions)
	}
	total(root)
	image.root = root
	return image, nil
}

// Files is the image's files: all layers together.
func (image *Image) Files() *Node { return image.root }

// UpTo is the image's files as they are once a layer, from 0 at the
// bottom, is put over those below it.
func (image *Image) UpTo(layer int) *Node {
	root := newNode(rootEntry(), nil)
	for _, each := range image.Layers {
		if each.Index > layer {
			break
		}
		apply(root, each, false)
	}
	total(root)
	return root
}

// Close lets go of the image's source.
func (image *Image) Close() error {
	if image.source == nil {
		return nil
	}
	err := image.source.close()
	image.source = nil
	return err
}

// OpenEntry reads an entry's bytes: a file's, or a hard link's file's.
// A folder, a symlink or a deleted entry has none to read.
func (image *Image) OpenEntry(entry *Entry) (io.ReadCloser, error) {
	return image.OpenEntryContext(context.Background(), entry)
}

// OpenEntryContext reads an entry's bytes as OpenEntry does, stopping
// with the context: a file of a compressed layer is unpacked from the
// layer's start, which can take a while.
func (image *Image) OpenEntryContext(ctx context.Context, entry *Entry) (io.ReadCloser, error) {
	if image.source == nil {
		return nil, errors.New("the image is closed")
	}
	holder := entry.content()
	switch {
	case entry.Change == Deleted:
		return nil, fmt.Errorf("%s was deleted: %w", entry.Path, fs.ErrNotExist)
	case holder.Kind != File:
		return nil, fmt.Errorf("%s is a %s, with no content to read", entry.Path, holder.Kind)
	case holder.Layer < 0 || holder.Layer >= len(image.Layers):
		return nil, fmt.Errorf("%s is in no layer", entry.Path)
	}
	return image.Layers[holder.Layer].open(ctx, holder)
}

// Open reads a file of the image, by its path, following links.
func (image *Image) Open(name string) (io.ReadCloser, error) {
	found, err := resolve(image.root, name, true)
	if err != nil {
		return nil, err
	}
	return image.OpenEntry(found.Entry)
}
