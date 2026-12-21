package browser

import (
	stdimage "image"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
)

// An empty folder has nothing to open, and says so.
func TestAnEmptyFolderSaysSo(t *testing.T) {
	source := filepath.Join(t.TempDir(), "mounts.tar")
	require.NoError(t, imagetest.WriteDocker(source, false, imagetest.Image{Name: "mounts:1", Layers: []imagetest.Layer{
		{Files: []imagetest.File{{Path: "work", Folder: true}, {Path: "etc/hosts", Content: "localhost"}}},
	}}))
	browser := New(testKit(t), Options{})
	t.Cleanup(browser.Close)
	browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
	browser.Open(source)
	require.NotNil(t, browser.Image(), browser.foot.Label)

	var work, etc int
	for index, row := range browser.files.Rows() {
		switch row.Cells[0].Text {
		case "work/":
			work = index
		case "etc/":
			etc = index
		}
	}
	empty, full := browser.files.Rows()[work], browser.files.Rows()[etc]
	assert.Equal(t, "empty", empty.Cells[1].Text)
	assert.Equal(t, "0", empty.Cells[1].OutText(), "exported as a size")
	assert.Equal(t, browser.kit.Theme.Dim, empty.Colour)
	assert.False(t, empty.Lazy)
	assert.NotEqual(t, "empty", full.Cells[1].Text)
	assert.Nil(t, full.Colour)

	browser.files.SetCursor(empty)
	assert.Contains(t, browser.footText(), "/work  ·  empty folder")
}

// A new build of a tag kept takes the place of the one before; other
// tags', and names that only begin alike, stay.
func TestOlderBuildsForgotten(t *testing.T) {
	folder := t.TempDir()
	for _, name := range []string{"shop_1.0-aaaaaaaaaaaa.tar", "shop_1.0-beta-bbbbbbbbbbbb.tar", "shop_2.0-cccccccccccc.tar", "shop_1.0-notes.tar"} {
		require.NoError(t, os.WriteFile(filepath.Join(folder, name), nil, 0o644))
	}
	local := imagefs.Local{Repository: "shop", Tag: "1.0", ID: "sha256:0a1b2c3d4e5f6789"}
	kept := filepath.Join(folder, SavedName(local))
	require.NoError(t, os.WriteFile(kept, nil, 0o644))
	forgetOlder(kept, local)
	left, err := filepath.Glob(filepath.Join(folder, "*"))
	require.NoError(t, err)
	for index := range left {
		left[index] = filepath.Base(left[index])
	}
	assert.ElementsMatch(t, []string{"shop_1.0-0a1b2c3d4e5f.tar", "shop_1.0-beta-bbbbbbbbbbbb.tar", "shop_2.0-cccccccccccc.tar", "shop_1.0-notes.tar"}, left)
}
