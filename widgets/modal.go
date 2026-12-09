package widgets

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/widget"
)

// ModalMargin is the share of the window's width and height left around a
// window modal on each side: it takes the middle 90%.
const ModalMargin = 0.05

// MarginLayout places its children in the middle of its area, a share of
// the width and height left free on each side. It follows the window as it
// is resized, where fixed padding would not.
type MarginLayout struct {
	Margin float64
}

func (layout MarginLayout) PreferredSize(widgets []widget.PreferredSizeLocateableWidget) (int, int) {
	return 0, 0
}

func (layout MarginLayout) Layout(widgets []widget.PreferredSizeLocateableWidget, rect stdimage.Rectangle) {
	inner := ModalRect(rect, layout.Margin)
	for _, child := range widgets {
		child.SetLocation(inner)
	}
}

// ModalRect is area with margin of its width and height cut off each side.
func ModalRect(area stdimage.Rectangle, margin float64) stdimage.Rectangle {
	horizontal := int(float64(area.Dx()) * margin)
	vertical := int(float64(area.Dy()) * margin)
	return stdimage.Rect(area.Min.X+horizontal, area.Min.Y+vertical, area.Max.X-horizontal, area.Max.Y-vertical)
}
