package command

// Double Shift, in ticks (60 a second): each press at most tapHold long,
// the second press at most tapGap after the first release.
const (
	tapHold = 18
	tapGap  = 18
)

// doubleShift tells two quick taps of Shift from Shift held for a capital,
// a click or a selection.
type doubleShift struct {
	state int
	// at is the tick the state began.
	at int
	// held is Shift's state the tick before: a tap begins with a fresh
	// press, not Shift still held from a capital.
	held bool
}

const (
	tapIdle = iota
	tapFirstDown
	tapFirstUp
	tapSecondDown
)

// update takes Shift's state at a tick, and clean: false when another key
// or a button is held, or typing goes elsewhere, which spoils a tap. It
// reports true on the release that ends a double tap.
func (tap *doubleShift) update(tick int, shift bool, clean bool) bool {
	pressed := shift && !tap.held
	tap.held = shift
	if !clean {
		tap.state = tapIdle
		return false
	}
	switch tap.state {
	case tapIdle:
		if pressed {
			tap.state, tap.at = tapFirstDown, tick
		}
	case tapFirstDown:
		if !shift {
			if tick-tap.at <= tapHold {
				tap.state, tap.at = tapFirstUp, tick
			} else {
				tap.state = tapIdle
			}
		}
	case tapFirstUp:
		switch {
		case shift && tick-tap.at <= tapGap:
			tap.state, tap.at = tapSecondDown, tick
		case shift:
			tap.state, tap.at = tapFirstDown, tick // too slow: a new first tap
		case tick-tap.at > tapGap:
			tap.state = tapIdle
		}
	case tapSecondDown:
		if !shift {
			tap.state = tapIdle
			return tick-tap.at <= tapHold
		}
	}
	return false
}
