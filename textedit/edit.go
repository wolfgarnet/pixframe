package textedit

import (
	"strings"
	"unicode/utf8"
)

// Type inserts typed text in place of the selection. Characters typed one
// after another, without a line break, are one step for Undo.
func (edited *Text) Type(text string) {
	text = normalise(text)
	if text == "" {
		return
	}
	joins := edited.typing && !edited.HasSelection() && !strings.Contains(text, "\n")
	edited.replace(text, !joins)
	edited.typing = !strings.Contains(text, "\n")
}

// Paste inserts text in place of the selection, as one step for Undo.
func (edited *Text) Paste(text string) {
	text = normalise(text)
	if text == "" && !edited.HasSelection() {
		return
	}
	edited.replace(text, true)
}

// Cut removes the selection and gives it, for the clipboard.
func (edited *Text) Cut() string {
	selected := edited.SelectedText()
	if selected != "" {
		edited.replace("", true)
	}
	return selected
}

// Backspace removes the selection, or the character before the caret.
func (edited *Text) Backspace() {
	edited.removeTo(edited.previous(edited.caret))
}

// Delete removes the selection, or the character after the caret.
func (edited *Text) Delete() {
	edited.removeTo(edited.next(edited.caret))
}

// DeleteWordBack removes the selection, or back to the word's start.
func (edited *Text) DeleteWordBack() {
	edited.removeTo(edited.wordLeft(edited.caret))
}

// DeleteWordForward removes the selection, or on to the word's end.
func (edited *Text) DeleteWordForward() {
	edited.removeTo(edited.wordRight(edited.caret))
}

// removeTo removes the selection, or the text between the caret and an
// offset.
func (edited *Text) removeTo(offset int) {
	if !edited.HasSelection() {
		if offset == edited.caret {
			return
		}
		edited.anchor = offset
	}
	edited.replace("", true)
}

// replace puts text in place of the selection, the caret after it. step
// starts a new step for Undo.
func (edited *Text) replace(text string, step bool) {
	if step {
		edited.remember()
	}
	start, end := edited.Selection()
	edited.text = edited.text[:start] + text + edited.text[end:]
	edited.caret = start + len(text)
	edited.anchor = edited.caret
	edited.goal, edited.typing = -1, false
	edited.redo = nil
	edited.wrap()
}

// remember keeps the state before an edit for Undo.
func (edited *Text) remember() {
	edited.undo = append(edited.undo, state{edited.text, edited.caret, edited.anchor})
	if len(edited.undo) > maxUndo {
		edited.undo = edited.undo[len(edited.undo)-maxUndo:]
	}
}

// Undo goes back one step; false when there is none.
func (edited *Text) Undo() bool {
	if len(edited.undo) == 0 {
		return false
	}
	edited.redo = append(edited.redo, state{edited.text, edited.caret, edited.anchor})
	edited.restore(edited.undo[len(edited.undo)-1])
	edited.undo = edited.undo[:len(edited.undo)-1]
	return true
}

// Redo goes forward one step undone; false when there is none.
func (edited *Text) Redo() bool {
	if len(edited.redo) == 0 {
		return false
	}
	edited.undo = append(edited.undo, state{edited.text, edited.caret, edited.anchor})
	edited.restore(edited.redo[len(edited.redo)-1])
	edited.redo = edited.redo[:len(edited.redo)-1]
	return true
}

func (edited *Text) restore(back state) {
	edited.text, edited.caret, edited.anchor = back.text, back.caret, back.anchor
	edited.goal, edited.typing = -1, false
	edited.wrap()
}

// Motion is a way the caret moves.
type Motion int

const (
	Left Motion = iota
	Right
	WordLeft
	WordRight
	Up
	Down
	RowStart
	RowEnd
	TextStart
	TextEnd
)

// Move moves the caret; extend keeps the selection's anchor, as Shift does.
// Without extend, Left and Right first close a selection at its start or
// end.
func (edited *Text) Move(motion Motion, extend bool) {
	switch motion {
	case Up:
		edited.MoveRows(-1, extend)
		return
	case Down:
		edited.MoveRows(1, extend)
		return
	}
	start, end := edited.Selection()
	var offset int
	switch {
	case motion == Left && edited.HasSelection() && !extend:
		offset = start
	case motion == Right && edited.HasSelection() && !extend:
		offset = end
	case motion == Left:
		offset = edited.previous(edited.caret)
	case motion == Right:
		offset = edited.next(edited.caret)
	case motion == WordLeft:
		offset = edited.wordLeft(edited.caret)
	case motion == WordRight:
		offset = edited.wordRight(edited.caret)
	case motion == RowStart:
		offset = edited.rows[edited.rowOf(edited.caret)].Start
	case motion == RowEnd:
		row := edited.rowOf(edited.caret)
		offset = edited.OffsetAt(row, int(^uint(0)>>1))
	case motion == TextStart:
		offset = 0
	case motion == TextEnd:
		offset = len(edited.text)
	}
	edited.place(offset, extend)
}

// MoveRows moves the caret count rows down, or up when negative, keeping to
// the column it was at before the first such move. Past the first row it
// goes to the text's start, past the last to its end.
func (edited *Text) MoveRows(count int, extend bool) {
	row, column := edited.Position()
	if edited.goal >= 0 {
		column = edited.goal
	}
	target := row + count
	offset := edited.OffsetAt(target, column)
	edited.place(offset, extend)
	if target >= 0 && target < len(edited.rows) {
		edited.goal = column
	}
}

func (edited *Text) previous(offset int) int {
	if offset <= 0 {
		return 0
	}
	_, size := utf8.DecodeLastRuneInString(edited.text[:offset])
	return offset - size
}

func (edited *Text) next(offset int) int {
	if offset >= len(edited.text) {
		return len(edited.text)
	}
	_, size := utf8.DecodeRuneInString(edited.text[offset:])
	return offset + size
}

// wordLeft skips spaces back from an offset, then the run of one kind
// before them.
func (edited *Text) wordLeft(offset int) int {
	for offset > 0 {
		character, size := utf8.DecodeLastRuneInString(edited.text[:offset])
		if kindOf(character) != kindSpace {
			break
		}
		offset -= size
	}
	if offset == 0 {
		return 0
	}
	character, _ := utf8.DecodeLastRuneInString(edited.text[:offset])
	kind := kindOf(character)
	for offset > 0 {
		character, size := utf8.DecodeLastRuneInString(edited.text[:offset])
		if kindOf(character) != kind {
			break
		}
		offset -= size
	}
	return offset
}

// wordRight skips the run of one kind at an offset, then the spaces after
// it.
func (edited *Text) wordRight(offset int) int {
	if offset < len(edited.text) {
		character, _ := utf8.DecodeRuneInString(edited.text[offset:])
		if kind := kindOf(character); kind != kindSpace {
			for offset < len(edited.text) {
				character, size := utf8.DecodeRuneInString(edited.text[offset:])
				if kindOf(character) != kind {
					break
				}
				offset += size
			}
		}
	}
	for offset < len(edited.text) {
		character, size := utf8.DecodeRuneInString(edited.text[offset:])
		if kindOf(character) != kindSpace {
			break
		}
		offset += size
	}
	return offset
}

// Tab types spaces up to the next tab stop of the caret's line.
func (edited *Text) Tab() {
	start, _ := edited.Selection()
	lineStart := strings.LastIndexByte(edited.text[:start], '\n') + 1
	column := 0
	for _, character := range edited.text[lineStart:start] {
		column += edited.runeWidth(character, column)
	}
	edited.Type(strings.Repeat(" ", edited.tabWidth-column%edited.tabWidth))
}
