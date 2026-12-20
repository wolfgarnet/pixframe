package browser

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
)

// manyLines is a text of 3000 numbered lines.
func manyLines() string {
	var lines strings.Builder
	for index := range 3000 {
		fmt.Fprintf(&lines, "line %d\n", index+1)
	}
	return lines.String()
}

// contents is an image of text, bytes, a long text, links, and a file a
// later layer deletes.
var contents = imagetest.Image{
	Name: "contents:1",
	Layers: []imagetest.Layer{
		{Compression: imagetest.Gzip, Files: []imagetest.File{
			{Path: "etc/config", Content: "name = shop\r\n\tport = 80\n"},
			{Path: "bin/blob", Content: "ELF\x00\x01\x02 binary bytes, more than sixteen", Mode: 0o755},
			{Path: "var/long.txt", Content: manyLines()},
			{Path: "var/gone.txt", Content: "was here"},
			{Path: "var/empty", Content: ""},
		}},
		{Files: []imagetest.File{
			{Path: "var/gone.txt", Whiteout: true},
			{Path: "etc/link", Symlink: "config"},
			{Path: "etc/hard", Link: "etc/config"},
		}},
	},
}

// recorder is a clipboard that keeps what was copied.
type recorder struct{ copies []string }

func (clipboard *recorder) Write(value string) error {
	clipboard.copies = append(clipboard.copies, value)
	return nil
}

func (clipboard *recorder) Read() (string, error) { return "", nil }

// openedContents is a browser of the contents image, read at once.
func openedContents(t *testing.T, options Options) (*Browser, *recorder) {
	t.Helper()
	source := filepath.Join(t.TempDir(), "contents.tar")
	require.NoError(t, imagetest.WriteDocker(source, false, contents))
	clipboard := &recorder{}
	kit := testKit(t)
	kit.Clipboard = clipboard
	browser := New(kit, options)
	browser.Open(source)
	require.NotNil(t, browser.Image(), browser.foot.Label)
	t.Cleanup(browser.Close)
	return browser, clipboard
}

func nodeAt(t *testing.T, root *imagefs.Node, path string) *imagefs.Node {
	t.Helper()
	node := root.Lookup(path)
	require.NotNil(t, node, path)
	return node
}

// Text shows by lines, numbered, its tabs as spaces; bytes as hex.
func TestViewTextAndBytes(t *testing.T) {
	browser, _ := openedContents(t, Options{})
	files := browser.Image().Files()
	browser.View(nodeAt(t, files, "etc/config"))
	require.True(t, browser.IsViewing())
	assert.Equal(t, []string{"name = shop", "    port = 80"}, browser.Viewed())
	assert.False(t, browser.viewer.hex)
	assert.Contains(t, browser.viewer.title(), "/etc/config")

	browser.View(nodeAt(t, files, "bin/blob"))
	assert.True(t, browser.viewer.hex, "a zero byte: not text")
	require.Len(t, browser.Viewed(), 3)
	assert.Equal(t, "00000000  45 4c 46 00 01 02 20 62  69 6e 61 72 79 20 62 79  |ELF... binary by|", browser.Viewed()[0])

	browser.View(nodeAt(t, files, "etc/config"))
	browser.ShowHex(true)
	assert.True(t, strings.HasPrefix(browser.Viewed()[0], "00000000  6e 61 6d 65"), "text as hex, when asked")
	browser.viewer.Typed('h')
	assert.Equal(t, "name = shop", browser.Viewed()[0], "h turns it back")

	browser.View(nodeAt(t, files, "var/empty"))
	assert.Contains(t, browser.viewer.footText(), "Empty")
}

// A file longer than MaxPreview shows its start, and says so.
func TestMaxPreview(t *testing.T) {
	browser, _ := openedContents(t, Options{MaxPreview: 100})
	browser.View(nodeAt(t, browser.Image().Files(), "var/long.txt"))
	assert.Len(t, browser.viewer.data, 100)
	assert.True(t, browser.viewer.cut)
	assert.Contains(t, browser.viewer.footText(), "The first 100 B of")
	assert.Equal(t, "line 1", browser.Viewed()[0])
}

// Links show what they lead to; a deletion shows what it took away.
func TestViewThroughLinksAndDeletions(t *testing.T) {
	browser, _ := openedContents(t, Options{})
	browser.View(nodeAt(t, browser.Image().Files(), "etc/link"))
	assert.Equal(t, "name = shop", browser.Viewed()[0])
	assert.Contains(t, browser.viewer.title(), "through the link to config")
	browser.View(nodeAt(t, browser.Image().Files(), "etc/hard"))
	assert.Equal(t, "name = shop", browser.Viewed()[0], "a hard link reads its file")

	browser.PickLayer(1)
	browser.View(nodeAt(t, browser.Image().Layers[1].Files(), "etc/link"))
	assert.Equal(t, "name = shop", browser.Viewed()[0], "a layer's link reaches the layers below")
	browser.View(nodeAt(t, browser.Image().Layers[1].Files(), "var/gone.txt"))
	assert.Equal(t, []string{"was here"}, browser.Viewed())
	assert.Contains(t, browser.viewer.title(), "as it was before layer 2 deleted it")

	browser.CloseView()
	browser.View(nodeAt(t, browser.Image().Files(), "etc"))
	assert.False(t, browser.IsViewing())
	assert.Contains(t, browser.foot.Label, "is a folder")
}

// Saved, a file is written whole, readable by the user.
func TestSave(t *testing.T) {
	browser, _ := openedContents(t, Options{MaxPreview: 10})
	node := nodeAt(t, browser.Image().Files(), "var/long.txt")
	found, err := browser.contentOf(node)
	require.NoError(t, err)
	target := filepath.Join(t.TempDir(), "saved", "long.txt")
	browser.saveTo(node, found, target)
	data, err := os.ReadFile(target)
	require.NoError(t, err)
	assert.Equal(t, manyLines(), string(data), "whole, past MaxPreview")
	assert.Equal(t, filepath.Dir(target), browser.saveFolder, "the next save starts there")

	blob := nodeAt(t, browser.Image().Files(), "bin/blob")
	found, err = browser.contentOf(blob)
	require.NoError(t, err)
	target = filepath.Join(t.TempDir(), "blob")
	browser.saveTo(blob, found, target)
	info, err := os.Stat(target)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o755), info.Mode().Perm())

	browser.SaveFile()
	assert.Contains(t, browser.foot.Label, "pick a file", "nothing under the cursor")
}

func TestCopyPath(t *testing.T) {
	browser, clipboard := openedContents(t, Options{})
	browser.files.SetCursor(browser.files.Find([]string{"etc", "config"}))
	browser.CopyPath()
	browser.View(nodeAt(t, browser.Image().Files(), "bin/blob"))
	browser.CopyPath()
	assert.Equal(t, []string{"/etc/config", "/bin/blob"}, clipboard.copies, "the file viewed, when one is")
}

// Enter on a file views it; on a folder, opens it.
func TestActivate(t *testing.T) {
	browser, _ := openedContents(t, Options{})
	etc := browser.files.Find([]string{"etc"})
	browser.activate(etc)
	assert.True(t, browser.files.Opened(etc))
	browser.activate(browser.files.Find([]string{"etc", "config"}))
	assert.True(t, browser.IsViewing())
}

// The keys scroll within the lines, and Escape closes; it draws.
func TestViewerKeys(t *testing.T) {
	browser, _ := openedContents(t, Options{})
	browser.View(nodeAt(t, browser.Image().Files(), "var/long.txt"))
	shown := browser.viewer
	var none pixframe.Modifiers
	page := shown.pageLines()
	shown.Key(ebiten.KeyPageDown, none)
	assert.Equal(t, page, shown.top)
	shown.Key(ebiten.KeyEnd, none)
	assert.Equal(t, 3000-page, shown.top)
	shown.Key(ebiten.KeyArrowDown, none)
	assert.Equal(t, 3000-page, shown.top, "no further than the last page")
	shown.Key(ebiten.KeyHome, none)
	assert.Equal(t, 0, shown.top)
	shown.Key(ebiten.KeyArrowRight, none)
	assert.Equal(t, 0, shown.left, "nothing is wider than the page")

	shown.draw(ebiten.NewImage(1024, 768))
	shown.Key(ebiten.KeyEscape, none)
	assert.False(t, browser.IsViewing())
}

func TestIsText(t *testing.T) {
	tests := []struct {
		name string
		data string
		cut  bool
		text bool
	}{
		{"plain", "hello\n", false, true},
		{"UTF-8", "blåbær", false, true},
		{"a zero byte", "a\x00b", false, false},
		{"not UTF-8", "a\xffb", false, false},
		{"a rune cut where the read stopped", "blå"[:3], true, true},
		{"a rune cut, the file whole", "blå"[:3], false, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.text, isText([]byte(test.data), test.cut))
		})
	}
}
