package imagefs

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// store is where a source's files are: a folder, or the entries of a tar.
// Each is read where it lies, without a copy.
type store interface {
	// open is a file of the source by its path, and its size.
	open(name string) (*io.SectionReader, error)
	has(name string) bool
	close() error
}

// folderStore is an OCI layout in a folder.
type folderStore struct {
	root  string
	files []*os.File
}

func (store *folderStore) open(name string) (*io.SectionReader, error) {
	file, err := os.Open(filepath.Join(store.root, filepath.FromSlash(name)))
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", name, err)
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, fmt.Errorf("reading %s: %w", name, err)
	}
	// Kept open until the image is closed: its contents are read later.
	store.files = append(store.files, file)
	return io.NewSectionReader(file, 0, info.Size()), nil
}

func (store *folderStore) has(name string) bool {
	info, err := os.Stat(filepath.Join(store.root, filepath.FromSlash(name)))
	return err == nil && !info.IsDir()
}

func (store *folderStore) close() error {
	var failed error
	for _, file := range store.files {
		failed = errors.Join(failed, file.Close())
	}
	store.files = nil
	return failed
}

// tarStore is a tar's entries, by name, read in place. temporary is the
// file it was unpacked to, removed when closed.
type tarStore struct {
	file      *os.File
	entries   map[string]span
	temporary string
}

// span is where an entry's bytes are in the tar.
type span struct{ offset, size int64 }

func (store *tarStore) open(name string) (*io.SectionReader, error) {
	found, ok := store.entries[name]
	if !ok {
		return nil, fmt.Errorf("%s: %w", name, fs.ErrNotExist)
	}
	return io.NewSectionReader(store.file, found.offset, found.size), nil
}

func (store *tarStore) has(name string) bool {
	_, ok := store.entries[name]
	return ok
}

func (store *tarStore) close() error {
	failed := store.file.Close()
	if store.temporary != "" {
		failed = errors.Join(failed, os.Remove(store.temporary))
	}
	return failed
}

// counter counts the bytes read through it.
type counter struct {
	reader io.Reader
	count  int64
}

func (counted *counter) Read(buffer []byte) (int, error) {
	read, err := counted.reader.Read(buffer)
	counted.count += int64(read)
	return read, err
}

// cleanName is a tar entry's name as a path: no "./", no leading or
// trailing slash; "." for the root.
func cleanName(name string) string {
	cleaned := path.Clean("/" + name)
	if cleaned == "/" {
		return "."
	}
	return strings.TrimPrefix(cleaned, "/")
}

// indexTar finds where each entry of a tar file is. The tar reader reads
// exactly a header's blocks, so what was read when Next returns is where
// the entry's bytes start.
func indexTar(file *os.File) (map[string]span, error) {
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return nil, fmt.Errorf("reading %s: %w", file.Name(), err)
	}
	counted := &counter{reader: file}
	reader := tar.NewReader(counted)
	entries := map[string]span{}
	// Older docker archives link a layer met twice to its first copy.
	links := map[string]string{}
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("reading %s as a tar: %w", file.Name(), err)
		}
		name := cleanName(header.Name)
		switch header.Typeflag {
		case tar.TypeReg:
			entries[name] = span{offset: counted.count, size: header.Size}
		case tar.TypeSymlink:
			links[name] = cleanName(path.Join(path.Dir(name), header.Linkname))
		case tar.TypeLink:
			links[name] = cleanName(header.Linkname)
		}
	}
	for name, target := range links {
		for hops := 0; hops < 8; hops++ {
			if found, ok := entries[target]; ok {
				entries[name] = found
				break
			}
			next, ok := links[target]
			if !ok {
				break
			}
			target = next
		}
	}
	return entries, nil
}

// openStore opens a source: a folder holding an OCI layout, or a tar of
// an image, gzipped or not. A gzipped tar is unpacked to a file in
// temporary (the system's when empty), as gzip can't be read from the
// middle.
func openStore(source string, temporary string) (store, error) {
	info, err := os.Stat(source)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", source, err)
	}
	if info.IsDir() {
		folder := &folderStore{root: source}
		if !folder.has("index.json") && !folder.has("manifest.json") {
			return nil, fmt.Errorf("%s holds no image: it has no index.json or manifest.json", source)
		}
		return folder, nil
	}
	file, err := os.Open(source)
	if err != nil {
		return nil, fmt.Errorf("opening %s: %w", source, err)
	}
	magic := make([]byte, 2)
	if _, err := io.ReadFull(file, magic); err != nil {
		file.Close()
		return nil, fmt.Errorf("%s is too short to be an image: %w", source, err)
	}
	unpacked := ""
	if magic[0] == 0x1f && magic[1] == 0x8b {
		file, unpacked, err = gunzip(file, temporary)
		if err != nil {
			return nil, fmt.Errorf("unpacking %s: %w", source, err)
		}
	}
	entries, err := indexTar(file)
	if err != nil {
		file.Close()
		if unpacked != "" {
			os.Remove(unpacked)
		}
		return nil, err
	}
	result := &tarStore{file: file, entries: entries, temporary: unpacked}
	if !result.has("index.json") && !result.has("manifest.json") {
		result.close()
		return nil, fmt.Errorf("%s holds no image: it has no index.json or manifest.json", source)
	}
	return result, nil
}

// gunzip unpacks a gzipped file to a temporary one, closing the first.
func gunzip(packed *os.File, temporary string) (*os.File, string, error) {
	defer packed.Close()
	if _, err := packed.Seek(0, io.SeekStart); err != nil {
		return nil, "", fmt.Errorf("reading: %w", err)
	}
	reader, err := gzip.NewReader(bufio.NewReader(packed))
	if err != nil {
		return nil, "", fmt.Errorf("reading gzip: %w", err)
	}
	defer reader.Close()
	file, err := os.CreateTemp(temporary, "image-*.tar")
	if err != nil {
		return nil, "", fmt.Errorf("making a file to unpack to: %w", err)
	}
	if _, err := io.Copy(file, reader); err != nil {
		file.Close()
		os.Remove(file.Name())
		return nil, "", fmt.Errorf("unpacking to %s: %w", file.Name(), err)
	}
	return file, file.Name(), nil
}
