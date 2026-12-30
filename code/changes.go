package code

import (
	"maps"
	"math"
	"slices"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/syntax/units"
)

// Lines are lines of a side, from 0, the last included.
type Lines struct {
	Side  diff.Side
	First int
	Last  int
}

// DiffOptions say how a change is shown. The zero value is right for most.
type DiffOptions struct {
	// Language is how both sides are coloured, and their units found; told
	// by the file's name and content when left out.
	Language syntax.Language
	// Keep are the unchanged lines never folded. Nil keeps the function,
	// type or block around each change; empty, but not nil, keeps none.
	Keep []Lines
	// MinFold is the fewest lines worth folding; 4 when 0.
	MinFold int
	// ColourMaxBytes is the size over which a side leaves the file plain;
	// syntax.DefaultMaxBytes when 0.
	ColourMaxBytes int
	// Spans are the colours of File.Lines, for an app that has them already;
	// empty, but not nil, leaves the file plain. Nil works them out.
	Spans [][]syntax.Span
}

// SetDiff shows a change to a file, whole, from its top: its lines on both
// sides, what is unchanged folded away from the changes. One that changes no
// line isn't folded. The file isn't to be changed after.
func (view *View) SetDiff(file *diff.File, options DiffOptions) {
	oldText, newText := file.Text(diff.Old), file.Text(diff.New)
	view.name, view.source = file.Path(), newText.Source
	view.changed = false
	view.notice = "No line is changed"
	if file.Binary {
		view.notice = "Not text"
	}
	language := func(source string) syntax.Language {
		if options.Language != syntax.None {
			return options.Language
		}
		return syntax.Guess(file.Path(), source)
	}
	most := options.ColourMaxBytes
	if most == 0 {
		most = syntax.DefaultMaxBytes
	}
	view.spans = options.Spans
	if view.spans == nil {
		view.spans = spansOf(file, oldText, newText, language, most)
	}
	view.show(file.Lines)
	view.changes = diff.Changes(file.Lines)
	if len(view.changes) == 0 {
		return
	}
	view.changed = true
	view.words = diff.Words(file.Lines, view.changes)
	view.minFold = options.MinFold
	if view.minFold == 0 {
		view.minFold = leastFold
	}
	kept := options.Keep
	if kept == nil {
		kept = view.keepAround(func(source string) units.Way { return units.WayFor(language(source), file.Path()) })
	}
	view.keep(kept)
	view.layRows()
}

// spansOf are the colours of a file's lines, given its two sides; nil when one
// is over a size.
func spansOf(file *diff.File, oldText diff.Text, newText diff.Text, language func(source string) syntax.Language, most int) [][]syntax.Span {
	if max(len(oldText.Source), len(newText.Source)) > most {
		return nil
	}
	made := make([][]syntax.Span, len(file.Lines))
	for _, text := range []diff.Text{oldText, newText} { // the new last: it colours what is on both
		for line, spans := range syntax.Highlight(text.Source, language(text.Source)) {
			if line < len(text.Lines) {
				made[text.Lines[line]] = spans
			}
		}
	}
	return made
}

// Changes is how many changes there are: runs of lines added and removed.
func (view *View) Changes() int { return len(view.changes) }

// Change is the change in focus, from 0; -1 for none.
func (view *View) Change() int { return view.focus }

// GoToChange puts a change in focus, from 0, and scrolls to it.
func (view *View) GoToChange(change int) {
	if change < 0 || change >= len(view.changes) {
		return
	}
	view.focus = change
	at, shown := view.rowOf(view.changes[change].First), view.shownRows()
	last := view.rowOf(view.changes[change].Last)
	if float64(at) < view.goal || float64(last) > view.goal+float64(shown-1) {
		view.scrollTo(float64(at-shown/4), false)
	}
}

// SetChange puts a change in focus, from 0, where the view is; -1 none.
func (view *View) SetChange(change int) {
	if change >= -1 && change < len(view.changes) {
		view.focus = change
	}
}

// NextChange goes to the change after the one in focus, or before it with
// direction -1, round at the ends; with none in focus, to the first from
// what is on show. It says which, from 1, or 0 when there is none.
func (view *View) NextChange(direction int) int {
	count := len(view.changes)
	if count == 0 {
		return 0
	}
	next := 0
	if view.focus >= 0 {
		next = (view.focus + direction + count) % count
	} else {
		for index, change := range view.changes {
			if float64(view.rowOf(change.Last)) >= view.top {
				next = index
				break
			}
		}
	}
	view.GoToChange(next)
	return next + 1
}

// changeAt is the change a line is in, given its place; -1 for none.
func (view *View) changeAt(index int) int {
	at, _ := slices.BinarySearchFunc(view.changes, index, func(change diff.Change, index int) int { return change.Last - index })
	if at < len(view.changes) && view.changes[at].First <= index {
		return at
	}
	return -1
}

// Actions are what the view does with changes and notes, for an app's menu and keys.
func (view *View) Actions() []pixframe.Action {
	changes := func() bool { return len(view.changes) > 0 }
	return []pixframe.Action{
		{Name: "Next change", Run: func() { view.NextChange(1) }, Applies: changes},
		{Name: "Previous change", Run: func() { view.NextChange(-1) }, Applies: changes},
		{Name: "Side by side, or one column", Run: func() { view.SetSplit(!view.split) }, Applies: changes},
		{Name: "Open all folds", Run: func() { view.OpenFolds(true) }, Applies: view.Folded},
		{Name: "Fold again", Run: func() { view.OpenFolds(false) }, Applies: func() bool { return len(view.opened) > 0 }},
		{Name: "Next note", Run: func() { view.NextNote(1) }, Applies: func() bool { return len(view.notes) > 0 }},
		{Name: "Previous note", Run: func() { view.NextNote(-1) }, Applies: func() bool { return len(view.notes) > 0 }},
		{Name: "Open all notes", Run: func() { view.OpenNotes(true) }, Applies: func() bool { return view.anyNote(false) }},
		{Name: "Close all notes", Run: func() { view.OpenNotes(false) }, Applies: func() bool { return view.anyNote(true) }},
	}
}

// State is what a reader changed that is worth keeping: where they are, and
// the folds they opened. It is for the same text; in another it is a place
// near by.
type State struct {
	// Line is the line at the top, from 0, and Old says it is on the old
	// side.
	Line int  `json:"line,omitempty"`
	Old  bool `json:"old,omitempty"`
	// Column is how far it is scrolled across.
	Column float64 `json:"column,omitempty"`
	// Opened are the folds opened, by their first line on the new side.
	Opened []int `json:"opened,omitempty"`
	// Split says side by side was chosen.
	Split bool `json:"split,omitempty"`
	// Notes are the notes the reader opened or closed, by key.
	Notes map[string]bool `json:"notes,omitempty"`
}

// State is where the reader is now.
func (view *View) State() State {
	var notes map[string]bool
	if len(view.openNotes) > 0 {
		notes = maps.Clone(view.openNotes)
	}
	if len(view.rows) == 0 || len(view.lines) == 0 {
		return State{Split: view.split, Notes: notes}
	}
	at := min(max(int(math.Round(view.goal)), 0), len(view.rows)-1)
	side, line := view.sideOf(view.rows[at].line())
	state := State{Line: line, Old: side == diff.Old, Column: view.left, Split: view.split, Notes: notes}
	for first := range view.opened {
		state.Opened = append(state.Opened, view.places[diff.New][first])
	}
	slices.Sort(state.Opened)
	return state
}

// SetState puts the reader where they were, once the text is set.
func (view *View) SetState(state State) {
	view.split, view.openNotes = state.Split, maps.Clone(state.Notes)
	if len(view.rows) == 0 {
		return
	}
	view.opened = map[int]bool{}
	for _, line := range state.Opened {
		if line >= 0 && line < len(view.sides[diff.New]) {
			view.opened[view.sides[diff.New][line]] = true
		}
	}
	view.layRows()
	side := diff.New
	if state.Old {
		side = diff.Old
	}
	view.left = state.Column
	if all := view.sides[side]; len(all) > 0 {
		if at := all[min(max(state.Line, 0), len(all)-1)]; at > 0 {
			view.scrollTo(float64(view.rowOf(at)), true)
		} else {
			view.scrollTo(0, true) // with the notes over the first line
		}
	}
}
