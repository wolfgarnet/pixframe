package browser

import (
	stdimage "image"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
)

func TestAContainersFolderShown(t *testing.T) {
	tests := []struct {
		root  string
		shown []string
	}{
		{"/home/shop", []string{" .profile"}},
		{"home/shop/", []string{" .profile"}},
		{"/work", []string{" notes with spaces.txt"}},
		{"/bin", []string{" tool"}},
	}
	for _, test := range tests {
		t.Run(test.root, func(t *testing.T) {
			browser, _ := containerBrowser(t, "gnu")
			browser.options.Root = test.root
			openShop(t, browser)
			assert.Equal(t, test.shown, shown(browser.files.Shown()))
		})
	}
}

func TestAContainerWithoutTheFolder(t *testing.T) {
	for _, root := range []string{"/nowhere", "/etc/motd"} {
		browser, _ := containerBrowser(t, "gnu")
		browser.options.Root = root
		var containers []imagefs.Container
		browser.ListContainers(func(found []imagefs.Container) { containers = found })
		browser.OpenContainer(containers[0])
		_, ok := browser.ShownContainer()
		assert.False(t, ok, root)
		assert.Contains(t, browser.foot.Label, "Not opened: ", root)
	}
}

func TestNothingAboveTheFolderShown(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	browser.options.Root = "/work"
	openShop(t, browser)
	assert.Len(t, browser.layers.Rows(), 2, "the container and the mount in the folder; not /root/.cache")

	browser.Reveal("/etc")
	settle(t, browser)
	assert.Contains(t, browser.foot.Label, "/etc is outside /work, the folder shown")
	browser.Reveal("/work/notes with spaces.txt")
	settle(t, browser)
	assert.Equal(t, "work/notes with spaces.txt", nodeOf(t, browser.files.Cursor()).Path())
}

func TestTheStartInTheFolderShown(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	browser.options.Root = "/home"
	browser.options.Start = "home"
	openShop(t, browser)
	settle(t, browser)
	assert.Equal(t, "home/shop", nodeOf(t, browser.files.Cursor()).Path(), "the home is in it")

	browser, _ = containerBrowser(t, "gnu")
	browser.options.Root = "/usr"
	browser.options.Start = "home"
	openShop(t, browser)
	settle(t, browser)
	assert.Equal(t, "usr/bin", nodeOf(t, browser.files.Cursor()).Path(), "the home is outside: the folder's first")
	assert.NotContains(t, browser.foot.Label, "outside", "nothing said")
}

func TestAnImagesFolderShown(t *testing.T) {
	source := filepath.Join(t.TempDir(), "linked.tar")
	require.NoError(t, imagetest.WriteDocker(source, false, linked))
	open := func(root string) *Browser {
		browser := New(testKit(t), Options{Root: root})
		t.Cleanup(browser.Close)
		browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
		browser.Open(source)
		return browser
	}

	browser := open("/usr")
	require.NotNil(t, browser.Image(), browser.foot.Label)
	assert.Equal(t, []string{" bin/", " lib/"}, shown(browser.files.Shown()))

	viaLink := open("/sbin")
	assert.Equal(t, []string{" run", " tool"}, shown(viaLink.files.Shown()), "a link to a folder: the folder")

	browser.PickLayer(1)
	assert.Empty(t, browser.files.Shown(), "the layer has nothing in /usr")
	browser.SetUpToLayer(true)
	assert.Len(t, browser.files.Shown(), 2, "the image up to it has")

	missing := open("/nowhere")
	assert.Nil(t, missing.Image())
	assert.Contains(t, missing.foot.Label, "Not opened: it has no /nowhere")
}
