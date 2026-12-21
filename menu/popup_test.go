package menu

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

// window is the area pop-ups are kept inside in the tests.
var window = stdimage.Rect(0, 0, 800, 600)

// testPopup is a pop-up, closed; items to open it with, View and Save,
// a separator, Sort with a submenu; and what ran.
func testPopup(t *testing.T) (*Popup, []Item, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	var ran []string
	run := func(name string) func() { return func() { ran = append(ran, name) } }
	items := []Item{
		Action(pixframe.Action{Name: "View", Key: "enter", Run: run("view")}),
		{Name: "Save", Run: run("save")},
		Separator,
		{Name: "Sort", Items: []Item{{Name: "By name", Run: run("name")}, {Name: "By size", Run: run("size")}}},
	}
	return NewPopup(widgets.Kit{Theme: &theme, Scale: 1, Text: &face}), items, &ran
}

func TestAPopupPlacedInsideTheWindow(t *testing.T) {
	tests := []struct {
		name  string
		point stdimage.Point
		check func(t *testing.T, box stdimage.Rectangle)
	}{
		{name: "below and right", point: stdimage.Pt(100, 100), check: func(t *testing.T, box stdimage.Rectangle) {
			assert.Equal(t, stdimage.Pt(100, 100), box.Min)
		}},
		{name: "left at the right edge", point: stdimage.Pt(790, 100), check: func(t *testing.T, box stdimage.Rectangle) {
			assert.Equal(t, 790, box.Max.X)
			assert.Equal(t, 100, box.Min.Y)
		}},
		{name: "above at the bottom", point: stdimage.Pt(100, 590), check: func(t *testing.T, box stdimage.Rectangle) {
			assert.Equal(t, 590, box.Max.Y)
			assert.Equal(t, 100, box.Min.X)
		}},
		{name: "in the corner", point: stdimage.Pt(799, 599), check: func(t *testing.T, box stdimage.Rectangle) {
			assert.Equal(t, stdimage.Pt(799, 599), box.Max)
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			popup, items, _ := testPopup(t)
			popup.Open(items, test.point, window, false)
			box := popup.Box()
			assert.True(t, box.In(window), box)
			test.check(t, box)
		})
	}
}

func TestAPopupByKeys(t *testing.T) {
	popup, items, ran := testPopup(t)
	popup.Open(items, stdimage.Pt(100, 100), window, true)
	assert.Equal(t, "View", popup.Selected(), "opened by a key: the first picked")
	popup.Key(ebiten.KeyArrowUp, pixframe.Modifiers{})
	assert.Equal(t, "Sort", popup.Selected(), "round, over the separator")
	popup.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	assert.Equal(t, "By name", popup.Selected(), "into the submenu")
	popup.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	assert.Equal(t, "Sort", popup.Selected(), "← closes the submenu")
	popup.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	assert.True(t, popup.IsOpen(), "← at the first level leaves it open")
	popup.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	popup.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	popup.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, []string{"save"}, *ran)
	assert.False(t, popup.IsOpen(), "running an item closes it")

	popup.Open(items, stdimage.Pt(100, 100), window, false)
	popup.Typed('S')
	assert.Equal(t, "Save", popup.Selected(), "a letter two share picks the first")
	popup.Typed('v')
	assert.Equal(t, []string{"save", "view"}, *ran, "a letter one has runs it")

	popup.Open(items, stdimage.Pt(100, 100), window, false)
	popup.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.False(t, popup.IsOpen(), "Escape closes it")
}

func TestAPopupByTheMouse(t *testing.T) {
	popup, items, ran := testPopup(t)
	popup.Open(items, stdimage.Pt(100, 100), window, false)
	assert.Empty(t, popup.Selected(), "opened by a click: nothing picked")
	box := popup.Box()
	save := box.Min.Add(stdimage.Pt(4, int(popup.rowHeight())+4))
	popup.Pointer(save, true, false, pixframe.Modifiers{})
	popup.Pointer(save, false, true, pixframe.Modifiers{})
	assert.Equal(t, []string{"save"}, *ran, "a press and release on an item runs it")
	assert.False(t, popup.IsOpen())

	popup.Open(items, stdimage.Pt(100, 100), window, false)
	separator := box.Min.Add(stdimage.Pt(4, int(2*popup.rowHeight())+2))
	popup.Pointer(separator, true, false, pixframe.Modifiers{})
	popup.Pointer(separator, false, true, pixframe.Modifiers{})
	assert.True(t, popup.IsOpen(), "a separator runs nothing")
	sort := box.Min.Add(stdimage.Pt(4, int(2*popup.rowHeight()+popup.separatorHeight())+4))
	popup.Pointer(sort, false, false, pixframe.Modifiers{})
	require.Len(t, popup.levels, 2, "hovering a submenu's item opens it")
	popup.Pointer(stdimage.Pt(700, 500), true, false, pixframe.Modifiers{})
	assert.False(t, popup.IsOpen(), "a press outside closes it")
	assert.Equal(t, []string{"save"}, *ran, "and runs nothing")
}

func TestAPopupTidiesItsSeparators(t *testing.T) {
	popup, _, _ := testPopup(t)
	item := Item{Name: "Copy"}
	popup.Open([]Item{Separator, item, Separator, Separator, item, Separator}, stdimage.Pt(10, 10), window, false)
	assert.Equal(t, []Item{item, Separator, item}, popup.Items())
	popup.Open([]Item{Separator, Separator}, stdimage.Pt(10, 10), window, false)
	assert.False(t, popup.IsOpen(), "nothing to show: not opened")
}

func TestAPopupRegistered(t *testing.T) {
	popup, items, _ := testPopup(t)
	var registered pixframe.Window
	popup.Register(&registered)
	assert.Nil(t, registered.TopOverlay())
	popup.Open(items, stdimage.Pt(10, 10), window, false)
	assert.NotNil(t, registered.TopOverlay(), "open, it is an overlay")
	assert.Equal(t, pixframe.CursorPointer, popup.CursorAt(popup.Box().Min.Add(stdimage.Pt(4, 4))))
	assert.Equal(t, pixframe.CursorDefault, popup.CursorAt(stdimage.Pt(700, 500)))
}
