package browser

import (
	stdimage "image"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
	"github.com/wolfgarnet/pixframe/tree"
)

// linked is an image of links: to a folder, absolute, through another
// link, to itself, to nothing, and to a file.
var linked = imagetest.Image{Name: "linked:1", Layers: []imagetest.Layer{
	{Files: []imagetest.File{
		{Path: "usr/bin/tool", Content: "#!/bin/sh"},
		{Path: "usr/lib/libc.so", Content: "elf"},
		{Path: "bin", Symlink: "usr/bin"},
		{Path: "lib", Symlink: "/usr/lib"},
		{Path: "sbin", Symlink: "bin"},
		{Path: "loop", Symlink: "loop"},
		{Path: "dangling", Symlink: "nowhere"},
		{Path: "usr/bin/run", Symlink: "tool"},
	}},
	{Files: []imagetest.File{{Path: "etc/motd", Content: "hi"}, {Path: "opt/tools", Symlink: "/usr/bin"}}},
}}

func linkedBrowser(t *testing.T) *Browser {
	t.Helper()
	source := filepath.Join(t.TempDir(), "linked.tar")
	require.NoError(t, imagetest.WriteDocker(source, false, linked))
	browser := New(testKit(t), Options{})
	t.Cleanup(browser.Close)
	browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
	browser.Open(source)
	require.NotNil(t, browser.Image(), browser.foot.Label)
	return browser
}

func TestALinkToAFolderFollowed(t *testing.T) {
	tests := []struct {
		link   string
		cursor string
	}{
		{"bin", "usr/bin"},
		{"lib", "usr/lib"},
		{"sbin", "usr/bin"},
	}
	for _, test := range tests {
		t.Run(test.link, func(t *testing.T) {
			browser := linkedBrowser(t)
			link := rowAt(t, browser, test.link)
			assert.True(t, strings.HasSuffix(targetCell(link), "/"), "a folder's target ends with /")
			browser.files.SetCursor(link)
			browser.activate(link)
			cursor := browser.files.Cursor()
			require.NotNil(t, cursor)
			assert.Equal(t, "/"+test.cursor, "/"+nodeOf(t, cursor).Path())
			assert.True(t, browser.files.Opened(cursor), "opened where it points")

			browser.Back()
			assert.Equal(t, test.link, nodeOf(t, browser.files.Cursor()).Path(), "back to the link")
			browser.Back()
			assert.Equal(t, test.link, nodeOf(t, browser.files.Cursor()).Path(), "nothing more to go back to")
		})
	}
}

func TestLinksThatGoNowhere(t *testing.T) {
	browser := linkedBrowser(t)
	for _, name := range []string{"dangling", "loop"} {
		link := rowAt(t, browser, name)
		browser.files.SetCursor(link)
		browser.activate(link)
		assert.Contains(t, browser.foot.Label, "/"+name+" is a link to")
		assert.Equal(t, name, nodeOf(t, browser.files.Cursor()).Path(), "the cursor stays")
	}
}

func TestALinkToAFileShowsIt(t *testing.T) {
	browser := linkedBrowser(t)
	run := rowAt(t, browser, "usr", "bin", "run")
	assert.Equal(t, "tool", targetCell(run), "no slash for a file")
	browser.activate(run)
	require.True(t, browser.viewer.open, browser.foot.Label)
	assert.Equal(t, "#!/bin/sh", string(browser.viewer.data))
	assert.Empty(t, browser.back, "nothing to go back to")
}

func TestALinkToALowerLayer(t *testing.T) {
	browser := linkedBrowser(t)
	browser.PickLayer(1)
	link := rowAt(t, browser, "opt", "tools")
	assert.Equal(t, "/usr/bin", targetCell(link), "not a folder in the layer's own files")
	browser.files.SetCursor(link)
	browser.activate(link)
	assert.Contains(t, browser.foot.Label, "which isn't in this layer")

	browser.SetUpToLayer(true)
	link = rowAt(t, browser, "opt", "tools")
	assert.Equal(t, "/usr/bin/", targetCell(link), "the image up to the layer has it")
	browser.files.SetCursor(link)
	browser.activate(link)
	assert.Equal(t, "usr/bin", nodeOf(t, browser.files.Cursor()).Path())
}

func TestALinkInAContainerFollowed(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	openShop(t, browser)
	link := rowAt(t, browser, "bin")
	assert.Equal(t, "usr/bin", targetCell(link), "not known to be a folder before it is read")
	browser.files.SetCursor(link)
	browser.activate(link)
	settle(t, browser)
	cursor := browser.files.Cursor()
	require.NotNil(t, cursor)
	assert.Equal(t, "usr/bin", nodeOf(t, cursor).Path(), "the folders on the way read first")
	assert.True(t, browser.files.Opened(cursor))
	assert.Equal(t, "usr/bin/", targetCell(rowAt(t, browser, "bin")), "known once read")

	browser.Back()
	settle(t, browser)
	assert.Equal(t, "bin", nodeOf(t, browser.files.Cursor()).Path())
}

func nodeOf(t *testing.T, row *tree.Row) *imagefs.Node {
	t.Helper()
	require.NotNil(t, row)
	node, ok := row.Value.(*imagefs.Node)
	require.True(t, ok)
	return node
}

// targetCell is a row's Target column.
func targetCell(row *tree.Row) string { return row.Cells[len(row.Cells)-1].Text }
