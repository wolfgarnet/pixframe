package browser

import (
	stdimage "image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
	"github.com/wolfgarnet/pixframe/tree"
)

// containerBrowser is a browser whose engine is scripts standing for
// docker over a folder, of a kind (see imagetest.ContainerKinds); and
// that folder. Its files start at the root.
func containerBrowser(t *testing.T, kind string) (*Browser, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "root")
	require.NoError(t, imagetest.WriteContainerFiles(root))
	scripts, err := imagetest.FakeContainers(t.TempDir(), root, kind)
	require.NoError(t, err)
	browser := localBrowser(t, Options{Start: "/", Engine: Engine{Containers: Containers{Enabled: true, ContainerCommands: imagefs.ContainerCommands{
		List: scripts.List, Exec: scripts.Exec, Copy: scripts.Copy, Inspect: scripts.Inspect}}}})
	browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
	return browser, root
}

// openShop opens the container shop-web-1.
func openShop(t *testing.T, browser *Browser) {
	t.Helper()
	var containers []imagefs.Container
	browser.ListContainers(func(found []imagefs.Container) { containers = found })
	require.Len(t, containers, 2)
	browser.OpenContainer(containers[0])
	_, ok := browser.ShownContainer()
	require.True(t, ok, browser.foot.Label)
}

// settle polls until no folder is being read.
func settle(t *testing.T, browser *Browser) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(2 * time.Millisecond) {
		browser.poll()
		if !browser.Listing() {
			return
		}
	}
	t.Fatal("the folders weren't read in time")
}

// rowAt is the files' row at a path of names.
func rowAt(t *testing.T, browser *Browser, names ...string) *tree.Row {
	t.Helper()
	row := browser.files.Find(names)
	require.NotNil(t, row, names)
	return row
}

func TestAContainerOpened(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	assert.Contains(t, actionNames(browser), "Open running container…")
	openShop(t, browser)
	assert.Equal(t, "shop/web · shop:1.0 · Up 2 hours · 2 mounts", browser.Summary())
	assert.Equal(t, []string{" etc/", " home/", " srv/", " usr/", "↔work/", " bin"}, shown(browser.files.Shown()), "folders first; a mount signed")

	side := browser.layers.Rows()
	require.Len(t, side, 3)
	assert.Equal(t, "shop/web", side[0].Cells[0].Text)
	assert.Equal(t, "/root/.cache", side[1].Cells[0].Text)
	assert.Equal(t, "volume, read only", side[1].Cells[1].Text)
	assert.Equal(t, "bind from /home/me/shop", rowAt(t, browser, "work").Note)

	etc := rowAt(t, browser, "etc")
	browser.files.Open(etc, true)
	assert.Equal(t, "Reading…", etc.Children[0].Cells[0].Text, "while it is read")
	settle(t, browser)
	assert.Equal(t, []string{" etc/", "   hosts", "   motd", "   passwd", " home/", " srv/", " usr/", "↔work/", " bin"}, shown(browser.files.Shown()))
	browser.files.SetCursor(rowAt(t, browser, "etc", "hosts"))
	assert.Equal(t, "/etc/hosts  ·  9 B  ·  -rw-r--r--  ·  "+owner(rowAt(t, browser, "etc", "hosts").Value.(*imagefs.Node).Entry), browser.footText())

	browser.files.Open(rowAt(t, browser, "srv"), true)
	settle(t, browser)
	srv := rowAt(t, browser, "srv")
	assert.Equal(t, "empty", srv.Cells[1].Text)
	assert.False(t, srv.Opens(), "nothing to open")
}

func TestAContainersFileReadAndSaved(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	openShop(t, browser)
	browser.files.Open(rowAt(t, browser, "etc"), true)
	settle(t, browser)
	motd := rowAt(t, browser, "etc", "motd").Value.(*imagefs.Node)
	browser.View(motd)
	require.True(t, browser.viewer.open, browser.foot.Label)
	assert.Equal(t, "welcome", string(browser.viewer.data))

	found, err := browser.contentOf(motd)
	require.NoError(t, err)
	saved := filepath.Join(t.TempDir(), "motd")
	browser.saveTo(motd, found, saved)
	data, err := os.ReadFile(saved)
	require.NoError(t, err)
	assert.Equal(t, "welcome", string(data))
}

func TestAMountGoneTo(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	openShop(t, browser)
	browser.activateSide(browser.layers.Rows()[2])
	settle(t, browser)
	cursor := browser.files.Cursor()
	require.NotNil(t, cursor)
	assert.Equal(t, "work/", cursor.Cells[0].Text)
	assert.True(t, browser.files.Opened(cursor))
	assert.Contains(t, browser.footText(), "mounted: bind from /home/me/shop")
	assert.Equal(t, "   notes with spaces.txt", shown(browser.files.Shown())[5])
}

func TestReadAgain(t *testing.T) {
	browser, root := containerBrowser(t, "gnu")
	openShop(t, browser)
	browser.files.Open(rowAt(t, browser, "etc"), true)
	settle(t, browser)
	browser.files.SetCursor(rowAt(t, browser, "etc", "motd"))

	require.NoError(t, os.WriteFile(filepath.Join(root, "etc/issue"), []byte("shop"), 0o644))
	require.NoError(t, os.Remove(filepath.Join(root, "etc/hosts")))
	browser.ReadAgain()
	settle(t, browser)
	assert.Equal(t, []string{" etc/", "   issue", "   motd", "   passwd", " home/", " srv/", " usr/", "↔work/", " bin"}, shown(browser.files.Shown()))
	assert.Equal(t, "motd", browser.files.Cursor().Cells[0].Text, "the cursor kept")
}

func TestAContainerKeptBetweenRuns(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	openShop(t, browser)
	browser.files.Open(rowAt(t, browser, "usr"), true)
	settle(t, browser)
	browser.files.Open(rowAt(t, browser, "usr", "bin"), true)
	settle(t, browser)
	browser.files.SetCursor(rowAt(t, browser, "usr", "bin", "tool"))
	state := browser.State()
	assert.Equal(t, "shop-web-1", state.Container)

	again, _ := containerBrowser(t, "gnu")
	again.options.Engine = browser.options.Engine
	again.SetState(state)
	assert.Equal(t, state, again.State(), "given back until it is put")
	again.OpenContainer(imagefs.Container{Name: state.Container})
	settle(t, again)
	assert.True(t, again.files.Opened(rowAt(t, again, "usr", "bin")), "opened deeper than the first folder read")
	assert.Equal(t, "tool", again.files.Cursor().Cells[0].Text)
	assert.Equal(t, "shop/web · shop:1.0 · Up 2 hours · 2 mounts", again.Summary(), "the rest found by its name")
}

func TestAContainerThatCantBeListed(t *testing.T) {
	browser, _ := containerBrowser(t, "distroless")
	openShop(t, browser)
	rows := browser.files.Rows()
	require.Len(t, rows, 1)
	assert.Contains(t, rows[0].Cells[0].Text, "Not read: listing /: the container has neither find nor ls")
	assert.Equal(t, browser.kit.Theme.Problem, rows[0].Colour)
}

func TestClosingAContainer(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	openShop(t, browser)
	browser.Close()
	_, ok := browser.ShownContainer()
	assert.False(t, ok)
	assert.Empty(t, browser.files.Rows())
	assert.Equal(t, layerColumns, browser.layers.Columns(), "the layers' columns back")

	browser.Open(writeShop(t))
	assert.Equal(t, "shop:1.0", browser.Image().Name)
	openShop(t, browser)
	assert.Nil(t, browser.Image(), "the image closed for the container")
}

func actionNames(browser *Browser) []string {
	var names []string
	for _, action := range browser.Actions() {
		names = append(names, action.Name)
	}
	return names
}

// One tree takes the keys: the files at first, the side once pressed
// in, and the files again once a mount there is gone to.
func TestOneTreeTakesTheKeys(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	openShop(t, browser)
	assert.True(t, browser.files.Keys())
	assert.False(t, browser.layers.Keys())
	browser.layers.OnPress()
	assert.True(t, browser.layers.Keys(), "pressed in, the side has them")
	assert.False(t, browser.files.Keys())
	browser.activateSide(browser.layers.Rows()[1])
	settle(t, browser)
	assert.True(t, browser.files.Keys(), "a mount gone to: the files have them")
	browser.layers.OnPress()
	browser.files.OnPress()
	assert.True(t, browser.files.Keys())
}
