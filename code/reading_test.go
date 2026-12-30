package code

import (
	"encoding/json"
	stdimage "image"
	"image/color"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/widgets"
)

// on is a point at a row and a column, a part of one counting from its left.
func on(view *View, row int, column float64) stdimage.Point {
	return stdimage.Pt(int(view.panes()[0].left+(column-view.left)*view.letter()+0.5), at(view, row).Y)
}

func TestSelectingByLetter(t *testing.T) {
	tests := []struct {
		name     string
		from, to [2]float64
		want     string
	}{
		{"within a line", [2]float64{0, 0}, [2]float64{0, 3}, "one"},
		{"backwards", [2]float64{0, 7}, [2]float64{0, 4}, "two"},
		{"over lines", [2]float64{0, 4}, [2]float64{2, 2}, "two\n\ttab\nøl"},
		{"over lines, backwards", [2]float64{2, 2}, [2]float64{0, 4}, "two\n\ttab\nøl"},
		{"the near half of a tab", [2]float64{1, 1.5}, [2]float64{1, 5}, "\tt"},
		{"the far half of a tab", [2]float64{1, 2.5}, [2]float64{1, 5}, "t"},
		{"past a line's end", [2]float64{0, 4}, [2]float64{0, 20}, "two"},
		{"past the last line", [2]float64{2, 0}, [2]float64{6, 0}, "øl æble"},
		{"nothing moved: the line", [2]float64{0, 4}, [2]float64{0, 4}, "one two"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view, _ := shown(t, "one two\n\ttab\nøl æble\n")
			view.Selecting = ByText
			view.pointer(on(view, int(test.from[0]), test.from[1]), true, true, false)
			view.pointer(on(view, int(test.to[0]), test.to[1]), false, true, false)
			view.pointer(on(view, int(test.to[0]), test.to[1]), false, false, false)
			assert.Equal(t, test.want, view.PickedText())
		})
	}
}

func TestSelectedLetters(t *testing.T) {
	view, clipboard := shown(t, "one two\n\ttab\nthree\n")
	view.Selecting = ByText
	var picked [][2]int
	view.OnPick = func(first int, last int) { picked = append(picked, [2]int{first, last}) }
	view.pointer(on(view, 0, 4), true, true, false)
	view.pointer(on(view, 1, 5), false, true, false)
	view.pointer(on(view, 1, 5), false, false, false)
	assert.Equal(t, [][2]int{{0, 1}}, picked, "the lines touched")
	selection, ok := view.Selection()
	assert.True(t, ok)
	assert.Equal(t, Selection{First: 0, Start: 4, Last: 1, End: 2}, selection)
	view.Key(ebiten.KeyC, false, true)
	assert.Equal(t, "two\n\tt", clipboard.text)

	view.pointer(on(view, 2, 1), true, true, true)
	assert.Equal(t, "one two\n\ttab\nthree", view.PickedText(), "shift picks whole lines from there")
	_, ok = view.Selection()
	assert.False(t, ok)
	view.pointer(on(view, 1, 1), false, true, true)
	assert.Equal(t, "one two\n\ttab", view.PickedText(), "and drags so")
	view.pointer(on(view, 1, 1), false, false, false)

	view.Press(stdimage.Pt(15, at(view, 0).Y), false)
	view.Drag(on(view, 1, 5))
	assert.Equal(t, "one two\n\ttab", view.PickedText(), "so does a drag from the numbers")

	view.SelectText(Selection{First: 0, Start: -3, Last: 99, End: 99})
	assert.Equal(t, "one two\n\ttab\nthree", view.PickedText())
	view.Key(ebiten.KeyUp, false, false)
	assert.Equal(t, "\ttab", view.PickedText(), "a key picks a line")
	view.SelectText(Selection{First: 0, Start: 1, Last: 0, End: 2})
	view.Unpick()
	assert.Empty(t, view.PickedText())
}

func TestLettersKeepToASide(t *testing.T) {
	view, _ := shown(t, "")
	view.Selecting = ByText
	view.SetDiff(fileOf("a.txt", " one", "-two", "+TWO", "-three", " four"), DiffOptions{})
	view.Press(on(view, 1, 1), false)
	view.Drag(on(view, 2, 2))
	assert.Equal(t, "wo", view.PickedText(), "over a line of the other side: to the end of the one before")
	view.Drag(on(view, 4, 2))
	assert.Equal(t, "wo\nthree\nfo", view.PickedText())
	view.Press(on(view, 4, 2), false)
	view.Drag(on(view, 1, 1))
	assert.Equal(t, "\nTWO\nfo", view.PickedText())

	view, _ = shown(t, strings.Repeat("long ", 60))
	view.Selecting = ByText
	view.Press(on(view, 0, 1), false)
	view.Drag(stdimage.Pt(600, at(view, 0).Y))
	assert.Equal(t, 2.0, view.left, "past the edge it scrolls across")
}

func TestNameAround(t *testing.T) {
	tests := []struct {
		text   string
		offset int
		want   string
	}{
		{"total := sum(æble_2)", 2, "total"},
		{"total := sum(æble_2)", 6, ":="},
		{"total := sum(æble_2)", 12, "("},
		{"total := sum(æble_2)", 14 + 1, "æble_2"},
		{"total := sum(æble_2)", 5, ""},
		{"total", 5, ""},
		{"", 0, ""},
	}
	for _, test := range tests {
		start, end, ok := nameAround(test.text, test.offset)
		assert.Equal(t, test.want != "", ok)
		assert.Equal(t, test.want, test.text[start:end])
	}
}

func TestNamesUnderTheMouse(t *testing.T) {
	view, _ := shown(t, "\tfirst.Second(third)\n")
	assert.False(t, view.Hover(on(view, 0, 11.5), true, false), "with nobody to tell")
	assert.True(t, view.isUnder)
	assert.Equal(t, Piece{Start: 7, End: 13}, view.under)
	view.Hover(on(view, 0, 1.5), false, false)
	assert.False(t, view.isUnder, "a tab is no name, over all its width")

	var asked, followed []string
	view.OnNavigate = func(name Name) { followed = append(followed, name.Text) }
	assert.True(t, view.Hover(on(view, 0, 11.5), true, false), "any name, with nobody to ask")
	assert.False(t, view.Hover(on(view, 0, 9.5), true, false), "but no operator")
	assert.False(t, view.Hover(on(view, 0, 11.5), false, false), "not without Control")

	view.OnHover = func(name Name) (int, int, bool) {
		asked = append(asked, name.Text)
		if name.Shift {
			return 0, 0, false
		}
		return 1, 13, name.Text != "third"
	}
	for _, column := range []float64{11.5, 12.5, 9.5, 5.5, 18.5, 19.5} {
		view.Hover(on(view, 0, column), true, false)
	}
	assert.Equal(t, []string{"Second", "third"}, asked, "once for all that leads there")
	assert.True(t, view.Hover(on(view, 0, 11.5), true, false))
	assert.False(t, view.Hover(on(view, 0, 11.5), true, true), "asked again with shift")

	assert.False(t, view.Follow(on(view, 0, 1.5), false))
	assert.True(t, view.Follow(on(view, 0, 18.5), false))
	_, marked := view.Marked()
	assert.False(t, marked, "it leads nowhere")
	view.OnNavigate = func(Name) {
		mark, ok := view.Marked()
		assert.True(t, ok, "marked before the app is told")
		assert.Equal(t, Piece{Start: 1, End: 13}, mark)
	}
	assert.True(t, view.Follow(on(view, 0, 11.5), false))
	assert.Equal(t, []string{"third"}, followed)
	view.Press(on(view, 0, 11.5), false)
	_, marked = view.Marked()
	assert.False(t, marked, "until a press")
	view.Hover(on(view, 0, 11.5), false, false)
	assert.False(t, view.isUnder, "no tint in a drag")
}

func TestMarkingAndPlaces(t *testing.T) {
	view, _ := shown(t, numbered(100)+strings.Repeat(" ", 200)+"far")
	var trail Trail[Place]
	_, ok := trail.Back(view.Place())
	assert.False(t, ok)
	view.Reveal(50)
	trail.Push(view.Place())
	view.Mark(Piece{Line: 99, Start: 208, End: 211})
	view.Mark(Piece{Line: 500})
	mark, ok := view.Marked()
	assert.True(t, ok)
	assert.Equal(t, 99, mark.Line, "one there isn't is left")
	assert.Greater(t, view.left, 100.0)
	left := view.top

	place, ok := trail.Back(view.Place())
	require.True(t, ok)
	assert.True(t, view.Restore(place))
	assert.Zero(t, view.left)
	assert.Equal(t, place.State, view.State())
	_, ok = view.Marked()
	assert.False(t, ok)
	back, forward := trail.Ways()
	assert.False(t, back)
	assert.True(t, forward)
	place, _ = trail.Forward(view.Place())
	assert.True(t, view.Restore(place))
	mark, _ = view.Marked()
	assert.Equal(t, 99, mark.Line)
	assert.GreaterOrEqual(t, view.top, left)

	view.SetText("other.go", "x")
	assert.False(t, view.Restore(place), "of another file")
	_, ok = view.Marked()
	assert.False(t, ok)
	trail.Back(view.Place())
	trail.Push(place)
	_, forward = trail.Ways()
	assert.False(t, forward, "a new jump drops the way forward")
	trail.Clear()
	back, _ = trail.Ways()
	assert.False(t, back)

	view.SetDiff(pattern("+..-"), DiffOptions{})
	view.GoToChange(1)
	place = view.Place()
	view.GoToChange(0)
	view.Restore(place)
	assert.Equal(t, 1, view.Change())
}

func TestMargin(t *testing.T) {
	view, _ := shown(t, numbered(4))
	plain := view.gutter()
	view.SetMargin(&Margin{Lines: []MarginLine{{Text: "anna, may", Key: "a"}, {Text: "anna, may", Key: "a"}, {}, {Text: "bo", Key: "b"}}})
	assert.InDelta(t, plain+11*view.letter(), view.gutter(), 0.01, "as wide as its longest")
	beside := func(row int) stdimage.Point { return stdimage.Pt(20, at(view, row).Y) }
	var hovered []string
	view.OnMarginHover = func(key string) { hovered = append(hovered, key) }
	assert.False(t, view.Hover(beside(0), false, false), "a press does nothing")
	clicked := -1
	view.OnMarginClick = func(key string, line int) { assert.Equal(t, "a", key); clicked = line }
	assert.True(t, view.Hover(beside(1), false, false))
	view.Hover(beside(2), false, false)
	view.Hover(beside(3), false, false)
	view.Hover(on(view, 3, 5), false, false)
	assert.Equal(t, []string{"a", "", "b", ""}, hovered)
	view.pointer(beside(1), true, true, false)
	assert.Equal(t, 1, clicked)
	_, _, ok := view.Picked()
	assert.False(t, ok, "it picks no line")
	view.pointer(beside(2), true, true, false)
	_, _, ok = view.Picked()
	assert.True(t, ok, "with nothing beside it, it does")

	view.SetMargin(&Margin{Width: 3})
	assert.InDelta(t, plain+5*view.letter(), view.gutter(), 0.01)
	view.SetText("b.go", "x")
	assert.InDelta(t, plain, view.gutter(), 0.01, "gone with its text")
}

func TestStylesAndZoom(t *testing.T) {
	plain, err := fonts.Face(0, 14)
	require.NoError(t, err)
	face, theme := text.Face(plain), look.Dark
	zoom := widgets.NewZoom(widgets.Kit{Theme: &theme, Scale: 1, Text: &face, Mono: &face})
	view := New(zoom.Kit())
	view.SetLocation(stdimage.Rect(0, 0, 400, 400))
	view.SetText("a.go", numbered(200))
	bold := view.styledFace(look.Bold)
	assert.NotEqual(t, view.face(), bold)
	assert.InDelta(t, view.letter(), text.Advance("x", bold), 0.01)

	view.Reveal(100)
	last := int(view.top) + view.shownRows() - 1
	view.Pick(last, last)
	letter := view.letter()
	zoom.Set(2)
	assert.InDelta(t, 2*letter, view.letter(), 0.1)
	assert.InDelta(t, 2*letter, text.Advance("x", view.styledFace(look.Bold)), 0.1)
	assert.Less(t, float64(last), view.top+float64(view.shownRows()), "the line picked stays in sight")
	view.Unpick()
	top := view.top
	zoom.Set(1)
	assert.Equal(t, top, view.top, "else the top stays")
}

func TestDrawingWhatIsRead(t *testing.T) {
	view, _ := shown(t, "")
	view.Selecting = ByText
	view.Style = func(kind syntax.Kind, _ syntax.Kind) look.Style {
		return map[syntax.Kind]look.Style{syntax.Keyword: look.Bold, syntax.Comment: look.Italic}[kind]
	}
	view.OnNavigate = func(Name) {}
	view.OnMarginClick = func(string, int) {}
	view.SetDiff(fileOf("a.go", " package a", "-var one = 1", "+var two = 1", " // done"), DiffOptions{})
	view.SetMargin(&Margin{Lines: []MarginLine{{Text: "a long text", Key: "a"}, {Key: "b", Dim: true}}, Width: 4})
	view.SelectText(Selection{First: 0, Start: 2, Last: 2, End: 3})
	view.Mark(Piece{Side: diff.Old, Line: 1})
	view.Hover(on(view, 2, 5), true, false)
	screen := ebiten.NewImage(420, 220)
	assert.NotPanics(t, func() { view.Render(screen) })
	view.Mark(Piece{Line: 1, Start: 4, End: 7})
	view.Hover(stdimage.Pt(20, at(view, 0).Y), true, false)
	view.SetLocation(stdimage.Rect(0, 0, 30, 220))
	assert.NotPanics(t, func() { view.Render(screen) }, "narrower than its gutter")
}

func TestNamesRead(t *testing.T) {
	light, dark := look.Light, look.Dark
	for name, theme := range map[string]*look.Theme{"light": &light, "dark": &dark} {
		palette, colours := PaletteOf(theme), Colours(theme)
		over := func(ground color.Color, through color.Color) color.Color {
			seen := color.NRGBAModel.Convert(through).(color.NRGBA)
			return mix(ground, color.NRGBA{R: seen.R, G: seen.G, B: seen.B, A: 0xff}, float64(seen.A)/255)
		}
		for kind := syntax.Plain; kind <= syntax.Function; kind++ {
			assert.GreaterOrEqual(t, contrast(colours(kind, kind), over(theme.Background, palette.Name)), 4.5, "%s name: %d", name, kind)
			assert.GreaterOrEqual(t, contrast(colours(kind, kind), over(theme.Background, palette.Mark)), 3.0, "%s mark: %d", name, kind)
		}
	}
}

func TestReadingOptions(t *testing.T) {
	path := t.TempDir() + "/a.txt"
	require.NoError(t, writeFile(path, "text"))
	made := func(more string) (*part, error) {
		written, _ := json.Marshal(path)
		got, err := partOf(t, `{"file": `+string(written)+more+`}`)
		if err != nil {
			return nil, err
		}
		return got.(*part), nil
	}
	got, err := made(`, "select": "text", "styles": {"keyword": "bold", "builtin": "italic"}`)
	require.NoError(t, err)
	assert.Equal(t, ByText, got.Selecting)
	assert.Equal(t, look.Bold, got.Style(syntax.Keyword, syntax.Keyword))
	assert.Equal(t, look.Italic, got.Style(syntax.Type, syntax.Builtin), "as its base")
	for _, wrong := range []string{`, "select": "words"`, `, "styles": {"verb": "bold"}`, `, "styles": {"keyword": "loud"}`} {
		_, err := made(wrong)
		assert.Error(t, err, wrong)
	}
}
