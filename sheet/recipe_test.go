package sheet

import (
	"encoding/json"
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

func settingsKit(t *testing.T) widgets.Kit {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	return widgets.Kit{Theme: &theme, Scale: 1, Text: &face, Mono: &face}
}

const settingRows = `[
	{"name": "name", "label": "Name", "value": "Shop"},
	{"name": "open", "kind": "toggle", "value": "true"},
	{"name": "stalls", "kind": "integer", "value": "4", "min": 1, "max": 20},
	{"name": "contact", "kind": "group", "rows": [{"name": "phone", "kind": "id"}]}
]`

func TestRowsAsJSON(t *testing.T) {
	var rows []Row
	require.NoError(t, json.Unmarshal([]byte(settingRows), &rows))
	assert.Equal(t, Toggle, rows[1].Kind)
	assert.Equal(t, Text, rows[0].Kind, "text when left out")
	assert.Equal(t, "phone", rows[3].Rows[0].Name)
	data, err := json.Marshal(Row{Name: "level", Kind: Slider, Min: 1, Max: 3})
	require.NoError(t, err)
	assert.JSONEq(t, `{"name": "level", "kind": "slider", "min": 1, "max": 3}`, string(data))
	assert.Error(t, json.Unmarshal([]byte(`[{"name": "x", "kind": "wheel"}]`), &rows))
	assert.Equal(t, "colour", Colour.String())
}

func newSettings(t *testing.T, path string) *Settings {
	t.Helper()
	var rows []Row
	require.NoError(t, json.Unmarshal([]byte(settingRows), &rows))
	settings, err := NewSettings(New(settingsKit(t), nil), path, rows)
	require.NoError(t, err)
	return settings
}

func TestSettingsKeptInAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shop.json")
	settings := newSettings(t, path)
	assert.Equal(t, "shop.json", settings.Summary())
	settings.Set("stalls", "6")
	settings.Set("contact.phone", "555")
	assert.Equal(t, "shop.json — 2 changed", settings.Summary())
	assert.Equal(t, []string{"shop.json"}, settings.Unsaved())
	require.NoError(t, settings.Save())
	assert.Empty(t, settings.Unsaved())

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	assert.JSONEq(t, `{"name": "Shop", "open": true, "stalls": 6, "contact.phone": "555"}`, string(data), "typed as they are")

	again := newSettings(t, path)
	value, _ := again.Value("stalls")
	assert.Equal(t, "6", value, "read from the file")
	value, _ = again.Value("open")
	assert.Equal(t, "true", value)
	assert.Empty(t, again.Modified(), "what the file says is the baseline")

	again.Set("name", "Market")
	again.Revert()
	value, _ = again.Value("name")
	assert.Equal(t, "Shop", value)

	require.NoError(t, os.WriteFile(path, []byte("{broken"), 0o644))
	_, err = NewSettings(New(settingsKit(t), nil), path, nil)
	assert.Error(t, err)
	_, err = NewSettings(New(settingsKit(t), nil), path, []Row{{Name: "markets", Kind: List}})
	assert.ErrorContains(t, err, "markets is a list")
}

func TestSettingsFromARecipe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shop.json")
	build := func(options string) (*recipe.App, error) {
		parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Shop",
			"parts": [{"id": "settings", "kind": "`+RecipeKind+`", "options": `+options+`}]}`), fstest.MapFS{})
		require.NoError(t, err)
		return recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{Recipe()}, Folder: t.TempDir()})
	}
	app, err := build(`{"file": "` + path + `", "rows": ` + settingRows + `}`)
	require.NoError(t, err)
	settings, ok := SettingsOf(app.Part("settings"))
	require.True(t, ok)
	settings.Set("name", "Market")
	assert.Equal(t, []string{"shop.json"}, app.Window.Unsaved())

	_, err = build(`{"rows": []}`)
	assert.ErrorContains(t, err, "file: missing")
	_, err = build(`{"file": "x", "rows": [{"name": "a", "kind": "wheel"}]}`)
	assert.ErrorContains(t, err, `"wheel" is no kind of row`)
}
