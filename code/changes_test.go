package code

import (
	"fmt"
	stdimage "image"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/syntax"
)

// fileOf is a change from lines written as "+text", "-text" or " text".
func fileOf(name string, lines ...string) *diff.File {
	var before, after []string
	file := &diff.File{OldPath: name, NewPath: name}
	for _, line := range lines {
		made := diff.Line{Text: line[1:]}
		if line[0] != '+' {
			before = append(before, line[1:])
			made.Old = len(before)
		}
		if line[0] != '-' {
			after = append(after, line[1:])
			made.New = len(after)
		}
		switch line[0] {
		case '+':
			made.Kind = diff.Added
		case '-':
			made.Kind = diff.Removed
		}
		file.Lines = append(file.Lines, made)
	}
	return file
}

// pattern is a change with a line for each letter: + - or unchanged.
func pattern(letters string) *diff.File {
	var lines []string
	for index, letter := range letters {
		sign := string(letter)
		if letter == '.' {
			sign = " "
		}
		lines = append(lines, fmt.Sprintf("%sline %d", sign, index))
	}
	return fileOf("x.txt", lines...)
}

// rowsOf writes the rows back as a pattern, a fold as "[n]".
func rowsOf(view *View) string {
	var out strings.Builder
	for _, each := range view.rows {
		if each.fold {
			fmt.Fprintf(&out, "[%d]", each.last-each.old+1)
			continue
		}
		out.WriteString(map[diff.Kind]string{diff.Context: ".", diff.Added: "+", diff.Removed: "-"}[view.lines[each.line()].Kind])
	}
	return out.String()
}

// near keeps two lines around each change.
func near(file *diff.File) []Lines {
	kept := []Lines{}
	for _, change := range diff.Changes(file.Lines) {
		for index := max(change.First-2, 0); index <= min(change.Last+2, len(file.Lines)-1); index++ {
			line := file.Lines[index]
			if line.On(diff.New) {
				kept = append(kept, Lines{First: line.New - 1, Last: line.New - 1})
			}
		}
	}
	return kept
}

func TestFolding(t *testing.T) {
	tests := []struct {
		name    string
		pattern string
		want    string
	}{
		{"the start and the end", "..........+..........", "[8]..+..[8]"},
		{"between two changes", "-..........+", "-..[6]..+"},
		{"too short to be worth it", "-......+", "-......+"},
		{"just long enough", "-.......+", "-..[3]..+"},
		{"no line changed", "..........", ".........."},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view, _ := shown(t, "")
			file := pattern(test.pattern)
			view.SetDiff(file, DiffOptions{Keep: near(file), MinFold: 3})
			assert.Equal(t, test.want, rowsOf(view))
		})
	}
	view, _ := shown(t, "")
	view.SetDiff(pattern("....-...."), DiffOptions{Keep: []Lines{{Side: diff.Old, First: 3, Last: 5}, {First: -4, Last: 0}, {First: 99, Last: 200}}, MinFold: 1})
	assert.Equal(t, ".[2].-.[3]", rowsOf(view), "ranges on either side, cut to the lines there are")
	view.SetDiff(pattern(".....+"), DiffOptions{Keep: []Lines{}})
	assert.Equal(t, "[5]+", rowsOf(view), "nothing kept")
}

// TestFoldingKeepsTheFunction leaves what to keep to the view.
func TestFoldingKeepsTheFunction(t *testing.T) {
	lines := []string{" package a", " "}
	for _, name := range []string{"one", "two", "three"} {
		lines = append(lines, " func "+name+"() {")
		for index := range 8 {
			sign := " "
			if name == "two" && index == 4 {
				sign = "+"
			}
			lines = append(lines, fmt.Sprintf("%s\tcall(%d)", sign, index))
		}
		lines = append(lines, " }", " ")
	}
	view, _ := shown(t, "")
	view.SetDiff(fileOf("a.go", lines...), DiffOptions{})
	assert.Equal(t, "[13].....+....[12]", rowsOf(view))
	view.SetDiff(fileOf("a.go", lines...), DiffOptions{Language: "yaml"})
	assert.Contains(t, rowsOf(view), "+", "another language named")
	assert.True(t, view.Folded())
}

func TestOpeningFolds(t *testing.T) {
	view, _ := shown(t, "")
	file := pattern("..........+..........")
	set := func() { view.SetDiff(file, DiffOptions{Keep: near(file)}) }
	set()
	view.Press(at(view, 0), false)
	assert.Equal(t, "..........+..[8]", rowsOf(view), "a press opens one")
	_, _, ok := view.Picked()
	assert.False(t, ok, "and picks nothing")
	view.OpenFolds(true)
	assert.False(t, view.Folded())
	view.OpenFolds(false)
	assert.Equal(t, "[8]..+..[8]", rowsOf(view))
	view.Pick(2, 3)
	assert.Equal(t, "..........+..[8]", rowsOf(view), "a line picked is to be seen")
	set()
	assert.Equal(t, 1, view.Find("line 19"))
	assert.Equal(t, 1, view.Next(1))
	assert.Equal(t, "[8]..+..........", rowsOf(view), "so is what was found")
}

func TestLinesHaveASide(t *testing.T) {
	view, clipboard := shown(t, "")
	var picked, old [][2]int
	view.OnPick = func(first int, last int) { picked = append(picked, [2]int{first, last}) }
	view.OnPickOld = func(first int, last int) { old = append(old, [2]int{first, last}) }
	view.SetDiff(fileOf("a.txt", " one", "-two", "-three", "+TWO", " four"), DiffOptions{})
	assert.Equal(t, 3, view.Lines())
	assert.Equal(t, "one\nTWO\nfour\n", view.Text())
	assert.Equal(t, "one\ntwo\nthree\nfour\n", view.TextOn(diff.Old))

	line, ok := view.LineAt(at(view, 3))
	assert.True(t, ok)
	assert.Equal(t, 1, line)
	_, ok = view.LineAt(at(view, 2))
	assert.False(t, ok, "a line that is no more isn't in the new text")
	side, line, ok := view.LineOn(at(view, 2))
	assert.True(t, ok)
	assert.Equal(t, diff.Old, side)
	assert.Equal(t, 2, line)

	drag := func(from int, to int) {
		view.pointer(at(view, from), true, true, false)
		view.pointer(at(view, to), false, true, false)
		view.pointer(at(view, to), false, false, false)
	}
	drag(0, 4)
	assert.Equal(t, "one\nTWO\nfour", view.PickedText(), "begun on both sides: the new")
	drag(1, 4)
	assert.Equal(t, "two\nthree\nfour", view.PickedText(), "begun on a removed line: the old")
	_, _, ok = view.Picked()
	assert.False(t, ok)
	drag(1, 3)
	assert.Equal(t, "two\nthree", view.PickedText(), "a line not on the side is passed over")
	assert.Equal(t, [][2]int{{0, 2}}, picked)
	assert.Equal(t, [][2]int{{1, 3}, {1, 2}}, old)
	view.Key(ebiten.KeyC, false, true)
	assert.Equal(t, "two\nthree", clipboard.text)

	view.PickOn(diff.Old, 1, 1)
	view.Key(ebiten.KeyDown, true, false)
	view.Key(ebiten.KeyDown, true, false)
	assert.Equal(t, "two\nthree\nfour", view.PickedText(), "picking on by key passes it over too")
	view.Key(ebiten.KeyUp, false, false)
	assert.Equal(t, "TWO", view.PickedText())

	menus := 0
	view.OnMenu = func(int, stdimage.Point) { menus++ }
	view.Menu(at(view, 1))
	assert.Zero(t, menus, "the menu is about the new text")
	assert.Equal(t, "two", view.PickedText())
	view.Menu(at(view, 3))
	assert.Equal(t, 1, menus)
	assert.Equal(t, 4, view.Find("o"))
	assert.Equal(t, Match{Side: diff.Old, Line: 1, Start: 2, End: 3}, view.Matches()[1])
}

func TestGoingThroughChanges(t *testing.T) {
	view, _ := shown(t, numbered(3))
	assert.Zero(t, view.Changes())
	assert.Zero(t, view.NextChange(1))
	file := pattern("..+" + strings.Repeat(".", 60) + "-+" + strings.Repeat(".", 60) + "+")
	view.SetDiff(file, DiffOptions{Keep: []Lines{{First: 0, Last: 999}}})
	assert.Equal(t, 3, view.Changes())
	assert.Equal(t, -1, view.Change())
	assert.Equal(t, 1, view.NextChange(1))
	assert.Equal(t, 2, view.NextChange(1))
	assert.Equal(t, 1, view.Change())
	assert.Greater(t, 63.0, view.goal)
	assert.Less(t, 64.0, view.goal+float64(view.shownRows()))
	assert.Equal(t, 3, view.NextChange(1))
	assert.Equal(t, 1, view.NextChange(1), "round the end")
	assert.Equal(t, 3, view.NextChange(-1))
	view.GoToChange(17)
	assert.Equal(t, 2, view.Change(), "one there isn't")
	view.GoToChange(0)
	view.scrollTo(0, true)
	view.Press(at(view, 0), false)
	assert.Equal(t, 0, view.Change())

	var names []string
	for _, action := range view.Actions() {
		if action.Applicable() {
			names = append(names, action.Name)
		}
	}
	assert.Equal(t, []string{"Next change", "Previous change", "Side by side, or one column"}, names, "with nothing folded")
}

func TestGliding(t *testing.T) {
	view, _ := shown(t, numbered(300))
	view.Reveal(100)
	assert.Equal(t, view.goal, view.top, "a text just set is at its place at once")
	view.glide()
	from := view.top
	view.Scroll(20, 0)
	assert.Equal(t, from, view.top)
	view.glide()
	assert.Greater(t, view.top, from)
	assert.Less(t, view.top, from+20)
	for range 60 {
		view.glide()
	}
	assert.Equal(t, from+20, view.top)
	view.scrollBy(0.5, 0)
	for range 60 {
		view.glide()
	}
	assert.Equal(t, from+20.5, view.top, "parts of a row")
	line, _ := view.LineAt(stdimage.Pt(200, 11))
	assert.Equal(t, int(from)+20, line)
	view.Scroll(50, 0)
	view.glide()
	view.Press(at(view, 3), false)
	assert.Equal(t, view.top, view.goal, "a press stops it")
}

func TestStateOfAView(t *testing.T) {
	view, _ := shown(t, "")
	file := pattern(strings.Repeat(".", 50) + "-+" + strings.Repeat(".", 50))
	view.SetDiff(file, DiffOptions{Keep: near(file)})
	view.Press(at(view, 0), false)
	view.scrollTo(30, true)
	state := view.State()
	assert.Equal(t, State{Line: 30, Opened: []int{0}}, state)
	view.SetDiff(file, DiffOptions{Keep: near(file)})
	view.SetState(state)
	assert.Equal(t, 30.0, view.top)
	assert.True(t, slices.Contains(view.State().Opened, 0))
	view.SetText("b", "one\ntwo")
	assert.NotPanics(t, func() { view.SetState(State{Line: 99, Old: true, Opened: []int{-1, 77}}) })
	view.SetDiff(diff.Between("a.png", "\x00", "\x00\x00"), DiffOptions{})
	assert.NotPanics(t, func() { view.SetState(state); view.State() })
}

func TestDrawingChanges(t *testing.T) {
	screen := ebiten.NewImage(420, 220)
	long := pattern(strings.Repeat("....................-+", 20))
	for name, file := range map[string]*diff.File{
		"folded":  long,
		"words":   fileOf("a.go", " package a", "-var one = 1", "+var two = 1", "+\tx"),
		"renamed": {OldPath: "a", NewPath: "b", Status: diff.Renamed},
		"binary":  diff.Between("a", "\x00", ""),
		"added":   diff.Between("a.go", "", "package a\n"),
		"deleted": diff.Between("a.go", "package a\n", ""),
	} {
		t.Run(name, func(t *testing.T) {
			view, _ := shown(t, "")
			view.Palette = func() Palette { return Palette{Fold: look.Dark.Accent} }
			view.SetDiff(file, DiffOptions{})
			view.Find("a")
			view.Next(1)
			view.NextChange(1)
			view.Key(ebiten.KeyEnd, false, false)
			view.scrollBy(-1.5, 0)
			view.glide()
			assert.NotPanics(t, func() { view.Render(screen) })
		})
	}
}

func TestColouringBothSides(t *testing.T) {
	view, _ := shown(t, "")
	file := fileOf("a.go", " package a", "-/* gone", "-*/", "+var a = 1", " var b = 2")
	view.SetDiff(file, DiffOptions{})
	require.Len(t, view.spans, 5)
	assert.Equal(t, syntax.Comment, view.spans[1][0].Kind, "as it was")
	assert.Equal(t, syntax.Keyword, view.spans[4][0].Kind, "as it is, not in a comment")
	assert.Equal(t, []diff.Range(nil), view.words[0])
	view.SetDiff(file, DiffOptions{ColourMaxBytes: 5})
	assert.Nil(t, view.spans)
}

func TestChangesRead(t *testing.T) {
	light, dark := look.Light, look.Dark
	for name, theme := range map[string]*look.Theme{"light": &light, "dark": &dark} {
		palette, colours := PaletteOf(theme), Colours(theme)
		for kind := syntax.Plain; kind <= syntax.Function; kind++ {
			assert.GreaterOrEqual(t, contrast(colours(kind, kind), palette.Added), 4.5, "%s added: %d", name, kind)
			assert.GreaterOrEqual(t, contrast(colours(kind, kind), palette.Removed), 4.5, "%s removed: %d", name, kind)
			assert.GreaterOrEqual(t, contrast(colours(kind, kind), palette.AddedWord), 3.0, "%s added word: %d", name, kind)
			assert.GreaterOrEqual(t, contrast(colours(kind, kind), palette.RemovedWord), 3.0, "%s removed word: %d", name, kind)
		}
		assert.GreaterOrEqual(t, contrast(theme.Dim, palette.Fold), 4.5, name)
		assert.GreaterOrEqual(t, contrast(palette.AddedSign, palette.Added), 3.0, name)
		assert.GreaterOrEqual(t, contrast(palette.RemovedSign, palette.Removed), 3.0, name)
	}
}
