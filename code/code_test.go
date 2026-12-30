package code

import (
	stdimage "image"
	"image/color"
	"math"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/widgets"
)

type recorder struct{ text string }

func (clipboard *recorder) Write(value string) error { clipboard.text = value; return nil }
func (clipboard *recorder) Read() (string, error)    { return clipboard.text, nil }

func shown(t *testing.T, source string) (*View, *recorder) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	clipboard := &recorder{}
	view := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face, Mono: &face, Clipboard: clipboard})
	view.SetLocation(stdimage.Rect(10, 10, 410, 210))
	view.SetText("main.go", source)
	return view, clipboard
}

func numbered(count int) string { return strings.TrimSuffix(strings.Repeat("\tx := 1\n", count), "\n") }

// at is a point on a line, counted from the first on show.
func at(view *View, line int) stdimage.Point {
	return stdimage.Pt(200, 10+int((float64(line)+0.5)*view.lineHeight()))
}

func TestPickingLines(t *testing.T) {
	view, clipboard := shown(t, "one\ntwo\r\nthree\nfour\n")
	assert.Equal(t, 4, view.Lines())
	_, _, ok := view.Picked()
	assert.False(t, ok)
	var told [][2]int
	view.OnPick = func(first int, last int) { told = append(told, [2]int{first, last}) }

	view.pointer(at(view, 2), true, true, false)
	view.pointer(at(view, 1), false, true, false)
	view.pointer(at(view, 1), false, false, false)
	assert.Equal(t, "two\nthree", view.PickedText())
	assert.Equal(t, [][2]int{{1, 2}}, told, "told once, when let go")
	view.Press(at(view, 3), true)
	first, last, _ := view.Picked()
	assert.Equal(t, [2]int{2, 3}, [2]int{first, last}, "shift goes on from where it began")

	assert.True(t, view.Key(ebiten.KeyC, false, true))
	assert.Equal(t, "three\nfour", clipboard.text)
	assert.False(t, view.Key(ebiten.KeyC, false, false))
	view.Pick(-3, 99)
	assert.Equal(t, "one\ntwo\nthree\nfour", view.PickedText())
	view.pointer(stdimage.Pt(0, 0), true, true, false)
	assert.False(t, view.HasKeys(), "a press elsewhere takes the keys away")
}

func TestARightPress(t *testing.T) {
	view, _ := shown(t, "one\ntwo\nthree")
	asked := -1
	view.OnMenu = func(line int, _ stdimage.Point) { asked = line }
	view.Pick(0, 1)
	view.Menu(at(view, 1))
	assert.Equal(t, 1, asked)
	assert.Equal(t, "one\ntwo", view.PickedText(), "among those picked: they stay")
	view.Menu(at(view, 2))
	assert.Equal(t, "three", view.PickedText())
	view.Menu(at(view, 7))
	assert.Equal(t, 2, asked, "past the last line there is nothing")
}

func TestScrollingStaysInTheText(t *testing.T) {
	view, _ := shown(t, numbered(300))
	view.Scroll(9999, 9999)
	assert.EqualValues(t, 300-view.shownRows(), view.top)
	assert.Zero(t, view.left, "nothing is wider than the view")
	view.Scroll(-9999, 0)
	assert.Zero(t, view.top)
	view.Reveal(150)
	assert.Greater(t, 150.0, view.top)
	assert.Less(t, 150.0, view.top+float64(view.shownRows()))
	for range 5 {
		view.Key(ebiten.KeyPageDown, false, false)
	}
	_, line, _ := view.Picked()
	assert.GreaterOrEqual(t, float64(line), view.top)
	assert.Less(t, float64(line), view.top+float64(view.shownRows()))
}

func TestFinding(t *testing.T) {
	view, _ := shown(t, "Alpha\n\talpha beta\nİalpha\n"+numbered(100)+"\nALPHA")
	assert.Equal(t, 4, view.Find("alpha"))
	assert.Equal(t, Match{Line: 1, Start: 1, End: 6}, view.Matches()[1])
	assert.Equal(t, 1, view.Next(1))
	assert.Equal(t, 4, view.Next(-1), "round the end")
	assert.Greater(t, view.top, 50.0)
	assert.Zero(t, view.Find("nowhere"))
	assert.Zero(t, view.Next(1))
	view.Find("beta")
	view.SetText("b.go", "beta beta")
	assert.Len(t, view.Matches(), 2, "looked for in the next file too")
}

func TestTabsAndLettersThatCantBeDrawn(t *testing.T) {
	value, width := expand("\ta\tb\x01", 0, 4)
	assert.Equal(t, "    a   b.", value)
	assert.Equal(t, 10, width)
	value, _ = expand("\tb", 5, 4)
	assert.Equal(t, "   b", value, "to the next stop from where it begins")
	view, _ := shown(t, "a\tø\tb")
	assert.Equal(t, 8, view.column(0, 5))
}

func TestDrawing(t *testing.T) {
	screen := ebiten.NewImage(420, 220)
	for _, source := range []string{"", "package main\n\n/* a\nb */\nfunc main() {\n\tprintln(\"x\")\n}\n", numbered(400), strings.Repeat("long ", 400)} {
		view, _ := shown(t, source)
		view.Find("x")
		view.Next(1)
		view.Pick(0, 3)
		assert.NotPanics(t, func() { view.Render(screen) })
	}
}

func TestColoursRead(t *testing.T) {
	light, dark := look.Light, look.Dark
	for name, theme := range map[string]*look.Theme{"light": &light, "dark": &dark} {
		colours := Colours(theme)
		assert.Equal(t, theme.Text, colours(syntax.Operator, syntax.Plain), name)
		assert.Equal(t, colours(syntax.Builtin, syntax.Builtin), colours(syntax.Type, syntax.Builtin), name)
		for kind := syntax.Keyword; kind <= syntax.Function; kind++ {
			assert.GreaterOrEqual(t, contrast(colours(kind, kind), theme.Background), 4.5, "%s: %d", name, kind)
		}
	}
}

func contrast(first color.Color, second color.Color) float64 {
	one, other := luminance(first), luminance(second)
	return (max(one, other) + 0.05) / (min(one, other) + 0.05)
}

func luminance(colour color.Color) float64 {
	red, green, blue, _ := colour.RGBA()
	linear := func(value uint32) float64 {
		part := float64(value) / 0xffff
		if part <= 0.04045 {
			return part / 12.92
		}
		return math.Pow((part+0.055)/1.055, 2.4)
	}
	return 0.2126*linear(red) + 0.7152*linear(green) + 0.0722*linear(blue)
}
