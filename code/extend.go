package code

import (
	stdimage "image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe/diff"
)

// Decoration is what an app draws of its own with the lines, for what the
// view knows nothing of. Each func is optional, and called as the view is
// drawn.
type Decoration struct {
	// Room is kept left of everything else for Beside, in letters, so it
	// follows the text's size.
	Room float64
	// Beside draws in that room, once for each row of code on show.
	Beside func(canvas *ebiten.Image, line Drawn)
	// Behind draws behind a line, over its own ground: side by side, for
	// each side.
	Behind func(canvas *ebiten.Image, line Drawn)
	// Fades says that a line's code is drawn faded, as what is done with.
	Fades func(line Drawn) bool
	// Tick is a change's colour beside the scrollbar, nil for the palette's.
	Tick func(change int) color.Color
}

// Drawn is a line as it is drawn.
type Drawn struct {
	// Side and Line tell the line, a line on both sides by the new one.
	Side diff.Side
	Line int
	// Change is the change it is in, -1 for none, and Begins says this is
	// the change's first row.
	Change int
	Begins bool
	// Rect is where to draw: the room beside the row, or the line's row in
	// its pane.
	Rect stdimage.Rectangle
}

// Spot is what is at a point.
type Spot struct {
	// Side and Line tell the line, Line being -1 for none. Side by side it
	// is told by the side it is shown on.
	Side diff.Side
	Line int
	// Change is the change there, -1 for none.
	Change int
	// Note is the key of the note there, "" for none; one that was given no
	// key has "#" and its number, from 0.
	Note string
	// Beside says it is in the room of the Decoration.
	Beside bool
	// Name is the name there, when Named.
	Name  Name
	Named bool
	// Selected is what is selected or picked, when the point is in it.
	Selected string
}

// SpotAt is what is at a point; false outside the view.
func (view *View) SpotAt(point stdimage.Point) (Spot, bool) {
	spot := Spot{Line: -1, Change: -1}
	if !point.In(view.widget.Rect) {
		return spot, false
	}
	at := view.rowAt(point.Y)
	if at < 0 || at >= len(view.rows) || view.rows[at].fold {
		return spot, true
	}
	if note := view.noteAt(at); note >= 0 {
		spot.Note = view.noteKey(note)
		return spot, true
	}
	spot.Beside = float64(point.X-view.widget.Rect.Min.X) < view.room()
	spot.Change = view.changeAt(view.rows[at].line())
	index, pane, ok := view.placeAt(point)
	if !ok {
		return spot, true
	}
	spot.Side, spot.Line = view.told(index, pane)
	spot.Name, spot.Named = view.nameAt(point, false)
	if side, first, last, some := view.PickedOn(); some && (!view.paired || side == pane.side) {
		number := view.places[side][index]
		inside := number >= first && number <= last
		if selection, ok := view.Selection(); ok && inside {
			offset := view.letterAt(view.lines[index].Text, view.columnAt(point, pane))
			inside = (number > selection.First || offset >= selection.Start) && (number < selection.Last || offset < selection.End)
		}
		if inside {
			spot.Selected = view.PickedText()
		}
	}
	return spot, true
}

// room is what the decoration asked for.
func (view *View) room() float64 {
	if view.Decoration == nil {
		return 0
	}
	return max(view.Decoration.Room, 0) * view.letter()
}

// drawn is a line, given its place, as the decoration is told of it.
func (view *View) drawn(index int, row int, rect stdimage.Rectangle) Drawn {
	side, line := view.sideOf(index)
	made := Drawn{Side: side, Line: line, Change: view.changeAt(index), Rect: rect}
	made.Begins = made.Change >= 0 && view.rowOf(view.changes[made.Change].First) == row
	return made
}

// taken asks the app whether it takes a press, before the view does anything
// with it. The scrollbars are the view's.
func (view *View) taken(point stdimage.Point) bool {
	if view.TakePress == nil || !view.over(point) || point.In(view.downSpan().Track) || point.In(view.acrossSpan().Track) {
		return false
	}
	spot, ok := view.SpotAt(point)
	return ok && view.TakePress(spot, point)
}
