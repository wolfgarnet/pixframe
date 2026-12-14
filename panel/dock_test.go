package panel

import (
	stdimage "image"
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// awayButton is the title bar's "–", the last thing in it.
func awayButton(t *testing.T, panel *Panel) *widget.Button {
	t.Helper()
	children := panel.title.Children()
	button, ok := children[len(children)-1].(*widget.Button)
	require.True(t, ok, "the title bar ends in a button")
	return button
}

func TestPutAwayAndBack(t *testing.T) {
	window, kit := testWindow(t)
	area := stdimage.Rect(100, 50, 700, 450)
	dock := NewDock(kit, window, func() stdimage.Rectangle { return area })
	panel := New(kit, window, Options{Title: "Totals", Width: 200})
	panel.SetDock(dock)
	panel.Show()
	panel.Place(stdimage.Pt(300, 100))
	assert.True(t, dock.Rect().Empty(), "nothing put away, no dock")

	awayButton(t, panel).Click()
	event.ExecuteDeferred() // ebitenui fires a click's handlers later
	assert.True(t, panel.PutAway())
	assert.False(t, panel.Shown(), "put away, it leaves the screen")
	require.Len(t, dock.Chips(), 1, "its chip goes in the dock at once")
	assert.Equal(t, "▲ Totals", dock.Chips()[0].Text().Label)
	at := dock.Rect()
	assert.False(t, at.Empty())
	assert.Equal(t, 100+dockMargin, at.Min.X, "at the area's bottom-left, a margin in")
	assert.Equal(t, 450-dockMargin, at.Max.Y)
	assert.True(t, window.Covered(at.Min.Add(stdimage.Pt(1, 1))), "the dock covers what is under it")

	dock.Chips()[0].Click()
	event.ExecuteDeferred()
	assert.False(t, panel.PutAway())
	assert.True(t, panel.Shown())
	assert.Equal(t, stdimage.Pt(300, 100), panel.Rect().Min, "back where it was")
	assert.Empty(t, dock.Chips())
	assert.True(t, dock.Rect().Empty())
}

func TestChipsFollowWhatIsWanted(t *testing.T) {
	window, kit := testWindow(t)
	dock := NewDock(kit, window, window.Bounds)
	first := New(kit, window, Options{Title: "Totals", Width: 200})
	second := New(kit, window, Options{Title: "Check", Width: 200})
	first.SetDock(dock)
	second.SetDock(dock)
	state := "fine"
	second.SetChipLabel(func() string { return "Check · " + state })
	first.Show()
	second.Show()
	first.SetPutAway(true)
	second.SetPutAway(true)
	require.Len(t, dock.Chips(), 2)
	assert.Equal(t, "▲ Check · fine", dock.Chips()[1].Text().Label, "a chip says how things stand")

	state = "2 problems"
	require.NoError(t, window.Update())
	assert.Equal(t, "▲ Check · 2 problems", dock.Chips()[1].Text().Label, "and keeps saying it")

	first.Hide()
	require.Len(t, dock.Chips(), 1, "a panel not wanted has no chip either")
	assert.Equal(t, []*Panel{second}, dock.Docked())
	first.Show()
	assert.False(t, first.Shown(), "shown again, it is still put away")
	assert.Len(t, dock.Chips(), 2)
}

func TestNoDockNoPuttingAway(t *testing.T) {
	window, kit := testWindow(t)
	panel := New(kit, window, Options{Title: "Totals", Width: 200})
	assert.Len(t, panel.title.Children(), 1, "the title alone, no –")
	panel.Show()
	panel.SetPutAway(true)
	assert.False(t, panel.PutAway())
	assert.True(t, panel.Shown())
	assert.Equal(t, "Totals", panel.ChipLabel())
	panel.SetChipLabel(func() string { return "" })
	assert.Equal(t, "Totals", panel.ChipLabel(), "an empty label falls back to the title")
}
