package panel

import (
	stdimage "image"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
)

// resizable is a resizable panel shown at 100,100, 200 wide, with lines in
// its body.
func resizable(t *testing.T, lines int) (*pixframe.Window, *Panel) {
	t.Helper()
	window, kit := testWindow(t)
	panel := New(kit, window, Options{Title: "Totals", Width: 200, Resizable: true})
	for range lines {
		panel.Content().AddChild(widget.NewText(widget.TextOpts.Text("a line", kit.TextFace(), kit.Theme.Text)))
	}
	panel.Show()
	panel.Fit()
	panel.Place(stdimage.Pt(100, 100))
	return window, panel
}

// render lays the window out, as a frame drawn does.
func render(window *pixframe.Window) {
	window.Draw(ebiten.NewImage(800, 500))
}

func TestEdgesAndCursors(t *testing.T) {
	window, panel := resizable(t, 2)
	rect := panel.Rect()
	middle := (rect.Min.Y + rect.Max.Y) / 2
	tests := []struct {
		name  string
		point stdimage.Point
		want  pixframe.Cursor
	}{
		{"left side", stdimage.Pt(rect.Min.X+1, middle), pixframe.CursorResize},
		{"right side", stdimage.Pt(rect.Max.X-2, middle), pixframe.CursorResize},
		{"bottom", stdimage.Pt(rect.Min.X+50, rect.Max.Y-2), pixframe.CursorResizeVertical},
		{"bottom-left corner", stdimage.Pt(rect.Min.X+1, rect.Max.Y-2), pixframe.CursorResizeCornerLeft},
		{"bottom-right corner", stdimage.Pt(rect.Max.X-2, rect.Max.Y-2), pixframe.CursorResizeCornerRight},
		{"the body", stdimage.Pt(rect.Min.X+50, middle), pixframe.CursorDefault},
		{"the title bar's side moves it", stdimage.Pt(rect.Min.X+1, rect.Min.Y+2), pixframe.CursorDefault},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, window.CursorAt(test.point), "the window asks the panel")
		})
	}

	fixed, kit := testWindow(t)
	plain := New(kit, fixed, Options{Title: "Fixed", Width: 200})
	plain.Show()
	plain.Place(stdimage.Pt(100, 100))
	at := plain.Rect()
	assert.Equal(t, pixframe.CursorDefault, plain.CursorAt(stdimage.Pt(at.Max.X-1, at.Max.Y-1)), "a panel not resizable has no edges to drag")
}

func TestDragTheEdges(t *testing.T) {
	_, panel := resizable(t, 2)
	var told []State
	panel.OnChange = func(state State) { told = append(told, state) }
	start := panel.Rect()
	corner := stdimage.Pt(start.Max.X-2, start.Max.Y-2)

	panel.Pointer(corner, false, false)
	assert.True(t, panel.Lit(), "the edge lights under the mouse")
	panel.Pointer(corner, true, true)
	panel.Pointer(corner.Add(stdimage.Pt(60, 40)), false, true)
	assert.Equal(t, start.Max.Add(stdimage.Pt(60, 40)), panel.Rect().Max, "the corner follows the mouse")
	assert.Equal(t, start.Min, panel.Rect().Min)
	assert.Empty(t, told, "told when the drag ends, not as it goes")
	panel.Pointer(corner.Add(stdimage.Pt(60, 40)), false, false)
	require.Len(t, told, 1)
	assert.Equal(t, State{Sized: true, Width: start.Dx() + 60, Height: start.Dy() + 40}, told[0])
	assert.Equal(t, start.Dx()+60, panel.Width())

	panel.Pointer(stdimage.Pt(10, 10), false, false)
	assert.False(t, panel.Lit(), "off the edge, it goes out")

	size := panel.Rect().Size()
	panel.Fit()
	assert.Equal(t, size, panel.Rect().Size(), "sized by the user, Fit keeps their size")

	left := stdimage.Pt(panel.Rect().Min.X+1, panel.Rect().Max.Y-30)
	panel.Pointer(left, true, true)
	panel.Pointer(left.Add(stdimage.Pt(1000, 0)), false, true)
	assert.Equal(t, leastWidth, panel.Rect().Dx(), "no narrower than the least")
	panel.Pointer(left.Add(stdimage.Pt(1000, 0)), false, false)
	assert.True(t, panel.State().Moved, "its left side dragged, the panel moved")
}

func TestSmallerThanItsBody(t *testing.T) {
	window, panel := resizable(t, 20)
	render(window)
	tall := panel.Rect()
	bottom := stdimage.Pt(tall.Min.X+50, tall.Max.Y-2)
	panel.Pointer(bottom, true, true)
	panel.Pointer(bottom.Sub(stdimage.Pt(0, tall.Dy())), false, true)
	panel.Pointer(bottom.Sub(stdimage.Pt(0, tall.Dy())), false, false)
	assert.Less(t, panel.Rect().Dy(), tall.Dy()/2)
	assert.Greater(t, panel.Rect().Dy(), panel.titleHeight(), "never smaller than its title and a line")

	render(window)
	require.NoError(t, window.Update())
	render(window)
	assert.True(t, panel.sliderShown, "a scrollbar while there is more than fits")
	panel.Wheel(-3)
	assert.Positive(t, panel.scroll.ScrollTop, "the wheel scrolls it")
	panel.Wheel(1000)
	assert.Zero(t, panel.scroll.ScrollTop, "no further than the top")

	grow := stdimage.Pt(panel.Rect().Min.X+50, panel.Rect().Max.Y-2)
	panel.Pointer(grow, true, true)
	panel.Pointer(grow.Add(stdimage.Pt(0, 1000)), false, true)
	panel.Pointer(grow.Add(stdimage.Pt(0, 1000)), false, false)
	assert.Equal(t, 500, panel.Rect().Max.Y, "no larger than the window")
	render(window)
	require.NoError(t, window.Update())
	assert.False(t, panel.sliderShown, "it all fits: no scrollbar")
}

func TestSizeRestored(t *testing.T) {
	window, kit := testWindow(t)
	kit.Scale = 2
	panel := New(kit, window, Options{Title: "Totals", Width: 100, Resizable: true})
	panel.Restore(State{Moved: true, X: 50, Y: 40, Sized: true, Width: 150, Height: 90})
	panel.Show()
	panel.Fit()
	assert.Equal(t, stdimage.Rect(100, 80, 400, 260), panel.Rect(), "place and size in window units, scaled")
	assert.Equal(t, State{Moved: true, X: 50, Y: 40, Sized: true, Width: 150, Height: 90}, panel.State())

	fixed := New(kit, window, Options{Title: "Fixed", Width: 100})
	fixed.Restore(State{Sized: true, Width: 150, Height: 90})
	assert.False(t, fixed.State().Sized, "a size kept is no use to a panel that isn't resizable")
}
