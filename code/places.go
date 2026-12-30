package code

import "github.com/wolfgarnet/pixframe/diff"

// Place is where a reader is in a file, to come back to.
type Place struct {
	// Name is the file's, as it was given to the view.
	Name  string
	State State
	// Change is the change in focus, -1 for none.
	Change int
	// Mark is the piece highlighted, when Marked.
	Mark   Piece
	Marked bool
	markIn diff.Side
}

// Place is where the reader is now.
func (view *View) Place() Place {
	return Place{Name: view.name, State: view.State(), Change: view.focus, Mark: view.mark, Marked: view.marked, markIn: view.markIn}
}

// Restore goes back to a place, at once; side by side or not, and
// which notes are open, stay as the reader has them now. The view shows one file: for a
// place in another it does nothing and says false, and the app is to show
// that file first.
func (view *View) Restore(place Place) bool {
	if place.Name != view.name {
		return false
	}
	state := place.State
	state.Split, state.Notes = view.split, view.State().Notes
	view.SetState(state)
	if place.Change < len(view.changes) {
		view.focus = max(place.Change, -1)
	}
	view.mark, view.marked, view.markIn = place.Mark, place.Marked && view.has(place.Mark), place.markIn
	return true
}

// Trail is where a reader has been, as in a browser: a jump adds the place
// it left, going back keeps the one it came from for going forward, and a
// new jump drops the way forward. An app of one file uses Place; one that
// must say more of a file than its name uses a type of its own.
type Trail[Stop any] struct {
	back    []Stop
	forward []Stop
}

// Push adds the place a jump leaves.
func (trail *Trail[Stop]) Push(left Stop) {
	trail.back = append(trail.back, left)
	trail.forward = nil
}

// Back is the place to go back to, given where the reader is now; false when
// there is none.
func (trail *Trail[Stop]) Back(now Stop) (Stop, bool) { return step(&trail.back, &trail.forward, now) }

// Forward is the place to go forward to, given where the reader is now;
// false when there is none.
func (trail *Trail[Stop]) Forward(now Stop) (Stop, bool) {
	return step(&trail.forward, &trail.back, now)
}

// Ways says whether there is somewhere to go back to, and forward to.
func (trail *Trail[Stop]) Ways() (back bool, forward bool) {
	return len(trail.back) > 0, len(trail.forward) > 0
}

// Clear forgets both ways.
func (trail *Trail[Stop]) Clear() { trail.back, trail.forward = nil, nil }

func step[Stop any](from *[]Stop, to *[]Stop, now Stop) (Stop, bool) {
	if len(*from) == 0 {
		var none Stop
		return none, false
	}
	last := len(*from) - 1
	stop := (*from)[last]
	*from, *to = (*from)[:last], append(*to, now)
	return stop, true
}
