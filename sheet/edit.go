package sheet

import (
	"slices"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/textedit"
)

// editable says whether a row's value can be changed here.
func (sheet *Sheet) editable(index int) bool {
	return index >= 0 && index < len(sheet.entries) && !sheet.entries[index].ReadOnly
}

// setValue makes a value a row's, telling OnChange when it changed.
func (sheet *Sheet) setValue(index int, value string) {
	entry := sheet.entries[index]
	entry.problem = ""
	if value == entry.Value {
		return
	}
	entry.Value = value
	sheet.writeBack(entry)
	if sheet.OnChange != nil {
		sheet.OnChange(entry.path, value)
	}
}

// Activate acts on the row marked, as Enter does: a typed value opens
// its field, all selected; a choice or a checklist opens its list; a
// toggle flips; a group folds or opens; "+ Add" adds an item.
func (sheet *Sheet) Activate() {
	index := sheet.marked
	if index < 0 || index >= len(sheet.entries) {
		return
	}
	marked := sheet.entries[index]
	switch {
	case marked.adder:
		sheet.Add(marked.parent.path)
		return
	case marked.folds():
		sheet.fold(marked, !marked.open)
		return
	case !sheet.editable(index):
		return
	}
	switch marked.Kind {
	case Toggle:
		sheet.flip(index)
	case Choice, Checklist:
		sheet.openList(index)
	case Colour:
		sheet.openColour(index)
	default:
		sheet.openField(index, marked.effective(), true)
	}
}

// fold opens or folds a group, keeping its heading marked.
func (sheet *Sheet) fold(group *entry, open bool) {
	if !sheet.commitOpen() {
		return
	}
	group.open = open
	sheet.flatten()
	sheet.markRow(slices.Index(sheet.entries, group))
}

// flip turns a toggle from yes to no, or from no (or empty) to yes.
func (sheet *Sheet) flip(index int) {
	value := Yes
	if sheet.entries[index].effective() == Yes {
		value = No
	}
	sheet.setValue(index, value)
}

// openField opens a typed row's field on a text, all selected or with
// the caret at its end. A field open elsewhere is committed first; if it
// can't be, it stays open.
func (sheet *Sheet) openField(index int, value string, selectAll bool) {
	if !sheet.commitOpen() {
		return
	}
	sheet.markRow(index)
	sheet.editing = index
	sheet.field = textedit.New(value)
	sheet.field.Move(textedit.TextEnd, false)
	if selectAll {
		sheet.field.SelectAll()
	}
}

// closeField closes the field without committing.
func (sheet *Sheet) closeField() {
	sheet.editing = -1
	sheet.field = nil
}

// commitField checks what the field holds and, when it is right, makes it
// the row's value and closes the field, saying so. When it is wrong, the
// problem shows under the row and the field stays open.
func (sheet *Sheet) commitField() bool {
	if sheet.editing < 0 {
		return true
	}
	entry := sheet.entries[sheet.editing]
	value, problem := entry.check(sheet.field.String())
	if problem != "" {
		entry.problem = problem
		return false
	}
	index := sheet.editing
	sheet.closeField()
	sheet.setValue(index, value)
	return true
}

// cancelField closes the field and puts back what the row held.
func (sheet *Sheet) cancelField() {
	if sheet.editing >= 0 {
		sheet.entries[sheet.editing].problem = ""
	}
	sheet.closeField()
}

// commitOpen commits an open field and closes an open list, saying
// whether nothing is left open.
func (sheet *Sheet) commitOpen() bool {
	sheet.closeList()
	return sheet.commitField()
}

// openList opens a choice's or a checklist's list under its value, its
// value lit, or the first option.
func (sheet *Sheet) openList(index int) {
	if !sheet.commitOpen() {
		return
	}
	sheet.markRow(index)
	entry := sheet.entries[index]
	sheet.dropped = index
	sheet.option = max(0, slices.Index(entry.Choices, entry.effective()))
}

// closeList closes the open list.
func (sheet *Sheet) closeList() { sheet.dropped = -1 }

// pickOption acts on the option lit: a choice takes it and its list
// closes; a checklist ticks it or unticks it, and its list stays open.
func (sheet *Sheet) pickOption() {
	if sheet.dropped < 0 {
		return
	}
	index := sheet.dropped
	entry := sheet.entries[index]
	if sheet.option < 0 || sheet.option >= len(entry.Choices) {
		return
	}
	choice := entry.Choices[sheet.option]
	if entry.Kind == Checklist {
		picked := sheet.Values().Picked(entry.path)
		var kept []string
		for _, each := range entry.Choices {
			if (each == choice) != slices.Contains(picked, each) {
				kept = append(kept, each)
			}
		}
		sheet.setValue(index, form.JoinPicked(kept...))
		return
	}
	sheet.closeList()
	sheet.setValue(index, choice)
}

// markRow marks a row and scrolls to it.
func (sheet *Sheet) markRow(index int) {
	if len(sheet.entries) == 0 {
		sheet.marked = -1
		return
	}
	sheet.marked = min(max(index, 0), len(sheet.entries)-1)
	sheet.keepShown(sheet.marked)
}

// nextTyped is the next row after one, by direction, whose value is typed
// and editable, round again; -1 when there is none.
func (sheet *Sheet) nextTyped(from int, direction int) int {
	count := len(sheet.entries)
	for step := 1; step <= count; step++ {
		candidate := ((from+direction*step)%count + count) % count
		if sheet.editable(candidate) && sheet.entries[candidate].typed() {
			return candidate
		}
	}
	return -1
}

// Escape closes what is open, one thing a press: a list, a field (its
// value put back), a find (cleared), then the sheet lets the keys go. It
// says whether it closed something.
func (sheet *Sheet) Escape() bool {
	switch {
	case sheet.picking >= 0:
		sheet.cancelColour()
	case sheet.dropped >= 0:
		sheet.closeList()
	case sheet.editing >= 0:
		sheet.cancelField()
	case sheet.finding || sheet.Query() != "":
		sheet.finding = false
		sheet.Find("")
	case sheet.focused:
		sheet.focused = false
	default:
		return false
	}
	return true
}

// Typed acts on a character: in a field it is typed; in a list a letter
// lights the next option with it and space picks; on a row, space flips a
// toggle or opens a list, a letter picks the next choice with it, and on a
// typed row a character opens its field and starts it afresh.
func (sheet *Sheet) Typed(character rune) {
	if unicode.IsControl(character) {
		return
	}
	switch {
	case sheet.finding:
		sheet.found(func(query *textedit.Text) { query.Type(string(character)) })
	case sheet.editing >= 0:
		sheet.edited(func(edited *textedit.Text) { edited.Type(string(character)) })
	case sheet.dropped >= 0:
		if character == ' ' {
			sheet.pickOption()
			return
		}
		if next := nextByLetter(sheet.entries[sheet.dropped].Choices, sheet.option, character); next >= 0 {
			sheet.option = next
		}
	case sheet.editable(sheet.marked):
		entry := sheet.entries[sheet.marked]
		switch {
		case (entry.folds() || entry.adder) && character == ' ':
			sheet.Activate()
		case entry.Kind == Toggle && character == ' ':
			sheet.flip(sheet.marked)
		case (entry.Kind == Choice || entry.Kind == Checklist) && character == ' ':
			sheet.openList(sheet.marked)
		case entry.Kind == Choice:
			if next := nextByLetter(entry.Choices, slices.Index(entry.Choices, entry.Value), character); next >= 0 {
				sheet.setValue(sheet.marked, entry.Choices[next])
			}
		case (entry.typed() || entry.Kind == Colour) && character != ' ':
			sheet.openField(sheet.marked, string(character), false)
		}
	}
}

// nextByLetter is the next choice after current that starts with a
// letter, round again, or -1.
func nextByLetter(choices []string, current int, character rune) int {
	letter := unicode.ToLower(character)
	for step := 1; step <= len(choices); step++ {
		candidate := ((current+step)%len(choices) + len(choices)) % len(choices)
		if first := []rune(choices[candidate]); len(first) > 0 && unicode.ToLower(first[0]) == letter {
			return candidate
		}
	}
	return -1
}

// edited makes a change to the field, and clears the row's problem when
// its text changed.
func (sheet *Sheet) edited(change func(edited *textedit.Text)) {
	before := sheet.field.String()
	change(sheet.field)
	if sheet.field.String() != before {
		sheet.entries[sheet.editing].problem = ""
	}
}

// Key acts on a key. With nothing open: ↑ ↓, page up and down, Home and
// End mark a row, Enter acts on it, Tab marks the next. In a list: ↑ ↓,
// Home and End light an option, Enter picks it (closing a checklist's).
// In a field: Enter commits, Tab commits and opens the next typed row
// (Shift+Tab the one before), ↑ ↓ commit and mark another row, and the
// rest edit as in a form's field. Escape is Escape's.
func (sheet *Sheet) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if key == ebiten.KeyEscape {
		sheet.Escape()
		return
	}
	if key == ebiten.KeyF && modifiers.Control {
		sheet.StartFind()
		return
	}
	if key == ebiten.KeyArrowDown && modifiers.Alt && !sheet.finding && sheet.dropped < 0 {
		index := sheet.marked
		if sheet.editing >= 0 {
			index = sheet.editing
		}
		sheet.openCalendar(index)
		return
	}
	switch {
	case sheet.finding:
		sheet.findKey(key, modifiers)
	case sheet.dropped >= 0:
		sheet.listKey(key)
	case sheet.editing >= 0:
		sheet.fieldKey(key, modifiers)
	default:
		sheet.rowKey(key, modifiers)
	}
}

// findKey edits the find field; Enter, ↓ and Tab leave it for the rows
// it found.
func (sheet *Sheet) findKey(key ebiten.Key, modifiers pixframe.Modifiers) {
	switch key {
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyArrowDown, ebiten.KeyTab:
		sheet.finding = false
		sheet.markRow(0)
		return
	}
	control, shift := modifiers.Control, modifiers.Shift
	sheet.found(func(query *textedit.Text) {
		switch key {
		case ebiten.KeyArrowLeft:
			query.Move(pick(control, textedit.WordLeft, textedit.Left), shift)
		case ebiten.KeyArrowRight:
			query.Move(pick(control, textedit.WordRight, textedit.Right), shift)
		case ebiten.KeyHome:
			query.Move(textedit.TextStart, shift)
		case ebiten.KeyEnd:
			query.Move(textedit.TextEnd, shift)
		case ebiten.KeyBackspace:
			query.Backspace()
		case ebiten.KeyDelete:
			query.Delete()
		case ebiten.KeyA:
			if control {
				query.SelectAll()
			}
		}
	})
}

// rowKey moves the mark, or acts on the row marked: ← folds a group, or
// goes to the group a row is in; → opens a group, or goes into it;
// Delete removes an item.
func (sheet *Sheet) rowKey(key ebiten.Key, modifiers pixframe.Modifiers) {
	page := max(1, sheet.pageRows())
	var marked *entry
	if sheet.marked >= 0 && sheet.marked < len(sheet.entries) {
		marked = sheet.entries[sheet.marked]
	}
	switch key {
	case ebiten.KeyArrowLeft, ebiten.KeyArrowRight:
		if marked != nil && marked.Kind == Slider && !marked.ReadOnly {
			sheet.stepSlider(sheet.marked, key == ebiten.KeyArrowRight, modifiers.Shift)
			return
		}
	}
	switch key {
	case ebiten.KeyArrowLeft:
		switch {
		case marked == nil:
		case marked.folds() && marked.open && sheet.Query() == "":
			sheet.fold(marked, false)
		case marked.parent != nil:
			sheet.markRow(slices.Index(sheet.entries, marked.parent))
		}
	case ebiten.KeyArrowRight:
		switch {
		case marked == nil || !marked.folds():
		case !marked.open && sheet.Query() == "":
			sheet.fold(marked, true)
		case sheet.marked+1 < len(sheet.entries) && sheet.entries[sheet.marked+1].parent == marked:
			sheet.markRow(sheet.marked + 1)
		}
	case ebiten.KeyDelete:
		switch {
		case marked == nil:
		case marked.item():
			sheet.Remove(marked.path)
		case marked.resettable():
			sheet.Reset(marked.path)
		}
	case ebiten.KeyArrowUp:
		sheet.markRow(sheet.marked - 1)
	case ebiten.KeyArrowDown:
		sheet.markRow(sheet.marked + 1)
	case ebiten.KeyPageUp:
		sheet.markRow(sheet.marked - page)
	case ebiten.KeyPageDown:
		sheet.markRow(sheet.marked + page)
	case ebiten.KeyHome:
		sheet.markRow(0)
	case ebiten.KeyEnd:
		sheet.markRow(len(sheet.entries) - 1)
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		sheet.Activate()
	case ebiten.KeyTab:
		if modifiers.Shift {
			sheet.markRow(sheet.marked - 1)
		} else {
			sheet.markRow(sheet.marked + 1)
		}
	}
}

// listKey lights an option, or picks it.
func (sheet *Sheet) listKey(key ebiten.Key) {
	entry := sheet.entries[sheet.dropped]
	count := len(entry.Choices)
	switch key {
	case ebiten.KeyArrowUp:
		sheet.option = max(0, sheet.option-1)
	case ebiten.KeyArrowDown:
		sheet.option = min(count-1, sheet.option+1)
	case ebiten.KeyHome:
		sheet.option = 0
	case ebiten.KeyEnd:
		sheet.option = count - 1
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyTab:
		if entry.Kind == Checklist {
			sheet.closeList()
			return
		}
		sheet.pickOption()
	}
}

// fieldKey commits, moves on, or edits the field.
func (sheet *Sheet) fieldKey(key ebiten.Key, modifiers pixframe.Modifiers) {
	switch key {
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		sheet.commitField()
		return
	case ebiten.KeyTab:
		from := sheet.editing
		direction := 1
		if modifiers.Shift {
			direction = -1
		}
		if sheet.commitField() {
			if next := sheet.nextTyped(from, direction); next >= 0 {
				sheet.openField(next, sheet.entries[next].Value, true)
			}
		}
		return
	case ebiten.KeyArrowUp, ebiten.KeyArrowDown:
		if sheet.commitField() {
			sheet.rowKey(key, modifiers)
		}
		return
	}
	if modifiers.Control && sheet.shortcut(key, modifiers) {
		return
	}
	shift, control := modifiers.Shift, modifiers.Control
	sheet.edited(func(edited *textedit.Text) {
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

// shortcut acts on a Control letter in the field, saying whether it was
// one: A selects all, C copies, X cuts, V pastes on one line, Z undoes,
// Shift+Z or Y redoes.
func (sheet *Sheet) shortcut(key ebiten.Key, modifiers pixframe.Modifiers) bool {
	switch key {
	case ebiten.KeyArrowLeft, ebiten.KeyArrowRight, ebiten.KeyHome, ebiten.KeyEnd,
		ebiten.KeyBackspace, ebiten.KeyDelete:
		return false
	}
	sheet.edited(func(edited *textedit.Text) {
		switch key {
		case ebiten.KeyA:
			edited.SelectAll()
		case ebiten.KeyC:
			if edited.HasSelection() {
				sheet.kit.Copy(edited.SelectedText(), nil)
			}
		case ebiten.KeyX:
			if edited.HasSelection() {
				sheet.kit.Copy(edited.Cut(), nil)
			}
		case ebiten.KeyV:
			edited.Paste(strings.Join(strings.Fields(sheet.kit.Paste()), " "))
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

func pick(first bool, yes textedit.Motion, no textedit.Motion) textedit.Motion {
	if first {
		return yes
	}
	return no
}
