package page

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
	return widgets.Kit{Theme: &look.Dark, Scale: 1, Text: &face}
}

func TestShowsADiagram(t *testing.T) {
	page := New(testKit(t), "sequenceDiagram\n  A->>B: hi\n  B-->>A: hello", "")
	assert.Empty(t, page.Problem())
	assert.Equal(t, "2 participants, 2 messages", page.Summary())

	page.SetText("sequenceDiagram\n  A=>B")
	assert.Contains(t, page.Problem(), "line 2")
	assert.Equal(t, page.Problem(), page.Summary())
}

func TestAFileReadAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "flow.mmd")
	page := New(testKit(t), "", path)
	assert.Contains(t, page.Problem(), "reading flow.mmd")

	require.NoError(t, os.WriteFile(path, []byte("sequenceDiagram\n  A->>B: hi"), 0o644))
	page.Reload()
	assert.Empty(t, page.Problem())
	assert.Len(t, page.View.Diagram().Participants, 2)
	assert.Len(t, page.Actions(), 4, "fit, zoom in, zoom out, read again")
}

func TestFromARecipe(t *testing.T) {
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Flow",
		"parts": [{"id": "flow", "kind": "`+Kind+`", "options": {"text": "sequenceDiagram\n  A->>B: hi"}}]}`), fstest.MapFS{})
	require.NoError(t, err)
	app, err := recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{Recipe()}, Folder: t.TempDir()})
	require.NoError(t, err)
	shown, ok := Of(app.Part("flow"))
	require.True(t, ok)
	assert.Len(t, shown.View.Diagram().Steps, 1)

	parsed, err = recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Flow",
		"parts": [{"id": "flow", "kind": "`+Kind+`", "options": {}}]}`), fstest.MapFS{})
	require.NoError(t, err)
	_, err = recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{Recipe()}, Folder: t.TempDir()})
	assert.ErrorContains(t, err, "give its text or its file")
}
