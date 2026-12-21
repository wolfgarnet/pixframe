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
	"github.com/wolfgarnet/pixframe/widgets"
)

// putBrowser is a browser on the fake container shop-web-1, files put
// into /work only, run as user ("" for root); the questions it asks,
// answered with answer; and the container's folder. /work/etc leads
// out, to /etc, and /home/shop/work in, to /work.
func putBrowser(t *testing.T, user string, answer bool) (*Browser, *[]widgets.Question, string) {
	t.Helper()
	root := filepath.Join(t.TempDir(), "root")
	require.NoError(t, imagetest.WriteContainerFiles(root))
	require.NoError(t, os.Symlink("/etc", filepath.Join(root, "work/etc")))
	require.NoError(t, os.Symlink("../../work", filepath.Join(root, "home/shop/work")))
	require.NoError(t, os.Mkdir(filepath.Join(root, "work/folder"), 0o755))
	folder := t.TempDir()
	scripts, err := imagetest.FakeContainers(folder, root, "gnu")
	require.NoError(t, err)
	inspect, err := imagetest.Script(folder, "inspect-user", `printf '[{"Config":{"User":"%s"},"Mounts":[]}]' '`+user+`'`)
	require.NoError(t, err)
	browser := localBrowser(t, Options{Start: "/", PutInto: []string{"/work/"},
		Engine: Engine{Containers: Containers{Enabled: true, ContainerCommands: imagefs.ContainerCommands{
			List: scripts.List, Exec: scripts.Exec, Copy: scripts.Copy, Inspect: inspect, Put: scripts.Put}}}})
	browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
	var asked []widgets.Question
	browser.ask = func(question widgets.Question, yes func()) {
		asked = append(asked, question)
		if answer {
			yes()
		}
	}
	openShop(t, browser)
	return browser, &asked, root
}

// hostFile is a file of the machine, by name, holding content.
func hostFile(t *testing.T, name string, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))
	return path
}

func TestAFilePutHere(t *testing.T) {
	tests := []struct {
		name     string
		folder   string
		file     string
		user     string
		answer   bool
		written  string
		question string
		problem  string
	}{
		{name: "in the folder allowed", folder: "/work", file: "notes.md", user: "shop", written: "work/notes.md"},
		{name: "under it", folder: "/work/folder", file: "notes.md", user: "shop", written: "work/folder/notes.md"},
		{name: "by a link into it", folder: "/home/shop/work", file: "notes.md", user: "shop", written: "work/notes.md"},
		{name: "a file replaced, asked", folder: "/work", file: "notes with spaces.txt", user: "shop", answer: true,
			written: "work/notes with spaces.txt", question: "Replace /work/notes with spaces.txt in the container?"},
		{name: "a file not replaced, no", folder: "/work", file: "notes with spaces.txt", user: "shop",
			question: "Replace /work/notes with spaces.txt in the container?"},
		{name: "as root, asked", folder: "/work", file: "notes.md", user: "", answer: true, written: "work/notes.md",
			question: "Put notes.md in /work? It will belong to root: the container sets no user."},
		{name: "as root, no", folder: "/work", file: "notes.md", user: "0:0",
			question: "Put notes.md in /work? It will belong to root: the container sets no user."},
		{name: "a folder by the name", folder: "/work", file: "folder", user: "shop", problem: "Not put: /work/folder is a folder"},
		{name: "a folder not allowed", folder: "/etc", file: "notes.md", user: "shop",
			problem: "Not put: /etc isn't one files may be put in: /work"},
		{name: "a link out of it", folder: "/work/etc", file: "notes.md", user: "shop",
			problem: "Not put: /work/etc, which leads to /etc, isn't one files may be put in: /work"},
		{name: "a folder not there", folder: "/work/nowhere", file: "notes.md", user: "shop", problem: "Not put: /work/nowhere isn't there"},
		{name: "a file for a folder", folder: "/etc/hosts", file: "notes.md", user: "shop", problem: "Not put: /etc/hosts isn't a folder"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			browser, asked, root := putBrowser(t, test.user, test.answer)
			before, _ := os.ReadFile(filepath.Join(root, "work", test.file))
			browser.Put(test.folder, hostFile(t, test.file, "from the machine"))
			settle(t, browser)

			if test.question != "" {
				require.Len(t, *asked, 1)
				assert.Equal(t, test.question, (*asked)[0].Text)
			} else {
				assert.Empty(t, *asked)
			}
			if test.problem != "" {
				assert.Equal(t, test.problem, browser.foot.Label)
			}
			if test.written == "" {
				after, _ := os.ReadFile(filepath.Join(root, "work", test.file))
				assert.Equal(t, before, after, "nothing written")
				return
			}
			data, err := os.ReadFile(filepath.Join(root, test.written))
			require.NoError(t, err)
			assert.Equal(t, "from the machine", string(data))
			cursor := browser.cursorNode()
			require.NotNil(t, cursor, browser.foot.Label)
			assert.Equal(t, test.written, cursor.Path(), "the cursor on the file, its folder read again")
		})
	}
}

func TestAFolderOfTheMachineNotPut(t *testing.T) {
	browser, asked, _ := putBrowser(t, "shop", true)
	browser.Put("/work", t.TempDir())
	assert.Contains(t, browser.foot.Label, "isn't a file; one file is put at a time")
	assert.Empty(t, *asked)
}

func TestPutHereFollowsTheCursor(t *testing.T) {
	browser, _, _ := putBrowser(t, "shop", true)
	browser.Reveal("/work/notes with spaces.txt")
	settle(t, browser)
	folder, ok := browser.putHere()
	require.True(t, ok)
	assert.Equal(t, "work", folder, "a file's folder")
	browser.files.SetCursor(rowAt(t, browser, "work", "folder"))
	folder, _ = browser.putHere()
	assert.Equal(t, "work/folder", folder, "a folder itself")
}

func TestPutOffered(t *testing.T) {
	browser, _, _ := putBrowser(t, "shop", true)
	assert.Contains(t, actionNames(browser), "Put a file here…")
	browser.options.PutInto = nil
	assert.NotContains(t, actionNames(browser), "Put a file here…", "nowhere allowed")
}

func TestContainersOnly(t *testing.T) {
	browser := localBrowser(t, Options{ContainersOnly: true, Engine: Engine{Enabled: true, Containers: Containers{Enabled: true}}})
	names := actionNames(browser)
	for _, hidden := range []string{"Open image…", "Open image folder…", "Open from Docker…", "Image details",
		"Show the image up to the layer", "Show only what the layer changed"} {
		assert.NotContains(t, names, hidden)
	}
	assert.Contains(t, names, "Open running container…")
	assert.Contains(t, names, "Container details")
	assert.NotContains(t, browser.options.columns(), ColumnLayer)
	assert.Equal(t, containerColumns, browser.layers.Columns(), "the side's columns are a container's")
	assert.Contains(t, Options{}.columns(), ColumnLayer, "off by default")
}

func TestTheOneContainerNotRunning(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	browser.options.Engine.Containers.Open = "godev"
	browser.OpenContainer(imagefs.Container{Name: "godev"})
	assert.Equal(t, "godev isn't running: start it, then Read the folders again (F5)", browser.foot.Label)
	browser.options.Engine.Containers.Open = "shop-web-1"
	browser.ReadAgain()
	shownContainer, ok := browser.ShownContainer()
	require.True(t, ok, "read again opens it, once running")
	assert.Equal(t, "shop-web-1", shownContainer.Name)
}

func TestAStateOfAnotherContainerIgnored(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	browser.options.Engine.Containers.Open = "godev"
	browser.SetState(State{Container: "shop-web-1"})
	_, ok := browser.ShownContainer()
	assert.False(t, ok)
	assert.Nil(t, browser.pending)
}
