package panel

import (
	stdimage "image"
	"testing"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// testWindow is a window 800 by 500 with a UI, and a kit to make panels
// with.
func testWindow(t *testing.T) (*pixframe.Window, widgets.Kit) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	window := &pixframe.Window{Theme: &theme, Face: &face, Scale: 1}
	window.UI = &ebitenui.UI{Container: widget.NewContainer()}
	window.Layout(800, 500)
	return window, widgets.Kit{Theme: &theme, Scale: 1, Text: &face}
}

func TestShowAndHide(t *testing.T) {
	window, kit := testWindow(t)
	panel := New(kit, window, Options{Title: "Totals", Width: 200})
	assert.False(t, panel.Shown(), "hidden until shown")
	assert.True(t, panel.Rect().Empty())

	panel.Show()
	assert.True(t, panel.Shown())
	assert.True(t, window.UI.IsWindowOpen(panel.frame))
	panel.Place(stdimage.Pt(100, 50))
	assert.True(t, panel.Placed())
	inside := panel.Rect().Min.Add(stdimage.Pt(2, 2))
	assert.True(t, window.Covered(inside), "the window knows the panel is there")
	assert.False(t, window.Covered(stdimage.Pt(10, 10)))
	assert.Equal(t, pixframe.CursorDefault, window.CursorAt(inside))

	panel.Hide()
	assert.False(t, panel.Shown())
	assert.False(t, window.UI.IsWindowOpen(panel.frame))
	assert.False(t, window.Covered(inside), "a panel gone covers nothing")
	panel.Show()
	assert.Equal(t, stdimage.Pt(100, 50), panel.Rect().Min, "back where it was")
}

func TestShownBeforeTheUI(t *testing.T) {
	window, kit := testWindow(t)
	ui := window.UI
	window.UI = nil
	panel := New(kit, window, Options{Title: "Early", Width: 100})
	panel.Show()
	assert.False(t, panel.Shown(), "no UI to go up in yet")
	window.UI = ui
	require.NoError(t, window.Update())
	assert.True(t, panel.Shown(), "up once the UI is there")
}

func TestFitAndKeepInside(t *testing.T) {
	window, kit := testWindow(t)
	panel := New(kit, window, Options{Title: "Totals", Width: 200})
	panel.Show()
	before := panel.Rect().Dy()
	for range 3 {
		panel.Content().AddChild(widget.NewText(widget.TextOpts.Text("a line", kit.TextFace(), kit.Theme.Text)))
	}
	panel.Fit()
	assert.Equal(t, 200, panel.Rect().Dx(), "the width is fixed")
	assert.Greater(t, panel.Rect().Dy(), before, "the height follows the body")
	assert.Less(t, panel.TextWidth(), 200)

	panel.Place(stdimage.Pt(790, 490))
	rect := panel.Rect()
	assert.Equal(t, 800, rect.Max.X, "kept inside the window")
	assert.Equal(t, 500, rect.Max.Y)

	window.Layout(400, 300)
	require.NoError(t, window.Update())
	rect = panel.Rect()
	assert.Equal(t, 400, rect.Max.X, "the window shrank: the panel moved in with it")
	assert.Equal(t, 300, rect.Max.Y)

	window.Layout(100, 50)
	require.NoError(t, window.Update())
	assert.Equal(t, stdimage.Pt(0, 0), panel.Rect().Min, "too small for it: its title bar at the corner")

	panel.SetTitle("Sums")
	assert.Equal(t, "Sums", panel.Title())
	assert.Equal(t, "Sums", panel.heading.Label)
}

// TestAPanelFollowsTheScale: at twice the scale a panel keeps its place in
// points, twice as far from the corner in pixels, twice as wide, its
// title bar as tall as its face.
func TestAPanelFollowsTheScale(t *testing.T) {
	window, kit := testWindow(t)
	window.Layout(1600, 1000)
	kit.Text = nil
	kit.Scaling = widgets.NewScaling(1, func(scale float64) (text.Face, text.Face) {
		plain, err := fonts.Face(0, 12*scale)
		require.NoError(t, err)
		return plain, nil
	})
	panel := New(kit, window, Options{Title: "Totals", Width: 200})
	panel.Show()
	panel.Content().AddChild(widget.NewText(widget.TextOpts.Text("a line", kit.TextFace(), kit.Theme.Text)))
	panel.Fit()
	panel.Place(stdimage.Pt(100, 50))
	before := panel.Rect()
	title := panel.titleHeight()

	kit.Scaling.Set(2)
	after := panel.Rect()
	assert.Equal(t, stdimage.Pt(200, 100), after.Min, "where it was, in points")
	assert.Equal(t, 400, after.Dx(), "its width in points")
	assert.InDelta(t, 2, float64(after.Dy())/float64(before.Dy()), 0.3, "its body and title, taller")
	assert.InDelta(t, 2*title, panel.titleHeight(), 2)
	panel.moved, panel.at = true, after.Min
	assert.Equal(t, State{Moved: true, X: 100, Y: 50}, panel.State(), "the state it is kept in stays in points")
}
