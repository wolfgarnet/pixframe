package sheet

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
)

// Register ties the sheet to the window: while it has the keys the window
// counts it as typing, Escape closes what it has open, and the mouse
// cursor is the hand over what a click changes.
func (sheet *Sheet) Register(window *pixframe.Window) {
	sheet.window = window
	window.AddKeyTaker(sheet.Focused)
	window.AddEscape(sheet.Escape)
	window.AddCursor(sheet.CursorAt)
	if sheet.picker != nil {
		window.AddOverlay(sheet.colourOverlay())
	}
	sheet.dates.Register(window)
}

// GetWidget is part of ebitenui's widget interface.
func (sheet *Sheet) GetWidget() *widget.Widget { return sheet.widget }

// SetLocation is part of ebitenui's widget interface.
func (sheet *Sheet) SetLocation(rect stdimage.Rectangle) {
	sheet.widget.Rect = rect
	sheet.clampOffset()
}

// PreferredSize is part of ebitenui's widget interface: the rows' height
// and the help line's, as wide as it is made.
func (sheet *Sheet) PreferredSize() (int, int) {
	return 0, sheet.findHeight() + sheet.contentHeight() + sheet.helpHeight()
}

// Validate is part of ebitenui's widget interface.
func (sheet *Sheet) Validate() {}

// covered says whether something floats over a point.
func (sheet *Sheet) covered(point stdimage.Point) bool {
	if sheet.Covered != nil && sheet.Covered(point) {
		return true
	}
	return sheet.window != nil && sheet.window.Covered(point)
}

// Update is part of ebitenui's widget interface: the mouse, and the keys
// while the sheet has them. An overlay up takes both.
func (sheet *Sheet) Update(updateObject *widget.UpdateObject) {
	sheet.widget.Update(updateObject)
	if sheet.window != nil && sheet.window.TopOverlay() != nil {
		return
	}
	point := stdimage.Pt(ebiten.CursorPosition())
	sheet.Pointer(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft))
	if sheet.bar.Dragging() {
		if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			sheet.DragBar(point)
		} else {
			sheet.bar.Release()
		}
	}
	if sheet.sliding >= 0 {
		if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			sheet.Slide(point)
		} else {
			sheet.Release()
		}
	}
	if _, wheel := ebiten.Wheel(); wheel != 0 && point.In(sheet.area()) && !sheet.covered(point) {
		sheet.Scroll(-int(wheel * 3 * float64(sheet.rowHeight())))
	}
	if !sheet.focused {
		return
	}
	if sheet.quiet > 0 {
		sheet.quiet--
		ebiten.AppendInputChars(nil) // read and let go
	} else {
		for _, character := range ebiten.AppendInputChars(nil) {
			sheet.Typed(character)
		}
	}
	modifiers := pixframe.HeldModifiers()
	for _, key := range []ebiten.Key{ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyTab,
		ebiten.KeyA, ebiten.KeyC, ebiten.KeyX, ebiten.KeyV, ebiten.KeyZ, ebiten.KeyY, ebiten.KeyF} {
		if inpututil.IsKeyJustPressed(key) && (modifiers.Control || key == ebiten.KeyEnter || key == ebiten.KeyNumpadEnter || key == ebiten.KeyTab) {
			opened := sheet.editing < 0 && sheet.dropped < 0
			sheet.Key(key, modifiers)
			if opened && sheet.editing >= 0 {
				sheet.quiet = 1 // Enter's own character, if any, isn't typed
			}
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight,
		ebiten.KeyPageUp, ebiten.KeyPageDown, ebiten.KeyHome, ebiten.KeyEnd, ebiten.KeyBackspace, ebiten.KeyDelete} {
		if repeated(key) {
			sheet.Key(key, modifiers)
		}
	}
}

// repeated says whether a key was pressed this tick, or is held long
// enough to repeat.
func repeated(key ebiten.Key) bool {
	duration := inpututil.KeyPressDuration(key)
	if duration == 1 {
		return true
	}
	delay, interval := ebiten.TPS()*2/5, max(1, ebiten.TPS()/25)
	return duration > delay && (duration-delay)%interval == 0
}

// Pointer acts on the mouse: moving lights the row or the option under
// it; a press in the sheet gives it the keys and acts where it lands (see
// press); a press outside commits what is open and lets the keys go.
func (sheet *Sheet) Pointer(point stdimage.Point, pressed bool) {
	inside := point.In(sheet.widget.Rect) && !sheet.covered(point)
	sheet.hovered, sheet.hoveredRemove = -1, false
	if inside {
		sheet.hovered = sheet.rowAt(point)
		sheet.hoveredRemove = sheet.removable(sheet.hovered) && point.In(sheet.removeBox(sheet.hovered))
	}
	if sheet.dropped >= 0 {
		if option := sheet.optionAt(point); option >= 0 {
			sheet.option = option
		}
	}
	if !pressed {
		return
	}
	if inside {
		if at, ok := sheet.bar.Press(point, sheet.span()); ok {
			sheet.offset = int(at)
			sheet.clampOffset()
			return
		}
	}
	if sheet.dropped >= 0 && sheet.optionAt(point) >= 0 {
		sheet.pickOption()
		return
	}
	if !inside {
		if sheet.focused {
			sheet.Focus(false)
		}
		return
	}
	sheet.focused = true
	sheet.press(point)
}

// press acts on a press in the sheet: in the open field it puts the caret
// there; elsewhere it commits the field, closes a list, and marks the row
// pressed; on an editable value it edits: a toggle flips, a choice or a
// checklist opens its list, a typed value opens its field.
func (sheet *Sheet) press(point stdimage.Point) {
	if sheet.editing >= 0 && point.In(sheet.fieldBox(sheet.editing)) {
		box := sheet.fieldBox(sheet.editing)
		column := int((float64(point.X-box.Min.X) - sheet.inset()) / sheet.character())
		sheet.field.SetCaret(byteOffset(sheet.field.String(), sheet.scrolled(box)+column), false)
		return
	}
	if point.In(sheet.findBox()) {
		sheet.StartFind()
		box := sheet.findBox()
		column := int((float64(point.X-box.Min.X) - sheet.inset()) / sheet.character())
		sheet.query.SetCaret(byteOffset(sheet.query.String(), column), false)
		return
	}
	sheet.finding = false
	wasDropped := sheet.dropped
	if !sheet.commitOpen() {
		return // a wrong value stays in its field until it is right
	}
	index := sheet.rowAt(point)
	if index < 0 {
		return
	}
	sheet.markRow(index)
	pressed := sheet.entries[index]
	switch {
	case point.In(sheet.buttonBox(index)):
		sheet.pressButton(index)
		return
	case point.In(sheet.calendarBox(index)):
		sheet.openCalendar(index)
		return
	case sheet.removable(index) && point.In(sheet.removeBox(index)):
		sheet.Remove(pressed.path)
		return
	case pressed.folds() || pressed.adder:
		sheet.Activate()
		return
	}
	if !point.In(sheet.valueBox(index)) || !sheet.editable(index) {
		return
	}
	switch sheet.entries[index].Kind {
	case Slider:
		sheet.sliding = index
		sheet.slid = sheet.sliderAt(index, point)
	case Colour:
		sheet.openColour(index)
	case Toggle:
		sheet.flip(index)
	case Choice, Checklist:
		if wasDropped != index { // a second press on it closes the list
			sheet.openList(index)
		}
	default:
		sheet.openField(index, sheet.entries[index].effective(), false)
	}
}

// DragBar moves the scrollbar's thumb, held, to a point.
func (sheet *Sheet) DragBar(point stdimage.Point) {
	sheet.offset = int(sheet.bar.Drag(point, sheet.span()))
	sheet.clampOffset()
}

// byteOffset is the offset of a column, counted in runes, in a text.
func byteOffset(value string, column int) int {
	if column <= 0 {
		return 0
	}
	for offset := range value {
		if column == 0 {
			return offset
		}
		column--
	}
	return len(value)
}

// CursorAt is the hand over a value a click changes or an option; the
// text cursor over a typed value.
func (sheet *Sheet) CursorAt(point stdimage.Point) pixframe.Cursor {
	if sheet.covered(point) {
		return pixframe.CursorDefault
	}
	if sheet.dropped >= 0 && sheet.optionAt(point) >= 0 {
		return pixframe.CursorPointer
	}
	if point.In(sheet.findBox()) {
		return pixframe.CursorText
	}
	if span := sheet.span(); span.Needed() && point.In(span.Track) || sheet.bar.Dragging() {
		return pixframe.CursorPointer
	}
	index := sheet.rowAt(point)
	if index >= 0 && (sheet.entries[index].folds() || sheet.entries[index].adder || point.In(sheet.buttonBox(index)) || point.In(sheet.calendarBox(index))) {
		return pixframe.CursorPointer
	}
	if index < 0 || !point.In(sheet.valueBox(index)) || !sheet.editable(index) {
		return pixframe.CursorDefault
	}
	if sheet.entries[index].typed() && sheet.entries[index].Kind != Slider {
		return pixframe.CursorText
	}
	return pixframe.CursorPointer
}
