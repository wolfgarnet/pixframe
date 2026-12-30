package code

import (
	stdimage "image"
	"strings"

	"github.com/wolfgarnet/pixframe/diff"
)

// Selecting is what a drag over the code selects.
type Selecting string

const (
	// ByLine picks whole lines; the default.
	ByLine Selecting = "lines"
	// ByText selects text by letter. A press alone picks its line, and one
	// with shift, or a drag along the line numbers, picks whole lines.
	ByText Selecting = "text"
)

// Selection is text selected by letter, on one side: from byte Start of line
// First to before byte End of line Last.
type Selection struct {
	Side  diff.Side
	First int
	Start int
	Last  int
	End   int
}

// Selection is the text selected by letter; false when there is none, or
// whole lines are picked. The lines it touches are the ones Picked.
func (view *View) Selection() (Selection, bool) {
	if !view.letters || view.cursor < 0 {
		return Selection{}, false
	}
	made := Selection{Side: view.pickSide, First: view.anchor, Start: view.anchorAt, Last: view.cursor, End: view.cursorAt}
	if made.Last < made.First || made.Last == made.First && made.End < made.Start {
		made.First, made.Start, made.Last, made.End = made.Last, made.End, made.First, made.Start
	}
	return made, true
}

// SelectText selects text by letter and scrolls to it, whatever a drag
// selects. Places there aren't are cut to those there are.
func (view *View) SelectText(selection Selection) {
	if len(view.sides[selection.Side]) == 0 {
		return
	}
	view.pickSide = selection.Side
	view.anchor, view.cursor = view.within(selection.First), view.within(selection.Last)
	inside := func(line int, offset int) int {
		return min(max(offset, 0), len(view.lines[view.sides[view.pickSide][line]].Text))
	}
	view.anchorAt, view.cursorAt = inside(view.anchor, selection.Start), inside(view.cursor, selection.End)
	view.letters = view.anchor != view.cursor || view.anchorAt != view.cursorAt
	view.RevealOn(view.pickSide, view.anchor)
	view.picked()
}

// textOf is the text of a selection, as written.
func (view *View) textOf(selection Selection) string {
	var texts []string
	for line := selection.First; line <= selection.Last; line++ {
		text := view.lines[view.sides[selection.Side][line]].Text
		from, to := 0, len(text)
		if line == selection.First {
			from = selection.Start
		}
		if line == selection.Last {
			to = selection.End
		}
		texts = append(texts, text[from:max(from, to)])
	}
	return strings.Join(texts, "\n")
}

// codeLeft is where the code's first column is, scrolled or not.
func (view *View) codeLeft() float64 { return float64(view.widget.Rect.Min.X) + view.gutter() }

// columnAt is the column at a point, with a part of one.
func (view *View) columnAt(point stdimage.Point) float64 {
	return (float64(point.X)-view.codeLeft())/view.letter() + view.left
}

// caretAt is the byte of a text nearest to a column, between two letters.
func (view *View) caretAt(value string, column float64) int {
	return view.byteAt(value, column, 0.5)
}

// letterAt is the byte of the letter at a column, a tab being as wide as it
// is drawn; the text's length past its end.
func (view *View) letterAt(value string, column float64) int {
	return view.byteAt(value, column, 1)
}

// byteAt is the first letter that a column is before the given part of.
func (view *View) byteAt(value string, column float64, part float64) int {
	at, tab := 0, view.tab()
	for offset, letter := range value {
		width := 1
		if letter == '\t' {
			width = tab - at%tab
		}
		if column < float64(at)+float64(width)*part {
			return offset
		}
		at += width
	}
	return len(value)
}

// dragLetters moves the end of the text selected to a point, at a row.
func (view *View) dragLetters(point stdimage.Point, row int) {
	rect := view.widget.Rect
	switch {
	case point.X < int(view.codeLeft()):
		view.left -= 2
	case point.X >= rect.Max.X-view.barSize():
		view.left += 2
	}
	view.keepInRange()
	at := min(max(row, 0), len(view.rows)-1)
	step := view.pickTo(at)
	text := view.lines[view.sides[view.pickSide][view.cursor]].Text
	switch {
	case step < 0 || row > at: // past the line, over one of the other side or a fold
		view.cursorAt = len(text)
	case step > 0 || row < 0:
		view.cursorAt = 0
	default:
		view.cursorAt = view.caretAt(text, view.columnAt(point))
	}
	view.letters = view.cursor != view.anchor || view.cursorAt != view.anchorAt
}
