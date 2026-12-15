package files

import (
	"errors"
	stdimage "image"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/textedit"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Kind is what a dialog is for.
type Kind int

const (
	// PickFile opens a file.
	PickFile Kind = iota
	// SaveFile saves one: a name field under the list.
	SaveFile
	// PickFolder picks a folder: only folders are listed.
	PickFolder
)

// Request says what a dialog is for, and where it starts. Folder is where
// it starts, the working folder when empty. Name is the name field's text
// when saving. Extensions (".csv") list only those files, and a name
// saved without an extension gets the first.
type Request struct {
	Kind       Kind
	Title      string
	Folder     string
	Name       string
	Extensions []string
}

// Place is a folder the dialog goes to with a click, in the row above the
// list.
type Place struct {
	Name string
	Path string
}

// Dialog moves through folders to pick a file or a folder, or to name a
// file to save. Make it with New, register it, and open it with Open.
type Dialog struct {
	// Bounds is the area the dialog is placed in; the window's, as a rule.
	Bounds func() stdimage.Rectangle
	// Places are the app's own folders, after home and the folder the
	// dialog started in.
	Places []Place

	kit     widgets.Kit
	face    *text.Face
	mono    *text.Face
	options text.DrawOptions

	request *Request
	chosen  func(path string)
	// started is the folder the dialog opened in; folder the one shown.
	started string
	folder  string
	entries []Entry
	// marked is the entry marked, -1 for none; top the first row shown.
	marked int
	top    int
	hidden bool
	// problem says why the last step failed, such as a folder that
	// can't be read; replacing is the file asked about before saving
	// over it.
	problem   string
	replacing string
	// field is the name when saving, or a path typed after ctrl+l while
	// going is set; nil when neither shows.
	field *textedit.Text
	going bool
	// quiet ignores characters for the first ticks: a character arrives a
	// tick after its key, and the key that opened the dialog is not for it.
	quiet int
	// ticks counts the pointer's ticks; lastClick and lastRow are the
	// last press on a row, for a double click.
	ticks     int
	lastClick int
	lastRow   int
}

// quietTicks is how many ticks a dialog just opened ignores typing.
const quietTicks = 2

// doubleClickTicks is the most ticks, of 60 a second, between the presses
// of a double click.
const doubleClickTicks = 30

// New makes a dialog, closed.
func New(kit widgets.Kit) *Dialog {
	return &Dialog{kit: kit, face: kit.TextFace(), mono: kit.MonoFace(), marked: -1}
}

// Register adds the dialog to the window as an overlay over those added
// before it, placed in the window's bounds. Register it after a form that
// opens it, so it shows over the form.
func (dialog *Dialog) Register(window *pixframe.Window) {
	if dialog.Bounds == nil {
		dialog.Bounds = window.Bounds
	}
	window.AddOverlay(pixframe.Overlay{
		Open:    dialog.IsOpen,
		Update:  dialog.update,
		Draw:    dialog.draw,
		TextBox: dialog.inField,
		Cursor:  dialog.CursorAt,
	})
}

// Open opens the dialog. chosen gets a clean, absolute path once the user
// picks one; the dialog has closed by then, so it can open another.
// Cancelled, it gets nothing. A start folder that can't be read gives way
// to the nearest one above it that can.
func (dialog *Dialog) Open(request Request, chosen func(path string)) {
	dialog.request = &request
	dialog.chosen = chosen
	dialog.problem, dialog.replacing = "", ""
	dialog.going = false
	dialog.field = nil
	dialog.quiet = quietTicks
	dialog.lastClick = -doubleClickTicks
	if request.Kind == SaveFile {
		dialog.field = textedit.New(request.Name)
		// The name without its extension is selected, so typing replaces
		// it and keeps the extension.
		stem := strings.TrimSuffix(request.Name, filepath.Ext(request.Name))
		dialog.field.SetCaret(0, false)
		dialog.field.SetCaret(len(stem), true)
	}
	folder := request.Folder
	if folder == "" {
		folder, _ = os.Getwd()
	}
	folder = Resolve("", folder)
	for !dialog.Go(folder) {
		parent := filepath.Dir(folder)
		if parent == folder {
			break
		}
		folder = parent
	}
	dialog.started = dialog.folder
}

// IsOpen says whether the dialog is on show.
func (dialog *Dialog) IsOpen() bool { return dialog.request != nil }

// Close closes the dialog without choosing.
func (dialog *Dialog) Close() {
	dialog.request = nil
	dialog.chosen = nil
}

// Folder is the folder shown.
func (dialog *Dialog) Folder() string { return dialog.folder }

// Entries are the folder's entries as listed.
func (dialog *Dialog) Entries() []Entry { return dialog.entries }

// Marked is the index of the entry marked, or -1.
func (dialog *Dialog) Marked() int { return dialog.marked }

// Problem says why the last step failed, or "".
func (dialog *Dialog) Problem() string { return dialog.problem }

// Replacing is the file the dialog asks about saving over, or "".
func (dialog *Dialog) Replacing() string { return dialog.replacing }

// Field is the name field's text when saving, or the path typed after
// ctrl+l; "" when neither shows.
func (dialog *Dialog) Field() string {
	if dialog.field == nil {
		return ""
	}
	return dialog.field.String()
}

// ShowsHidden says whether hidden entries are listed.
func (dialog *Dialog) ShowsHidden() bool { return dialog.hidden }

// listing is what the folder's list leaves out.
func (dialog *Dialog) listing() Listing {
	return Listing{Hidden: dialog.hidden, FoldersOnly: dialog.request.Kind == PickFolder, Extensions: dialog.request.Extensions}
}

// Go shows a folder, its first entry marked, saying whether it could. A
// folder that can't be read says so, and the dialog stays where it was.
func (dialog *Dialog) Go(folder string) bool {
	if !dialog.IsOpen() {
		return false
	}
	folder = filepath.Clean(folder)
	entries, err := Read(folder, dialog.listing())
	if err != nil {
		dialog.problem = "Can't open " + folder + ": " + reason(err)
		return false
	}
	dialog.folder, dialog.entries = folder, entries
	dialog.problem = ""
	dialog.top = 0
	dialog.marked = -1
	if len(entries) > 0 {
		dialog.marked = 0
	}
	return true
}

// reason is why a file can't be read, in a person's words when it's a
// common one.
func reason(err error) string {
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "it isn't there"
	case errors.Is(err, fs.ErrPermission):
		return "no permission"
	}
	return err.Error()
}

// Up goes to the folder above, the one left marked.
func (dialog *Dialog) Up() {
	if !dialog.IsOpen() {
		return
	}
	left := dialog.folder
	parent := filepath.Dir(left)
	if parent == left || !dialog.Go(parent) {
		return
	}
	dialog.markName(filepath.Base(left))
}

// markName marks the entry of a name, when there is one.
func (dialog *Dialog) markName(name string) {
	for index, entry := range dialog.entries {
		if entry.Name == name {
			dialog.Mark(index)
			return
		}
	}
}

// Mark marks an entry and scrolls to it.
func (dialog *Dialog) Mark(index int) {
	if len(dialog.entries) == 0 {
		dialog.marked = -1
		return
	}
	dialog.marked = min(max(index, 0), len(dialog.entries)-1)
	rows := dialog.layOut().rows
	if dialog.marked < dialog.top {
		dialog.top = dialog.marked
	}
	if dialog.marked >= dialog.top+rows {
		dialog.top = dialog.marked - rows + 1
	}
}

// SetHidden lists hidden entries or leaves them out, the entry marked
// kept when it still shows.
func (dialog *Dialog) SetHidden(hidden bool) {
	if !dialog.IsOpen() {
		return
	}
	marked := ""
	if dialog.marked >= 0 {
		marked = dialog.entries[dialog.marked].Name
	}
	dialog.hidden = hidden
	if dialog.Go(dialog.folder) && marked != "" {
		dialog.markName(marked)
	}
}

// Activate acts on the entry marked: a folder is gone into; a file is
// taken, or when saving is the name saved.
func (dialog *Dialog) Activate() {
	if !dialog.IsOpen() || dialog.marked < 0 {
		return
	}
	entry := dialog.entries[dialog.marked]
	path := filepath.Join(dialog.folder, entry.Name)
	switch {
	case entry.Folder:
		dialog.Go(path)
	case dialog.request.Kind == PickFile:
		dialog.finish(path)
	case dialog.request.Kind == SaveFile:
		dialog.field.SetText(entry.Name)
		dialog.save()
	}
}

// Enter is the Enter key: it answers the question about replacing, goes
// where a path typed says, saves the name typed, or acts on the entry
// marked.
func (dialog *Dialog) Enter() {
	if !dialog.IsOpen() {
		return
	}
	switch {
	case dialog.replacing != "":
		dialog.finish(dialog.replacing)
	case dialog.going:
		dialog.goTyped()
	case dialog.request.Kind == SaveFile && strings.TrimSpace(dialog.Field()) != "":
		dialog.save()
	default:
		dialog.Activate()
	}
}

// Choose is the dialog's button: when picking a folder, it takes the one
// shown; otherwise it is Enter.
func (dialog *Dialog) Choose() {
	if !dialog.IsOpen() {
		return
	}
	if dialog.request.Kind == PickFolder && dialog.replacing == "" && !dialog.going {
		dialog.finish(dialog.folder)
		return
	}
	dialog.Enter()
}

// goTyped goes where the path typed after ctrl+l says: into a folder, or
// to a file, which is taken when opening and named when saving.
func (dialog *Dialog) goTyped() {
	path := Resolve(dialog.folder, dialog.Field())
	info, err := os.Stat(path)
	switch {
	case err == nil && info.IsDir():
		if dialog.Go(path) {
			dialog.going = false
			dialog.field = nil
		}
	case err == nil && dialog.request.Kind == PickFile:
		dialog.finish(path)
	default:
		dialog.problem = "No folder " + path
	}
}

// save saves the name typed: a folder's name goes into it, a name without
// an extension gets the first wanted, and a file there already is asked
// about first.
func (dialog *Dialog) save() {
	typed := strings.TrimSpace(dialog.Field())
	if typed == "" {
		return
	}
	path := Resolve(dialog.folder, typed)
	if info, err := os.Stat(path); err == nil && info.IsDir() {
		if dialog.Go(path) {
			dialog.field.SetText("")
		}
		return
	}
	if extensions := dialog.request.Extensions; len(extensions) > 0 && filepath.Ext(path) == "" {
		path += extensions[0]
	}
	if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
		dialog.problem = "No folder " + filepath.Dir(path)
		return
	}
	if info, err := os.Stat(path); err == nil && !info.IsDir() {
		dialog.replacing = path
		return
	}
	dialog.finish(path)
}

// finish closes the dialog and gives the path chosen.
func (dialog *Dialog) finish(path string) {
	chosen := dialog.chosen
	dialog.Close()
	if chosen != nil {
		chosen(filepath.Clean(path))
	}
}

// GoPlace goes to the place at an index in the row above the list.
func (dialog *Dialog) GoPlace(index int) {
	places := dialog.places()
	if index >= 0 && index < len(places) {
		dialog.Go(places[index].Path)
	}
}

// places are the row above the list: home, the folder the dialog started
// in when it isn't home, and the app's own.
func (dialog *Dialog) places() []Place {
	var places []Place
	home, err := os.UserHomeDir()
	if err == nil {
		places = append(places, Place{Name: "Home", Path: home})
	}
	if dialog.started != "" && dialog.started != home {
		places = append(places, Place{Name: "Started in", Path: dialog.started})
	}
	return append(places, dialog.Places...)
}

// typing says whether typed characters go to the field.
func (dialog *Dialog) typing() bool { return dialog.field != nil && dialog.replacing == "" }

// Typed acts on a character typed: in the field it is typed; in the list a
// letter marks the next entry starting with it; asked about replacing, y
// replaces and n doesn't.
func (dialog *Dialog) Typed(character rune) {
	if !dialog.IsOpen() || unicode.IsControl(character) {
		return
	}
	switch {
	case dialog.replacing != "":
		switch unicode.ToLower(character) {
		case 'y':
			dialog.finish(dialog.replacing)
		case 'n':
			dialog.replacing = ""
		}
	case dialog.typing():
		dialog.edited(func(edited *textedit.Text) { edited.Type(string(character)) })
	default:
		dialog.markByLetter(character)
	}
}

// markByLetter marks the next entry after the one marked that starts with
// a letter, round again.
func (dialog *Dialog) markByLetter(character rune) {
	letter := unicode.ToLower(character)
	count := len(dialog.entries)
	for step := 1; step <= count; step++ {
		candidate := (dialog.marked + step + count) % count
		if first := []rune(dialog.entries[candidate].Name); len(first) > 0 && unicode.ToLower(first[0]) == letter {
			dialog.Mark(candidate)
			return
		}
	}
}

// edited makes a change to the field, and clears the problem when its
// text changed.
func (dialog *Dialog) edited(change func(edited *textedit.Text)) {
	before := dialog.field.String()
	change(dialog.field)
	if dialog.field.String() != before {
		dialog.problem = ""
	}
}

// Key acts on a key. See the hint for what each does.
func (dialog *Dialog) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if !dialog.IsOpen() {
		return
	}
	if dialog.replacing != "" {
		switch key {
		case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
			dialog.finish(dialog.replacing)
		case ebiten.KeyEscape:
			dialog.replacing = ""
		}
		return
	}
	if modifiers.Control && dialog.shortcut(key, modifiers) {
		return
	}
	if modifiers.Alt {
		switch {
		case key == ebiten.KeyArrowUp:
			dialog.Up()
		case key >= ebiten.KeyDigit1 && key <= ebiten.KeyDigit9:
			dialog.GoPlace(int(key - ebiten.KeyDigit1))
		}
		return
	}
	rows := max(1, dialog.layOut().rows)
	switch key {
	case ebiten.KeyEscape:
		if dialog.going {
			dialog.going, dialog.field, dialog.problem = false, nil, ""
			return
		}
		dialog.Close()
		return
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		dialog.Enter()
		return
	case ebiten.KeyArrowUp:
		dialog.Mark(dialog.marked - 1)
		return
	case ebiten.KeyArrowDown:
		dialog.Mark(dialog.marked + 1)
		return
	case ebiten.KeyPageUp:
		dialog.Mark(dialog.marked - rows)
		return
	case ebiten.KeyPageDown:
		dialog.Mark(dialog.marked + rows)
		return
	case ebiten.KeyTab:
		// The file marked's name goes in the name field, to save over it
		// or save beside it.
		if dialog.request.Kind == SaveFile && dialog.marked >= 0 && !dialog.going {
			if entry := dialog.entries[dialog.marked]; !entry.Folder {
				dialog.field.SetText(entry.Name)
			}
		}
		return
	}
	if !dialog.typing() {
		switch key {
		case ebiten.KeyHome:
			dialog.Mark(0)
		case ebiten.KeyEnd:
			dialog.Mark(len(dialog.entries) - 1)
		case ebiten.KeyBackspace:
			dialog.Up()
		}
		return
	}
	if key == ebiten.KeyBackspace && dialog.Field() == "" && !dialog.going {
		dialog.Up() // nothing left to delete: up a folder, as in the list
		return
	}
	shift, control := modifiers.Shift, modifiers.Control
	dialog.edited(func(edited *textedit.Text) {
		switch key {
		case ebiten.KeyArrowLeft:
			edited.Move(pick(control, textedit.WordLeft, textedit.Left), shift)
		case ebiten.KeyArrowRight:
			edited.Move(pick(control, textedit.WordRight, textedit.Right), shift)
		case ebiten.KeyHome:
			edited.Move(textedit.TextStart, shift)
		case ebiten.KeyEnd:
			edited.Move(textedit.TextEnd, shift)
		case ebiten.KeyBackspace:
			if control {
				edited.DeleteWordBack()
			} else {
				edited.Backspace()
			}
		case ebiten.KeyDelete:
			if control {
				edited.DeleteWordForward()
			} else {
				edited.Delete()
			}
		}
	})
}

// shortcut acts on a Control key, saying whether it was one: ctrl+h shows
// hidden entries or hides them, ctrl+l types a path, ctrl+Enter is the
// button, and in the field ctrl+a, c, x, v, z and y edit as anywhere.
// Control with the arrows, Home, End, Backspace and Delete is for Key.
func (dialog *Dialog) shortcut(key ebiten.Key, modifiers pixframe.Modifiers) bool {
	switch key {
	case ebiten.KeyH:
		dialog.SetHidden(!dialog.hidden)
		return true
	case ebiten.KeyL:
		dialog.typePath()
		return true
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		dialog.Choose()
		return true
	case ebiten.KeyArrowLeft, ebiten.KeyArrowRight, ebiten.KeyHome, ebiten.KeyEnd,
		ebiten.KeyBackspace, ebiten.KeyDelete:
		return false
	}
	if !dialog.typing() {
		return true
	}
	dialog.edited(func(edited *textedit.Text) {
		switch key {
		case ebiten.KeyA:
			edited.SelectAll()
		case ebiten.KeyC:
			if edited.HasSelection() {
				dialog.kit.Copy(edited.SelectedText(), nil)
			}
		case ebiten.KeyX:
			if edited.HasSelection() {
				dialog.kit.Copy(edited.Cut(), nil)
			}
		case ebiten.KeyV:
			edited.Paste(strings.TrimSpace(strings.ReplaceAll(dialog.kit.Paste(), "\n", "")))
		case ebiten.KeyZ:
			if modifiers.Shift {
				edited.Redo()
			} else {
				edited.Undo()
			}
		case ebiten.KeyY:
			edited.Redo()
		}
	})
	return true
}

// typePath lets the user type a path: when saving, in the name field, all
// selected; otherwise in a field of its own, starting at the folder shown.
func (dialog *Dialog) typePath() {
	if dialog.request.Kind == SaveFile {
		dialog.field.SelectAll()
		return
	}
	start := dialog.folder
	if !strings.HasSuffix(start, string(filepath.Separator)) {
		start += string(filepath.Separator)
	}
	dialog.going = true
	dialog.field = textedit.New(start)
	dialog.field.Move(textedit.TextEnd, false)
}

func pick(first bool, yes textedit.Motion, no textedit.Motion) textedit.Motion {
	if first {
		return yes
	}
	return no
}

// update runs while the dialog is the top overlay.
func (dialog *Dialog) update() {
	if dialog.quiet > 0 {
		dialog.quiet--
		ebiten.AppendInputChars(nil) // read and let go
	} else {
		for _, character := range ebiten.AppendInputChars(nil) {
			dialog.Typed(character)
			if !dialog.IsOpen() {
				return
			}
		}
	}
	modifiers := pixframe.HeldModifiers()
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyTab,
		ebiten.KeyH, ebiten.KeyL, ebiten.KeyA, ebiten.KeyC, ebiten.KeyX, ebiten.KeyV, ebiten.KeyZ, ebiten.KeyY,
		ebiten.KeyDigit1, ebiten.KeyDigit2, ebiten.KeyDigit3, ebiten.KeyDigit4, ebiten.KeyDigit5,
		ebiten.KeyDigit6, ebiten.KeyDigit7, ebiten.KeyDigit8, ebiten.KeyDigit9} {
		if inpututil.IsKeyJustPressed(key) {
			dialog.Key(key, modifiers)
			if !dialog.IsOpen() {
				return
			}
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight,
		ebiten.KeyPageUp, ebiten.KeyPageDown, ebiten.KeyHome, ebiten.KeyEnd, ebiten.KeyBackspace, ebiten.KeyDelete} {
		if repeated(key) {
			dialog.Key(key, modifiers)
			if !dialog.IsOpen() {
				return
			}
		}
	}
	if _, wheel := ebiten.Wheel(); wheel != 0 {
		dialog.Scroll(-int(wheel * 3))
	}
	dialog.Pointer(stdimage.Pt(ebiten.CursorPosition()),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft))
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

// Scroll moves the rows shown by a number of rows, the mark left where
// it is.
func (dialog *Dialog) Scroll(rows int) {
	shown := dialog.layOut().rows
	dialog.top = min(max(0, dialog.top+rows), max(0, len(dialog.entries)-shown))
}

// Pointer acts on the mouse: a press on a row marks it, and a second press
// on it soon after acts on it; a press on a place or a part of the path
// goes there; the buttons choose or cancel; a press in the field puts the
// caret there.
func (dialog *Dialog) Pointer(point stdimage.Point, pressed bool) {
	if !dialog.IsOpen() {
		return
	}
	dialog.ticks++
	if !pressed {
		return
	}
	layout := dialog.layOut()
	if dialog.replacing != "" {
		switch {
		case point.In(layout.submit):
			dialog.finish(dialog.replacing)
		case point.In(layout.cancel):
			dialog.replacing = ""
		}
		return
	}
	switch {
	case point.In(layout.submit):
		dialog.Choose()
		return
	case point.In(layout.cancel):
		dialog.Close()
		return
	case point.In(layout.field) && dialog.field != nil:
		column := int((float64(point.X-layout.field.Min.X) - dialog.inset()) / dialog.character())
		dialog.field.SetCaret(byteOffset(dialog.Field(), dialog.scrolled(layout.field)+column), false)
		return
	}
	for index, box := range layout.places {
		if point.In(box) {
			dialog.GoPlace(index)
			return
		}
	}
	for index, box := range layout.crumbs {
		if point.In(box) {
			dialog.Go(layout.crumbPaths[index])
			return
		}
	}
	if row := dialog.rowAt(point); row >= 0 {
		if row == dialog.lastRow && dialog.ticks-dialog.lastClick <= doubleClickTicks {
			dialog.lastClick = -doubleClickTicks
			dialog.Mark(row)
			dialog.Activate()
			return
		}
		dialog.lastClick, dialog.lastRow = dialog.ticks, row
		dialog.Mark(row)
		if entry := dialog.entries[row]; dialog.request.Kind == SaveFile && !entry.Folder && !dialog.going {
			dialog.field.SetText(entry.Name)
		}
	}
}

// rowAt is the entry at a point in the list, or -1.
func (dialog *Dialog) rowAt(point stdimage.Point) int {
	layout := dialog.layOut()
	if !point.In(layout.list) {
		return -1
	}
	row := dialog.top + int(float64(point.Y-layout.list.Min.Y)/dialog.lineHeight())
	if row >= len(dialog.entries) || row >= dialog.top+layout.rows {
		return -1
	}
	return row
}

// CursorAt is the hand over what a click acts on: a row, a place, a part
// of the path, a button.
func (dialog *Dialog) CursorAt(point stdimage.Point) pixframe.Cursor {
	if !dialog.IsOpen() {
		return pixframe.CursorDefault
	}
	layout := dialog.layOut()
	if point.In(layout.submit) || point.In(layout.cancel) || dialog.rowAt(point) >= 0 {
		return pixframe.CursorPointer
	}
	for _, box := range append(layout.places, layout.crumbs...) {
		if point.In(box) {
			return pixframe.CursorPointer
		}
	}
	return pixframe.CursorDefault
}

// inField says whether a point is on the field, for the text cursor.
func (dialog *Dialog) inField(point stdimage.Point) bool {
	return dialog.IsOpen() && dialog.field != nil && point.In(dialog.layOut().field)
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
