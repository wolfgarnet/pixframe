package page

import (
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/widgets"
)

func testKit(t *testing.T, theme *look.Theme) widgets.Kit {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	return widgets.Kit{Theme: theme, Scale: 1, Text: &face, Mono: &face}
}

func TestShowsMarkdown(t *testing.T) {
	theme := look.Dark
	page, err := New(testKit(t, &theme), "# Hello\n\nSome **strong** words.", "")
	require.NoError(t, err)
	assert.Contains(t, page.Shown(), "Hello")
	assert.Contains(t, page.Shown(), "[color=", "rendered in colours")
	assert.Empty(t, page.Actions(), "no file to read again")
	before := page.Shown()

	window := &pixframe.Window{Theme: &theme}
	page.Register(window)
	theme = look.Light
	page.watch()
	assert.NotEqual(t, before, page.Shown(), "rendered again in the theme switched to")

	page.SetText("other")
	assert.Equal(t, "other", page.Source())
}

func TestAFileReadAgain(t *testing.T) {
	path := filepath.Join(t.TempDir(), "read.md")
	require.NoError(t, os.WriteFile(path, []byte("first"), 0o644))
	theme := look.Dark
	page, err := New(testKit(t, &theme), "", path)
	require.NoError(t, err)
	assert.Contains(t, page.Shown(), "first")
	require.Len(t, page.Actions(), 1)
	assert.Equal(t, "F5", page.Actions()[0].Key)

	window := &pixframe.Window{Theme: &theme}
	page.Register(window)
	require.NoError(t, os.WriteFile(path, []byte("second"), 0o644))
	require.NoError(t, os.Chtimes(path, time.Now(), time.Now().Add(time.Minute)))
	for range watchEvery {
		page.watch()
	}
	assert.Contains(t, page.Shown(), "second", "read again once changed")

	require.NoError(t, os.Remove(path))
	page.Reload()
	assert.Contains(t, page.Shown(), "read.md isn't there")
	require.NoError(t, os.Mkdir(path, 0o755))
	page.Reload()
	assert.Contains(t, window.Notices.Notice(), "Not read again", "a file that can't be read")
	assert.Contains(t, page.Shown(), "isn't there", "the page as it was")

	missing := filepath.Join(t.TempDir(), "missing.md")
	page, err = New(testKit(t, &theme), "", missing)
	require.NoError(t, err)
	assert.Contains(t, page.Shown(), "isn't there")
	page.Register(window)
	require.NoError(t, os.WriteFile(missing, []byte("arrived"), 0o644))
	for range watchEvery {
		page.watch()
	}
	assert.Contains(t, page.Shown(), "arrived", "read once it is there")

	_, err = New(testKit(t, &theme), "", t.TempDir())
	assert.Error(t, err, "a folder is no file")
}

func TestFromARecipe(t *testing.T) {
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Read",
		"parts": [{"id": "page", "kind": "`+Kind+`", "options": {"text": "# Read me"}}]}`), fstest.MapFS{})
	require.NoError(t, err)
	app, err := recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{Recipe()}, Folder: t.TempDir()})
	require.NoError(t, err)
	shown, ok := Of(app.Part("page"))
	require.True(t, ok)
	assert.Equal(t, "# Read me", shown.Source())
}

func TestADiagramDrawn(t *testing.T) {
	theme := look.Dark
	page, err := New(testKit(t, &theme), "Before.\n\n```mermaid\ngraph LR\n  a --> b\n```\n\nAfter.", "")
	require.NoError(t, err)
	assert.Contains(t, page.Shown(), "[diagram: 2 nodes]")
	require.Len(t, page.Document().Diagrams(), 1)
}
