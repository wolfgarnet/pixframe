package widgets

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/widget"
)

// FlowLayout lays its widgets out left to right, starting a new line when
// the next would not fit, as words wrap: chips that a narrow pane stacks
// and a wide one strings along. ebitenui has no wrapping layout.
//
// How tall it is depends on how wide it is, and a layout is asked its size
// before it is told its width; so it answers from the width it was last
// laid out at, and calls relayout when that width changes, so what holds
// it can be laid out again at the height that width needs. A first frame
// has no width, and stacks one to a line.
type FlowLayout struct {
	spacing int
	// width is the width it was last laid out at.
	width    int
	relayout func()
}

// NewFlowLayout is a flow layout with spacing pixels between widgets and
// between lines. relayout, when not nil, is called when the width given
// changes: a container's RequestRelayout, or the window's.
func NewFlowLayout(spacing int, relayout func()) *FlowLayout {
	return &FlowLayout{spacing: spacing, relayout: relayout}
}

// PreferredSize is part of ebitenui's layout interface: as wide as its
// widest widget, so it never widens what holds it, and as tall as its
// lines are at the width it last had.
func (layout *FlowLayout) PreferredSize(widgets []widget.PreferredSizeLocateableWidget) (int, int) {
	widest := 0
	for _, child := range widgets {
		width, _ := child.PreferredSize()
		widest = max(widest, width)
	}
	_, height := layout.place(widgets, max(layout.width, widest), nil)
	return widest, height
}

// Layout is part of ebitenui's layout interface.
func (layout *FlowLayout) Layout(widgets []widget.PreferredSizeLocateableWidget, rect stdimage.Rectangle) {
	if rect.Dx() != layout.width {
		layout.width = rect.Dx()
		if layout.relayout != nil {
			layout.relayout()
		}
	}
	layout.place(widgets, rect.Dx(), func(child widget.PreferredSizeLocateableWidget, at stdimage.Rectangle) {
		child.SetLocation(at.Add(rect.Min))
	})
}

// place puts each widget on its line within width, telling locate where,
// and gives how wide and tall the lines came to.
func (layout *FlowLayout) place(widgets []widget.PreferredSizeLocateableWidget, width int, locate func(widget.PreferredSizeLocateableWidget, stdimage.Rectangle)) (int, int) {
	x, y, lineHeight, used := 0, 0, 0, 0
	for _, child := range widgets {
		childWidth, childHeight := child.PreferredSize()
		if x > 0 && x+childWidth > width {
			x = 0
			y += lineHeight + layout.spacing
			lineHeight = 0
		}
		if locate != nil {
			locate(child, stdimage.Rect(x, y, x+childWidth, y+childHeight))
		}
		x += childWidth + layout.spacing
		used = max(used, x-layout.spacing)
		lineHeight = max(lineHeight, childHeight)
	}
	return used, y + lineHeight
}
