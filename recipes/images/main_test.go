package main

import (
	stdimage "image"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs/browser"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
	"github.com/wolfgarnet/pixframe/recipe"
)

// itemNames are the names of what the app's context menu shows.
func itemNames(app *recipe.App) []string {
	var names []string
	for _, item := range app.Popup.Items() {
		names = append(names, item.Name)
	}
	return names
}

// The app is made from its recipe alone, and opens an image.
func TestTheAppIsMadeFromItsRecipe(t *testing.T) {
	made, err := recipe.FromFiles(files)
	require.NoError(t, err)
	app, err := recipe.Build(made, recipe.Options{Kinds: kinds(), Folder: t.TempDir()})
	require.NoError(t, err)
	assert.NotNil(t, app.Icon)
	assert.Equal(t, []string{"images"}, app.Parts())
	images, ok := browser.Of(app.Part("images"))
	require.True(t, ok)
	assert.True(t, images.Options().Engine.Enabled, "the engine is on")
	assert.Same(t, app.Files, images.Files)

	source := filepath.Join(t.TempDir(), "small.tar")
	require.NoError(t, imagetest.WriteDocker(source, false, imagetest.Image{
		Name:   "small:1",
		Layers: []imagetest.Layer{{Files: []imagetest.File{{Path: "etc/hosts", Content: "localhost"}}}},
	}))
	images.Open(source)
	deadline := time.Now().Add(10 * time.Second)
	for images.Loading() {
		require.True(t, time.Now().Before(deadline), "still opening")
		require.NoError(t, app.Window.Update())
		time.Sleep(time.Millisecond)
	}
	require.NoError(t, app.Window.Update())
	assert.Contains(t, app.Status.Left, "small:1")

	// A right click on a folder offers a folder's actions; on a file, a
	// file's.
	files := images.FilesTree()
	etc := files.Find([]string{"etc"})
	require.NotNil(t, etc)
	files.SetCursor(etc)
	files.OnContext(etc, stdimage.Pt(40, 40))
	assert.Equal(t, []string{"Copy the file's path"}, itemNames(app))
	files.Open(etc, true)
	hosts := files.Find([]string{"etc", "hosts"})
	require.NotNil(t, hosts)
	files.SetCursor(hosts)
	files.OnContext(hosts, stdimage.Pt(40, 60))
	assert.Equal(t, []string{"View the file", "Save the file as…", "", "Copy the file's path"}, itemNames(app))
	require.NoError(t, app.Close())
}
