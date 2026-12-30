package code

import (
	"fmt"
	stdimage "image"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe/diff"
)

// beside is a view wide enough for two panes, showing a change so.
func beside(t *testing.T, file *diff.File, options DiffOptions) *View {
	t.Helper()
	view, _ := shown(t, "")
	view.SetLocation(stdimage.Rect(10, 10, 1210, 210))
	view.SetSplit(true)
	view.SetDiff(file, options)
	return view
}

// in is a point in the pane of a side, at a row and a column.
func in(view *View, side diff.Side, row int, column float64) stdimage.Point {
	return stdimage.Pt(int(view.paneOf(side).left+(column-view.left)*view.letter()+0.5), at(view, row).Y)
}

func TestPairs(t *testing.T) {
	// A row is "old/new", by the lines' places, "_" for none.
	tests := []struct {
		name    string
		pattern string
		want    string
	}{
		{"unchanged lines are on both sides", "..-+", "0/0 1/1 2/3"},
		{"a line is beside the one it became", ".-+.", "0/0 1/2 3/3"},
		{"more removed than added", "---+", "0/3 1/_ 2/_"},
		{"more added than removed", "-+++", "0/1 _/2 _/3"},
		{"only added", ".++.", "0/0 _/1 _/2 3/3"},
		{"mixed lines pair in order", "-+-+", "0/1 2/3"},
		{"changes never share a row", "-.+", "0/_ 1/1 _/2"},
		{"folds go through both", "-.........", "0/_ 1/1 2/2 fold"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			file := pattern(test.pattern)
			view := beside(t, file, DiffOptions{Keep: near(file), MinFold: 3})
			assert.True(t, view.SplitShown())
			cell := func(index int) string {
				if index < 0 {
					return "_"
				}
				return fmt.Sprint(index)
			}
			var got []string
			for at, each := range view.rows {
				if each.fold {
					got = append(got, "fold")
					continue
				}
				got = append(got, cell(each.old)+"/"+cell(each.new))
				for _, index := range []int{each.old, each.new} {
					if index >= 0 {
						assert.Equal(t, at, view.rowOf(index))
					}
				}
			}
			assert.Equal(t, test.want, strings.Join(got, " "))
		})
	}
}

func TestWhenItIsSideBySide(t *testing.T) {
	view := beside(t, pattern("..-+.."), DiffOptions{})
	assert.True(t, view.SplitShown())
	view.SetDiff(diff.Between("a", "", "new\n"), DiffOptions{})
	assert.False(t, view.SplitShown(), "a file with one side")
	assert.True(t, view.Split(), "it stays chosen")
	view.SetText("a", "text")
	assert.False(t, view.SplitShown())

	view.SetDiff(pattern(strings.Repeat(".", 100)+strings.Repeat("-", 30)+strings.Repeat("+", 30)+strings.Repeat(".", 100)), DiffOptions{Keep: []Lines{{First: 0, Last: 999}}})
	assert.True(t, view.SplitShown())
	view.scrollTo(150, true)
	line, _ := view.LineAt(in(view, diff.New, 0, 1))
	view.SetLocation(stdimage.Rect(10, 10, 700, 210))
	assert.False(t, view.SplitShown(), "too narrow")
	narrow, _ := view.LineAt(at(view, 0))
	assert.Equal(t, line, narrow, "the line at the top stays")
	view.SetLocation(stdimage.Rect(10, 10, 1210, 210))
	assert.True(t, view.SplitShown())
	wide, _ := view.LineAt(in(view, diff.New, 0, 1))
	assert.Equal(t, line, wide)
	view.Actions()[2].Run()
	assert.False(t, view.SplitShown())
}

func TestPanesHaveASideEach(t *testing.T) {
	view := beside(t, fileOf("a.txt", "-gone", " one two", "-three", "+THREE", "+more", " four"), DiffOptions{})
	// Rows: gone/_, one two, three/THREE, _/more, four.
	side, line, ok := view.LineOn(in(view, diff.Old, 1, 1))
	assert.True(t, ok)
	assert.Equal(t, diff.Old, side)
	assert.Equal(t, 1, line)
	side, line, _ = view.LineOn(in(view, diff.New, 1, 1))
	assert.Equal(t, diff.New, side)
	assert.Equal(t, 0, line)
	line, ok = view.LineAt(in(view, diff.Old, 1, 1))
	assert.True(t, ok, "it is in the new text too")
	assert.Equal(t, 0, line)
	_, _, ok = view.LineOn(in(view, diff.New, 0, 1))
	assert.False(t, ok, "the empty half")
	view.Press(in(view, diff.New, 0, 1), false)
	assert.Empty(t, view.PickedText())
	assert.Len(t, view.rows, 5)

	view.Selecting = ByText
	view.Press(in(view, diff.Old, 1, 4), false)
	view.Drag(in(view, diff.New, 2, 3))
	assert.Equal(t, "two\nthree", view.PickedText(), "over the other pane: to the line's end")
	view.Drag(in(view, diff.Old, 4, 2))
	assert.Equal(t, "two\nthree\nfo", view.PickedText())
	view.pointer(stdimage.Pt(0, 0), false, false, false)
	view.Press(in(view, diff.New, 1, 4), false)
	view.Drag(in(view, diff.New, 4, 2))
	assert.Equal(t, "two\nTHREE\nmore\nfo", view.PickedText())
	view.pointer(stdimage.Pt(0, 0), false, false, false)

	view.PickOn(diff.Old, 2, 2)
	view.Key(ebiten.KeyDown, false, false)
	side, line, _, _ = view.PickedOn()
	assert.Equal(t, diff.Old, side, "keys stay in the pane")
	assert.Equal(t, 3, line, "past its empty half")
	view.Key(ebiten.KeyA, false, true)
	assert.Equal(t, "gone\none two\nthree\nfour", view.PickedText())
	menus := []int{}
	view.OnMenu = func(line int, _ stdimage.Point) { menus = append(menus, line) }
	view.Menu(in(view, diff.Old, 1, 1))
	view.Menu(in(view, diff.Old, 2, 1))
	assert.Equal(t, []int{0}, menus, "a line that is no more has none")
}

func TestReadingInPanes(t *testing.T) {
	view := beside(t, fileOf("a.txt", " one two", "-three", "+THREE two"), DiffOptions{})
	view.OnNavigate = func(Name) {}
	view.Hover(in(view, diff.Old, 0, 5), true, false)
	assert.Equal(t, Piece{Start: 4, End: 7}, view.under, "told by the new side")
	assert.Equal(t, diff.Old, view.hoverIn, "shown where the mouse is")
	view.Hover(in(view, diff.New, 0, 5), true, false)
	assert.Equal(t, diff.New, view.hoverIn)
	view.Hover(in(view, diff.Old, 1, 1), true, false)
	assert.Equal(t, Piece{Side: diff.Old, Line: 1, End: 5}, view.under)
	assert.True(t, view.Follow(in(view, diff.Old, 0, 5), false))
	place := view.Place()
	view.Mark(Piece{Line: 1, Start: 0, End: 5})
	assert.Equal(t, diff.New, view.markIn)
	view.SetSplit(false)
	view.Restore(place)
	assert.Equal(t, diff.Old, view.markIn)
	assert.False(t, view.Split(), "going back leaves the layout")
	view.SetSplit(true)
	state := view.State()
	assert.True(t, state.Split)
	view.SetSplit(false)
	view.SetState(state)
	assert.True(t, view.SplitShown(), "a state kept has it")

	view.SetMargin(&Margin{Lines: []MarginLine{{Text: "x", Key: "x"}}})
	assert.Zero(t, view.marginWidth())
	assert.Equal(t, 2, view.Find("two"), "found once, though it is seen twice")
	view.Next(1)
	view.SelectText(Selection{First: 0, Start: 2, Last: 1, End: 3})
	view.GoToChange(0)
	screen := ebiten.NewImage(1220, 220)
	assert.NotPanics(t, func() { view.Render(screen) })
}
