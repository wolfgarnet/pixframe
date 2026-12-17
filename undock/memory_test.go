package undock

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestMemoryIsShared maps the frames' memory twice, as the app and a
// viewer do, through another handle of it: what one writes, the other
// reads.
func TestMemoryIsShared(t *testing.T) {
	file, memory, err := newMemory(framesSize(4, 4))
	require.NoError(t, err)
	copied, err := duplicate(file)
	require.NoError(t, err)
	require.NoError(t, file.Close())
	other, err := mapMemory(copied, framesSize(4, 4))
	require.NoError(t, err)
	require.NoError(t, copied.Close(), "the mapping outlives its file")

	memory[framesHeader] = 42
	assert.Equal(t, byte(42), other[framesHeader])
	state(other).Store(5)
	assert.Equal(t, uint32(5), state(memory).Load())
	unmapMemory(memory)
	unmapMemory(other)
}

func TestHandlesInTheEnvironment(t *testing.T) {
	tests := []struct {
		name    string
		handles []uintptr
		written string
	}{
		{name: "the channel", handles: []uintptr{316, 320}, written: "316,320"},
		{name: "and the frames", handles: []uintptr{316, 320, 1024}, written: "316,320,1024"},
		{name: "none", written: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.written, formatHandles(test.handles))
			read, err := parseHandles(test.written)
			require.NoError(t, err)
			assert.Equal(t, test.handles, read)
		})
	}
	_, err := parseHandles("316,pipe")
	assert.ErrorContains(t, err, "reading the handles from the app")
}
