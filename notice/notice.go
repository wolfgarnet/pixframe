// Package notice holds a window's notice, shown for a few seconds, and its
// problem, shown until it is cleared. Where they are drawn is the app's
// choice.
package notice

import "github.com/hajimehoshi/ebiten/v2"

// Board is the notice and the problem. The zero value is empty and ready.
type Board struct {
	problem string
	notice  string
	// ticks is how many more updates the notice shows for.
	ticks int
}

// Showing is how long a notice shows, in seconds.
const Showing = 4

// Notify shows a message for a few seconds.
func (board *Board) Notify(message string) {
	board.notice = message
	board.ticks = Showing * ebiten.TPS()
}

// SetProblem shows an error until it is set again; "" clears it.
func (board *Board) SetProblem(problem string) { board.problem = problem }

// Problem is the problem on show, or "".
func (board *Board) Problem() string { return board.problem }

// Notice is the last message, whether or not it still shows.
func (board *Board) Notice() string { return board.notice }

// Fresh says whether the notice still shows.
func (board *Board) Fresh() bool { return board.ticks > 0 }

// Tick counts an update off the notice's time. Whoever draws the board
// ticks it, so a notice waits out its time where it can be seen.
func (board *Board) Tick() {
	if board.ticks > 0 {
		board.ticks--
	}
}
