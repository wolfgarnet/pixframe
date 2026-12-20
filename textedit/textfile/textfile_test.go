package textfile

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/widgets"
)

func testKit(t *testing.T) widgets.Kit {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	return widgets.Kit{Theme: &theme, Scale: 1, Text: &face, Mono: &face}
}

func TestEditsAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	require.NoError(t, os.WriteFile(path, []byte("first"), 0o600))
	file, err := New(testKit(t), path, Options{})
	require.NoError(t, err)
	assert.Equal(t, "first", file.Text())
	assert.False(t, file.Changed())
	assert.Empty(t, file.Unsaved())
	assert.Equal(t, "notes.md", file.Summary())

	file.Editor().SetText("second")
	assert.True(t, file.Changed())
	assert.Equal(t, []string{"notes.md"}, file.Unsaved())
	assert.Equal(t, "notes.md — changed", file.Summary())
	file.Revert()
	assert.Equal(t, "first", file.Text())

	file.Editor().SetText("third")
	require.NoError(t, file.Save())
	assert.False(t, file.Changed())
	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.Equal(t, "third", string(data))
	info, err := os.Stat(path)
	require.NoError(t, err)
	assert.Equal(t, os.FileMode(0o600), info.Mode().Perm(), "its mode kept")

	names := map[string]string{}
	for _, action := range file.Actions() {
		names[action.Name] = action.Key
	}
	assert.Equal(t, map[string]string{"Save": "ctrl+s", "Revert to saved": ""}, names)
}

func TestANewFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "new", "notes.md")
	file, err := New(testKit(t), path, Options{})
	require.NoError(t, err)
	assert.Equal(t, "", file.Text())
	file.Editor().SetText("made")
	require.NoError(t, file.Save())
	assert.FileExists(t, path)

	_, err = New(testKit(t), "", Options{})
	assert.Error(t, err)
	_, err = New(testKit(t), t.TempDir(), Options{})
	assert.Error(t, err, "a folder is no text file")
}

func TestFromARecipe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notes.md")
	build := func(options string) (*recipe.App, error) {
		parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Notes",
			"parts": [{"id": "notes", "kind": "`+Kind+`", "options": `+options+`}]}`), fstest.MapFS{})
		require.NoError(t, err)
		return recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{Recipe()}, Folder: t.TempDir()})
	}
	app, err := build(`{"file": "` + path + `", "tabWidth": 2}`)
	require.NoError(t, err)
	file, ok := Of(app.Part("notes"))
	require.True(t, ok)
	assert.Equal(t, path, file.Path())
	assert.Empty(t, app.Window.Unsaved())
	file.Editor().SetText("changed")
	assert.Equal(t, []string{"notes.md"}, app.Window.Unsaved(), "quitting asks")

	_, err = build(`{}`)
	assert.ErrorContains(t, err, "file: missing")
	_, err = build(`{"file": "x", "tabSize": 2}`)
	assert.ErrorContains(t, err, `unknown field "tabSize"`)
}
