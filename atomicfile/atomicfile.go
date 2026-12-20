// Package atomicfile writes a file whole or not at all: through a temporary
// file beside it, synced and then renamed over it. A crash or a full disk
// leaves the old file, never half a new one.
package atomicfile

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Write replaces the file at path with data, making its folder if missing.
// The file gets perm; a file that was there keeps the new perm too.
func Write(path string, data []byte, perm os.FileMode) error {
	return WriteFrom(path, bytes.NewReader(data), perm)
}

// WriteFrom replaces the file at path with what source reads, as Write
// does, so a big file need not be held whole. A source that fails leaves
// the old file.
func WriteFrom(path string, source io.Reader, perm os.FileMode) error {
	folder := filepath.Dir(path)
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	// A name of its own: two writers never share a temporary file.
	temporary, err := os.CreateTemp(folder, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	defer os.Remove(temporary.Name()) // a no-op once renamed
	if _, err := io.Copy(temporary, source); err != nil {
		temporary.Close()
		return fmt.Errorf("writing %s: %w", path, err)
	}
	// Synced before the rename, so a power cut can't leave the new name on
	// empty content.
	if err := temporary.Sync(); err != nil {
		temporary.Close()
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := os.Chmod(temporary.Name(), perm); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	if err := os.Rename(temporary.Name(), path); err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}
