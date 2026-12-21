package recipe

import (
	stdimage "image"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
)

// rows is a test part with rows to right-click: a note whose "Forget it"
// applies only once it was said, and whose open is the context menu's.
type rows struct {
	note
	open func(point stdimage.Point)
}

func (part *rows) Actions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "Say it", Run: func() { part.said++ }},
		{Name: "Forget it", Run: func() { part.said = 0 }, Applies: func() bool { return part.said > 0 }},
		{Name: "Shout it", Run: func() { part.said += 10 }},
	}
}

func (part *rows) OnContext(open func(point stdimage.Point)) { part.open = open }

const rowsKind = "example.com/parts/rows"

var rowParts = KindOf(rowsKind,
	func() noteOptions { return noteOptions{Text: "rows", Place: true} },
	func(app *App, options noteOptions) (Part, error) {
		made, err := notes.Make(app, &options)
		if err != nil {
			return nil, err
		}
		return &rows{note: *made.(*note)}, nil
	})

// buildRows makes an app of a rows part, a, and a note, b, with what more
// the recipe says.
func buildRows(t *testing.T, more string) (*App, error) {
	t.Helper()
	parsed, err := Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "A",
		"parts": [{"id": "a", "kind": "example.com/parts/rows"}, {"id": "b", "kind": "example.com/parts/note", "options": {"place": false}}],
		"layout": {"part": "a"}`+more+`}`), fstest.MapFS{})
	if err != nil {
		return nil, err
	}
	return Build(parsed, Options{Kinds: []Kind{notes, rowParts}, Folder: t.TempDir()})
}

// popupNames are the names of the items the app's pop-up shows.
func popupNames(app *App) []string {
	var names []string
	for _, item := range app.Popup.Items() {
		names = append(names, item.Name)
	}
	return names
}

func TestAContextMenu(t *testing.T) {
	app, err := buildRows(t, `, "context": [{"part": "a", "actions": ["a:Forget it", "-", "a:Say it", "a:Shout it"]}]`)
	require.NoError(t, err)
	part := app.Part("a").(*rows)
	require.NotNil(t, part.open, "the part was given what opens its menu")

	part.open(stdimage.Pt(50, 60))
	assert.Equal(t, []string{"Say it", "Shout it"}, popupNames(app), "Forget it doesn't apply yet, nor its separator")
	assert.Equal(t, stdimage.Pt(50, 60), app.Popup.Box().Min, "where the click was")

	app.Popup.Items()[0].Run()
	assert.Equal(t, 1, part.said, "an item runs the part's action")
	part.open(stdimage.Pt(50, 60))
	assert.Equal(t, []string{"Forget it", "", "Say it", "Shout it"}, popupNames(app), "now it applies")

	app.Popup.Close()
	all, err := buildRows(t, `, "context": [{"part": "a", "actions": ["a:*"]}]`)
	require.NoError(t, err)
	all.Part("a").(*rows).open(stdimage.Pt(5, 5))
	assert.Equal(t, []string{"Say it", "Shout it"}, popupNames(all), "all of the part's that apply")
}

func TestAContextMenuOfAPartWithout(t *testing.T) {
	app, err := buildRows(t, "")
	require.NoError(t, err)
	assert.Nil(t, app.Part("a").(*rows).open, "no context menu in the recipe: none given")
}

func TestContextMenusFindWhatIsWrong(t *testing.T) {
	cases := []struct {
		name  string
		more  string
		wants []string
	}{
		{"a part not there", `, "context": [{"part": "z", "actions": ["z:Say it"]}]`, []string{`context[0].part: no part "z"`}},
		{"twice", `, "context": [{"part": "a", "actions": ["a:Say it"]}, {"part": "a", "actions": ["a:Say it"]}]`,
			[]string{`context[1].part: "a" has a context menu already`}},
		{"no actions", `, "context": [{"part": "a", "actions": []}]`, []string{"context[0].actions: none"}},
		{"another part's action", `, "context": [{"part": "a", "actions": ["b:Say it", "nothing"]}]`,
			[]string{`context[0].actions[0]: "b:Say it" is another part's`, `context[0].actions[1]: "nothing" is not part:action`}},
		{"an action not there", `, "context": [{"part": "a", "actions": ["a:Sing it"]}]`, []string{`context[0].actions[0]: a has no action "Sing it"`}},
		{"a part with no rows", `, "context": [{"part": "b", "actions": ["b:Say it"]}]`,
			[]string{"context[0].part: b has no rows to open a context menu on"}},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			_, err := buildRows(t, test.more)
			require.Error(t, err)
			for _, want := range test.wants {
				assert.Contains(t, err.Error(), want)
			}
		})
	}
}
