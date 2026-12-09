// Package textedit is the text of a multi-line editor without its drawing:
// the text, a caret and a selection, wrapping to a width, moves, edits and
// undo. Offsets are bytes into the text, always on rune boundaries; columns
// count runes, a tab running to the next tab stop. It uses only the
// standard library, so any user interface can draw it.
package textedit

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// maxUndo is the most edits Undo goes back.
const maxUndo = 100

// Text is the text being edited.
type Text struct {
	text string
	// caret is where typing goes; anchor is the other end of the selection,
	// equal to caret when nothing is selected.
	caret  int
	anchor int
	// goal is the column Up and Down keep to, or -1 before the first.
	goal int
	// width wraps rows at this many columns; 0 doesn't wrap.
	width    int
	tabWidth int
	rows     []Row

	undo []state
	redo []state
	// typing says the last edit typed characters, which the next typed
	// characters join in one undo step.
	typing bool
}

// state is the text and selection that Undo returns to.
type state struct {
	text   string
	caret  int
	anchor int
}

// Row is one shown row of the text: its bytes from Start to End, without
// the line break that may end it.
type Row struct {
	Start int
	End   int
}

// New makes a text with the caret at its end.
func New(text string) *Text {
	result := &Text{goal: -1, tabWidth: 4}
	result.SetText(text)
	return result
}

// String is the text.
func (edited *Text) String() string { return edited.text }

// SetText replaces the text, with the caret at its end, and forgets undo.
func (edited *Text) SetText(text string) {
	edited.text = normalise(text)
	edited.caret, edited.anchor = len(edited.text), len(edited.text)
	edited.undo, edited.redo, edited.typing, edited.goal = nil, nil, false, -1
	edited.wrap()
}

// SetWidth wraps rows at columns; 0 or less doesn't wrap.
func (edited *Text) SetWidth(columns int) {
	if columns == edited.width {
		return
	}
	edited.width = max(columns, 0)
	edited.wrap()
}

// SetTabWidth sets the columns between tab stops, at least 1.
func (edited *Text) SetTabWidth(columns int) {
	edited.tabWidth = max(columns, 1)
	edited.wrap()
}

// Caret is the caret's offset.
func (edited *Text) Caret() int { return edited.caret }

// Selection is the selected text's start and end; equal when none is.
func (edited *Text) Selection() (int, int) {
	return min(edited.caret, edited.anchor), max(edited.caret, edited.anchor)
}

// HasSelection says whether any text is selected.
func (edited *Text) HasSelection() bool { return edited.caret != edited.anchor }

// SelectedText is the text selected, or "".
func (edited *Text) SelectedText() string {
	start, end := edited.Selection()
	return edited.text[start:end]
}

// SetCaret puts the caret at an offset, moved to a rune boundary; extend
// keeps the selection's anchor, as a drag or a Shift+click does.
func (edited *Text) SetCaret(offset int, extend bool) {
	edited.place(edited.boundary(offset), extend)
}

// SelectAll selects the whole text.
func (edited *Text) SelectAll() {
	edited.anchor, edited.caret = 0, len(edited.text)
	edited.goal, edited.typing = -1, false
}

// SelectWord selects the word, or run of spaces or punctuation, at an
// offset, as a double-click does.
func (edited *Text) SelectWord(offset int) {
	offset = edited.boundary(offset)
	start, end := offset, offset
	kind := -1
	if next, _ := utf8.DecodeRuneInString(edited.text[offset:]); offset < len(edited.text) && next != '\n' {
		kind = kindOf(next)
	} else if previous, _ := utf8.DecodeLastRuneInString(edited.text[:offset]); offset > 0 && previous != '\n' {
		kind = kindOf(previous)
	}
	if kind < 0 {
		edited.place(offset, false)
		return
	}
	for start > 0 {
		previous, size := utf8.DecodeLastRuneInString(edited.text[:start])
		if previous == '\n' || kindOf(previous) != kind {
			break
		}
		start -= size
	}
	for end < len(edited.text) {
		next, size := utf8.DecodeRuneInString(edited.text[end:])
		if next == '\n' || kindOf(next) != kind {
			break
		}
		end += size
	}
	edited.anchor, edited.caret = start, end
	edited.goal, edited.typing = -1, false
}

// place moves the caret, ending typing and the goal column.
func (edited *Text) place(offset int, extend bool) {
	edited.caret = offset
	if !extend {
		edited.anchor = offset
	}
	edited.goal, edited.typing = -1, false
}

// boundary clamps an offset into the text and back to a rune's start.
func (edited *Text) boundary(offset int) int {
	offset = min(max(offset, 0), len(edited.text))
	for offset > 0 && offset < len(edited.text) && !utf8.RuneStart(edited.text[offset]) {
		offset--
	}
	return offset
}

// normalise makes every line break a single "\n".
func normalise(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
}

// Kinds of rune for word moves.
const (
	kindSpace = iota
	kindWord
	kindOther
)

func kindOf(character rune) int {
	switch {
	case unicode.IsSpace(character):
		return kindSpace
	case character == '_' || unicode.IsLetter(character) || unicode.IsDigit(character):
		return kindWord
	}
	return kindOther
}
