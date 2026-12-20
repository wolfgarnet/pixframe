package main

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/imagefs/browser"
	"github.com/wolfgarnet/pixframe/imagefs/imagetest"
	"github.com/wolfgarnet/pixframe/recipe"
)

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
	require.NoError(t, app.Close())
}
