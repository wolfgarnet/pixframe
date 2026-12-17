// Package columns asks which of a table's columns show, and in what order:
// a list of the columns, each checked when it shows, moved by dragging or
// with Alt and the arrows. The app gives the columns and keeps the answer,
// as the framework knows nothing of where it is saved.
package columns

import (
	stdimage "image"
	"slices"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Entry is a column, by its name, and whether it shows.
type Entry struct {
	Name  string
	Shown bool
}

// Request is what the dialog starts from: the columns in their order, and
// what Reset goes back to, when the app has a default. Title names the
// dialog; "Columns" when empty.
type Request struct {
	Title   string
	Entries []Entry
	Default []Entry
}

// Dialog asks for a table's columns. Make it with New, register it, and
// open it with Open.
type Dialog struct {
	// Bounds is the area the dialog is placed in; the window's, as a rule.
	Bounds func() stdimage.Rectangle

	kit     widgets.Kit
	face    *text.Face
	options text.DrawOptions

	request *Request
	chosen  func(entries []Entry)
	entries []Entry
	// cursor is the entry the keys act on; top the first entry shown.
	cursor int
	top    int
	// dragging says an entry is being moved by the mouse: the one at the
	// cursor, which follows the pointer.
	dragging bool
	problem  string
	// quiet ignores characters for the first ticks: a character arrives a
	// tick after its key, and the key that opened the dialog is not for it.
	quiet int
}

// quietTicks is how many ticks a dialog just opened ignores typing.
const quietTicks = 2

// New makes a dialog, closed.
func New(kit widgets.Kit) *Dialog {
	return &Dialog{kit: kit, face: kit.TextFace()}
}

// Register adds the dialog to the window as an overlay over those added
// before it, placed in the window's bounds.
func (dialog *Dialog) Register(window *pixframe.Window) {
	if dialog.Bounds == nil {
		dialog.Bounds = window.Bounds
	}
	window.AddOverlay(pixframe.Overlay{
		Open:   dialog.IsOpen,
		Update: dialog.update,
		Draw:   dialog.draw,
		Cursor: dialog.CursorAt,
	})
}

// Open opens the dialog. chosen gets the columns in their new order, each
// saying whether it shows, once the user applies them; at least one
// shows. Cancelled, it gets nothing.
func (dialog *Dialog) Open(request Request, chosen func(entries []Entry)) {
	dialog.request = &request
	dialog.chosen = chosen
	dialog.entries = slices.Clone(request.Entries)
	dialog.cursor, dialog.top = 0, 0
	dialog.dragging = false
	dialog.problem = ""
	dialog.quiet = quietTicks
}

// IsOpen says whether the dialog is on show.
func (dialog *Dialog) IsOpen() bool { return dialog.request != nil }

// Close closes the dialog without applying.
func (dialog *Dialog) Close() {
	dialog.request = nil
	dialog.chosen = nil
	dialog.dragging = false
}

// Entries are the columns as the dialog has them now.
func (dialog *Dialog) Entries() []Entry { return slices.Clone(dialog.entries) }

// Cursor is the entry the keys act on.
func (dialog *Dialog) Cursor() int { return dialog.cursor }

// Problem says why the last step was refused, or "".
func (dialog *Dialog) Problem() string { return dialog.problem }

// CanReset says whether the request has a default to go back to.
func (dialog *Dialog) CanReset() bool { return dialog.IsOpen() && dialog.request.Default != nil }

// SetCursor puts the cursor on an entry and scrolls it into view.
func (dialog *Dialog) SetCursor(index int) {
	if len(dialog.entries) == 0 {
		return
	}
	dialog.cursor = max(0, min(index, len(dialog.entries)-1))
	rows := dialog.layOut().rows
	if dialog.cursor < dialog.top {
		dialog.top = dialog.cursor
	}
	if rows > 0 && dialog.cursor >= dialog.top+rows {
		dialog.top = dialog.cursor - rows + 1
	}
}

// Toggle shows or hides an entry. The last column shown stays.
func (dialog *Dialog) Toggle(index int) {
	if index < 0 || index >= len(dialog.entries) {
		return
	}
	if dialog.entries[index].Shown && dialog.shownCount() == 1 {
		dialog.problem = "At least one column shows"
		return
	}
	dialog.problem = ""
	dialog.entries[index].Shown = !dialog.entries[index].Shown
}

// Move moves the entry at the cursor by a number of places, and the
// cursor with it.
func (dialog *Dialog) Move(by int) {
	dialog.moveTo(dialog.cursor + by)
}

// moveTo moves the entry at the cursor to a place, and the cursor with it.
func (dialog *Dialog) moveTo(place int) {
	if len(dialog.entries) == 0 {
		return
	}
	place = max(0, min(place, len(dialog.entries)-1))
	if place == dialog.cursor {
		return
	}
	moved := dialog.entries[dialog.cursor]
	dialog.entries = slices.Delete(dialog.entries, dialog.cursor, dialog.cursor+1)
	dialog.entries = slices.Insert(dialog.entries, place, moved)
	dialog.problem = ""
	dialog.SetCursor(place)
}

// Reset goes back to the request's default, when it has one.
func (dialog *Dialog) Reset() {
	if !dialog.CanReset() {
		return
	}
	dialog.entries = slices.Clone(dialog.request.Default)
	dialog.problem = ""
	dialog.SetCursor(0)
}

// Apply closes the dialog and gives the columns to the app.
func (dialog *Dialog) Apply() {
	if !dialog.IsOpen() {
		return
	}
	if dialog.shownCount() == 0 {
		dialog.problem = "At least one column shows"
		return
	}
	chosen, entries := dialog.chosen, dialog.Entries()
	dialog.Close()
	if chosen != nil {
		chosen(entries)
	}
}

func (dialog *Dialog) shownCount() int {
	count := 0
	for _, entry := range dialog.entries {
		if entry.Shown {
			count++
		}
	}
	return count
}

// Key acts on a key: the arrows move the cursor, and with Alt the entry;
// space shows or hides it; Enter applies and Escape closes.
func (dialog *Dialog) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if !dialog.IsOpen() {
		return
	}
	rows := max(1, dialog.layOut().rows)
	moves := map[ebiten.Key]int{
		ebiten.KeyArrowUp: -1, ebiten.KeyArrowDown: 1,
		ebiten.KeyPageUp: -rows, ebiten.KeyPageDown: rows,
		ebiten.KeyHome: -len(dialog.entries), ebiten.KeyEnd: len(dialog.entries),
	}
	switch {
	case key == ebiten.KeyEscape:
		dialog.Close()
	case key == ebiten.KeyEnter || key == ebiten.KeyNumpadEnter:
		dialog.Apply()
	case key == ebiten.KeySpace:
		dialog.Toggle(dialog.cursor)
	case moves[key] != 0 && modifiers.Alt:
		dialog.Move(moves[key])
	case moves[key] != 0:
		dialog.SetCursor(dialog.cursor + moves[key])
	}
}

// Typed puts the cursor on the next column whose name starts with the
// letter typed.
func (dialog *Dialog) Typed(character rune) {
	if !dialog.IsOpen() || character == ' ' {
		return
	}
	count := len(dialog.entries)
	for step := 1; step <= count; step++ {
		index := (dialog.cursor + step) % count
		if name := []rune(dialog.entries[index].Name); len(name) > 0 && unicode.ToLower(name[0]) == unicode.ToLower(character) {
			dialog.SetCursor(index)
			return
		}
	}
}

func (dialog *Dialog) update() {
	if dialog.quiet > 0 {
		dialog.quiet--
		ebiten.AppendInputChars(nil) // read and let go
	} else {
		for _, character := range ebiten.AppendInputChars(nil) {
			dialog.Typed(character)
		}
	}
	modifiers := pixframe.HeldModifiers()
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeySpace} {
		if inpututil.IsKeyJustPressed(key) {
			dialog.Key(key, modifiers)
			if !dialog.IsOpen() {
				return
			}
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyPageUp, ebiten.KeyPageDown, ebiten.KeyHome, ebiten.KeyEnd} {
		if repeated(key) {
			dialog.Key(key, modifiers)
		}
	}
	if _, wheel := ebiten.Wheel(); wheel != 0 {
		dialog.Scroll(-int(wheel * 3))
	}
	dialog.Pointer(stdimage.Pt(ebiten.CursorPosition()),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft))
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

// Scroll moves the entries shown by a number of rows.
func (dialog *Dialog) Scroll(rows int) {
	shown := dialog.layOut().rows
	dialog.top = min(max(0, dialog.top+rows), max(0, len(dialog.entries)-shown))
}

// Pointer acts on the mouse: a press on an entry's box shows or hides it;
// a press on its name puts the cursor there, and dragging moves it; the
// buttons apply, cancel or reset.
func (dialog *Dialog) Pointer(point stdimage.Point, pressed bool, released bool) {
	if !dialog.IsOpen() {
		return
	}
	layout := dialog.layOut()
	if dialog.dragging {
		if row := dialog.rowNear(point, layout); row >= 0 {
			dialog.moveTo(row)
		}
		if released {
			dialog.dragging = false
		}
		return
	}
	if !pressed {
		return
	}
	switch {
	case point.In(layout.apply):
		dialog.Apply()
		return
	case point.In(layout.cancel):
		dialog.Close()
		return
	case dialog.CanReset() && point.In(layout.reset):
		dialog.Reset()
		return
	}
	row := dialog.rowAt(point, layout)
	if row < 0 {
		return
	}
	if float64(point.X) < layout.nameLeft {
		dialog.SetCursor(row)
		dialog.Toggle(row)
		return
	}
	dialog.SetCursor(row)
	dialog.dragging = true
}

// rowAt is the entry at a point in the list, or -1.
func (dialog *Dialog) rowAt(point stdimage.Point, layout layout) int {
	if !point.In(layout.list) {
		return -1
	}
	row := dialog.top + int(float64(point.Y-layout.list.Min.Y)/dialog.lineHeight())
	if row >= len(dialog.entries) || row >= dialog.top+layout.rows {
		return -1
	}
	return row
}

// rowNear is the entry level with a point while dragging: above the list
// the first shown, scrolling up, and below it the last, scrolling down.
func (dialog *Dialog) rowNear(point stdimage.Point, layout layout) int {
	if len(dialog.entries) == 0 {
		return -1
	}
	switch {
	case point.Y < layout.list.Min.Y:
		dialog.Scroll(-1)
		return dialog.top
	case point.Y >= layout.list.Max.Y:
		dialog.Scroll(1)
		return min(len(dialog.entries), dialog.top+layout.rows) - 1
	}
	row := dialog.top + int(float64(point.Y-layout.list.Min.Y)/dialog.lineHeight())
	return min(row, len(dialog.entries)-1)
}

// CursorAt is the hand over what a click acts on, and the up and down
// arrows over a name, which is dragged.
func (dialog *Dialog) CursorAt(point stdimage.Point) pixframe.Cursor {
	if !dialog.IsOpen() {
		return pixframe.CursorDefault
	}
	layout := dialog.layOut()
	if dialog.dragging {
		return pixframe.CursorResizeVertical
	}
	if point.In(layout.apply) || point.In(layout.cancel) || (dialog.CanReset() && point.In(layout.reset)) {
		return pixframe.CursorPointer
	}
	if dialog.rowAt(point, layout) >= 0 {
		if float64(point.X) < layout.nameLeft {
			return pixframe.CursorPointer
		}
		return pixframe.CursorResizeVertical
	}
	return pixframe.CursorDefault
}

// title is the dialog's title.
func (dialog *Dialog) title() string {
	if dialog.request.Title != "" {
		return dialog.request.Title
	}
	return "Columns"
}

// hint says what the keys do.
const hint = "Space or a click on the box shows or hides · Alt+↑↓ or drag moves · Enter applies"
