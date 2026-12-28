package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/recipe"
)

func TestTheAppIsMadeFromItsRecipe(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	require.NoError(t, os.WriteFile(filepath.Join(home, "main.go"), []byte("package main\n\nfunc main() {}\n"), 0o600))
	made, err := recipe.FromFiles(files)
	require.NoError(t, err)
	app, err := recipe.Build(made, recipe.Options{Kinds: kinds(), Folder: t.TempDir()})
	require.NoError(t, err)
	shown, ok := code.Of(app.Part("code"))
	require.True(t, ok)
	assert.Equal(t, 3, shown.Lines())
	shown.Pick(2, 2)
	require.NoError(t, app.Window.Update())
	assert.Equal(t, "main.go — lines 3 to 3 of 3", app.Status.Left)
	require.NoError(t, app.Close())
}
