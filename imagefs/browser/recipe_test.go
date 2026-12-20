package browser

import (
	"encoding/json"
	stdimage "image"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/tree"
)

// What the browser is as a part, checked when built.
var (
	_ recipe.Summarizer = (*part)(nil)
	_ recipe.Stateful   = (*part)(nil)
	_ recipe.Helper     = (*part)(nil)
	_ recipe.Closer     = (*part)(nil)
)

// fromRecipe makes an app of the browser from a recipe whose part has
// options, its state in folder.
func fromRecipe(t *testing.T, folder string, options string) (*recipe.App, error) {
	t.Helper()
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Images",
		"parts": [{"id": "images", "kind": "`+Kind+`", "options": `+options+`}],
		"status": {"left": "images"}}`), nil)
	require.NoError(t, err)
	return recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{Recipe()}, Folder: folder})
}

// browserOf is the app's browser, once what it opens is open.
func browserOf(t *testing.T, app *recipe.App) *Browser {
	t.Helper()
	browser := app.Part("images").(*part).Browser
	waitLoaded(t, browser)
	browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
	return browser
}

func TestMadeFromARecipe(t *testing.T) {
	source := writeShop(t)
	app, err := fromRecipe(t, t.TempDir(), `{"source": "`+source+`", "upToLayer": true, "maxPreview": 10}`)
	require.NoError(t, err)
	browser := browserOf(t, app)
	require.NotNil(t, browser.Image(), browser.foot.Label)
	assert.True(t, browser.Options().UpToLayer)
	assert.Equal(t, int64(10), browser.Options().maxPreview())
	assert.Same(t, app.Files, browser.Files, "the app's files dialog")
	assert.Same(t, app.Commands, browser.Commands, "and its command line")
	require.NoError(t, app.Window.Update())
	assert.Contains(t, app.Status.Left, "shop:1.0", "its summary in the status bar")

	_, err = fromRecipe(t, t.TempDir(), `{"maxPreveiw": 10}`)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `parts[0] (images): options: json: unknown field "maxPreveiw"`)
}

func TestKeepsHowTheUserLeftIt(t *testing.T) {
	folder := t.TempDir()
	source := writeShop(t)
	app, err := fromRecipe(t, folder, `{"source": "`+source+`"}`)
	require.NoError(t, err)
	browser := browserOf(t, app)
	browser.PickLayer(1)
	browser.SetOnlyChanged(true)
	usr := browser.files.Find([]string{"usr"})
	require.NotNil(t, usr)
	browser.files.Open(usr, true)
	require.NoError(t, app.Close())

	again, err := fromRecipe(t, folder, `{}`)
	require.NoError(t, err)
	browser = browserOf(t, again)
	require.NotNil(t, browser.Image(), "the image open is opened again")
	assert.Equal(t, source, browser.Source())
	assert.Equal(t, 1, browser.Layer())
	assert.True(t, browser.Options().OnlyChanged)
	assert.True(t, browser.files.Opened(browser.files.Find([]string{"usr"})), "the folders open stay open")
}

func TestStateWithoutAWindow(t *testing.T) {
	source := writeShop(t)
	browser := New(testKit(t), Options{})
	t.Cleanup(browser.Close)
	browser.files.SetLocation(stdimage.Rect(0, 0, 800, 600))
	assert.Equal(t, State{Layer: -1, Files: browser.files.State()}, browser.State())

	browser.SetState(State{Source: source, Layer: 1, Files: browserFiles(t, `{"open": [["usr"]], "sort": 0}`)})
	assert.Nil(t, browser.Image(), "opened when registered")
	assert.Equal(t, source, browser.State().Source, "the state given stands until then")
	browser.Open(source)
	require.NotNil(t, browser.Image())
	assert.Equal(t, 1, browser.Layer())
	assert.True(t, browser.files.Opened(browser.files.Find([]string{"usr"})))
	assert.Nil(t, browser.pending)

	data, err := json.Marshal(browser.State())
	require.NoError(t, err)
	assert.True(t, strings.Contains(string(data), `"layer":1`), string(data))

	browser.SetState(State{Layer: -1})
	assert.Equal(t, "", browser.Options().Source)
}

func browserFiles(t *testing.T, data string) tree.State {
	t.Helper()
	var state tree.State
	require.NoError(t, json.Unmarshal([]byte(data), &state))
	return state
}
