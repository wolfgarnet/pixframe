package atomicfile

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestWrite(t *testing.T) {
	tests := []struct {
		name   string
		before string // "" for no file
	}{
		{name: "a new file, in a new folder"},
		{name: "a file replaced", before: "old content that is longer"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "a", "b.json")
			if test.before != "" {
				require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
				require.NoError(t, os.WriteFile(path, []byte(test.before), 0o600))
			}

			require.NoError(t, Write(path, []byte("new"), 0o644))

			data, err := os.ReadFile(path)
			require.NoError(t, err)
			assert.Equal(t, "new", string(data))
			info, err := os.Stat(path)
			require.NoError(t, err)
			assert.Equal(t, os.FileMode(0o644), info.Mode().Perm())
			entries, err := os.ReadDir(filepath.Dir(path))
			require.NoError(t, err)
			assert.Len(t, entries, 1, "no temporary file left")
		})
	}
}

func TestWriteFailureKeepsTheOldFile(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "b.json")
	require.NoError(t, os.WriteFile(path, []byte("old"), 0o644))
	require.NoError(t, os.Chmod(folder, 0o555)) // no temporary file can be made
	t.Cleanup(func() { _ = os.Chmod(folder, 0o755) })
	if os.Geteuid() == 0 {
		t.Skip("root writes anywhere")
	}

	err := Write(path, []byte("new"), 0o644)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "writing "+path)
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "old", string(data))
}

// WriteFrom writes what a reader reads; a reader that fails leaves the
// old file and no temporary one.
func TestWriteFrom(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "big.bin")
	require.NoError(t, WriteFrom(path, strings.NewReader("old"), 0o644))
	require.NoError(t, WriteFrom(path, strings.NewReader("new"), 0o600))
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "new", string(data))

	err = WriteFrom(path, io.MultiReader(strings.NewReader("half"), iotest.ErrReader(errors.New("cut"))), 0o600)
	assert.ErrorContains(t, err, "cut")
	data, err = os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "new", string(data))
	entries, err := os.ReadDir(folder)
	require.NoError(t, err)
	assert.Len(t, entries, 1)
}
