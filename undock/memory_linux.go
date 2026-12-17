package undock

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// newMemoryFile is a file with no name that lives in memory: the
// frames' shared memory.
func newMemoryFile() (*os.File, error) {
	descriptor, err := unix.MemfdCreate("pixframe-frames", unix.MFD_CLOEXEC)
	if err != nil {
		return nil, fmt.Errorf("making the frames' memory: %w", err)
	}
	return os.NewFile(uintptr(descriptor), "frames"), nil
}
