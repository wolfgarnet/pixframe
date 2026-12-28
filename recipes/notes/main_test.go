package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/markdown/page"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/textedit/textfile"
)

// The app is made from its recipe alone: the notes written are saved to
// the file the preview shows.
func TestTheAppIsMadeFromItsRecipe(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	made, err := recipe.FromFiles(files)
	require.NoError(t, err)
	app, err := recipe.Build(made, recipe.Options{Kinds: kinds(), Folder: t.TempDir()})
	require.NoError(t, err)
	assert.Equal(t, []string{"notes", "preview", "markdown"}, app.Parts())

	notes, ok := textfile.Of(app.Part("notes"))
	require.True(t, ok)
	assert.Equal(t, filepath.Join(home, "notes.md"), notes.Path())
	preview, ok := page.Of(app.Part("preview"))
	require.True(t, ok)
	assert.Contains(t, preview.Shown(), "isn't there")

	notes.Editor().SetText("# Shopping\n\n- apples")
	assert.Equal(t, []string{"notes.md"}, app.Window.Unsaved())
	require.NoError(t, notes.Save())
	preview.Reload()
	assert.Contains(t, preview.Shown(), "Shopping")
	data, err := os.ReadFile(filepath.Join(home, "notes.md"))
	require.NoError(t, err)
	assert.Equal(t, "# Shopping\n\n- apples", string(data))

	guide, ok := page.Of(app.Part("markdown"))
	require.True(t, ok)
	assert.Contains(t, guide.Shown(), "Writing notes")
	assert.Contains(t, guide.Shown(), "[diagram: 4 nodes]", "its flowchart drawn")
	assert.Contains(t, guide.Shown(), "[sequence: 2 participants, 2 messages]", "and its sequence diagram")
	assert.Contains(t, guide.Shown(), "[chart: pie, 3 slices]", "its pie")
	assert.Contains(t, guide.Shown(), "[chart: bars, 2 series, 5 categories]", "and its xychart")
	require.NoError(t, app.Window.Update())
	assert.Equal(t, "notes.md", app.Status.Left)
	require.NoError(t, app.Close())
}
