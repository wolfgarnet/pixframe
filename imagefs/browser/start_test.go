package browser

import (
	stdimage "image"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
)

func TestAContainerStarted(t *testing.T) {
	tests := []struct {
		start  string
		cursor string
	}{
		{"", "home/shop"},
		{"home", "home/shop"},
		{"workdir", "work"},
		{"/usr/bin", "usr/bin"},
		{"/bin", "usr/bin"},
		{"/", ""},
		{"/nowhere", ""},
	}
	for _, test := range tests {
		t.Run(test.start, func(t *testing.T) {
			browser, _ := containerBrowser(t, "gnu")
			browser.options.Start = test.start
			openShop(t, browser)
			settle(t, browser)
			cursor := browser.files.Cursor()
			if test.cursor == "" {
				assert.Equal(t, "etc", nodeOf(t, cursor).Path(), "at the root")
				assert.False(t, browser.files.Opened(rowAt(t, browser, "home")))
				return
			}
			assert.Equal(t, test.cursor, nodeOf(t, cursor).Path())
			assert.True(t, browser.files.Opened(cursor), "opened")
		})
	}
}

func TestAContainerStartsWhereItWasLeft(t *testing.T) {
	browser, _ := containerBrowser(t, "gnu")
	openShop(t, browser)
	browser.files.SetCursor(rowAt(t, browser, "srv"))
	state := browser.State()

	again, _ := containerBrowser(t, "gnu")
	again.options.Engine = browser.options.Engine
	again.options.Start = "home"
	again.SetState(state)
	openShop(t, again)
	settle(t, again)
	assert.Equal(t, "srv", nodeOf(t, again.files.Cursor()).Path(), "the state, not the home")
}

func TestAnImageStarted(t *testing.T) {
	users := imagetest.Image{Name: "users:1", User: "sam", WorkingDir: "/srv/app", Layers: []imagetest.Layer{{Files: []imagetest.File{
		{Path: "etc/passwd", Content: "root:x:0:0:root:/root:/bin/sh\nsam:x:1000:1000::/home/sam:/bin/sh\n"},
		{Path: "home/sam/.profile", Content: "export PATH"},
		{Path: "srv/app/main", Content: "run"},
	}}}}
	tests := []struct {
		user   string
		start  string
		cursor string
	}{
		{"sam", "", "home/sam"},
		{"", "", "home/sam"},
		{"sam", "workdir", "srv/app"},
		{"sam", "/", ""},
	}
	for _, test := range tests {
		t.Run(test.user+" "+test.start, func(t *testing.T) {
			image := users
			image.User = test.user
			source := filepath.Join(t.TempDir(), "users.tar")
			require.NoError(t, imagetest.WriteDocker(source, false, image))
			browser := New(testKit(t), Options{Start: test.start})
			t.Cleanup(browser.Close)
			browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
			browser.Open(source)
			cursor := browser.files.Cursor()
			if test.cursor == "" {
				assert.Equal(t, "etc", nodeOf(t, cursor).Path(), "at the root")
				return
			}
			assert.Equal(t, test.cursor, nodeOf(t, cursor).Path())
			assert.True(t, browser.files.Opened(cursor))
		})
	}
}
