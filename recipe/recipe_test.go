package recipe

import (
	"bytes"
	"encoding/json"
	"errors"
	stdimage "image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/help"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/menu"
)

// noteOptions are a note's: plain data, each with its default.
type noteOptions struct {
	Text  string `json:"text,omitempty"`
	Loud  bool   `json:"loud,omitempty"`
	Key   string `json:"key,omitempty"`
	Place bool   `json:"place,omitempty"`
}

// note is a test part: a text, an action that says it, and how often it
// was said, kept as its state.
type note struct {
	options noteOptions
	text    *widget.Text
	said    int
	closed  bool
}

func (part *note) Widget() widget.PreferredSizeLocateableWidget {
	if !part.options.Place {
		return nil
	}
	return part.text
}

func (part *note) Register(*pixframe.Window) {}

func (part *note) Actions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "Say it", Key: part.options.Key, Run: func() { part.said++ }},
		{Name: "Forget it", Run: func() { part.said = 0 }},
	}
}

func (part *note) Summary() string { return part.options.Text }

func (part *note) Help() []help.Key { return []help.Key{{Key: "click", Does: "nothing"}} }

func (part *note) State() any { return map[string]int{"said": part.said} }

func (part *note) SetState(state json.RawMessage) error {
	var kept map[string]int
	if err := json.Unmarshal(state, &kept); err != nil {
		return err
	}
	part.said = kept["said"]
	return nil
}

func (part *note) Close() { part.closed = true }

const noteKind = "example.com/parts/note"

var notes = KindOf(noteKind,
	func() noteOptions { return noteOptions{Text: "hello", Place: true} },
	func(app *App, options noteOptions) (Part, error) {
		if options.Text == "fail" {
			return nil, errors.New("a note can't say fail")
		}
		if options.Loud {
			options.Text = strings.ToUpper(options.Text)
		}
		return &note{options: options, text: widget.NewText(widget.TextOpts.Text(options.Text, app.Kit.TextFace(), app.Kit.Theme.Text))}, nil
	})

// build makes an app from a recipe's JSON, its state in folder.
func build(t *testing.T, folder string, recipe string) (*App, error) {
	t.Helper()
	parsed, err := Parse([]byte(recipe), fstest.MapFS{})
	if err != nil {
		return nil, err
	}
	return Build(parsed, Options{Kinds: []Kind{notes}, Folder: folder})
}

func mustBuild(t *testing.T, folder string, recipe string) *App {
	t.Helper()
	app, err := build(t, folder, recipe)
	require.NoError(t, err)
	return app
}

const oneNote = `{"recipe": 1, "id": "dk.example.notes", "name": "Notes",
	"parts": [{"id": "note", "kind": "example.com/parts/note"}]}`

func TestParseFindsWhatIsWrong(t *testing.T) {
	cases := []struct {
		name   string
		recipe string
		wants  []string
	}{
		{"a field not in the format", `{"recipe": 1, "id": "a.b", "name": "A", "naem": "x", "parts": [{"id": "a", "kind": "k"}]}`,
			[]string{`unknown field "naem"`}},
		{"no version, id or name", `{"parts": [{"id": "a", "kind": "k"}]}`,
			[]string{"recipe: the format's version is missing", `id: "" is no app ID`, "name: missing"}},
		{"too new", `{"recipe": 9, "id": "a.b", "name": "A", "parts": [{"id": "a", "kind": "k"}]}`,
			[]string{"recipe: version 9 is newer"}},
		{"no parts", `{"recipe": 1, "id": "a.b", "name": "A", "parts": []}`,
			[]string{"parts: an app has a part at least"}},
		{"parts' ids and kinds", `{"recipe": 1, "id": "a.b", "name": "A", "parts": [{"id": "a", "kind": "k"}, {"id": "a", "kind": ""}, {"id": "b:c", "kind": "k"}]}`,
			[]string{`parts[1].id: "a" is another part's too`, "parts[1].kind: missing", `parts[2].id: "b:c" has a colon`}},
		{"the layout", `{"recipe": 1, "id": "a.b", "name": "A", "parts": [{"id": "a", "kind": "k"}],
			"layout": {"split": "diagonal", "parts": [{"part": "a"}, {"part": "a"}, {"part": "z"}, {"part": "a", "tabs": []}, {"tabs": []}]}}`,
			[]string{`layout.split: "diagonal" is neither row nor column`, `layout.parts[1].part: "a" is placed already`,
				`layout.parts[2].part: no part "z"`, "layout.parts[3]: a place is one of", "layout.parts[4].tabs: empty"}},
		{"menus and status", `{"recipe": 1, "id": "a.b", "name": "A", "parts": [{"id": "a", "kind": "k"}],
			"menus": [{"name": "", "actions": ["a:*", "-", "b:x", "nothing"]}], "status": {"left": "z"}}`,
			[]string{"menus[0].name: missing", `menus[0].actions[2]: no part "b"`, `menus[0].actions[3]: "nothing" is not part:action`, `status.left: no part "z"`}},
		{"modules", `{"recipe": 1, "id": "a.b", "name": "A", "parts": [{"id": "a", "kind": "k"}], "modules": {"example.com/parts": "latest"}}`,
			[]string{`modules: "example.com/parts" at "latest"`}},
		{"the window", `{"recipe": 1, "id": "a.b", "name": "A", "parts": [{"id": "a", "kind": "k"}], "window": {"theme": "blue", "width": -1}}`,
			[]string{`window.theme: "blue" is neither dark nor light`, "window: a size can't be less than 0"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := Parse([]byte(test.recipe), nil)
			require.Error(t, err)
			for _, want := range test.wants {
				assert.Contains(t, err.Error(), want)
			}
		})
	}
	recipe, err := Parse([]byte(oneNote), nil)
	require.NoError(t, err)
	assert.Equal(t, "Notes", recipe.Name)
}

func TestReadAFile(t *testing.T) {
	folder := t.TempDir()
	path := filepath.Join(folder, "app.json")
	require.NoError(t, os.WriteFile(path, []byte(oneNote), 0o644))
	recipe, err := Read(path)
	require.NoError(t, err)
	assert.Equal(t, "dk.example.notes", recipe.ID)
	require.NoError(t, os.WriteFile(path, []byte(`{"recipe": 1}`), 0o644))
	_, err = Read(path)
	require.Error(t, err)
	assert.Contains(t, err.Error(), path)
}

func TestBuildMakesPartsFromTheirOptions(t *testing.T) {
	app := mustBuild(t, t.TempDir(), `{"recipe": 1, "id": "dk.example.notes", "name": "Notes",
		"parts": [{"id": "quiet", "kind": "example.com/parts/note"},
		          {"id": "loud", "kind": "example.com/parts/note", "options": {"text": "hey", "loud": true, "place": false}}],
		"layout": {"part": "quiet"},
		"status": {"left": "loud", "right": "quiet"}}`)
	assert.Equal(t, []string{"quiet", "loud"}, app.Parts())
	assert.Equal(t, "hello", app.Part("quiet").(*note).options.Text, "the defaults, left out")
	assert.Equal(t, "HEY", app.Part("loud").(*note).options.Text)
	assert.False(t, app.Part("loud").(*note).options.Place, "an option given over a default")
	assert.Nil(t, app.Part("missing"))
	assert.Equal(t, "HEY", app.Status.Left)
	assert.Equal(t, "hello", app.Status.Right)
	assert.NotNil(t, app.Window.UI)
	assert.Same(t, app.Kit.Theme, app.Window.Theme)
}

func TestBuildFindsWhatIsWrongWithTheParts(t *testing.T) {
	cases := []struct {
		name  string
		parts string
		more  string
		wants []string
	}{
		{"a kind not there", `[{"id": "a", "kind": "example.com/parts/nothing"}]`, "",
			[]string{`parts[0] (a): kind: "example.com/parts/nothing" is not a kind this app has`}},
		{"an option not there", `[{"id": "a", "kind": "example.com/parts/note", "options": {"txet": "x"}}]`, "",
			[]string{`parts[0] (a): options: json: unknown field "txet"`}},
		{"an option of the wrong type", `[{"id": "a", "kind": "example.com/parts/note", "options": {"loud": "yes"}}]`, "",
			[]string{`parts[0] (a): options:`, "bool"}},
		{"a kind that fails", `[{"id": "a", "kind": "example.com/parts/note", "options": {"text": "fail"}}]`, "",
			[]string{"parts[0] (a): making it: a note can't say fail"}},
		{"a key that can't be read", `[{"id": "a", "kind": "example.com/parts/note", "options": {"key": "ctrl+nothing"}}]`, "",
			[]string{`example.com/parts/note: action "Say it": key "ctrl+nothing": "nothing" is no key`}},
		{"an action not there", `[{"id": "a", "kind": "example.com/parts/note"}]`, `, "menus": [{"name": "Note", "actions": ["a:Shout it"]}]`,
			[]string{`menus[0].actions[0]: a has no action "Shout it"`}},
		{"a part with no place placed", `[{"id": "a", "kind": "example.com/parts/note", "options": {"place": false}}]`, `, "layout": {"part": "a"}`,
			[]string{"layout.part: a has no place"}},
		{"two parts and no layout", `[{"id": "a", "kind": "example.com/parts/note"}, {"id": "b", "kind": "example.com/parts/note"}]`, "",
			[]string{"layout: missing, and 2 parts have a place"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := build(t, t.TempDir(), `{"recipe": 1, "id": "a.b", "name": "A", "parts": `+test.parts+test.more+`}`)
			require.Error(t, err)
			for _, want := range test.wants {
				assert.Contains(t, err.Error(), want)
			}
		})
	}
}

// menuNames are the menus' names, and each menu's items' names.
func menuNames(menus []menu.Menu) map[string][]string {
	names := map[string][]string{}
	for _, shown := range menus {
		names[shown.Name] = []string{}
		for _, item := range shown.Items {
			names[shown.Name] = append(names[shown.Name], item.Name)
		}
	}
	return names
}

func TestMenus(t *testing.T) {
	t.Run("a menu for each part by default", func(t *testing.T) {
		app := mustBuild(t, t.TempDir(), `{"recipe": 1, "id": "a.b", "name": "Notes",
			"parts": [{"id": "a", "kind": "example.com/parts/note", "name": "First"}, {"id": "b", "kind": "example.com/parts/note", "options": {"place": false}}]}`)
		menus, err := app.menus()
		require.NoError(t, err)
		assert.Equal(t, map[string][]string{
			"&Notes": {"About Notes", "", "Find an action…", "Keys", "Switch theme", "", "Quit"},
			"First":  {"Say it", "Forget it"},
			"b":      {"Say it", "Forget it"},
		}, menuNames(menus))
	})
	t.Run("the recipe's", func(t *testing.T) {
		app := mustBuild(t, t.TempDir(), `{"recipe": 1, "id": "a.b", "name": "Notes",
			"parts": [{"id": "a", "kind": "example.com/parts/note"}, {"id": "b", "kind": "example.com/parts/note", "options": {"place": false}}],
			"menus": [{"name": "Both", "actions": ["a:*", "-", "b:Forget it"]}]}`)
		menus, err := app.menus()
		require.NoError(t, err)
		names := menuNames(menus)
		assert.Equal(t, []string{"Say it", "Forget it", "", "Forget it"}, names["Both"])
		assert.Len(t, names, 2)

		// An item runs the action as the part offers it now.
		app.Part("b").(*note).said = 3
		menus[1].Items[3].Run()
		assert.Equal(t, 0, app.Part("b").(*note).said)
		menus[1].Items[0].Run()
		assert.Equal(t, 1, app.Part("a").(*note).said)
	})
}

func TestTheCommandLineHasEveryAction(t *testing.T) {
	names := func(app *App) []string {
		var found []string
		for _, action := range app.allActions() {
			found = append(found, action.Name)
		}
		return found
	}
	one := mustBuild(t, t.TempDir(), oneNote)
	assert.Equal(t, []string{"About Notes", "Find an action…", "Keys", "Switch theme", "Quit", "Say it", "Forget it"}, names(one))
	two := mustBuild(t, t.TempDir(), `{"recipe": 1, "id": "a.b", "name": "Notes",
		"parts": [{"id": "a", "kind": "example.com/parts/note", "name": "First"}, {"id": "b", "kind": "example.com/parts/note", "options": {"place": false}}]}`)
	assert.Contains(t, names(two), "First: Say it", "named after their part, with several")
	assert.Contains(t, names(two), "b: Forget it")
}

func TestHelpHasEveryPartsKeys(t *testing.T) {
	app := mustBuild(t, t.TempDir(), `{"recipe": 1, "id": "a.b", "name": "Notes", "window": {"escapeStays": true},
		"parts": [{"id": "a", "kind": "example.com/parts/note", "name": "First", "options": {"key": "ctrl+shift+e"}}]}`)
	sections := app.helpSections()
	require.Len(t, sections, 2)
	assert.Equal(t, "Anywhere", sections[0].Name)
	assert.NotContains(t, sections[0].Keys, help.Key{Key: "esc esc", Does: "quit"}, "Escape stays")
	assert.Equal(t, help.Section{Name: "First", Keys: []help.Key{{Key: "ctrl+shift+e", Does: "Say it"}, {Key: "click", Does: "nothing"}}}, sections[1])
	require.Len(t, app.keys, 1)
	assert.Equal(t, shortcut{key: ebiten.KeyE, control: true, shift: true}, app.keys[0].key)
}

func TestParseShortcut(t *testing.T) {
	cases := map[string]shortcut{
		"ctrl+s":       {key: ebiten.KeyS, control: true},
		"Ctrl+Shift+E": {key: ebiten.KeyE, control: true, shift: true},
		"cmd+alt+left": {key: ebiten.KeyArrowLeft, control: true, alt: true},
		"F5":           {key: ebiten.KeyF5},
		"delete":       {key: ebiten.KeyDelete},
		"esc":          {key: ebiten.KeyEscape},
	}
	for written, want := range cases {
		found, err := parseShortcut(written)
		require.NoError(t, err, written)
		assert.Equal(t, want, found, written)
	}
	for _, broken := range []string{"", "ctrl+", "hyper+s", "ctrl+nothing", "? or F1"} {
		_, err := parseShortcut(broken)
		assert.Error(t, err, broken)
	}
}

const placed = `{"recipe": 1, "id": "a.b", "name": "Notes",
	"parts": [{"id": "a", "kind": "example.com/parts/note"}, {"id": "b", "kind": "example.com/parts/note"},
	          {"id": "c", "kind": "example.com/parts/note"}, {"id": "d", "kind": "example.com/parts/note"}],
	"layout": {"split": "row", "size": 200, "parts": [
		{"part": "a"},
		{"tabs": [{"part": "b", "name": "Bee"}, {"switch": [{"part": "c"}, {"part": "d"}]}]}
	]}}`

func TestLayoutAndWhatItKeeps(t *testing.T) {
	folder := t.TempDir()
	app := mustBuild(t, folder, placed)
	assert.Equal(t, 0, app.Shown("layout.parts[1]"))
	app.Show("layout.parts[1]", 1)
	app.Show("layout.parts[1].tabs[1]", 1)
	assert.Equal(t, 1, app.Shown("layout.parts[1]"))
	assert.Equal(t, 1, app.Shown("layout.parts[1].tabs[1]"))
	app.Show("layout.parts[1]", 7) // no such place: nothing changes
	assert.Equal(t, 1, app.Shown("layout.parts[1]"))
	app.Part("a").(*note).said = 2
	app.SwitchTheme()
	require.NoError(t, app.Close())
	assert.True(t, app.Part("a").(*note).closed)

	again := mustBuild(t, folder, placed)
	assert.Equal(t, 1, again.Shown("layout.parts[1]"), "the tab shown is kept")
	assert.Equal(t, 1, again.Shown("layout.parts[1].tabs[1]"), "and the switch")
	assert.Equal(t, 2, again.Part("a").(*note).said, "and the part's state")
	assert.Equal(t, look.Format(look.Light.Background), look.Format(again.Kit.Theme.Background), "and the theme")

	fresh, err := Build(mustParse(t, placed), Options{Kinds: []Kind{notes}, Folder: folder, Fresh: true})
	require.NoError(t, err)
	assert.Equal(t, 0, fresh.Shown("layout.parts[1]"))
	assert.Equal(t, 0, fresh.Part("a").(*note).said)
	assert.Equal(t, look.Format(look.Dark.Background), look.Format(fresh.Kit.Theme.Background))
}

func mustParse(t *testing.T, recipe string) Recipe {
	t.Helper()
	parsed, err := Parse([]byte(recipe), fstest.MapFS{})
	require.NoError(t, err)
	return parsed
}

func TestStateThatCantBeReadIsANotice(t *testing.T) {
	folder := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(folder, "state.json"), []byte("{broken"), 0o600))
	app := mustBuild(t, folder, oneNote)
	assert.Contains(t, app.Window.Notices.Notice(), "The state kept wasn't read")

	require.NoError(t, os.WriteFile(filepath.Join(folder, "state.json"), []byte(`{"parts": {"note": "not a map"}}`), 0o600))
	app = mustBuild(t, folder, oneNote)
	assert.Contains(t, app.Window.Notices.Notice(), "note starts afresh")
}

func TestAboutAndTheIcon(t *testing.T) {
	var icon bytes.Buffer
	picture := stdimage.NewRGBA(stdimage.Rect(0, 0, 16, 16))
	picture.Set(1, 1, color.RGBA{R: 255, A: 255})
	require.NoError(t, png.Encode(&icon, picture))
	folder := fstest.MapFS{"icon.png": {Data: icon.Bytes()}, "broken.png": {Data: []byte("no")}}
	recipe := func(icon string) Recipe {
		parsed, err := Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Notes", "version": "1.2.0", "author": "Someone",
			"icon": "`+icon+`", "parts": [{"id": "a", "kind": "example.com/parts/note"}]}`), folder)
		require.NoError(t, err)
		return parsed
	}
	app, err := Build(recipe("icon.png"), Options{Kinds: []Kind{notes}, Folder: t.TempDir()})
	require.NoError(t, err)
	require.NotNil(t, app.Icon)
	assert.Equal(t, 16, app.Icon.Bounds().Dx())
	app.ShowAbout()
	assert.True(t, app.Details.IsOpen())
	assert.Equal(t, "Notes", app.Details.Title())

	for _, broken := range []string{"missing.png", "broken.png"} {
		_, err = Build(recipe(broken), Options{Kinds: []Kind{notes}, Folder: t.TempDir()})
		require.Error(t, err, broken)
		assert.Contains(t, err.Error(), "icon:")
	}
}

func TestTheAppRunsATick(t *testing.T) {
	app := mustBuild(t, t.TempDir(), placed)
	require.NoError(t, app.Window.Update())
	screen := ebiten.NewImage(800, 600)
	app.Window.Layout(800, 600)
	app.Window.Draw(screen)
	assert.Equal(t, "hello", app.Part("a").(*note).text.Label)
}

func TestMainChecks(t *testing.T) {
	good := fstest.MapFS{RecipeFile: {Data: []byte(oneNote)}}
	assert.NoError(t, mainOf(good, []Kind{notes}, false, true))
	assert.ErrorContains(t, mainOf(good, nil, false, true), "is not a kind this app has")
	assert.ErrorContains(t, mainOf(fstest.MapFS{}, nil, false, true), "reading the recipe")
	broken := fstest.MapFS{RecipeFile: {Data: []byte(`{"recipe": 1}`)}}
	assert.ErrorContains(t, mainOf(broken, nil, false, true), "recipe.json: id:")
}

func TestSchema(t *testing.T) {
	kind := KindSchema(notes)
	assert.Equal(t, noteKind, kind.Title)
	assert.Equal(t, "string", kind.Properties["text"].Type)
	assert.Equal(t, "hello", kind.Properties["text"].Default, "the kind's default")
	assert.Nil(t, kind.Properties["loud"].Default, "a zero value isn't said")
	assert.Equal(t, "github.com/wolfgarnet/pixframe/recipe.noteOptions.Text", kind.Properties["text"].Go)
	assert.Equal(t, false, kind.AdditionalProperties)

	var paths []string
	kind.Describe(func(path string, property *Schema) { paths = append(paths, path+" "+property.Type) })
	assert.Equal(t, []string{"key string", "loud boolean", "place boolean", "text string"}, paths)

	schema := RecipeSchema([]Kind{notes})
	data, err := json.Marshal(schema)
	require.NoError(t, err)
	var decoded map[string]any
	require.NoError(t, json.Unmarshal(data, &decoded))
	assert.Equal(t, []any{"recipe", "id", "name", "parts"}, decoded["required"])
	part := schema.Properties["parts"].Items
	assert.Equal(t, []string{noteKind}, part.Properties["kind"].Enum)
	require.Len(t, part.AllOf, 1)
	assert.Equal(t, noteKind, part.AllOf[0].If.Properties["kind"].Const)
	assert.Equal(t, "string", part.AllOf[0].Then.Properties["options"].Properties["text"].Type)
	assert.Equal(t, "array", schema.Properties["layout"].Properties["tabs"].Type)
	assert.Equal(t, "object", schema.Properties["window"].Type)
	_, hasFolder := schema.Properties["Folder"]
	assert.False(t, hasFolder, "json:\"-\" is left out")

	type embedded struct {
		Inner string `json:"inner"`
	}
	type outer struct {
		embedded
		Shown   string `json:"shown"`
		hidden  string
		Skipped string            `json:"-"`
		Values  map[string]int    `json:"values"`
		Raw     json.RawMessage   `json:"raw"`
		List    []embedded        `json:"list"`
		Picked  *embedded         `json:"picked"`
		Any     any               `json:"any"`
		Named   map[string]string `json:"named,omitempty"`
	}
	described := SchemaOf(outer{hidden: "x"})
	var names []string
	for name := range described.Properties {
		names = append(names, name)
	}
	assert.ElementsMatch(t, []string{"inner", "shown", "values", "raw", "list", "picked", "any", "named"}, names)
	assert.Equal(t, "integer", described.Properties["values"].AdditionalProperties.(*Schema).Type)
	assert.Equal(t, "object", described.Properties["list"].Items.Type)
	assert.Equal(t, "object", described.Properties["picked"].Type)
	assert.Equal(t, "", described.Properties["raw"].Type)
}

// A part in a tab not shown has no place, so its keys aren't its to run.
func TestHiddenPartsTakeNoKeys(t *testing.T) {
	app := mustBuild(t, t.TempDir(), placed)
	bee := app.Part("b")
	bee.Widget().SetLocation(stdimage.Rect(0, 0, 100, 100))
	assert.True(t, isShown(bee))
	app.Show("layout.parts[1]", 1)
	assert.False(t, isShown(bee), "its tab hidden")
	assert.True(t, isShown(&note{options: noteOptions{Place: false}}), "a part with no place is always shown")
}
