package columns

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

var (
	none = pixframe.Modifiers{}
	alt  = pixframe.Modifiers{Alt: true}
)

func testDialog(t *testing.T) *Dialog {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	dialog := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face})
	dialog.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 1000, 800) }
	return dialog
}

// request is four columns, Team hidden, with a default of all four shown.
func request() Request {
	return Request{
		Entries: []Entry{{"Name", true}, {"Team", false}, {"Hours", true}, {"Started", true}},
		Default: []Entry{{"Name", true}, {"Team", true}, {"Hours", true}, {"Started", true}},
	}
}

// rowPoint is a point on a row's name, or with box on its box.
func rowPoint(dialog *Dialog, row int, box bool) stdimage.Point {
	layout := dialog.layOut()
	y := layout.list.Min.Y + int((float64(row-dialog.top)+0.5)*dialog.lineHeight())
	x := int(layout.nameLeft) + 10
	if box {
		x = layout.list.Min.X + int(dialog.inset()) + 2
	}
	return stdimage.Pt(x, y)
}

// The keys move the cursor, show and hide with space, move with Alt and the arrows, and Enter gives the
// columns in their new order; Escape gives nothing.
func TestKeys(t *testing.T) {
	dialog := testDialog(t)
	var chosen []Entry
	dialog.Open(request(), func(entries []Entry) { chosen = entries })
	dialog.Key(ebiten.KeyArrowDown, none)
	dialog.Key(ebiten.KeySpace, none)
	dialog.Key(ebiten.KeyArrowDown, alt)
	dialog.Key(ebiten.KeyArrowDown, alt)
	assert.Equal(t, 3, dialog.Cursor(), "the cursor moves with the column")
	dialog.Key(ebiten.KeyHome, alt)
	assert.Equal(t, 0, dialog.Cursor())
	dialog.Key(ebiten.KeyEnter, none)
	assert.False(t, dialog.IsOpen())
	assert.Equal(t, []Entry{{"Team", true}, {"Name", true}, {"Hours", true}, {"Started", true}}, chosen)

	chosen = nil
	dialog.Open(request(), func(entries []Entry) { chosen = entries })
	dialog.Key(ebiten.KeySpace, none)
	dialog.Key(ebiten.KeyEscape, none)
	assert.False(t, dialog.IsOpen())
	assert.Nil(t, chosen, "cancelled")
}

// The last column shown can't be hidden.
func TestLastColumnStays(t *testing.T) {
	dialog := testDialog(t)
	dialog.Open(Request{Entries: []Entry{{"Name", true}, {"Team", false}}}, func([]Entry) {})
	dialog.Toggle(0)
	assert.True(t, dialog.Entries()[0].Shown)
	assert.Equal(t, "At least one column shows", dialog.Problem())
	dialog.Toggle(1)
	assert.Empty(t, dialog.Problem())
}

// A click on a box shows or hides its column; a press on a name dragged over other rows moves it there;
// Reset goes back to the default, and the buttons apply or cancel.
func TestPointer(t *testing.T) {
	dialog := testDialog(t)
	var chosen []Entry
	dialog.Open(request(), func(entries []Entry) { chosen = entries })
	dialog.Pointer(rowPoint(dialog, 1, true), true, false)
	assert.True(t, dialog.Entries()[1].Shown)

	dialog.Pointer(rowPoint(dialog, 3, false), true, false)
	dialog.Pointer(rowPoint(dialog, 2, false), false, false)
	dialog.Pointer(rowPoint(dialog, 0, false), false, true)
	assert.Equal(t, []Entry{{"Started", true}, {"Name", true}, {"Team", true}, {"Hours", true}}, dialog.Entries())
	assert.Equal(t, 0, dialog.Cursor())

	assert.True(t, dialog.CanReset())
	dialog.Pointer(dialog.layOut().reset.Min.Add(stdimage.Pt(2, 2)), true, false)
	assert.Equal(t, request().Default, dialog.Entries())

	dialog.Pointer(dialog.layOut().apply.Min.Add(stdimage.Pt(2, 2)), true, false)
	assert.False(t, dialog.IsOpen())
	assert.Equal(t, request().Default, chosen)
}

// Without a default there is no Reset, and a click where it would be does nothing.
func TestNoReset(t *testing.T) {
	dialog := testDialog(t)
	given := request()
	given.Default = nil
	dialog.Open(given, func([]Entry) {})
	assert.False(t, dialog.CanReset())
	dialog.Toggle(1)
	dialog.Pointer(dialog.layOut().reset.Min.Add(stdimage.Pt(2, 2)), true, false)
	assert.True(t, dialog.Entries()[1].Shown)
}

// A letter puts the cursor on the next column starting with it.
func TestTyped(t *testing.T) {
	dialog := testDialog(t)
	dialog.Open(request(), func([]Entry) {})
	dialog.Typed('s')
	assert.Equal(t, 3, dialog.Cursor())
	dialog.Typed('N')
	assert.Equal(t, 0, dialog.Cursor())
}

// More columns than fit scroll, and the cursor stays in view.
func TestScrolls(t *testing.T) {
	dialog := testDialog(t)
	dialog.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 600, 300) }
	var entries []Entry
	for _, name := range "abcdefghijklmnopqrstuvwxyz" {
		entries = append(entries, Entry{Name: string(name), Shown: true})
	}
	dialog.Open(Request{Entries: entries}, func([]Entry) {})
	rows := dialog.layOut().rows
	require.Less(t, rows, len(entries))
	dialog.Key(ebiten.KeyEnd, none)
	assert.Equal(t, len(entries)-1, dialog.Cursor())
	assert.Equal(t, len(entries)-rows, dialog.top)
}
