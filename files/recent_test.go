package files

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRecent(t *testing.T) {
	recent := Recent{Limit: 3}
	for _, path := range []string{"/a/one.txt", "/a/two.txt", "/a/../a/one.txt", "/b/three.txt", "/b/four.txt"} {
		recent.Add(path)
	}
	assert.Equal(t, []string{"/b/four.txt", "/b/three.txt", "/a/one.txt"}, recent.Paths(), "newest first, each once, cleaned, within the limit")
	recent.Remove("/b/three.txt")
	assert.Equal(t, []string{"/b/four.txt", "/a/one.txt"}, recent.State())

	var again Recent
	again.Restore(recent.State())
	assert.Equal(t, recent.Paths(), again.Paths())
}

func TestRecentItems(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{"one.txt", filepath.Join("other", "one.txt"), "two.txt"} {
		require.NoError(t, os.MkdirAll(filepath.Dir(filepath.Join(folder, name)), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), nil, 0o644))
	}
	var recent Recent
	assert.Equal(t, "No files yet", recent.Items(nil)[0].Name)
	assert.Nil(t, recent.Items(nil)[0].Run)

	for _, name := range []string{"gone.txt", "two.txt", filepath.Join("other", "one.txt"), "one.txt"} {
		recent.Add(filepath.Join(folder, name))
	}
	var opened string
	items := recent.Items(func(path string) { opened = path })
	var labels []string
	for _, item := range items {
		labels = append(labels, item.Name)
	}
	assert.Equal(t, []string{"one.txt — " + folder, "one.txt — " + filepath.Join(folder, "other"), "two.txt"}, labels,
		"a file gone is left out; two of a name show their folders")
	items[2].Run()
	assert.Equal(t, filepath.Join(folder, "two.txt"), opened)
}
