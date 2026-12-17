//go:build unix && !linux

package undock

import (
	"fmt"
	"os"
)

// newMemoryFile is a file with no name: one made and removed at once,
// which stays while it is open. macOS has no memfd.
func newMemoryFile() (*os.File, error) {
	file, err := os.CreateTemp("", "pixframe-frames-")
	if err != nil {
		return nil, fmt.Errorf("making the frames' memory: %w", err)
	}
	if err := os.Remove(file.Name()); err != nil {
		file.Close()
		return nil, fmt.Errorf("making the frames' memory: %w", err)
	}
	return file, nil
}
