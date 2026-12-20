package form

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/datepicker"
	"github.com/wolfgarnet/pixframe/textedit"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Modal shows a form over the window. Make it with New, register it, and
// open a form in it with Open.
type Modal struct {
	// Bounds is the area the modal is placed in; the window's, as a rule.
	Bounds func() stdimage.Rectangle

	kit  widgets.Kit
	face *text.Face
	// mono draws what is typed: the caret, a selection and a click are
	// found by counting characters.
	mono    *text.Face
	form    *Form
	submit  func(values Values)
	options text.DrawOptions

	// edits are the fields' texts as typed, each with its caret and
	// selection; problems what is wrong with each, shown once the field
	// was left or the form tried.
	edits    []*textedit.Text
	problems []string
	focus    int
	// quiet ignores characters for the first ticks: a character arrives a
	// tick after its key, and the key that opened the form is not for it.
	quiet int
	// dropped is the choice field whose list is open, -1 for none;
	// hovered the option lit in it, and pointer where the mouse was, as
	// only a move lights another.
	dropped int
	hovered int
	pointer stdimage.Point
	// dragging says a press in a text field is held, so moving selects;
	// ticks counts the pointer's ticks, and lastClick and lastPlace are
	// the last press's tick and offset, for a double-click.
	dragging  bool
	ticks     int
	lastClick int
	lastPlace int
	// dates is the calendar the date fields open, over the form.
	dates *datepicker.Picker
}

// quietTicks is how many ticks a new form ignores typing.
const quietTicks = 2

// doubleClickTicks is the most ticks, of 60 a second, between the presses
// of a double-click.
const doubleClickTicks = 30

// New makes a modal with no form open.
func New(kit widgets.Kit) *Modal {
	return &Modal{kit: kit, face: kit.TextFace(), mono: kit.MonoFace(), dates: datepicker.New(kit)}
}

// Register adds the modal to the window as an overlay over those added
// before it, placed in the window's bounds.
func (modal *Modal) Register(window *pixframe.Window) {
	if modal.Bounds == nil {
		modal.Bounds = window.Bounds
	}
	window.AddOverlay(pixframe.Overlay{
		Open:    modal.IsOpen,
		Update:  modal.update,
		Draw:    modal.draw,
		TextBox: modal.inField,
		Cursor:  modal.CursorAt,
	})
	// Over the form, as its date fields open it.
	modal.dates.Register(window)
}

// DatePicker is the calendar the date fields open.
func (modal *Modal) DatePicker() *datepicker.Picker { return modal.dates }

// CursorAt is the hand over the buttons and a choice; over a text field,
// TextBox gives the text cursor.
func (modal *Modal) CursorAt(point stdimage.Point) pixframe.Cursor {
	if !modal.IsOpen() {
		return pixframe.CursorDefault
	}
	if modal.ListOpen() && modal.optionAt(point) >= 0 {
		return pixframe.CursorPointer
	}
	layout := modal.layOut()
	if point.In(layout.submit) || point.In(layout.cancel) || point.In(layout.help) {
		return pixframe.CursorPointer
	}
	for index, box := range layout.fields {
		if point.In(box) && modal.form.Fields[index].Kind == Choice {
			return pixframe.CursorPointer
		}
		if point.In(modal.browseBox(index, box)) {
			return pixframe.CursorPointer
		}
	}
	return pixframe.CursorDefault
}

// Open shows a form, its first field focused. submit gets the values,
// checked, once the form runs; the modal has closed by then, so it can
// open another.
func (modal *Modal) Open(form Form, submit func(values Values)) {
	modal.form = &form
	modal.submit = submit
	modal.edits = make([]*textedit.Text, len(form.Fields))
	modal.problems = make([]string, len(form.Fields))
	for index, field := range form.Fields {
		value := field.Value
		if field.Kind == Choice && value == "" && len(field.Choices) > 0 {
			value = field.Choices[0]
		}
		modal.edits[index] = textedit.New(value)
	}
	modal.focus = 0
	modal.quiet = quietTicks
	modal.dropped = -1
	modal.dragging = false
	modal.lastClick = -doubleClickTicks
}

// IsOpen says whether a form is on show.
func (modal *Modal) IsOpen() bool { return modal.form != nil }

// Close closes the form without running it.
func (modal *Modal) Close() {
	modal.form = nil
	modal.dropped = -1
}

// OpenList opens the focused choice's or checklist's list of options, its
// value lit; a stepper has none.
func (modal *Modal) OpenList() {
	if !modal.IsOpen() || len(modal.edits) == 0 {
		return
	}
	field := modal.form.Fields[modal.focus]
	if field.Kind == Checklist {
		modal.dropped = modal.focus
		modal.hovered = 0
		return
	}
	if field.Kind != Choice || field.Picker == Stepper {
		return
	}
	modal.dropped = modal.focus
	modal.hovered = max(0, indexOf(field.Choices, modal.Text(modal.focus)))
}

// ListOpen says whether a choice's list is open.
func (modal *Modal) ListOpen() bool { return modal.IsOpen() && modal.dropped >= 0 }

// pickHovered makes the lit option the choice's value and closes the
// list; in a checklist it ticks or unticks the option, and the list stays
// open.
func (modal *Modal) pickHovered() {
	if modal.form.Fields[modal.dropped].Kind == Checklist {
		modal.toggleHovered()
		return
	}
	choices := modal.form.Fields[modal.dropped].Choices
	if modal.hovered >= 0 && modal.hovered < len(choices) {
		modal.focus = modal.dropped
		modal.setChoice(choices[modal.hovered])
	}
	modal.dropped = -1
}

// toggleHovered ticks the lit option of an open checklist, or unticks it.
func (modal *Modal) toggleHovered() {
	field := modal.form.Fields[modal.dropped]
	if modal.hovered < 0 || modal.hovered >= len(field.Choices) {
		return
	}
	choice := field.Choices[modal.hovered]
	picked := splitPicked(modal.Text(modal.dropped))
	var kept []string
	for _, each := range field.Choices {
		if (each == choice) != slices.Contains(picked, each) {
			kept = append(kept, each)
		}
	}
	modal.edits[modal.dropped].SetText(JoinPicked(kept...))
	modal.problems[modal.dropped] = ""
}

// listKey acts on a key while a list is open: the arrows, Home and End
// light an option, Enter picks it, Escape closes the list and Tab picks
// it and goes on. A checklist's list is ticked with space or a click, so
// Enter and Tab only close it.
func (modal *Modal) listKey(key ebiten.Key, modifiers pixframe.Modifiers) {
	count := len(modal.form.Fields[modal.dropped].Choices)
	checklist := modal.form.Fields[modal.dropped].Kind == Checklist
	switch key {
	case ebiten.KeyEscape:
		modal.dropped = -1
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		if checklist {
			modal.dropped = -1
			return
		}
		modal.pickHovered()
	case ebiten.KeyTab:
		if checklist {
			modal.dropped = -1
		} else {
			modal.pickHovered()
		}
		modal.Key(key, modifiers)
	case ebiten.KeyArrowUp:
		modal.hovered = max(0, modal.hovered-1)
	case ebiten.KeyArrowDown:
		modal.hovered = min(count-1, modal.hovered+1)
	case ebiten.KeyHome:
		modal.hovered = 0
	case ebiten.KeyEnd:
		modal.hovered = count - 1
	}
}

// Focused is the field focused.
func (modal *Modal) Focused() int { return modal.focus }

// Text is a field's text as typed.
func (modal *Modal) Text(field int) string { return modal.edits[field].String() }

// Problem is what is wrong with a field, as shown, or "".
func (modal *Modal) Problem(field int) string { return modal.problems[field] }

// Submit checks every field and runs the form when all are right, saying
// whether it ran. When not, the first wrong field is focused.
func (modal *Modal) Submit() bool {
	if !modal.IsOpen() {
		return false
	}
	values := Values{}
	wrong := -1
	for index, field := range modal.form.Fields {
		value, problem := Check(field, modal.Text(index))
		modal.problems[index] = problem
		values[field.Name] = value
		if problem != "" && wrong < 0 {
			wrong = index
		}
	}
	if wrong < 0 && modal.form.Check != nil {
		if name, problem := modal.form.Check(values); problem != "" {
			wrong = 0
			for index, field := range modal.form.Fields {
				if field.Name == name {
					wrong = index
				}
			}
			modal.problems[wrong] = problem
		}
	}
	if wrong >= 0 {
		modal.focus = wrong
		return false
	}
	submit := modal.submit
	modal.Close()
	if submit != nil {
		submit(values)
	}
	return true
}

// Typed acts on a character typed: it goes in the focused field at its
// cursor; in a choice, a letter picks the next choice starting with it,
// and space opens the list, or steps a stepper.
func (modal *Modal) Typed(character rune) {
	modal.typeText(string(character))
}

// typeText puts text in the focused field, as typed or pasted.
func (modal *Modal) typeText(typed string) {
	if !modal.IsOpen() || len(modal.edits) == 0 {
		return
	}
	if modal.ListOpen() {
		for _, character := range typed {
			if character == ' ' {
				modal.pickHovered()
				return
			}
			modal.hoverByLetter(character)
		}
		return
	}
	field := modal.form.Fields[modal.focus]
	if field.Kind == Checklist {
		if strings.ContainsRune(typed, ' ') {
			modal.OpenList()
		}
		return
	}
	if field.Kind == Choice {
		for _, character := range typed {
			switch {
			case character == ' ' && field.Picker == Stepper:
				modal.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
			case character == ' ':
				modal.OpenList()
				return
			default:
				modal.pickByLetter(character)
			}
		}
		return
	}
	typed = strings.Map(func(character rune) rune {
		if unicode.IsControl(character) {
			return -1
		}
		return character
	}, typed)
	modal.edited(func(edited *textedit.Text) { edited.Type(typed) })
}

// edited makes a change to the focused text field, and clears its problem
// when the text changed.
func (modal *Modal) edited(change func(edited *textedit.Text)) {
	edited := modal.edits[modal.focus]
	before := edited.String()
	change(edited)
	if edited.String() != before {
		modal.problems[modal.focus] = ""
	}
}

// pickByLetter picks the next choice, after the one picked, that starts
// with a letter.
func (modal *Modal) pickByLetter(character rune) {
	choices := modal.form.Fields[modal.focus].Choices
	if next := nextByLetter(choices, indexOf(choices, modal.Text(modal.focus)), character); next >= 0 {
		modal.setChoice(choices[next])
	}
}

// hoverByLetter lights the next option in the open list that starts
// with a letter.
func (modal *Modal) hoverByLetter(character rune) {
	choices := modal.form.Fields[modal.dropped].Choices
	if next := nextByLetter(choices, modal.hovered, character); next >= 0 {
		modal.hovered = next
	}
}

// nextByLetter is the next choice after current that starts with a
// letter, round again, or -1.
func nextByLetter(choices []string, current int, character rune) int {
	letter := unicode.ToLower(character)
	for step := 1; step <= len(choices); step++ {
		candidate := (current + step + len(choices)) % len(choices)
		if first := []rune(choices[candidate]); len(first) > 0 && unicode.ToLower(first[0]) == letter {
			return candidate
		}
	}
	return -1
}

func indexOf(choices []string, value string) int {
	for index, choice := range choices {
		if choice == value {
			return index
		}
	}
	return -1
}

func (modal *Modal) setChoice(value string) {
	modal.edits[modal.focus].SetText(value)
	modal.problems[modal.focus] = ""
}

// Key acts on a key: Escape closes, Enter runs, Tab and the arrows up and
// down move between fields, and the rest edit the focused field or, in a
// choice, ← → pick another. In a text field Shift selects as the caret
// moves, and Control moves or deletes by words; see shortcut for the
// Control letters.
func (modal *Modal) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if !modal.IsOpen() {
		return
	}
	if modifiers.Control && modal.shortcut(key, modifiers) {
		return
	}
	if modal.ListOpen() {
		modal.listKey(key, modifiers)
		return
	}
	if key == ebiten.KeyArrowDown && modifiers.Alt && len(modal.edits) > 0 {
		modal.OpenCalendar(modal.focus)
		return
	}
	switch key {
	case ebiten.KeyEscape:
		modal.Close()
		return
	case ebiten.KeyF1:
		if modal.form.Help != nil {
			modal.form.Help()
		}
		return
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		modal.Submit()
		return
	case ebiten.KeyTab:
		if modifiers.Shift {
			modal.moveFocus(-1)
		} else {
			modal.moveFocus(1)
		}
		return
	case ebiten.KeyArrowDown:
		modal.moveFocus(1)
		return
	case ebiten.KeyArrowUp:
		modal.moveFocus(-1)
		return
	}
	if len(modal.edits) == 0 {
		return
	}
	field := modal.form.Fields[modal.focus]
	if field.Kind == Choice {
		if count := len(field.Choices); count > 0 {
			current := indexOf(field.Choices, modal.Text(modal.focus))
			switch key {
			case ebiten.KeyArrowLeft:
				modal.setChoice(field.Choices[(current-1+count)%count])
			case ebiten.KeyArrowRight:
				modal.setChoice(field.Choices[(current+1)%count])
			}
		}
		return
	}
	if field.Kind == Checklist {
		return
	}
	shift, control := modifiers.Shift, modifiers.Control
	modal.edited(func(edited *textedit.Text) {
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

// shortcut acts on a Control key, saying whether it was one: in a text
// field Control+A selects all, C copies the selection, X cuts it, V pastes
// in its place, Z undoes and Shift+Z or Y redoes. Pasted text goes on one
// line, as a field has no line breaks; in a choice it picks as typed.
// Control with the arrows, Home, End, Backspace and Delete is for Key.
func (modal *Modal) shortcut(key ebiten.Key, modifiers pixframe.Modifiers) bool {
	switch key {
	case ebiten.KeyArrowLeft, ebiten.KeyArrowRight, ebiten.KeyHome, ebiten.KeyEnd,
		ebiten.KeyBackspace, ebiten.KeyDelete:
		return false
	}
	if modal.ListOpen() || len(modal.edits) == 0 {
		return true
	}
	if key == ebiten.KeyO {
		modal.Browse(modal.focus)
		return true
	}
	if modal.form.Fields[modal.focus].picks() {
		if key == ebiten.KeyV {
			modal.typeText(oneLine(modal.kit.Paste()))
		}
		return true
	}
	modal.edited(func(edited *textedit.Text) {
		switch key {
		case ebiten.KeyA:
			edited.SelectAll()
		case ebiten.KeyC:
			if edited.HasSelection() {
				modal.kit.Copy(edited.SelectedText(), nil)
			}
		case ebiten.KeyX:
			if edited.HasSelection() {
				modal.kit.Copy(edited.Cut(), nil)
			}
		case ebiten.KeyV:
			edited.Paste(oneLine(modal.kit.Paste()))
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

// oneLine is pasted text on one line, without control characters.
func oneLine(pasted string) string {
	return strings.Join(strings.Fields(strings.Map(func(character rune) rune {
		if unicode.IsControl(character) && !unicode.IsSpace(character) {
			return -1
		}
		return character
	}, pasted)), " ")
}

func pick(first bool, yes textedit.Motion, no textedit.Motion) textedit.Motion {
	if first {
		return yes
	}
	return no
}

// moveFocus moves to another field, wrapping round, and checks the one
// left, so what is wrong shows as soon as it is left.
func (modal *Modal) moveFocus(by int) {
	count := len(modal.edits)
	if count == 0 {
		return
	}
	left := modal.focus
	if modal.Text(left) != "" {
		_, modal.problems[left] = Check(modal.form.Fields[left], modal.Text(left))
	}
	modal.focus = (modal.focus + by + count) % count
}

// update runs while the form is the top overlay.
func (modal *Modal) update() {
	if modal.quiet > 0 {
		modal.quiet--
		ebiten.AppendInputChars(nil) // read and let go
	} else {
		for _, character := range ebiten.AppendInputChars(nil) {
			modal.Typed(character)
		}
	}
	modifiers := pixframe.HeldModifiers()
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyTab,
		ebiten.KeyA, ebiten.KeyC, ebiten.KeyX, ebiten.KeyV, ebiten.KeyZ, ebiten.KeyY, ebiten.KeyO, ebiten.KeyF1} {
		if inpututil.IsKeyJustPressed(key) {
			modal.Key(key, modifiers)
			if !modal.IsOpen() {
				return
			}
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight,
		ebiten.KeyHome, ebiten.KeyEnd, ebiten.KeyBackspace, ebiten.KeyDelete} {
		if repeated(key) {
			modal.Key(key, modifiers)
		}
	}
	modal.Pointer(stdimage.Pt(ebiten.CursorPosition()),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft),
		modifiers)
}

// Pointer acts on the mouse: moving over an open list lights an option,
// and a press clicks (see click). The form acts on the press, not the
// release. Moving while a press in a text field is held selects from where
// it began.
func (modal *Modal) Pointer(point stdimage.Point, pressed bool, released bool, modifiers pixframe.Modifiers) {
	if !modal.IsOpen() {
		return
	}
	modal.ticks++
	if modal.dragging && !pressed && point != modal.pointer {
		modal.edits[modal.focus].SetCaret(modal.offsetAt(modal.focus, point), true)
	}
	if released {
		modal.dragging = false
	}
	if point != modal.pointer && modal.ListOpen() {
		if option := modal.optionAt(point); option >= 0 {
			modal.hovered = option
		}
	}
	modal.pointer = point
	if pressed {
		modal.click(point, modifiers.Shift)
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

// click acts on a click: on a field it focuses it, the caret where the
// click was (extend, as Shift does, selects to there, and a second click
// on the same place soon after selects the word), or on a choice opens its
// list; on an option in the list it
// picks it, and anywhere else closes the list. On a button it runs or
// cancels. A click outside leaves the form open, as what was typed would
// be lost.
func (modal *Modal) click(point stdimage.Point, extend bool) {
	if !modal.IsOpen() {
		return
	}
	if modal.ListOpen() {
		if option := modal.optionAt(point); option >= 0 {
			modal.hovered = option
			modal.pickHovered()
			return
		}
		dropped := modal.dropped
		modal.dropped = -1
		if point.In(modal.layOut().fields[dropped]) {
			return // a second click on the choice closes its list
		}
	}
	layout := modal.layOut()
	switch {
	case point.In(layout.submit):
		modal.Submit()
		return
	case point.In(layout.cancel):
		modal.Close()
		return
	case point.In(layout.help):
		modal.form.Help()
		return
	}
	for index, box := range layout.fields {
		if !point.In(box) {
			continue
		}
		if point.In(modal.browseBox(index, box)) {
			modal.moveFocus(index - modal.focus)
			modal.Browse(index)
			return
		}
		if index != modal.focus {
			modal.moveFocus(index - modal.focus)
			modal.lastClick = -doubleClickTicks
		}
		if field := modal.form.Fields[index]; field.Kind == Checklist {
			modal.OpenList()
			return
		} else if field.Kind == Choice {
			switch {
			case field.Picker != Stepper:
				modal.OpenList()
			case point.X < box.Min.X+box.Dx()/2:
				modal.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{}) // the left half steps back
			default:
				modal.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
			}
			return
		}
		edited, offset := modal.edits[index], modal.offsetAt(index, point)
		if !extend && offset == modal.lastPlace && modal.ticks-modal.lastClick <= doubleClickTicks {
			edited.SelectWord(offset)
			modal.lastClick = -doubleClickTicks
			return
		}
		edited.SetCaret(offset, extend)
		modal.lastClick, modal.lastPlace = modal.ticks, offset
		modal.dragging = true
		return
	}
}

// offsetAt is the offset in a text field's text nearest a point.
func (modal *Modal) offsetAt(index int, point stdimage.Point) int {
	box := modal.layOut().fields[index]
	column := modal.scrolled(index, box) + int(math.Round((float64(point.X-box.Min.X)-modal.inset())/modal.character()))
	return byteOffset(modal.Text(index), column)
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

// column is the column, counted in runes, of an offset in a text.
func column(value string, offset int) int { return utf8.RuneCountInString(value[:offset]) }

// inField says whether a point is on a field that takes text, for the
// text cursor.
func (modal *Modal) inField(point stdimage.Point) bool {
	if !modal.IsOpen() {
		return false
	}
	for index, box := range modal.layOut().fields {
		if point.In(box) && !modal.form.Fields[index].picks() {
			return true
		}
	}
	return false
}

// browses says whether a field picks its value elsewhere: with Browse,
// or a calendar.
func (modal *Modal) browses(index int) bool {
	field := modal.form.Fields[index]
	_, dated := field.calendar()
	return (field.Browse != nil || dated) && !field.picks()
}

// calendarAt says whether a field's button opens its calendar: it has
// one, and no Browse of the app's.
func (modal *Modal) calendarAt(index int) bool {
	field := modal.form.Fields[index]
	_, dated := field.calendar()
	return dated && field.Browse == nil && !field.picks()
}

// Browse calls a field's Browse, if it has one, with its text; what it
// puts back replaces the text, while the same form is open. A field with
// a calendar and no Browse opens its calendar.
func (modal *Modal) Browse(index int) {
	if !modal.IsOpen() || index < 0 || index >= len(modal.edits) || !modal.browses(index) {
		return
	}
	if modal.calendarAt(index) {
		modal.OpenCalendar(index)
		return
	}
	form := modal.form
	modal.form.Fields[index].Browse(modal.Text(index), func(value string) {
		if modal.form != form {
			return
		}
		modal.edits[index].SetText(value)
		modal.edits[index].Move(textedit.TextEnd, false)
		modal.problems[index] = ""
	})
}

// OpenCalendar opens a field's calendar beneath it, on the days the field
// holds when they read as days, and focuses the field. What is picked is
// written in it, while the same form is open. A field with no calendar
// does nothing.
func (modal *Modal) OpenCalendar(index int) {
	if !modal.IsOpen() || index < 0 || index >= len(modal.edits) || !modal.calendarAt(index) {
		return
	}
	options, _ := modal.form.Fields[index].calendar()
	current := modal.Text(index)
	switch options.Mode {
	case datepicker.Single:
		if day, err := datepicker.Parse(current); err == nil {
			options.Value = day
		}
	case datepicker.Range:
		if first, last, err := parseRange(current); err == nil {
			options.First, options.Last = first, last
		}
	case datepicker.Multiple:
		if days, err := parseDates(current); err == nil {
			options.Dates = days
		}
	}
	form := modal.form
	options.Show = datepicker.Beneath
	options.Under = func() stdimage.Rectangle {
		if modal.form != form {
			return stdimage.Rectangle{}
		}
		return modal.layOut().fields[index]
	}
	modal.focus = index
	modal.dates.Open(options, func(selection datepicker.Selection) {
		if modal.form != form {
			return
		}
		modal.edits[index].SetText(selection.Text())
		modal.edits[index].Move(textedit.TextEnd, false)
		modal.problems[index] = ""
	})
}

// browseMark is on the button at the end of a field that browses.
const browseMark = "…"

// browseBox is the button at the end of a field that browses, or empty: a
// square for a calendar's icon.
func (modal *Modal) browseBox(index int, box stdimage.Rectangle) stdimage.Rectangle {
	if !modal.browses(index) {
		return stdimage.Rectangle{}
	}
	width := int(text.Advance(browseMark, *modal.face) + 2*modal.inset())
	if modal.calendarAt(index) {
		width = box.Dy()
	}
	return stdimage.Rect(box.Max.X-width, box.Min.Y, box.Max.X, box.Max.Y)
}

// geometry -----------------------------------------------------------

func (modal *Modal) scale() float64 { return modal.kit.Factor() }

func (modal *Modal) lineHeight() float64 {
	metrics := (*modal.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
}

func (modal *Modal) textHeight() float64 {
	metrics := (*modal.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

func (modal *Modal) character() float64 { return text.Advance("0", *modal.mono) }

func (modal *Modal) padding() float64 { return 16 * modal.scale() }

// inset is the space left of a field's text in its box.
func (modal *Modal) inset() float64 { return 6 * modal.scale() }

// layout is where the parts of a form are.
type layout struct {
	box       stdimage.Rectangle
	title     []string
	text      []string
	textTop   float64
	labelLeft float64
	// description is the focused field's description, wrapped, and where
	// it starts: under the fields, in room kept for the longest one.
	description    []string
	descriptionTop float64
	fields         []stdimage.Rectangle
	problemTop     []float64
	submit         stdimage.Rectangle
	cancel         stdimage.Rectangle
	// help is the Help button, at the left; empty when the form has none.
	help    stdimage.Rectangle
	hintTop float64
}

// layOut places the form: its title, a row per field with its problem
// under it when it has one, then the buttons, centred in the bounds.
func (modal *Modal) layOut() layout {
	bounds := stdimage.Rect(0, 0, int(1024*modal.scale()), int(768*modal.scale()))
	if modal.Bounds != nil {
		if given := modal.Bounds(); !given.Empty() {
			bounds = given
		}
	}
	face := *modal.face
	labelWidth := 0.0
	for _, field := range modal.form.Fields {
		labelWidth = max(labelWidth, text.Advance(modal.label(field), face))
	}
	width := min(max(560*modal.scale(), labelWidth+2*modal.padding()+40*modal.character()), float64(bounds.Dx())-40*modal.scale())
	line := modal.lineHeight()
	row := line + 8*modal.scale()

	// The title wraps to the box, so a long one grows the form downwards.
	textWidth := width - 2*modal.padding()
	title := strings.Split(widgets.WrapWords(modal.form.Title, textWidth, face), "\n")
	titleHeight := float64(len(title)) * line
	var paragraphs []string
	if modal.form.Text != "" {
		paragraphs = strings.Split(widgets.WrapWords(modal.form.Text, textWidth, face), "\n")
		titleHeight += line / 2
	}
	textHeight := float64(len(paragraphs)) * line
	descriptionLines := 0
	var description []string
	for index, field := range modal.form.Fields {
		if field.Description == "" {
			continue
		}
		wrapped := strings.Split(widgets.WrapWords(field.Description, textWidth, face), "\n")
		descriptionLines = max(descriptionLines, len(wrapped))
		if index == modal.focus {
			description = wrapped
		}
	}
	descriptionHeight := float64(descriptionLines) * line
	if descriptionLines > 0 {
		descriptionHeight += row / 2
	}
	height := modal.padding() + titleHeight + textHeight + row/2 + descriptionHeight
	for _, problem := range modal.problems {
		height += row
		if problem != "" {
			height += line
		}
	}
	height += row/2 + row + line + modal.padding() // the buttons and the hint

	left := float64(bounds.Min.X) + (float64(bounds.Dx())-width)/2
	top := float64(bounds.Min.Y) + max(0, (float64(bounds.Dy())-height)/3)
	result := layout{
		box:         stdimage.Rect(int(left), int(top), int(left+width), int(top+height)),
		title:       title,
		text:        paragraphs,
		textTop:     top + modal.padding() + titleHeight,
		labelLeft:   left + modal.padding(),
		description: description,
	}
	fieldLeft := left + modal.padding() + labelWidth + modal.padding()
	fieldRight := left + width - modal.padding()
	y := top + modal.padding() + titleHeight + textHeight + row/2
	for _, problem := range modal.problems {
		result.fields = append(result.fields, stdimage.Rect(int(fieldLeft), int(y), int(fieldRight), int(y+line)))
		y += row
		result.problemTop = append(result.problemTop, y-row+line)
		if problem != "" {
			y += line
		}
	}
	result.descriptionTop = y
	y += descriptionHeight
	y += row / 2
	buttonWidth := text.Advance(modal.submitName(), face) + 4*modal.inset()
	cancelWidth := text.Advance("Cancel", face) + 4*modal.inset()
	result.cancel = stdimage.Rect(int(fieldRight-cancelWidth), int(y), int(fieldRight), int(y+line))
	result.submit = stdimage.Rect(int(fieldRight-cancelWidth-modal.padding()-buttonWidth), int(y), int(fieldRight-cancelWidth-modal.padding()), int(y+line))
	if modal.form.Help != nil {
		helpWidth := text.Advance(helpName, face) + 4*modal.inset()
		result.help = stdimage.Rect(int(result.labelLeft), int(y), int(result.labelLeft+helpWidth), int(y+line))
	}
	result.hintTop = y + row
	return result
}

// listBox is where the open list is: under its field, or over it when
// there is no room below.
func (modal *Modal) listBox() stdimage.Rectangle {
	field := modal.layOut().fields[modal.dropped]
	height := int(float64(len(modal.form.Fields[modal.dropped].Choices)) * modal.lineHeight())
	box := stdimage.Rect(field.Min.X, field.Max.Y+1, field.Max.X, field.Max.Y+1+height)
	if modal.Bounds != nil {
		if bounds := modal.Bounds(); !bounds.Empty() && box.Max.Y > bounds.Max.Y {
			box = stdimage.Rect(field.Min.X, field.Min.Y-1-height, field.Max.X, field.Min.Y-1)
		}
	}
	return box
}

// optionAt is the option of the open list at a point, or -1.
func (modal *Modal) optionAt(point stdimage.Point) int {
	if !modal.ListOpen() {
		return -1
	}
	box := modal.listBox()
	if !point.In(box) {
		return -1
	}
	option := int(float64(point.Y-box.Min.Y) / modal.lineHeight())
	if option >= len(modal.form.Fields[modal.dropped].Choices) {
		return -1
	}
	return option
}

// requiredMark follows a required field's label.
const requiredMark = " *"

// label is a field's label as it is drawn, with the required mark.
func (modal *Modal) label(field Field) string {
	if field.Required {
		return field.Label + requiredMark
	}
	return field.Label
}

// hint is the line under the buttons: the keys, and what the star means
// when a field has one.
func (modal *Modal) hint() string {
	hint := "Enter: " + strings.ToLower(modal.submitName()) + " · Tab: next field · Esc: cancel"
	if len(modal.edits) > 0 && modal.calendarAt(modal.focus) {
		hint += " · alt+↓: calendar"
	} else if len(modal.edits) > 0 && modal.browses(modal.focus) {
		hint += " · ctrl+o: browse"
	}
	if modal.form.Help != nil {
		hint += " · F1: help"
	}
	for _, field := range modal.form.Fields {
		if field.Required {
			return hint + " · *: needed"
		}
	}
	return hint
}

// helpName is the Help button's name.
const helpName = "Help"

func (modal *Modal) submitName() string {
	if modal.form.Submit != "" {
		return modal.form.Submit
	}
	return "OK"
}

// scrolled is the first character shown in a field, so its caret shows.
func (modal *Modal) scrolled(index int, box stdimage.Rectangle) int {
	room := float64(box.Dx()) - 2*modal.inset()
	if browse := modal.browseBox(index, box); !browse.Empty() {
		room -= float64(browse.Dx())
	}
	columns := max(1, int(room/modal.character()))
	return max(0, modal.caretColumn(index)-columns+1)
}

// caretColumn is the column of a field's caret.
func (modal *Modal) caretColumn(index int) int {
	edited := modal.edits[index]
	return column(edited.String(), edited.Caret())
}

// drawing ------------------------------------------------------------

// draw dims the window and draws the form.
func (modal *Modal) draw(screen *ebiten.Image) {
	theme := modal.kit.Theme
	layout := modal.layOut()
	fill(screen, screen.Bounds(), theme.Overlay)
	border := int(max(1, math.Round(modal.scale())))
	fill(screen, layout.box.Inset(-border), theme.Border)
	fill(screen, layout.box, theme.HeaderBackground)
	for index, title := range layout.title {
		modal.drawText(screen, title, layout.labelLeft, float64(layout.box.Min.Y)+modal.padding()+float64(index)*modal.lineHeight(), theme.Text)
	}
	for index, paragraph := range layout.text {
		modal.drawText(screen, paragraph, layout.labelLeft, layout.textTop+float64(index)*modal.lineHeight(), theme.Text)
	}
	for index, description := range layout.description {
		modal.drawText(screen, description, layout.labelLeft, layout.descriptionTop+float64(index)*modal.lineHeight(), theme.Dim)
	}

	for index, field := range modal.form.Fields {
		box := layout.fields[index]
		top := float64(box.Min.Y)
		modal.drawText(screen, field.Label, layout.labelLeft, top, theme.Dim)
		if field.Required {
			modal.drawText(screen, requiredMark, layout.labelLeft+text.Advance(field.Label, *modal.face), top, theme.Accent)
		}
		edge := theme.Border
		if index == modal.focus {
			edge = theme.Accent
		}
		if modal.problems[index] != "" {
			edge = theme.Problem
		}
		fill(screen, box.Inset(-border), edge)
		fill(screen, box, theme.Background)
		canvas := screen.SubImage(box).(*ebiten.Image)
		textLeft := float64(box.Min.X) + modal.inset()
		value := modal.Text(index)
		switch {
		case field.Kind == Choice && field.Picker == Stepper:
			modal.drawText(canvas, "‹ "+value+" ›", textLeft, top, theme.Text)
		case field.Kind == Choice || field.Kind == Checklist:
			if field.Kind == Checklist {
				value = pickedSummary(field.Choices, splitPicked(value))
			}
			modal.drawText(canvas, value, textLeft, top, theme.Text)
			arrow := "▼"
			modal.drawText(canvas, arrow, float64(box.Max.X)-modal.inset()-text.Advance(arrow, *modal.face), top, theme.Dim)
		case value == "" && field.Hint != "":
			modal.drawText(canvas, field.Hint, textLeft, top, faint(theme.Dim, theme.Background))
		default:
			start := modal.scrolled(index, box)
			if from, to := modal.edits[index].Selection(); from != to && index == modal.focus {
				left := textLeft + float64(column(value, from)-start)*modal.character()
				right := textLeft + float64(column(value, to)-start)*modal.character()
				fill(canvas, stdimage.Rect(int(left), int(top+2*modal.scale()), int(right), int(top+modal.lineHeight()-2*modal.scale())), theme.Selection)
			}
			modal.drawTextIn(canvas, string([]rune(value)[start:]), *modal.mono, textLeft, top, theme.Text)
		}
		if browse := modal.browseBox(index, box); !browse.Empty() {
			fill(screen, browse, theme.Raised)
			if modal.calendarAt(index) {
				datepicker.DrawIcon(screen, browse, modal.scale(), theme.Text)
			} else {
				modal.drawText(screen, browseMark, float64(browse.Min.X)+modal.inset(), top, theme.Text)
			}
		}
		if index == modal.focus && !field.picks() {
			x := textLeft + float64(modal.caretColumn(index)-modal.scrolled(index, box))*modal.character()
			fill(canvas, stdimage.Rect(int(x), int(top+2*modal.scale()), int(x)+border, int(top+modal.lineHeight()-2*modal.scale())), theme.Text)
		}
		if problem := modal.problems[index]; problem != "" {
			modal.drawText(screen, problem, float64(box.Min.X), layout.problemTop[index], theme.Problem)
		}
	}

	for _, button := range []struct {
		box  stdimage.Rectangle
		name string
		main bool
	}{{layout.submit, modal.submitName(), true}, {layout.cancel, "Cancel", false}, {layout.help, helpName, false}} {
		if button.box.Empty() {
			continue
		}
		edge := theme.Border
		if button.main {
			edge = theme.Accent
		}
		fill(screen, button.box.Inset(-border), edge)
		fill(screen, button.box, theme.Raised)
		width := text.Advance(button.name, *modal.face)
		modal.drawText(screen, button.name, float64(button.box.Min.X)+(float64(button.box.Dx())-width)/2, float64(button.box.Min.Y), theme.Text)
	}
	modal.drawText(screen, modal.hint(), layout.labelLeft, layout.hintTop, theme.Dim)
	if modal.ListOpen() {
		modal.drawList(screen)
	}
}

// drawList draws the open list over the form: the lit option on the
// selection colour, the value picked marked.
func (modal *Modal) drawList(screen *ebiten.Image) {
	theme := modal.kit.Theme
	box := modal.listBox()
	border := int(max(1, math.Round(modal.scale())))
	fill(screen, box.Inset(-border), theme.Accent)
	fill(screen, box, theme.Raised)
	current := modal.Text(modal.dropped)
	field := modal.form.Fields[modal.dropped]
	picked := splitPicked(current)
	for index, choice := range field.Choices {
		top := float64(box.Min.Y) + float64(index)*modal.lineHeight()
		if index == modal.hovered {
			fill(screen, stdimage.Rect(box.Min.X, int(top), box.Max.X, int(top+modal.lineHeight())), theme.ListSelected)
		}
		mark := "  "
		if choice == current || (field.Kind == Checklist && slices.Contains(picked, choice)) {
			mark = "√ "
		}
		modal.drawText(screen, mark+choice, float64(box.Min.X)+modal.inset(), top, theme.Text)
	}
}

// pickedSummary is a closed checklist's text: all of them, none, or how
// many and which.
func pickedSummary(choices []string, picked []string) string {
	switch len(picked) {
	case len(choices):
		return fmt.Sprintf("all %d", len(choices))
	case 0:
		return "none"
	}
	return fmt.Sprintf("%d of %d: %s", len(picked), len(choices), strings.Join(picked, ", "))
}

func (modal *Modal) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	modal.drawTextIn(screen, value, *modal.face, left, top, colour)
}

func (modal *Modal) drawTextIn(screen *ebiten.Image, value string, face text.Face, left float64, top float64, colour color.Color) {
	options := &modal.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top+(modal.lineHeight()-modal.textHeight())/2))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, face, options)
}

// faint is a colour halfway to the background, for a hint that must not
// read as typed.
func faint(colour color.Color, background color.Color) color.Color {
	red, green, blue, _ := colour.RGBA()
	backRed, backGreen, backBlue, _ := background.RGBA()
	mix := func(front uint32, back uint32) uint8 { return uint8((front*2 + back*3) / 5 >> 8) }
	return color.RGBA{R: mix(red, backRed), G: mix(green, backGreen), B: mix(blue, backBlue), A: 0xff}
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
