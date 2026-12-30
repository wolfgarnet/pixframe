package code

import (
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/syntax/units"
)

// row is what a row shows: a line of the old side and one of the new, as
// places among the view's lines, -1 for none; or a fold, standing for the
// lines from old to last. In one column a row has one line: an unchanged one
// is on both sides, and any other on its own. Or it is a row of a note.
type row struct {
	fold bool
	old  int
	new  int
	last int
	// noted says it is a row of a note, the first of it when head, and under
	// the line it is by.
	noted bool
	note  int
	head  bool
	text  string
	under int
}

// code says whether a row shows lines, and is no fold or note.
func (row row) code() bool { return !row.fold && !row.noted }

// line is the line a row shows in one column: the new side's, if any. For a
// note it is the line it is under.
func (row row) line() int {
	if row.noted {
		return row.under
	}
	if row.new >= 0 {
		return row.new
	}
	return row.old
}

// on is the line a row shows of a side, -1 for none.
func (row row) on(side diff.Side) int {
	if side == diff.Old {
		return row.old
	}
	return row.new
}

const (
	// leastFold is the fewest lines folded: a fold takes a row of its own.
	leastFold = 4
	// around is how many lines are kept around a change shown in its whole
	// unit, and aroundPart around one whose unit is too long, or that is in
	// none.
	around     = 2
	aroundPart = 6
)

// layRows makes the rows of the lines: every one kept or changed, and a fold
// for each run of others that is long enough and not opened. Side by side, a
// change's removed lines are beside its added ones, in order.
func (view *View) layRows() {
	view.paired = view.wantsPairs()
	view.layCode()
	view.layNotes()
	view.indexRows()
}

func (view *View) layCode() {
	view.rows = make([]row, 0, len(view.lines))
	kept := func(index int) bool {
		return view.kept == nil || view.kept[index] || index < len(view.noted) && view.noted[index]
	}
	add := func(index int) {
		made := row{old: -1, new: -1}
		if view.lines[index].On(diff.Old) {
			made.old = index
		}
		if view.lines[index].On(diff.New) {
			made.new = index
		}
		view.rows = append(view.rows, made)
	}
	for index := 0; index < len(view.lines); {
		if change := view.changeAt(index); view.paired && change >= 0 {
			view.rows = append(view.rows, view.pairs(view.changes[change])...)
			index = view.changes[change].Last + 1
			continue
		}
		if kept(index) {
			add(index)
			index++
			continue
		}
		first := index
		for index < len(view.lines) && !kept(index) {
			index++
		}
		if index-first >= view.minFold && !view.opened[first] {
			view.rows = append(view.rows, row{fold: true, old: first, new: first, last: index - 1})
			continue
		}
		for line := first; line < index; line++ {
			add(line)
		}
	}
}

// pairs are the rows of a change side by side: the shorter side has none on
// the last.
func (view *View) pairs(change diff.Change) []row {
	var sides [2][]int
	for index := change.First; index <= change.Last; index++ {
		side := diff.New
		if view.lines[index].Kind == diff.Removed {
			side = diff.Old
		}
		sides[side] = append(sides[side], index)
	}
	made := make([]row, max(len(sides[diff.Old]), len(sides[diff.New])))
	for index := range made {
		made[index] = row{old: -1, new: -1}
		if index < len(sides[diff.Old]) {
			made[index].old = sides[diff.Old][index]
		}
		if index < len(sides[diff.New]) {
			made[index].new = sides[diff.New][index]
		}
	}
	return made
}

// indexRows notes which row each line is in.
func (view *View) indexRows() {
	view.inRow = make([]int, len(view.lines))
	for at, each := range view.rows {
		if each.noted {
			continue
		}
		if each.fold {
			for index := each.old; index <= each.last; index++ {
				view.inRow[index] = at
			}
			continue
		}
		for _, index := range []int{each.old, each.new} {
			if index >= 0 {
				view.inRow[index] = at
			}
		}
	}
}

// rowOf is the row that shows a line, given its place, or the fold it is in.
func (view *View) rowOf(index int) int { return view.inRow[index] }

// reveal scrolls to a line, given its place, when it is out of sight.
func (view *View) reveal(index int) {
	at := view.rowOf(index)
	if view.rows[at].fold {
		view.openFold(at)
		at = view.rowOf(index)
	}
	shown := view.shownRows()
	if row := float64(at); row < view.goal || row > view.goal+float64(shown-1) {
		view.scrollTo(float64(at-shown/3), false)
	}
	view.keepInRange()
}

func (view *View) openFold(at int) {
	view.opened[view.rows[at].old] = true
	view.layRows()
	view.folds()
}

func (view *View) folds() {
	if view.OnFolds != nil {
		view.OnFolds()
	}
}

// Folded says whether any lines are folded.
func (view *View) Folded() bool {
	for _, each := range view.rows {
		if each.fold {
			return true
		}
	}
	return false
}

// OpenFolds opens every fold, or folds all again. What is at the top stays
// there.
func (view *View) OpenFolds(open bool) {
	if open {
		for _, each := range view.rows {
			if each.fold {
				view.opened[each.old] = true
			}
		}
	} else {
		view.opened = map[int]bool{}
	}
	view.keepingTop(view.layRows)
	view.folds()
}

// keepAround are the lines worth keeping around each change: the unit it is
// in, on each side, and a few lines around it.
func (view *View) keepAround(kind func(source string) units.Way) []Lines {
	var kept []Lines
	texts := [2]diff.Text{}
	finders := [2]*units.Finder{}
	file := &diff.File{Lines: view.lines}
	for _, side := range []diff.Side{diff.New, diff.Old} {
		texts[side] = file.Text(side)
		finders[side] = units.NewFinder(kind(texts[side].Source), texts[side].Source, units.Limits{TabWidth: view.tab()})
	}
	for _, change := range view.changes {
		whole, found := true, false
		for side, text := range texts {
			first, last := -1, -1
			for index := change.First; index <= change.Last; index++ {
				if line := text.Index[index]; line >= 0 {
					if first < 0 {
						first = line
					}
					last = line
				}
			}
			if first < 0 {
				continue
			}
			spans, complete := finders[side].Around(first, last)
			found, whole = found || len(spans) > 0, whole && complete
			for _, span := range spans {
				kept = append(kept, Lines{Side: diff.Side(side), First: span.First, Last: span.Last})
			}
		}
		room := around
		if !found || !whole {
			room = aroundPart
		}
		for index := max(change.First-room, 0); index <= min(change.Last+room, len(view.lines)-1); index++ {
			side, line := view.sideOf(index)
			kept = append(kept, Lines{Side: side, First: line, Last: line})
		}
	}
	return kept
}

// keep takes the lines not to fold; changed ones never are.
func (view *View) keep(kept []Lines) {
	view.kept = make([]bool, len(view.lines))
	for index, line := range view.lines {
		view.kept[index] = line.Kind != diff.Context
	}
	for _, lines := range kept {
		all := view.sides[lines.Side]
		for line := max(lines.First, 0); line <= min(lines.Last, len(all)-1); line++ {
			view.kept[all[line]] = true
		}
	}
}
