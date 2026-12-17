//go:build unix

package undock

import (
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// newMemory is memory another process can map: a file of size bytes,
// and the app's mapping of it.
func newMemory(size int) (*os.File, []byte, error) {
	file, err := newMemoryFile()
	if err != nil {
		return nil, nil, err
	}
	if err := file.Truncate(int64(size)); err != nil {
		file.Close()
		return nil, nil, fmt.Errorf("sizing the frames' memory: %w", err)
	}
	memory, err := mapMemory(file, size)
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, memory, nil
}

// mapMemory maps a memory file, shared: what one process writes, the
// other reads.
func mapMemory(file *os.File, size int) ([]byte, error) {
	memory, err := unix.Mmap(int(file.Fd()), 0, size, unix.PROT_READ|unix.PROT_WRITE, unix.MAP_SHARED)
	if err != nil {
		return nil, fmt.Errorf("mapping the frames' memory: %w", err)
	}
	return memory, nil
}

// unmapMemory lets a mapping go.
func unmapMemory(memory []byte) {
	_ = unix.Munmap(memory)
}

// duplicate is another file of the same open file, to close apart.
func duplicate(file *os.File) (*os.File, error) {
	descriptor, err := unix.Dup(int(file.Fd()))
	if err != nil {
		return nil, fmt.Errorf("keeping the frames' memory: %w", err)
	}
	return os.NewFile(uintptr(descriptor), file.Name()), nil
}
