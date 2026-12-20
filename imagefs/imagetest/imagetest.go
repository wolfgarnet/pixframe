// Package imagetest writes container images from a description, in the
// forms imagefs reads: as docker save writes them, as an OCI layout in a
// folder, and as an OCI layout in a tar. Tests use it to have images
// without an engine, and the example to have one to show.
package imagetest

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Compression is how a layer's tar is packed.
type Compression int

const (
	None Compression = iota
	Gzip
	Zstd
)

// File is an entry of a layer. A plain one is a file of Content. Folder
// makes a folder, Symlink a symbolic link to its target, Link a hard
// link to another path of the same layer. Whiteout deletes Path from the
// layers below; Opaque, on a folder, hides what the layers below have in
// it. Mode is 0o644 for a file and 0o755 for a folder when left out.
type File struct {
	Path     string
	Content  string
	Folder   bool
	Symlink  string
	Link     string
	Whiteout bool
	Opaque   bool
	Mode     fs.FileMode
	UID      int
	GID      int
	User     string
	Group    string
}

// Layer is a layer's files, how its tar is packed, and the command the
// history says made it.
type Layer struct {
	Files       []File
	Compression Compression
	CreatedBy   string
}

// Image is an image to write. Name is its reference, as "shop:1.0";
// OS and Architecture are "linux" and "amd64" when left out. The rest is
// its config.
type Image struct {
	Name         string
	OS           string
	Architecture string
	Variant      string
	Layers       []Layer
	Env          []string
	Entrypoint   []string
	Cmd          []string
	WorkingDir   string
	User         string
	ExposedPorts []string
	Volumes      []string
	Labels       map[string]string
	// Steps are history steps that made no layer, as ENV or LABEL, put
	// after the layers'.
	Steps []string
}

// Created is when every image and entry written was made, so what is
// written is the same each time.
var Created = time.Date(2026, time.January, 2, 3, 4, 5, 0, time.UTC)

// blob is written content and its digest.
type blob struct {
	digest string
	data   []byte
}

func digestOf(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func newBlob(data []byte) blob { return blob{digest: digestOf(data), data: data} }

// built is an image made into blobs.
type built struct {
	image    Image
	config   blob
	layers   []blob
	manifest blob
	// layerTypes are the layers' media types.
	layerTypes []string
}

func (image Image) platform() (string, string) {
	system, architecture := image.OS, image.Architecture
	if system == "" {
		system = "linux"
	}
	if architecture == "" {
		architecture = "amd64"
	}
	return system, architecture
}

// layerTar writes a layer's files as a tar.
func layerTar(layer Layer) ([]byte, error) {
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	for _, file := range layer.Files {
		header := &tar.Header{Name: file.Path, ModTime: Created, Uid: file.UID, Gid: file.GID, Uname: file.User, Gname: file.Group, Format: tar.FormatPAX}
		mode := file.Mode
		switch {
		case file.Whiteout:
			header.Name = path.Join(path.Dir(file.Path), ".wh."+path.Base(file.Path))
			header.Typeflag = tar.TypeReg
			mode = 0o644
		case file.Folder:
			header.Typeflag = tar.TypeDir
			header.Name = strings.TrimSuffix(file.Path, "/") + "/"
			if mode == 0 {
				mode = 0o755
			}
		case file.Symlink != "":
			header.Typeflag = tar.TypeSymlink
			header.Linkname = file.Symlink
			mode = 0o777
		case file.Link != "":
			header.Typeflag = tar.TypeLink
			header.Linkname = file.Link
		default:
			header.Typeflag = tar.TypeReg
			header.Size = int64(len(file.Content))
		}
		if mode == 0 {
			mode = 0o644
		}
		header.Mode = int64(mode.Perm())
		if err := writer.WriteHeader(header); err != nil {
			return nil, fmt.Errorf("writing %s: %w", file.Path, err)
		}
		if header.Typeflag == tar.TypeReg && header.Size > 0 {
			if _, err := writer.Write([]byte(file.Content)); err != nil {
				return nil, fmt.Errorf("writing %s: %w", file.Path, err)
			}
		}
		if file.Opaque {
			opaque := &tar.Header{Name: path.Join(file.Path, ".wh..wh..opq"), Typeflag: tar.TypeReg, Mode: 0o644, ModTime: Created, Format: tar.FormatPAX}
			if err := writer.WriteHeader(opaque); err != nil {
				return nil, fmt.Errorf("writing %s: %w", opaque.Name, err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("closing a layer: %w", err)
	}
	return buffer.Bytes(), nil
}

// pack compresses a layer's tar.
func pack(data []byte, compression Compression) ([]byte, string, error) {
	var buffer bytes.Buffer
	switch compression {
	case Gzip:
		writer := gzip.NewWriter(&buffer)
		if _, err := writer.Write(data); err != nil {
			return nil, "", fmt.Errorf("gzipping a layer: %w", err)
		}
		if err := writer.Close(); err != nil {
			return nil, "", fmt.Errorf("gzipping a layer: %w", err)
		}
		return buffer.Bytes(), "application/vnd.oci.image.layer.v1.tar+gzip", nil
	case Zstd:
		writer, err := zstd.NewWriter(&buffer)
		if err != nil {
			return nil, "", fmt.Errorf("zstd: %w", err)
		}
		if _, err := writer.Write(data); err != nil {
			return nil, "", fmt.Errorf("packing a layer with zstd: %w", err)
		}
		if err := writer.Close(); err != nil {
			return nil, "", fmt.Errorf("packing a layer with zstd: %w", err)
		}
		return buffer.Bytes(), "application/vnd.oci.image.layer.v1.tar+zstd", nil
	}
	return data, "application/vnd.oci.image.layer.v1.tar", nil
}

// build makes an image's blobs: its layers, its config, its manifest.
func build(image Image) (built, error) {
	result := built{image: image}
	var diffIDs []string
	type step struct {
		Created    time.Time `json:"created"`
		CreatedBy  string    `json:"created_by,omitempty"`
		EmptyLayer bool      `json:"empty_layer,omitempty"`
	}
	var history []step
	for index, layer := range image.Layers {
		data, err := layerTar(layer)
		if err != nil {
			return built{}, fmt.Errorf("layer %d: %w", index, err)
		}
		diffIDs = append(diffIDs, digestOf(data))
		packed, mediaType, err := pack(data, layer.Compression)
		if err != nil {
			return built{}, fmt.Errorf("layer %d: %w", index, err)
		}
		result.layers = append(result.layers, newBlob(packed))
		result.layerTypes = append(result.layerTypes, mediaType)
		history = append(history, step{Created: Created, CreatedBy: layer.CreatedBy})
	}
	for _, empty := range image.Steps {
		history = append(history, step{Created: Created, CreatedBy: empty, EmptyLayer: true})
	}
	set := func(values []string) map[string]struct{} {
		if len(values) == 0 {
			return nil
		}
		result := map[string]struct{}{}
		for _, value := range values {
			result[value] = struct{}{}
		}
		return result
	}
	system, architecture := image.platform()
	config := map[string]any{
		"created":      Created,
		"architecture": architecture,
		"os":           system,
		"config": map[string]any{
			"User": image.User, "Env": image.Env, "Entrypoint": image.Entrypoint, "Cmd": image.Cmd,
			"WorkingDir": image.WorkingDir, "ExposedPorts": set(image.ExposedPorts), "Volumes": set(image.Volumes),
			"Labels": image.Labels,
		},
		"rootfs":  map[string]any{"type": "layers", "diff_ids": diffIDs},
		"history": history,
	}
	if image.Variant != "" {
		config["variant"] = image.Variant
	}
	written, err := json.Marshal(config)
	if err != nil {
		return built{}, fmt.Errorf("the config: %w", err)
	}
	result.config = newBlob(written)
	layers := []map[string]any{}
	for index, layer := range result.layers {
		layers = append(layers, map[string]any{"mediaType": result.layerTypes[index], "digest": layer.digest, "size": len(layer.data)})
	}
	manifest, err := json.Marshal(map[string]any{
		"schemaVersion": 2,
		"mediaType":     "application/vnd.oci.image.manifest.v1+json",
		"config":        map[string]any{"mediaType": "application/vnd.oci.image.config.v1+json", "digest": result.config.digest, "size": len(written)},
		"layers":        layers,
	})
	if err != nil {
		return built{}, fmt.Errorf("the manifest: %w", err)
	}
	result.manifest = newBlob(manifest)
	return result, nil
}

// output is where files are written: a folder, or a tar.
type output interface {
	write(name string, data []byte) error
}

type folderOutput string

func (folder folderOutput) write(name string, data []byte) error {
	target := filepath.Join(string(folder), filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("making %s: %w", filepath.Dir(target), err)
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", target, err)
	}
	return nil
}

type tarOutput struct{ writer *tar.Writer }

func (output tarOutput) write(name string, data []byte) error {
	if err := output.writer.WriteHeader(&tar.Header{Name: name, Typeflag: tar.TypeReg, Size: int64(len(data)), Mode: 0o644, ModTime: Created}); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if _, err := output.writer.Write(data); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	return nil
}

// toTar writes a tar at a path, gzipped when asked, with what fill puts
// in it.
func toTar(target string, gzipped bool, fill func(out output) error) error {
	var buffer bytes.Buffer
	writer := tar.NewWriter(&buffer)
	if err := fill(tarOutput{writer}); err != nil {
		return err
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("closing %s: %w", target, err)
	}
	data := buffer.Bytes()
	if gzipped {
		var packed bytes.Buffer
		zipper := gzip.NewWriter(&packed)
		if _, err := zipper.Write(data); err != nil {
			return fmt.Errorf("gzipping %s: %w", target, err)
		}
		if err := zipper.Close(); err != nil {
			return fmt.Errorf("gzipping %s: %w", target, err)
		}
		data = packed.Bytes()
	}
	if err := os.WriteFile(target, data, 0o644); err != nil {
		return fmt.Errorf("writing %s: %w", target, err)
	}
	return nil
}

func buildAll(images []Image) ([]built, error) {
	var result []built
	for _, image := range images {
		made, err := build(image)
		if err != nil {
			return nil, fmt.Errorf("image %s: %w", image.Name, err)
		}
		result = append(result, made)
	}
	return result, nil
}

// WriteDocker writes images as docker save did before it wrote OCI
// layouts: a tar of manifest.json, each config as <digest>.json, and
// each layer as <digest>/layer.tar. gzipped packs the whole tar.
func WriteDocker(target string, gzipped bool, images ...Image) error {
	made, err := buildAll(images)
	if err != nil {
		return err
	}
	return toTar(target, gzipped, func(out output) error {
		type entry struct {
			Config   string
			RepoTags []string
			Layers   []string
		}
		var manifest []entry
		written := map[string]bool{}
		for _, image := range made {
			configName := strings.TrimPrefix(image.config.digest, "sha256:") + ".json"
			item := entry{Config: configName}
			if image.image.Name != "" {
				item.RepoTags = []string{image.image.Name}
			}
			if err := out.write(configName, image.config.data); err != nil {
				return err
			}
			for _, layer := range image.layers {
				name := strings.TrimPrefix(layer.digest, "sha256:") + "/layer.tar"
				item.Layers = append(item.Layers, name)
				if !written[name] {
					written[name] = true
					if err := out.write(name, layer.data); err != nil {
						return err
					}
				}
			}
			manifest = append(manifest, item)
		}
		data, err := json.Marshal(manifest)
		if err != nil {
			return fmt.Errorf("manifest.json: %w", err)
		}
		return out.write("manifest.json", data)
	})
}

// WriteLayout writes images as an OCI layout in a folder. Images of the
// same name and different platforms go under one index, as a
// multi-platform image does.
func WriteLayout(folder string, images ...Image) error {
	made, err := buildAll(images)
	if err != nil {
		return err
	}
	return writeLayout(folderOutput(folder), made, false)
}

// WriteLayoutTar writes images as an OCI layout in a tar, with a
// manifest.json too, as docker save writes them since version 25.
// gzipped packs the whole tar.
func WriteLayoutTar(target string, gzipped bool, images ...Image) error {
	made, err := buildAll(images)
	if err != nil {
		return err
	}
	return toTar(target, gzipped, func(out output) error { return writeLayout(out, made, true) })
}

func writeLayout(out output, made []built, dockerManifest bool) error {
	blobs := map[string][]byte{}
	put := func(content blob) { blobs[content.digest] = content.data }
	descriptor := func(mediaType string, content blob) map[string]any {
		return map[string]any{"mediaType": mediaType, "digest": content.digest, "size": len(content.data)}
	}
	// By name, in the order first met.
	var names []string
	byName := map[string][]built{}
	for _, image := range made {
		put(image.config)
		put(image.manifest)
		for _, layer := range image.layers {
			put(layer)
		}
		if _, seen := byName[image.image.Name]; !seen {
			names = append(names, image.image.Name)
		}
		byName[image.image.Name] = append(byName[image.image.Name], image)
	}
	var top []map[string]any
	for _, name := range names {
		group := byName[name]
		annotations := map[string]any{}
		if name != "" {
			annotations["org.opencontainers.image.ref.name"] = name
			annotations["io.containerd.image.name"] = name
		}
		if len(group) == 1 {
			item := descriptor("application/vnd.oci.image.manifest.v1+json", group[0].manifest)
			item["annotations"] = annotations
			top = append(top, item)
			continue
		}
		var manifests []map[string]any
		for _, image := range group {
			item := descriptor("application/vnd.oci.image.manifest.v1+json", image.manifest)
			system, architecture := image.image.platform()
			platform := map[string]any{"os": system, "architecture": architecture}
			if image.image.Variant != "" {
				platform["variant"] = image.image.Variant
			}
			item["platform"] = platform
			manifests = append(manifests, item)
		}
		index, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": "application/vnd.oci.image.index.v1+json", "manifests": manifests})
		if err != nil {
			return fmt.Errorf("an index: %w", err)
		}
		inner := newBlob(index)
		put(inner)
		item := descriptor("application/vnd.oci.image.index.v1+json", inner)
		item["annotations"] = annotations
		top = append(top, item)
	}
	digests := make([]string, 0, len(blobs))
	for digest := range blobs {
		digests = append(digests, digest)
	}
	sort.Strings(digests)
	for _, digest := range digests {
		if err := out.write("blobs/sha256/"+strings.TrimPrefix(digest, "sha256:"), blobs[digest]); err != nil {
			return err
		}
	}
	if err := out.write("oci-layout", []byte(`{"imageLayoutVersion":"1.0.0"}`)); err != nil {
		return err
	}
	index, err := json.Marshal(map[string]any{"schemaVersion": 2, "mediaType": "application/vnd.oci.image.index.v1+json", "manifests": top})
	if err != nil {
		return fmt.Errorf("index.json: %w", err)
	}
	if err := out.write("index.json", index); err != nil {
		return err
	}
	if !dockerManifest {
		return nil
	}
	type entry struct {
		Config   string
		RepoTags []string
		Layers   []string
	}
	var manifest []entry
	for _, image := range made {
		item := entry{Config: "blobs/sha256/" + strings.TrimPrefix(image.config.digest, "sha256:")}
		if image.image.Name != "" {
			item.RepoTags = []string{image.image.Name}
		}
		for _, layer := range image.layers {
			item.Layers = append(item.Layers, "blobs/sha256/"+strings.TrimPrefix(layer.digest, "sha256:"))
		}
		manifest = append(manifest, item)
	}
	data, err := json.Marshal(manifest)
	if err != nil {
		return fmt.Errorf("manifest.json: %w", err)
	}
	return out.write("manifest.json", data)
}

// Script writes a shell script to folder that runs body, and gives back
// the command that runs it, quoted, as an Engine's commands are written:
// a stand-in for Docker in tests.
func Script(folder string, name string, body string) (string, error) {
	path := filepath.Join(folder, name)
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		return "", fmt.Errorf("writing the script %s: %w", name, err)
	}
	return "'" + path + "'", nil
}
