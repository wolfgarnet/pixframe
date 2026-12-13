package dropdown

import (
	stdimage "image"
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe"
	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

var sides = []widgets.Choice{{Label: "Any", Value: "any"}, {Label: "Left", Value: "left"}, {Label: "Right", Value: "right"}, {Label: "Top", Value: "top"}, {Label: "Bottom", Value: "bottom"}}

// testDropdown is a dropdown on sides showing "any", its button at the top
// left of a window 400 by 600, and what it picked.
func testDropdown(t *testing.T) (*Popup, *Dropdown, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	popup := New(widgets.Kit{Theme: &theme, Scale: 1}, &face)
	popup.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 400, 600) }
	picked := &[]string{}
	dropdown := popup.Dropdown("Side", sides, "any", func(value string) { *picked = append(*picked, value) })
	dropdown.Button().GetWidget().Rect = stdimage.Rect(10, 10, 110, 30)
	return popup, dropdown, picked
}

// rowPoint is the middle of a row of the open list.
func rowPoint(popup *Popup, row int) stdimage.Point {
	box := popup.box()
	return stdimage.Pt(box.Min.X+5, box.Min.Y+int((float64(row-popup.top)+0.5)*popup.rowHeight()))
}

func TestDropdownByKeys(t *testing.T) {
	popup, dropdown, picked := testDropdown(t)
	assert.Equal(t, "Side: Any ▼", dropdown.text())

	dropdown.Button().Click()
	event.ExecuteDeferred()
	require.True(t, popup.IsOpen(), "a click opens the list")
	assert.Equal(t, 0, popup.picked, "on the choice shown")

	none := coreframe.Modifiers{}
	popup.Key(ebiten.KeyArrowDown, none)
	popup.Key(ebiten.KeyArrowDown, none)
	popup.Key(ebiten.KeyEnter, none)
	assert.False(t, popup.IsOpen())
	assert.Equal(t, "right", dropdown.Value())
	assert.Equal(t, "Side: Right ▼", dropdown.text())
	assert.Equal(t, []string{"right"}, *picked)

	dropdown.Open()
	assert.Equal(t, 2, popup.picked, "opens on the choice shown")
	popup.Key(ebiten.KeyEnd, none)
	popup.Key(ebiten.KeyEscape, none)
	assert.False(t, popup.IsOpen())
	assert.Equal(t, "right", dropdown.Value(), "Escape picks nothing")

	dropdown.Open()
	popup.Key(ebiten.KeyEnter, none)
	assert.Equal(t, []string{"right"}, *picked, "the choice shown again changes nothing")
}

func TestDropdownTyping(t *testing.T) {
	popup, dropdown, _ := testDropdown(t)
	dropdown.Open()
	popup.Typed('t')
	assert.Equal(t, 3, popup.picked, "Top")
	popup.Typed('B')
	assert.Equal(t, 4, popup.picked, "Bottom, by either case")
	popup.Typed('a')
	assert.Equal(t, 0, popup.picked, "wrapping round to Any")
	popup.Typed('z')
	assert.Equal(t, 0, popup.picked, "no choice starts with z")
}

func TestDropdownByMouse(t *testing.T) {
	popup, dropdown, picked := testDropdown(t)
	dropdown.Open()
	none := coreframe.Modifiers{}
	box := popup.box()
	assert.Equal(t, 30, box.Min.Y, "beneath the button")
	assert.Equal(t, 10, box.Min.X)

	popup.Pointer(rowPoint(popup, 3), false, false, none)
	assert.Equal(t, 3, popup.picked, "hovering picks")
	assert.Equal(t, coreframe.CursorPointer, popup.CursorAt(rowPoint(popup, 3)))
	popup.Pointer(rowPoint(popup, 3), true, false, none)
	popup.Pointer(rowPoint(popup, 1), false, true, none)
	assert.True(t, popup.IsOpen(), "released on another row: nothing chosen")

	popup.Pointer(rowPoint(popup, 4), true, false, none)
	popup.Pointer(rowPoint(popup, 4), false, true, none)
	assert.False(t, popup.IsOpen())
	assert.Equal(t, []string{"bottom"}, *picked)

	dropdown.Open()
	popup.Pointer(stdimage.Pt(390, 590), true, false, none)
	assert.False(t, popup.IsOpen(), "a press outside closes it")
	assert.Equal(t, []string{"bottom"}, *picked)
}

func TestDropdownPlace(t *testing.T) {
	popup, dropdown, _ := testDropdown(t)
	dropdown.Button().GetWidget().Rect = stdimage.Rect(10, 560, 110, 580)
	dropdown.Open()
	box, rows := popup.place()
	assert.Equal(t, 560, box.Max.Y, "above the button: more fits there")
	assert.Equal(t, len(sides), rows)

	popup.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 400, 80) }
	dropdown.Button().GetWidget().Rect = stdimage.Rect(10, 10, 110, 30)
	dropdown.Open()
	_, rows = popup.place()
	assert.Less(t, rows, len(sides), "a window too short shows part of the list")
	popup.Key(ebiten.KeyEnd, coreframe.Modifiers{})
	assert.Equal(t, len(sides)-rows, popup.top, "scrolled to keep the choice picked shown")
}

func TestDropdownChoicesChange(t *testing.T) {
	popup, dropdown, picked := testDropdown(t)
	dropdown.Show("left")
	assert.Equal(t, "left", dropdown.Value())
	assert.Empty(t, *picked, "shown is not picked")
	dropdown.Show("nowhere")
	assert.Equal(t, "left", dropdown.Value(), "a value no choice has is ignored")

	dropdown.Open()
	dropdown.SetChoices(sides[:2])
	assert.False(t, popup.IsOpen(), "new choices close the list")
	dropdown.SetChoices(nil)
	dropdown.Open()
	assert.False(t, popup.IsOpen(), "no choices, no list")

	missing, err := fonts.Missing("Side: Any ▼√")
	require.NoError(t, err)
	assert.Empty(t, missing)
}
