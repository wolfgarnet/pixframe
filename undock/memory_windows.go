package undock

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

// newMemory is memory another process can map: a mapping of size bytes
// on the paging file, and the app's view of it.
func newMemory(size int) (*os.File, []byte, error) {
	handle, err := windows.CreateFileMapping(windows.InvalidHandle, nil, windows.PAGE_READWRITE, uint32(uint64(size)>>32), uint32(size), nil)
	if err != nil {
		return nil, nil, fmt.Errorf("making the frames' memory: %w", err)
	}
	file := os.NewFile(uintptr(handle), "frames")
	memory, err := mapMemory(file, size)
	if err != nil {
		file.Close()
		return nil, nil, err
	}
	return file, memory, nil
}

// mapMemory maps a mapping, shared: what one process writes, the other
// reads.
func mapMemory(file *os.File, size int) ([]byte, error) {
	address, err := windows.MapViewOfFile(windows.Handle(file.Fd()), windows.FILE_MAP_READ|windows.FILE_MAP_WRITE, 0, 0, uintptr(size))
	if err != nil {
		return nil, fmt.Errorf("mapping the frames' memory: %w", err)
	}
	return unsafe.Slice((*byte)(unsafe.Add(nil, address)), size), nil
}

// unmapMemory lets a mapping go.
func unmapMemory(memory []byte) {
	if len(memory) > 0 {
		_ = windows.UnmapViewOfFile(uintptr(unsafe.Pointer(&memory[0])))
	}
}

// duplicate is another handle of the same mapping, to close apart.
func duplicate(file *os.File) (*os.File, error) {
	process := windows.CurrentProcess()
	var copied windows.Handle
	if err := windows.DuplicateHandle(process, windows.Handle(file.Fd()), process, &copied, 0, false, windows.DUPLICATE_SAME_ACCESS); err != nil {
		return nil, fmt.Errorf("keeping the frames' memory: %w", err)
	}
	return os.NewFile(uintptr(copied), file.Name()), nil
}
