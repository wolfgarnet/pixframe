package command

import (
	"fmt"
	stdimage "image"
	"path/filepath"
	"testing"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/palette"
	"github.com/wolfgarnet/pixframe/widgets"
)

// testLine is a command line over a window 1000 by 700, offering actions
// that note what ran.
type testLine struct {
	line    *Line
	window  *pixframe.Window
	kit     widgets.Kit
	ran     []string
	actions []pixframe.Action
}

func newTestLine(t *testing.T, recentPath string, names ...string) *testLine {
	t.Helper()
	theme := look.Dark
	test := &testLine{kit: widgets.Kit{Theme: &theme, Scale: 1}}
	test.window = &pixframe.Window{Theme: &theme, Scale: 1}
	test.window.UI = &ebitenui.UI{Container: widget.NewContainer()}
	test.window.Layout(1000, 700)
	for _, name := range names {
		test.actions = append(test.actions, pixframe.Action{Name: name, Run: func() { test.ran = append(test.ran, name) }})
	}
	test.line = New(test.kit, test.window, Options{
		Actions:    func() []pixframe.Action { return test.actions },
		RecentPath: recentPath,
	})
	test.line.Register()
	return test
}

// labels are the rows' labels, headings in brackets.
func labels(line *Line) []string {
	var shown []string
	for _, row := range line.rows {
		if row.heading {
			shown = append(shown, "["+row.Label+"]")
			continue
		}
		shown = append(shown, row.Label)
	}
	return shown
}

// selected is the label of the row selected.
func selected(line *Line) string {
	if line.selected < 0 {
		return ""
	}
	return line.rows[line.selected].Label
}

func TestTheLineListsActions(t *testing.T) {
	test := newTestLine(t, "", "Open a file", "Save the file", "Quit")
	line := test.line
	line.Open()
	assert.True(t, line.IsOpen())
	require.NotNil(t, line.window.TopOverlay(), "the window's top overlay")
	assert.Equal(t, []string{"[Actions]", "Open a file", "Save the file", "Quit"}, labels(line))
	assert.Equal(t, "Open a file", selected(line), "the first entry, not the heading")

	line.SetQuery("sf")
	assert.Equal(t, []string{"[Actions]", "Save the file"}, labels(line), "fuzzy")
	assert.Equal(t, []int{0, 9}, line.rows[1].Positions, "the runes matched")

	line.SetQuery("file")
	assert.Equal(t, []string{"[Actions]", "Open a file", "Save the file"}, labels(line))

	line.SetQuery("nothing like it")
	assert.Empty(t, line.rows)
	line.run()
	assert.True(t, line.IsOpen(), "nothing to run")
}

func TestTheLineRunsAndRemembers(t *testing.T) {
	path := filepath.Join(t.TempDir(), "palette", "recent.json")
	test := newTestLine(t, path, "Open a file", "Save the file", "Quit")
	line := test.line
	line.Open()
	line.SetQuery("save")
	line.run()
	assert.Equal(t, []string{"Save the file"}, test.ran)
	assert.False(t, line.IsOpen(), "closed after")

	line.Open()
	assert.Equal(t, "save", line.Query(), "what was typed last, to run again")
	line.SetQuery("")
	assert.Equal(t, []string{"[Recent]", "Save the file", "[Actions]", "Open a file", "Quit"}, labels(line))

	again := newTestLine(t, path, "Open a file", "Save the file", "Quit")
	again.line.Open()
	again.line.SetQuery("")
	assert.Equal(t, "[Recent]", labels(again.line)[0], "kept across runs")
	assert.Equal(t, "Save the file", labels(again.line)[1])

	gone := newTestLine(t, path, "Open a file")
	gone.line.Open()
	gone.line.SetQuery("")
	assert.Equal(t, []string{"[Actions]", "Open a file"}, labels(gone.line), "an action not offered now is left out")
}

func TestTheLinesKeys(t *testing.T) {
	test := newTestLine(t, "", "One", "Two", "Three")
	line := test.line
	line.Open()
	tests := []struct {
		name string
		key  ebiten.Key
		want string
	}{
		{name: "down", key: ebiten.KeyDown, want: "Two"},
		{name: "down", key: ebiten.KeyDown, want: "Three"},
		{name: "down wraps past the heading", key: ebiten.KeyDown, want: "One"},
		{name: "up wraps", key: ebiten.KeyUp, want: "Three"},
		{name: "a page wraps round a short list", key: ebiten.KeyPageUp, want: "Two"},
	}
	for _, step := range tests {
		require.True(t, line.key(step.key, false, false), step.name)
		assert.Equal(t, step.want, selected(line), step.name)
	}
	assert.False(t, line.key(ebiten.KeyA, false, false), "a letter is the editor's")
	line.run()
	assert.Equal(t, []string{"Two"}, test.ran)
}

func TestASectionOpensInFull(t *testing.T) {
	var names []string
	for _, name := range []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7", "a8", "a9", "a10"} {
		names = append(names, "Action "+name)
	}
	test := newTestLine(t, "", names...)
	line := test.line
	line.Open()
	assert.Len(t, line.rows, 11, "one section: all of it")

	line.Open()
	line.SetQuery("")
	line.recent = []string{"action:Action a1"}
	line.build()
	shown := labels(line)
	assert.Equal(t, "… 1 more", shown[len(shown)-1], "two sections: eight each, and the rest under one row")

	line.selected = len(line.rows) - 1
	line.run()
	assert.Equal(t, SectionActions, line.expanded)
	assert.Equal(t, []string{"[Actions]"}, labels(line)[:1], "only that section")
	assert.Len(t, line.rows, 10)
	assert.True(t, line.IsOpen())

	assert.True(t, line.key(ebiten.KeyBackspace, false, false), "Backspace with nothing typed goes back")
	assert.Empty(t, line.expanded)
	line.SetQuery("a")
	assert.False(t, line.key(ebiten.KeyBackspace, false, false), "with text, it deletes")
}

func TestTheSelectionStaysWhenTheListIsBuiltAgain(t *testing.T) {
	test := newTestLine(t, "", "One", "Two", "Three")
	line := test.line
	line.Open()
	line.move(2)
	test.actions = append([]pixframe.Action{{Name: "Zero", Run: func() {}}}, test.actions...)
	line.build()
	assert.Equal(t, "Three", selected(line))
}

func TestTheMouse(t *testing.T) {
	test := newTestLine(t, "", "One", "Two", "Three")
	line := test.line
	line.Open()
	geometry := line.geometry()
	assert.True(t, geometry.box.Overlaps(test.window.Bounds()))
	row := func(index int) stdimage.Point {
		return stdimage.Pt(geometry.list.Min.X+10, geometry.list.Min.Y+index*geometry.rowHeight+geometry.rowHeight/2)
	}
	assert.Equal(t, 2, geometry.rowAt(row(2), 0))
	assert.Equal(t, -1, geometry.rowAt(stdimage.Pt(0, 0), 0))

	line.press(geometry, row(2))
	line.release(geometry, row(3))
	assert.Empty(t, test.ran, "released on another row: nothing")
	line.press(geometry, row(0))
	line.release(geometry, row(0))
	assert.Empty(t, test.ran, "a heading runs nothing")
	line.press(geometry, row(2))
	line.release(geometry, row(2))
	assert.Equal(t, []string{"Two"}, test.ran)
	assert.False(t, line.IsOpen())

	line.Open()
	line.press(line.geometry(), stdimage.Pt(1, 1))
	assert.False(t, line.IsOpen(), "a press outside closes it")
}

func TestTheLineFollowsTheScale(t *testing.T) {
	test := newTestLine(t, "", "One", "Two")
	test.window.Layout(3000, 2000)
	scaling := widgets.NewScaling(1, nil)
	kit := test.kit
	kit.Scaling = scaling
	line := New(kit, test.window, Options{Actions: func() []pixframe.Action { return test.actions }})
	line.Open()
	before := line.geometry()
	scaling.Set(2)
	after := line.geometry()
	assert.InDelta(t, 2, float64(after.rowHeight)/float64(before.rowHeight), 0.2)
	assert.InDelta(t, 2, float64(after.input.Dy())/float64(before.input.Dy()), 0.2, "the box's face, again")
	assert.InDelta(t, 2, float64(after.box.Dy())/float64(before.box.Dy()), 0.2)
}

func TestTheLineDraws(t *testing.T) {
	test := newTestLine(t, "", "One", "Two")
	line := test.line
	screen := ebiten.NewImage(1000, 700)
	line.Draw(screen)
	line.Open()
	line.Draw(screen)
	line.SetQuery("nothing like it")
	line.Draw(screen)
}

// fruitSource lists fruit that match, remembered by name, and notes when
// the box closed.
func fruitSource(names []string, closed *int) Source {
	entry := func(name string) Entry {
		return Entry{Label: name, Recent: "fruit:" + name, Detail: "a fruit called " + name, Run: func() {}}
	}
	return Source{
		Name: "Fruit",
		Entries: func(query string) []Entry {
			if query == "" {
				return nil
			}
			var found []Entry
			for _, name := range names {
				if _, positions, ok := palette.Match(query, name); ok {
					one := entry(name)
					one.Positions = positions
					found = append(found, one)
				}
			}
			return found
		},
		Recall: func(key string) (Entry, bool) {
			for _, name := range names {
				if key == "fruit:"+name {
					return entry(name), true
				}
			}
			return Entry{}, false
		},
		Closed: func() { *closed++ },
	}
}

func TestSources(t *testing.T) {
	test := newTestLine(t, "", "Open a file", "Quit")
	closed := 0
	goTo := Source{Name: "Go to", Lead: true, Entries: func(query string) []Entry {
		if query == ":4" {
			return []Entry{{Label: "Line 4", Run: func() {}}}
		}
		return nil
	}}
	test.line.options.Sources = []Source{fruitSource([]string{"apple", "apricot", "fig"}, &closed), goTo}
	line := test.line
	line.Open()
	assert.Equal(t, []string{"[Actions]", "Open a file", "Quit"}, labels(line), "a source can list nothing for nothing typed")

	line.SetQuery("ap")
	assert.Equal(t, []string{"[Fruit]", "apple", "apricot"}, labels(line), "after the actions")
	line.SetQuery(":4")
	assert.Equal(t, []string{"[Go to]", "Line 4"}, labels(line), "a leading source first")

	line.SetQuery("apri")
	line.RunSelected()
	assert.Equal(t, 1, closed, "told the box closed")
	line.Open()
	line.SetQuery("ap")
	assert.Equal(t, []string{"[Recent]", "apricot", "[Fruit]", "apple"}, labels(line), "recalled, and not twice")
	assert.Equal(t, "fruit:apricot", line.rows[1].Recent, "remembered again by its key")
}

func TestTheDetailLine(t *testing.T) {
	test := newTestLine(t, "", "Quit")
	closed := 0
	test.line.options.Sources = []Source{fruitSource([]string{"apple"}, &closed)}
	line := test.line
	line.Open()
	assert.True(t, line.geometry().detail.Empty(), "no entry has one")
	line.SetQuery("a")
	geometry := line.geometry()
	assert.False(t, geometry.detail.Empty())
	assert.Equal(t, geometry.list.Max.Y, geometry.detail.Min.Y, "under the list")
	assert.GreaterOrEqual(t, geometry.box.Max.Y, geometry.detail.Max.Y)
	line.Draw(ebiten.NewImage(1000, 700))
}

func TestShowAllAndStay(t *testing.T) {
	test := newTestLine(t, "", "Quit")
	count := 0
	settings := Source{Name: "Settings", Entries: func(query string) []Entry {
		if query == "" && test.line.Expanded() != "Settings" {
			return nil
		}
		if query != "" && test.line.Expanded() != "Settings" {
			return []Entry{{Label: "Show all settings", ShowAll: true}}
		}
		return []Entry{
			{Label: fmt.Sprintf("Counted %d", count), Stay: true, Run: func() { count++ }},
			{Label: "Width"},
		}
	}}
	test.line.options.Sources = []Source{settings}
	line := test.line
	line.Open()
	line.SetQuery("set")
	require.Equal(t, "Show all settings", line.Selected())
	line.RunSelected()
	assert.Empty(t, line.Query(), "the query emptied")
	assert.Equal(t, []string{"[Settings]", "Counted 0", "Width"}, labels(line))

	line.RunSelected()
	assert.True(t, line.IsOpen(), "it stays")
	assert.Equal(t, 1, count)
	assert.Equal(t, "Counted 1", labels(line)[1], "built again")
}

func TestPicks(t *testing.T) {
	test := newTestLine(t, "", "Quit")
	line := test.line
	var moved string
	baskets := func(typed string) []Entry {
		var found []Entry
		for _, name := range []string{"Left basket", "Right basket"} {
			if _, positions, ok := palette.Match(typed, name); ok {
				found = append(found, Entry{Label: name, Positions: positions, Run: func() { moved = name }})
			}
		}
		return found
	}
	line.Open()
	line.SetQuery("qu")
	line.Close()
	line.lastQuery = "qu"
	line.Pick(&Pick{Heading: "Move apple to…", Entries: baskets})
	assert.True(t, line.IsOpen())
	assert.Equal(t, []string{"[Move apple to…]", "Left basket", "Right basket"}, labels(line))
	line.SetQuery("right")
	line.RunSelected()
	assert.Equal(t, "Right basket", moved)
	assert.False(t, line.IsOpen())
	line.Open()
	assert.Equal(t, "qu", line.Query(), "a pick is no search to come back to")
	assert.Nil(t, line.Picking())

	// A pick from an entry that stays lies over the list, and Escape
	// with Back goes back to it.
	line.SetQuery("qu")
	line.Pick(&Pick{Heading: "Set width", Entries: baskets, Back: true})
	line.SetQuery("left")
	line.back()
	assert.Nil(t, line.Picking())
	assert.Equal(t, "qu", line.Query())
	assert.Equal(t, []string{"[Actions]", "Quit"}, labels(line))
}

func TestRefreshKeepsTheSelection(t *testing.T) {
	test := newTestLine(t, "", "Quit")
	found := []string{"apple", "apricot"}
	test.line.options.Sources = []Source{{Name: "Slow", Entries: func(query string) []Entry {
		var entries []Entry
		for _, name := range found {
			entries = append(entries, Entry{Label: name, Run: func() {}})
		}
		return entries
	}}}
	line := test.line
	line.Open()
	line.SetQuery("ap")
	line.move(1)
	require.Equal(t, "apricot", line.Selected())
	found = []string{"ape", "apple", "apricot"}
	line.Refresh()
	assert.Equal(t, "apricot", line.Selected(), "more came: the selection stays")
	assert.Len(t, line.rows, 4)
}
