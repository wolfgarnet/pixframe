package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/code/browser"
	"github.com/wolfgarnet/pixframe/recipe"
)

func TestTheAppIsMadeFromItsRecipe(t *testing.T) {
	home := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(home, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600))
	made, err := recipe.FromFiles(files)
	require.NoError(t, err)
	app, err := recipe.Build(made, recipe.Options{Kinds: kinds(), Folder: t.TempDir()})
	require.NoError(t, err)
	shown, ok := browser.Of(app.Part("code"))
	require.True(t, ok)
	require.NoError(t, app.Window.Update())
	assert.Equal(t, "0 files", app.Status.Left)

	shown.Open(browser.Folder{FS: os.DirFS(home)})
	require.Eventually(t, func() bool {
		require.NoError(t, app.Window.Update())
		return shown.Shown() != ""
	}, 5*time.Second, time.Millisecond)
	require.NoError(t, app.Window.Update())
	assert.Equal(t, "main.go — 3 lines · 1 file", app.Status.Left)
	require.NoError(t, app.Close())
}
