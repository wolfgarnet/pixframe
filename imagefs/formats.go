package imagefs

import (
	"encoding/json"
	"fmt"
	"io"
	"path"
	"strings"
)

// descriptor points at a blob, as OCI writes it.
type descriptor struct {
	MediaType   string            `json:"mediaType"`
	Digest      string            `json:"digest"`
	Size        int64             `json:"size"`
	Platform    *platform         `json:"platform,omitempty"`
	Annotations map[string]string `json:"annotations,omitempty"`
}

type platform struct {
	Architecture string `json:"architecture"`
	OS           string `json:"os"`
	Variant      string `json:"variant,omitempty"`
}

func (found platform) String() string {
	written := found.OS + "/" + found.Architecture
	if found.Variant != "" {
		written += "/" + found.Variant
	}
	return written
}

// document is an index or a manifest: an index has Manifests, a manifest
// a Config and Layers.
type document struct {
	MediaType string       `json:"mediaType"`
	Manifests []descriptor `json:"manifests"`
	Config    descriptor   `json:"config"`
	Layers    []descriptor `json:"layers"`
}

// dockerEntry is an image in docker save's manifest.json.
type dockerEntry struct {
	Config   string
	RepoTags []string
	Layers   []string
}

// layerSource is where a layer's blob is, and its digest when the
// source gives it.
type layerSource struct {
	name   string
	digest string
	size   int64
}

// candidate is an image a source holds.
type candidate struct {
	tags     []string
	config   string
	layers   []layerSource
	platform string
	id       string
}

// blobName is where a layout keeps a blob.
func blobName(digest string) string {
	algorithm, hex, _ := strings.Cut(digest, ":")
	return "blobs/" + algorithm + "/" + hex
}

// digestOfName is the digest a layout's blob path names, or "".
func digestOfName(name string) string {
	if rest, ok := strings.CutPrefix(name, "blobs/"); ok {
		if algorithm, hex, ok := strings.Cut(rest, "/"); ok && !strings.Contains(hex, "/") {
			return algorithm + ":" + hex
		}
	}
	return ""
}

func readJSON(source store, name string, into any) error {
	reader, err := source.open(name)
	if err != nil {
		return err
	}
	data, err := io.ReadAll(reader)
	if err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("reading %s as JSON: %w", name, err)
	}
	return nil
}

// isIndex says whether a media type is an index of manifests.
func isIndex(mediaType string) bool {
	return mediaType == "application/vnd.oci.image.index.v1+json" ||
		mediaType == "application/vnd.docker.distribution.manifest.list.v2+json"
}

// candidates are the images a source holds: from docker's manifest.json
// when it has one, as it names the tags; else from the layout's
// index.json.
func candidates(source store) ([]candidate, error) {
	var found []candidate
	if source.has("manifest.json") {
		var entries []dockerEntry
		if err := readJSON(source, "manifest.json", &entries); err != nil {
			return nil, err
		}
		for _, entry := range entries {
			item := candidate{tags: entry.RepoTags, config: cleanName(entry.Config), id: digestOfName(cleanName(entry.Config))}
			if item.id == "" {
				// The older layout names a config by its digest's hex.
				item.id = "sha256:" + strings.TrimSuffix(path.Base(entry.Config), ".json")
			}
			for _, layer := range entry.Layers {
				name := cleanName(layer)
				item.layers = append(item.layers, layerSource{name: name, digest: digestOfName(name)})
			}
			found = append(found, item)
		}
	} else {
		var index document
		if err := readJSON(source, "index.json", &index); err != nil {
			return nil, err
		}
		for _, entry := range index.Manifests {
			name := entry.Annotations["io.containerd.image.name"]
			if name == "" {
				name = entry.Annotations["org.opencontainers.image.ref.name"]
			}
			more, err := fromDescriptor(source, entry, name, nil)
			if err != nil {
				return nil, err
			}
			found = append(found, more...)
		}
	}
	for index := range found {
		if err := found[index].readPlatform(source); err != nil {
			return nil, err
		}
	}
	return found, nil
}

// fromDescriptor follows a descriptor to its manifests, through indexes.
func fromDescriptor(source store, entry descriptor, name string, given *platform) ([]candidate, error) {
	if entry.Platform != nil {
		given = entry.Platform
	}
	// Attestations and other manifests that aren't images.
	if given != nil && given.OS == "unknown" {
		return nil, nil
	}
	var read document
	if err := readJSON(source, blobName(entry.Digest), &read); err != nil {
		return nil, fmt.Errorf("the manifest %s: %w", entry.Digest, err)
	}
	if isIndex(entry.MediaType) || isIndex(read.MediaType) || len(read.Manifests) > 0 {
		var found []candidate
		for _, inner := range read.Manifests {
			more, err := fromDescriptor(source, inner, name, given)
			if err != nil {
				return nil, err
			}
			found = append(found, more...)
		}
		return found, nil
	}
	item := candidate{config: blobName(read.Config.Digest), id: read.Config.Digest}
	if name != "" {
		item.tags = []string{name}
	}
	if given != nil {
		item.platform = given.String()
	}
	for _, layer := range read.Layers {
		item.layers = append(item.layers, layerSource{name: blobName(layer.Digest), digest: layer.Digest, size: layer.Size})
	}
	return []candidate{item}, nil
}

// readPlatform takes the platform from the config when no index gave it.
func (item *candidate) readPlatform(source store) error {
	if item.platform != "" {
		return nil
	}
	var config platform
	if err := readJSON(source, item.config, &config); err != nil {
		return fmt.Errorf("the config %s: %w", item.config, err)
	}
	item.platform = config.String()
	return nil
}

// ref is the candidate as the app sees it.
func (item candidate) ref(source store) Ref {
	result := Ref{Tags: item.tags, Platform: item.platform, ID: item.id, Layers: len(item.layers)}
	if len(item.tags) > 0 {
		result.Name = item.tags[0]
	} else {
		result.Name = shortID(item.id)
	}
	for _, layer := range item.layers {
		size := layer.size
		if size == 0 {
			if reader, err := source.open(layer.name); err == nil {
				size = reader.Size()
			}
		}
		result.Size += size
	}
	return result
}

// shortID is an ID as engines show it: twelve hex digits.
func shortID(id string) string {
	_, hex, _ := strings.Cut(id, ":")
	if len(hex) > 12 {
		return hex[:12]
	}
	return hex
}
