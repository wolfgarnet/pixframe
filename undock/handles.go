package undock

import (
	"fmt"
	"strconv"
	"strings"
)

// handlesEnvironment names the handles a viewer inherits on Windows,
// where a child's files are handles that keep their numbers, not file
// descriptors in a known order: its reading end, its writing end, and the
// frames' memory when it has frames.
const handlesEnvironment = environment + "_HANDLES"

// formatHandles writes handles as the environment carries them.
func formatHandles(handles []uintptr) string {
	written := make([]string, len(handles))
	for index, handle := range handles {
		written[index] = strconv.FormatUint(uint64(handle), 10)
	}
	return strings.Join(written, ",")
}

// parseHandles reads handles as formatHandles writes them.
func parseHandles(text string) ([]uintptr, error) {
	if strings.TrimSpace(text) == "" {
		return nil, nil
	}
	var handles []uintptr
	for _, part := range strings.Split(text, ",") {
		handle, err := strconv.ParseUint(strings.TrimSpace(part), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("reading the handles from the app: %w", err)
		}
		handles = append(handles, uintptr(handle))
	}
	return handles, nil
}
