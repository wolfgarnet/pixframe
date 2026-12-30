package code

import (
	stdimage "image"
	"unicode"
	"unicode/utf8"

	"github.com/wolfgarnet/pixframe/diff"
)

// Piece is some bytes of a line of a side, Start to before End. On a line
// that is on both sides it is told by the new one.
type Piece struct {
	Side  diff.Side
	Line  int
	Start int
	End   int
}

// Match is a place where what is looked for was found.
type Match = Piece

// Name is what the mouse is on: a name or number, a run of operator
// characters, or any other character alone.
type Name struct {
	Piece
	// Text is the name as written.
	Text string
	// Shift says shift is held: an app may lead elsewhere, as to where a
	// name is used.
	Shift bool
}

// nameAt is the name at a point, and whether there is one.
func (view *View) nameAt(point stdimage.Point, shift bool) (Name, bool) {
	index, pane, ok := view.placeAt(point)
	if !ok || point.X < int(pane.left) || float64(point.X) >= view.end(pane) || point.Y >= view.widget.Rect.Max.Y-view.barSize() {
		return Name{}, false
	}
	side, line := view.sideOf(index)
	text := view.lines[index].Text
	start, end, ok := nameAround(text, view.letterAt(text, view.columnAt(point, pane)))
	if !ok {
		return Name{}, false
	}
	return Name{Piece: Piece{Side: side, Line: line, Start: start, End: end}, Text: text[start:end], Shift: shift}, true
}

// nameAround is the bytes of the name at one; none on a space or past the
// end.
func nameAround(text string, offset int) (start int, end int, ok bool) {
	if offset < 0 || offset >= len(text) {
		return 0, 0, false
	}
	at, size := utf8.DecodeRuneInString(text[offset:])
	if unicode.IsSpace(at) {
		return 0, 0, false
	}
	start, end = offset, offset+size
	same := isOperator
	if isWord(at) {
		same = isWord
	} else if !isOperator(at) {
		return start, end, true
	}
	for start > 0 {
		before, size := utf8.DecodeLastRuneInString(text[:start])
		if !same(before) {
			break
		}
		start -= size
	}
	for end < len(text) {
		next, size := utf8.DecodeRuneInString(text[end:])
		if !same(next) {
			break
		}
		end += size
	}
	return start, end, true
}

func isOperator(letter rune) bool {
	switch letter {
	case '+', '-', '*', '/', '%', '&', '|', '^', '<', '>', '=', '!', ':', '~':
		return true
	}
	return false
}

func isWord(letter rune) bool {
	return letter == '_' || unicode.IsLetter(letter) || unicode.IsDigit(letter)
}

// Hover is the mouse at a point, with Control and shift held or not: the
// name under it is tinted, and with Control underlined when it leads
// somewhere. It says whether a press there does something of its own, for
// the hand to show.
func (view *View) Hover(point stdimage.Point, control bool, shift bool) bool {
	over := view.over(point) && !view.dragging && !view.downBar.Dragging() && !view.acrossBar.Dragging()
	name, ok := Name{}, false
	run := ""
	if over {
		name, ok = view.nameAt(point, shift)
		if _, line, some := view.marginAt(point); some {
			run = line.Key
		}
	}
	view.under, view.isUnder, view.hoverIn = name.Piece, ok, view.paneAt(point).side
	view.hoverRow = -1
	if at := view.rowAt(point.Y); over && at >= 0 && at < len(view.rows) && view.rows[at].code() {
		view.hoverRow = at
	}
	if run != view.marginRun {
		view.marginRun = run
		if view.OnMarginHover != nil {
			view.OnMarginHover(run)
		}
	}
	if !ok || !control || view.OnNavigate == nil {
		view.leads, view.asked = false, Name{}
		if note := view.noteAt(view.rowAt(point.Y)); over && note >= 0 {
			return view.OnNote != nil || view.notes[note].opens()
		}
		return run != "" && view.OnMarginClick != nil
	}
	lead := view.lead
	within := view.leads && lead.Side == name.Side && lead.Line == name.Line && lead.Start <= name.Start && name.End <= lead.End
	if name == view.asked || within && view.asked.Shift == shift {
		return view.leads // asked once for each name, not at each move
	}
	view.asked, view.lead = name, name.Piece
	if view.OnHover == nil {
		first, _ := utf8.DecodeRuneInString(name.Text)
		view.leads = isWord(first)
		return view.leads
	}
	start, end, leads := view.OnHover(name)
	view.lead.Start, view.lead.End, view.leads = start, end, leads
	return leads
}

// Follow is a press with Control at a point: OnNavigate is told of the name
// there, marked first when it leads somewhere, so that a Place taken then
// has it. It says whether there was one to tell of.
func (view *View) Follow(point stdimage.Point, shift bool) bool {
	if view.OnNavigate == nil || !view.over(point) {
		return false
	}
	name, ok := view.nameAt(point, shift)
	if !ok {
		return false
	}
	if view.Hover(point, true, shift) {
		view.mark, view.marked, view.markIn = view.lead, true, view.hoverIn
	}
	view.OnNavigate(name)
	return true
}

// Mark highlights a piece of a line, as the name gone to, and scrolls to it;
// an empty piece is its whole line. It lasts until a press, or another text.
func (view *View) Mark(piece Piece) {
	if !view.has(piece) {
		return
	}
	view.mark, view.marked, view.markIn = piece, true, piece.Side
	at := view.sides[piece.Side][piece.Line]
	view.reveal(at)
	view.revealAcross(at, piece.Start, piece.End)
}

// Marked is the piece highlighted, if any.
func (view *View) Marked() (Piece, bool) { return view.mark, view.marked }

// Unmark highlights none.
func (view *View) Unmark() { view.marked = false }

func (view *View) has(piece Piece) bool {
	return piece.Line >= 0 && piece.Line < len(view.sides[piece.Side])
}

// revealAcross scrolls across to bytes of a line, given its place, when they
// are out of sight.
func (view *View) revealAcross(index int, from int, to int) {
	start, end := view.column(index, from), view.column(index, to)
	if room := view.shownColumns(); float64(start) < view.left || float64(end) > view.left+room {
		view.left = float64(start) - room/3
		view.keepInRange()
	}
}
