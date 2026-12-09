package atomicfile

import (
	"os"
	"path/filepath"
	"testing"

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
