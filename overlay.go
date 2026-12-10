package coreframe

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
}

// AddOverlay adds an overlay over those added before it. The order is
// fixed, not the order they open in, and the top one open takes the input:
// add one that opens from another after it.
func (window *Window) AddOverlay(overlay Overlay) {
	window.overlays = append(window.overlays, overlay)
}

// TopOverlay is the highest overlay open, or nil.
func (window *Window) TopOverlay() *Overlay {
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
}
