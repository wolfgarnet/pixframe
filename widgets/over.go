package widgets

import (
	stdimage "image"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
)

// Corner is the corner of an area a strip is pinned to.
type Corner int

const (
	TopLeft Corner = iota
	TopRight
	BottomLeft
	BottomRight
)

// Pin is a strip's layout data in an Over: the corner it keeps to.
type Pin struct {
	Corner Corner
}

// OverLayout lays its first widget over the whole of its area, and each
// other at its own size in the corner its Pin names, Margin pixels in.
// They are drawn in order, so the pinned ones lie on top.
type OverLayout struct {
	Margin int
}

// PreferredSize is part of ebitenui's layout interface: the first
// widget's.
func (layout OverLayout) PreferredSize(widgets []widget.PreferredSizeLocateableWidget) (int, int) {
	if len(widgets) == 0 {
		return 0, 0
	}
	return widgets[0].PreferredSize()
}

// Layout is part of ebitenui's layout interface.
func (layout OverLayout) Layout(widgets []widget.PreferredSizeLocateableWidget, rect stdimage.Rectangle) {
	for index, child := range widgets {
		if index == 0 {
			child.SetLocation(rect)
			continue
		}
		width, height := child.PreferredSize()
		inside := rect.Inset(layout.Margin)
		at := stdimage.Pt(inside.Min.X, inside.Min.Y)
		corner := TopLeft
		if pin, ok := child.GetWidget().LayoutData.(Pin); ok {
			corner = pin.Corner
		}
		if corner == TopRight || corner == BottomRight {
			at.X = inside.Max.X - width
		}
		if corner == BottomLeft || corner == BottomRight {
			at.Y = inside.Max.Y - height
		}
		child.SetLocation(stdimage.Rectangle{Min: at, Max: at.Add(stdimage.Pt(width, height))})
	}
}

// Sizes before scaling: a strip's room inside and between its controls,
// how far it keeps from the edges, and its corners' radius.
const (
	stripPadding = 4
	stripGap     = 6
	stripMargin  = 8
	stripRadius  = 6
)

// Strip is a small row of controls to lie over a canvas, pinned to one of
// its corners: how the canvas is shown, as which series or which layer,
// kept with it rather than in a side pane, since it changes the view and
// not what is viewed. Put it in an Over with the canvas.
func (kit Kit) Strip(corner Corner, controls ...widget.PreferredSizeLocateableWidget) *widget.Container {
	theme := kit.Theme
	strip := widget.NewContainer(
		widget.ContainerOpts.Layout(kit.RowLayout(stripGap,
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Padding(kit.InsetsSimple(stripPadding)),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(Pin{Corner: corner})),
	)
	kit.Background(strip, func(scale float64) *image.NineSlice {
		return EdgedImage(theme.HeaderBackground, theme.Border, int(stripRadius*scale), max(1, int(scale)))
	})
	for _, control := range controls {
		control.GetWidget().LayoutData = widget.RowLayoutData{Position: widget.RowLayoutPositionCenter}
		strip.AddChild(control)
	}
	return strip
}

// Over puts strips over a canvas, which fills the whole of it. Give the
// canvas OnStrip, so the mouse over a strip is the strip's alone.
func (kit Kit) Over(canvas widget.PreferredSizeLocateableWidget, strips ...*widget.Container) *widget.Container {
	layout := &OverLayout{Margin: int(stripMargin * kit.Factor())}
	Keep(kit, layout, func(target *OverLayout, scale float64) { target.Margin = int(stripMargin * scale) })
	over := widget.NewContainer(widget.ContainerOpts.Layout(layout))
	over.AddChild(canvas)
	for _, strip := range strips {
		over.AddChild(strip)
	}
	return over
}

// OnStrip says whether a point is on a strip of an Over, one that shows
// and holds something.
func OnStrip(over *widget.Container, point stdimage.Point) bool {
	for index, child := range over.Children() {
		if index == 0 || !child.GetWidget().IsVisible() {
			continue
		}
		if container, ok := child.(*widget.Container); ok && len(container.Children()) == 0 {
			continue
		}
		if point.In(child.GetWidget().Rect) {
			return true
		}
	}
	return false
}
