package panel

import (
	stdimage "image"
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// drag moves the panel by an offset as the user does, and ends the drag.
func drag(panel *Panel, by stdimage.Point) {
	rect := panel.frame.GetContainer().GetWidget().Rect
	panel.frame.SetLocation(rect.Add(by))
	panel.frame.MoveEvent.Fire(&widget.WindowChangedEventArgs{Window: panel.frame, Rect: rect.Add(by)})
	event.ExecuteDeferred()
}

func TestStateFollowsTheUser(t *testing.T) {
	window, kit := testWindow(t)
	kit.Scale = 2
	dock := NewDock(kit, window, window.Bounds)
	panel := New(kit, window, Options{Title: "Totals", Width: 100})
	panel.SetDock(dock)
	var told []State
	panel.OnChange = func(state State) { told = append(told, state) }
	panel.Show()
	panel.Place(stdimage.Pt(100, 60))
	assert.Equal(t, State{}, panel.State(), "the app's place is its default, not the user's")
	assert.Empty(t, told)

	drag(panel, stdimage.Pt(0, 0))
	assert.Empty(t, told, "a drag that ends where it began moves nothing")

	drag(panel, stdimage.Pt(40, 20))
	require.Len(t, told, 1)
	assert.Equal(t, State{Moved: true, X: 70, Y: 40}, told[0], "in window units: the screen's halved at scale 2")

	panel.Place(stdimage.Pt(0, 0))
	assert.Equal(t, stdimage.Pt(140, 80), panel.Rect().Min, "the user's place goes before the app's")

	panel.SetPutAway(true)
	require.Len(t, told, 2)
	assert.Equal(t, State{PutAway: true, Moved: true, X: 70, Y: 40}, told[1])
	panel.SetPutAway(false)
	assert.False(t, told[2].PutAway)
}

func TestRestore(t *testing.T) {
	window, kit := testWindow(t)
	kit.Scale = 2
	dock := NewDock(kit, window, window.Bounds)
	panel := New(kit, window, Options{Title: "Totals", Width: 100})
	panel.SetDock(dock)
	told := 0
	panel.OnChange = func(State) { told++ }
	panel.Restore(State{PutAway: true, Moved: true, X: 70, Y: 40})
	panel.Show()
	assert.Zero(t, told, "restoring tells nothing")
	assert.True(t, panel.PutAway())
	assert.False(t, panel.Shown(), "put away, as it was left")
	assert.Len(t, dock.Chips(), 1)
	panel.Place(stdimage.Pt(0, 0))
	panel.SetPutAway(false)
	assert.Equal(t, stdimage.Pt(140, 80), panel.Rect().Min, "where it was dragged, scaled")

	far := New(kit, window, Options{Title: "Far", Width: 100})
	far.Restore(State{Moved: true, X: 5000, Y: 5000})
	far.Show()
	rect := far.Rect()
	assert.Equal(t, 800, rect.Max.X, "a place kept from a larger window is kept inside this one")
	assert.Equal(t, 500, rect.Max.Y)

	undocked := New(kit, window, Options{Title: "Loose", Width: 100})
	undocked.Restore(State{PutAway: true})
	undocked.Show()
	assert.True(t, undocked.Shown(), "put away with no dock to be in, it shows")
}

func TestAShrinkIsNotADrag(t *testing.T) {
	window, kit := testWindow(t)
	panel := New(kit, window, Options{Title: "Totals", Width: 100})
	told := 0
	panel.OnChange = func(State) { told++ }
	panel.Show()
	panel.Place(stdimage.Pt(600, 300))
	window.Layout(400, 200)
	require.NoError(t, window.Update())
	drag(panel, stdimage.Pt(0, 0))
	assert.Zero(t, told, "moved in by the window, then a click on the title: no drag")
	assert.False(t, panel.State().Moved)
}
