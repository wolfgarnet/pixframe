package imagefs

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"

	"github.com/klauspost/compress/zstd"
)

// Compression is how a layer's tar is packed.
type Compression int

const (
	Uncompressed Compression = iota
	Gzip
	Zstd
)

var compressionNames = []string{"none", "gzip", "zstd"}

// String is the compression's name, as "gzip".
func (compression Compression) String() string {
	if compression < Uncompressed || compression > Zstd {
		return "unknown"
	}
	return compressionNames[compression]
}

// Layer is a layer of an image, from 0 at the bottom. Size is its blob's
// bytes as stored, FilesSize the bytes of the files it holds. Command and
// Created are from the history step that made it. Added, Modified and
// Deleted count what it did to the layers below: folders that are only
// the parents of its files aren't counted.
type Layer struct {
	Index       int
	Digest      string
	DiffID      string
	Compression Compression
	Size        int64
	FilesSize   int64
	Command     string
	Comment     string
	Created     time.Time
	Added       int
	Modified    int
	Deleted     int

	// entries are its own, in its tar's order; whiteouts the paths it
	// deletes, opaques the folders it empties of what is below;
	// deletions what it deleted, for its own view, once applied.
	entries   []*Entry
	whiteouts []string
	opaques   []string
	deletions []*Entry
	// blob is where the layer is read from; root its own view.
	blob *io.SectionReader
	root *Node
}

// Files is the layer's own view: what it adds and changes, what it
// deletes, and the folders they are in.
func (layer *Layer) Files() *Node { return layer.root }

// sniff finds how a blob is packed from its first bytes.
func sniff(start []byte) Compression {
	switch {
	case len(start) >= 2 && start[0] == 0x1f && start[1] == 0x8b:
		return Gzip
	case len(start) >= 4 && bytes.Equal(start[:4], []byte{0x28, 0xb5, 0x2f, 0xfd}):
		return Zstd
	}
	return Uncompressed
}

// unpacked is a reader of a blob's tar, unpacked as it was packed, and a
// func that closes what unpacking opened.
func unpacked(blob io.Reader, compression Compression) (io.Reader, func(), error) {
	switch compression {
	case Gzip:
		reader, err := gzip.NewReader(blob)
		if err != nil {
			return nil, nil, fmt.Errorf("reading gzip: %w", err)
		}
		return reader, func() { reader.Close() }, nil
	case Zstd:
		reader, err := zstd.NewReader(blob)
		if err != nil {
			return nil, nil, fmt.Errorf("reading zstd: %w", err)
		}
		return reader, reader.Close, nil
	}
	return blob, func() {}, nil
}

// watched reads a blob for loading: it tells progress of each read and
// stops when the context is done.
type watched struct {
	reader   io.Reader
	context  context.Context
	progress func(read int64)
}

func (reader *watched) Read(buffer []byte) (int, error) {
	if err := reader.context.Err(); err != nil {
		return 0, fmt.Errorf("stopped: %w", err)
	}
	read, err := reader.reader.Read(buffer)
	if read > 0 && reader.progress != nil {
		reader.progress(int64(read))
	}
	return read, err
}

// digestOf writes a hash as a digest.
func digestOf(sum hash.Hash) string { return "sha256:" + hex.EncodeToString(sum.Sum(nil)) }

// readLayer reads a layer's entries from its blob, in one stream: what
// it holds, where each file's bytes are, its whiteouts. It checks the
// blob against its digest, when known, and the tar against the config's
// diff ID, when known.
func readLayer(ctx context.Context, layer *Layer, progress func(read int64)) error {
	start := make([]byte, 4)
	read, _ := layer.blob.ReadAt(start, 0)
	layer.Compression = sniff(start[:read])
	blobSum := sha256.New()
	stream := &watched{reader: io.TeeReader(io.NewSectionReader(layer.blob, 0, layer.blob.Size()), blobSum), context: ctx, progress: progress}
	opened, closeUnpacked, err := unpacked(bufio.NewReader(stream), layer.Compression)
	if err != nil {
		return err
	}
	defer closeUnpacked()
	tarSum := sha256.New()
	counted := &counter{reader: io.TeeReader(opened, tarSum)}
	reader := tar.NewReader(counted)
	byPath := map[string]*Entry{}
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			if errors.Is(err, io.ErrUnexpectedEOF) {
				return fmt.Errorf("it is cut short: %w", err)
			}
			return fmt.Errorf("reading its tar: %w", err)
		}
		name := cleanName(header.Name)
		base := path.Base(name)
		if base == ".wh..wh..opq" {
			layer.opaques = append(layer.opaques, path.Dir(name))
			continue
		}
		if strings.HasPrefix(base, ".wh..wh.") {
			continue // AUFS' own bookkeeping
		}
		if deleted, ok := strings.CutPrefix(base, ".wh."); ok {
			layer.whiteouts = append(layer.whiteouts, cleanName(path.Join(path.Dir(name), deleted)))
			continue
		}
		if name == "." {
			continue
		}
		entry := &Entry{
			Path: name, Size: header.Size, Mode: fs.FileMode(header.Mode).Perm(),
			UID: header.Uid, GID: header.Gid, User: header.Uname, Group: header.Gname,
			Modified: header.ModTime, Layer: layer.Index, offset: counted.count,
		}
		switch header.Typeflag {
		case tar.TypeDir:
			entry.Kind, entry.Size = Folder, 0
		case tar.TypeSymlink:
			entry.Kind, entry.Target, entry.Size = Symlink, header.Linkname, int64(len(header.Linkname))
		case tar.TypeLink:
			entry.Kind, entry.Target = HardLink, cleanName(header.Linkname)
			entry.linked = byPath[entry.Target]
			if entry.linked != nil {
				entry.Size = entry.linked.content().Size
			}
		case tar.TypeChar, tar.TypeBlock:
			entry.Kind, entry.Size = Device, 0
		case tar.TypeFifo:
			entry.Kind, entry.Size = Pipe, 0
		}
		entry.Mode |= entry.typeBits()
		if header.Mode&0o4000 != 0 {
			entry.Mode |= fs.ModeSetuid
		}
		if header.Mode&0o2000 != 0 {
			entry.Mode |= fs.ModeSetgid
		}
		if header.Mode&0o1000 != 0 {
			entry.Mode |= fs.ModeSticky
		}
		// A path met again in the same layer: the last one counts.
		if earlier := byPath[name]; earlier != nil {
			for index, kept := range layer.entries {
				if kept == earlier {
					layer.entries = append(layer.entries[:index], layer.entries[index+1:]...)
					break
				}
			}
		}
		byPath[name] = entry
		layer.entries = append(layer.entries, entry)
	}
	for _, folder := range layer.opaques {
		if found := byPath[folder]; found != nil {
			found.Opaque = true
		}
	}
	// What follows the tar's end still counts in the digests.
	if _, err := io.Copy(io.Discard, counted); err != nil {
		return fmt.Errorf("reading its end: %w", err)
	}
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return fmt.Errorf("reading its end: %w", err)
	}
	if layer.Digest != "" && strings.HasPrefix(layer.Digest, "sha256:") && digestOf(blobSum) != layer.Digest {
		return fmt.Errorf("its content doesn't match its digest: it is %s", digestOf(blobSum))
	}
	if layer.DiffID != "" && strings.HasPrefix(layer.DiffID, "sha256:") && digestOf(tarSum) != layer.DiffID {
		return fmt.Errorf("its files don't match the config's diff ID %s: they are %s", layer.DiffID, digestOf(tarSum))
	}
	if layer.DiffID == "" {
		layer.DiffID = digestOf(tarSum)
	}
	if layer.Digest == "" {
		layer.Digest = digestOf(blobSum)
	}
	for _, entry := range layer.entries {
		if entry.Kind == File {
			layer.FilesSize += entry.Size
		}
	}
	return nil
}

// open reads an entry's bytes from its layer: in place when the layer
// isn't packed, else unpacked from the layer's start up to it.
func (layer *Layer) open(ctx context.Context, entry *Entry) (io.ReadCloser, error) {
	if layer.Compression == Uncompressed {
		return io.NopCloser(&watched{reader: io.NewSectionReader(layer.blob, entry.offset, entry.Size), context: ctx}), nil
	}
	stream := &watched{reader: io.NewSectionReader(layer.blob, 0, layer.blob.Size()), context: ctx}
	opened, closeUnpacked, err := unpacked(bufio.NewReader(stream), layer.Compression)
	if err != nil {
		return nil, fmt.Errorf("layer %d: %w", layer.Index+1, err)
	}
	if _, err := io.CopyN(io.Discard, opened, entry.offset); err != nil {
		closeUnpacked()
		return nil, fmt.Errorf("layer %d, finding %s: %w", layer.Index+1, entry.Path, err)
	}
	return readCloser{Reader: io.LimitReader(opened, entry.Size), close: closeUnpacked}, nil
}

// readCloser reads, and closes what it read from.
type readCloser struct {
	io.Reader
	close func()
}

func (reader readCloser) Close() error {
	reader.close()
	return nil
}
