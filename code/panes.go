package code

import (
	stdimage "image"
	"math"

	"github.com/wolfgarnet/pixframe/diff"
)

// leastPane is the columns of code a pane must have room for: with less, a
// change is shown in one column.
const leastPane = 60

// pane is a column that code is shown in: all of the view, or side by side
// the old text's and the new one's.
type pane struct {
	side diff.Side
	// from and to are its edges across, and left where its code begins.
	from float64
	to   float64
	left float64
}

// SetSplit shows changes side by side, the old text left and the new one
// right, or in one column. The line at the top stays there. It is kept for
// what is shown later.
func (view *View) SetSplit(split bool) {
	view.split = split
	view.fit()
}

// Split says whether side by side was chosen, and SplitShown whether it is
// what shows: a change to a file that has two sides, in a view wide enough.
func (view *View) Split() bool { return view.split }

// SplitShown says whether the two sides are beside each other now.
func (view *View) SplitShown() bool { return view.paired }

func (view *View) wantsPairs() bool {
	return view.split && len(view.changes) > 0 && len(view.sides[diff.Old]) > 0 && len(view.sides[diff.New]) > 0 &&
		view.paneWidth()/view.letter()-view.paneGutter() >= leastPane
}

// paneWidth is the width of one of two panes, and paneGutter what is left of
// its code, in letters: a number and a sign.
func (view *View) paneWidth() float64 {
	return float64(view.widget.Rect.Dx()-view.barSize()) / 2
}

func (view *View) paneGutter() float64 { return float64(view.digits() + 5) }

// fit lays the rows out again when the view has become wide enough to show
// the sides beside each other, or too narrow.
func (view *View) fit() {
	if view.wantsPairs() != view.paired {
		view.keepingTop(view.layRows)
	}
}

// keepingTop does what lays the rows out again, and leaves the line at the
// top there.
func (view *View) keepingTop(lay func()) {
	if len(view.rows) == 0 {
		lay()
		return
	}
	at := min(max(int(math.Round(view.top)), 0), len(view.rows)-1)
	line := view.rows[at].line()
	lay()
	view.scrollTo(float64(view.rowOf(line)), true)
}

// panes are the columns shown, from the left.
func (view *View) panes() []pane {
	from, to := float64(view.widget.Rect.Min.X), float64(view.widget.Rect.Max.X)
	if !view.paired {
		return []pane{{side: diff.New, from: from, to: to, left: from + view.gutter()}}
	}
	middle, gutter := math.Round(from+view.paneWidth()), view.gutter()
	return []pane{
		{side: diff.Old, from: from, to: middle, left: from + gutter},
		{side: diff.New, from: middle, to: to, left: middle + gutter},
	}
}

// paneAt is the pane at a point, and paneOf the one a side is shown in.
func (view *View) paneAt(point stdimage.Point) pane {
	panes := view.panes()
	if last := panes[len(panes)-1]; float64(point.X) >= last.from {
		return last
	}
	return panes[0]
}

func (view *View) paneOf(side diff.Side) pane {
	for _, pane := range view.panes() {
		if pane.side == side {
			return pane
		}
	}
	return view.panes()[0]
}

// end is where a pane's code ends, short of the scrollbar.
func (view *View) end(pane pane) float64 {
	return min(pane.to, float64(view.widget.Rect.Max.X-view.barSize()))
}

// lineIn is the line a row shows in a pane, -1 for none.
func (view *View) lineIn(row row, pane pane) int {
	if !view.paired {
		return row.line()
	}
	return row.on(pane.side)
}

// told is how a line, given its place, is told of by a press in a pane: side
// by side by the pane's side.
func (view *View) told(index int, pane pane) (diff.Side, int) {
	if view.paired {
		return pane.side, view.places[pane.side][index]
	}
	return view.sideOf(index)
}

// placeAt is the place of the line at a point, and its pane; false past the
// last, on a fold, on an empty half of a row, or outside.
func (view *View) placeAt(point stdimage.Point) (int, pane, bool) {
	pane := view.paneAt(point)
	at := view.rowAt(point.Y)
	if !point.In(view.widget.Rect) || at < 0 || at >= len(view.rows) || view.rows[at].fold {
		return 0, pane, false
	}
	index := view.lineIn(view.rows[at], pane)
	return index, pane, index >= 0
}
