package pixframe

import (
	stdimage "image"

	"github.com/hajimehoshi/ebiten/v2"
)

// Overlay is drawn over the window with input of its own: a page, a modal,
// a box. While one is open the window waits, but the polls run.
type Overlay struct {
	Open func() bool
	// Update runs instead of the window's update while this is the top
	// overlay open.
	Update func()
	Draw   func(screen *ebiten.Image)
	// TextBox says whether a point is on a box text is typed in, for the
	// text cursor. Nil for none.
	TextBox func(point stdimage.Point) bool
	// Cursor, when set, is the mouse cursor at a point, as the hand over
	// what a click opens; it goes before TextBox.
	Cursor func(point stdimage.Point) Cursor
}

// Cursor is a shape of the mouse cursor.
type Cursor int

const (
	// CursorDefault is the arrow; a Cursor func gives it for "no opinion".
	CursorDefault Cursor = iota
	// CursorText is over text that can be typed in.
	CursorText
	// CursorPointer is the hand, over what a click opens or runs.
	CursorPointer
	// CursorResize is the sideways arrows, over an edge that is dragged
	// to resize what is left of it.
	CursorResize
	// CursorResizeVertical is the up and down arrows, over a bottom edge
	// dragged.
	CursorResizeVertical
	// CursorResizeCornerLeft and CursorResizeCornerRight are the diagonal
	// arrows, over a bottom corner dragged: the left one's, rising to the
	// right, and the right one's, falling to the right.
	CursorResizeCornerLeft
	CursorResizeCornerRight
)

// AddOverlay adds an overlay over those added before it. The order is
// fixed, not the order they open in, and the top one open takes the input:
// add one that opens from another after it.
func (window *Window) AddOverlay(overlay Overlay) {
	window.overlays = append(window.overlays, overlay)
}

// TopOverlay is the highest overlay open, or nil. The window's own
// question (Ask) is over them all.
func (window *Window) TopOverlay() *Overlay {
	if window.askOverlay != nil && window.askOverlay.Open() {
		return window.askOverlay
	}
	for index := len(window.overlays) - 1; index >= 0; index-- {
		if window.overlays[index].Open() {
			return &window.overlays[index]
		}
	}
	return nil
}

// drawOverlays draws the overlays open, lowest first.
func (window *Window) drawOverlays(screen *ebiten.Image) {
	for _, overlay := range window.overlays {
		if overlay.Open() {
			overlay.Draw(screen)
		}
	}
	if window.askOverlay != nil && window.askOverlay.Open() {
		window.askOverlay.Draw(screen)
	}
}
