package panel

import (
	stdimage "image"
	"math"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
)

// edges are the sides of a panel a drag resizes, as bits. The top is the
// title bar, which moves the panel, so it doesn't resize it.
type edges int

const (
	leftEdge edges = 1 << iota
	rightEdge
	bottomEdge
)

// Sizes before scaling: the band along a side the mouse takes it by, the
// narrowest a panel goes, its scrollbar's width, and how far a notch of
// the wheel scrolls.
const (
	bandWidth    = 5
	leastWidth   = 80
	sliderSize   = 8
	wheelScrolls = 40
)

// resizeState is a drag of a resizable panel's edges: the edges under the
// mouse, those dragged, and where the drag began.
type resizeState struct {
	hovered  edges
	dragging edges
	from     stdimage.Point
	start    stdimage.Rectangle
}

// band is the width of the band along a side the mouse takes it by.
func (panel *Panel) band() int { return max(3, int(bandWidth*panel.kit.Factor())) }

// sliderWidth is the scrollbar's width.
func (panel *Panel) sliderWidth() int { return max(4, int(sliderSize*panel.kit.Factor())) }

// makeScrolling puts the body in a scroll container, with a scrollbar
// beside it for when there is more than fits.
func (panel *Panel) makeScrolling() {
	background := image.NewNineSliceColor(panel.kit.Theme.HeaderBackground)
	panel.scroll = widget.NewScrollContainer(
		widget.ScrollContainerOpts.Content(panel.content),
		widget.ScrollContainerOpts.StretchContentWidth(),
		widget.ScrollContainerOpts.Image(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
	)
	params := panel.kit.SliderParams()
	panel.slider = widget.NewSlider(
		widget.SliderOpts.Direction(widget.DirectionVertical),
		widget.SliderOpts.MinMax(0, 1000),
		widget.SliderOpts.Images(params.TrackImage, params.HandleImage),
		widget.SliderOpts.MinHandleSize(*params.MinHandleSize),
		widget.SliderOpts.TrackPadding(params.TrackPadding),
		widget.SliderOpts.PageSizeFunc(func() int {
			view, content := panel.scroll.ViewRect().Dy(), panel.scroll.ContentRect().Dy()
			if content <= 0 {
				return 1000
			}
			return int(math.Round(float64(view) / float64(content) * 1000))
		}),
		widget.SliderOpts.ChangedHandler(func(args *widget.SliderChangedEventArgs) {
			panel.scroll.ScrollTop = float64(args.Slider.Current) / 1000
		}),
		widget.SliderOpts.WidgetOpts(widget.WidgetOpts.MinSize(panel.sliderWidth(), 0)),
	)
	panel.body = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(background),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{true, false}, []bool{true}),
		)),
	)
	panel.body.AddChild(panel.scroll)
}

// overflow is how much taller the body is than the room it has, 0 when
// it fits.
func (panel *Panel) overflow() int {
	view := panel.scroll.ViewRect()
	if view.Empty() {
		return 0
	}
	_, height := panel.content.PreferredSize()
	return max(0, height-view.Dy())
}

// syncSlider shows the scrollbar while the body is taller than its room,
// and keeps it at the scroll.
func (panel *Panel) syncSlider() {
	if !panel.shown {
		return
	}
	needed := panel.overflow() > 0
	if needed != panel.sliderShown {
		panel.sliderShown = needed
		if needed {
			panel.body.AddChild(panel.slider)
		} else {
			panel.body.RemoveChild(panel.slider)
			panel.scroll.ScrollTop = 0
		}
		panel.body.RequestRelayout()
	}
	if needed {
		panel.slider.Current = int(math.Round(panel.scroll.ScrollTop * 1000))
	}
}

// Wheel scrolls the body of a resizable panel by notches of the wheel,
// up for a positive notch, as the wheel does over it.
func (panel *Panel) Wheel(notches float64) {
	over := panel.overflow()
	if over <= 0 {
		return
	}
	step := wheelScrolls * panel.kit.Factor() / float64(over)
	panel.scroll.ScrollTop = min(max(panel.scroll.ScrollTop-notches*step, 0), 1)
	panel.slider.Current = int(math.Round(panel.scroll.ScrollTop * 1000))
}

// watchMouse reads this tick's mouse for the panel's edges and wheel,
// while the window takes input.
func (panel *Panel) watchMouse() {
	if !panel.shown || panel.window.TopOverlay() != nil || panel.window.ShownBlock() != nil {
		panel.resize = resizeState{}
		panel.light()
		return
	}
	point := stdimage.Pt(ebiten.CursorPosition())
	panel.Pointer(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft), ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft))
	if _, vertical := ebiten.Wheel(); vertical != 0 && point.In(panel.scroll.ViewRect()) {
		panel.Wheel(vertical)
	}
}

// Pointer acts on the mouse at a point, as the mouse does: a press on a
// side or a bottom corner and a drag resize the panel. held says the
// button is down.
func (panel *Panel) Pointer(point stdimage.Point, pressed bool, held bool) {
	state := &panel.resize
	if state.dragging != 0 {
		if held {
			panel.resizeTo(point)
			return
		}
		state.dragging = 0
		if panel.frame.GetContainer().GetWidget().Rect != state.start {
			panel.changed()
		}
	}
	state.hovered = panel.edgesAt(point)
	if pressed && state.hovered != 0 {
		state.dragging = state.hovered
		state.from = point
		state.start = panel.frame.GetContainer().GetWidget().Rect
	}
	panel.light()
}

// edgesAt are the edges whose band is at a point: the sides below the
// title bar, and the bottom.
func (panel *Panel) edgesAt(point stdimage.Point) edges {
	rect := panel.Rect()
	if !panel.options.Resizable || !point.In(rect) || point.Y < rect.Min.Y+panel.titleHeight() {
		return 0
	}
	band := panel.band()
	var found edges
	if point.X < rect.Min.X+band {
		found |= leftEdge
	}
	if point.X >= rect.Max.X-band {
		found |= rightEdge
	}
	if point.Y >= rect.Max.Y-band {
		found |= bottomEdge
	}
	return found
}

// resizeTo sizes the panel for a drag of its edges to a point.
func (panel *Panel) resizeTo(point stdimage.Point) {
	state := &panel.resize
	moved := point.Sub(state.from)
	rect := state.start
	if state.dragging&leftEdge != 0 {
		rect.Min.X += moved.X
	}
	if state.dragging&rightEdge != 0 {
		rect.Max.X += moved.X
	}
	if state.dragging&bottomEdge != 0 {
		rect.Max.Y += moved.Y
	}
	rect = panel.limit(rect, state.dragging)
	if rect == panel.frame.GetContainer().GetWidget().Rect {
		return
	}
	panel.sized = true
	if rect.Min != state.start.Min {
		// Its left side dragged, the panel moved: the place is the user's.
		panel.moved = true
		panel.placed = true
	}
	panel.frame.SetLocation(rect)
	panel.frame.RequestRelayout()
	panel.at = rect.Min
}

// limit keeps a panel's rectangle no smaller than the title bar and a line
// of the body, and inside the window, moving the edges dragged.
func (panel *Panel) limit(rect stdimage.Rectangle, dragged edges) stdimage.Rectangle {
	insets := panel.insets()
	metrics := (*panel.kit.TextFace()).Metrics()
	leastHeight := panel.titleHeight() + int(metrics.HAscent+metrics.HDescent) + 2*int(padding*panel.kit.Factor()) + insets.Top + insets.Bottom
	leastWide := int(leastWidth * panel.kit.Factor())
	bounds := panel.window.Bounds()
	if !bounds.Empty() {
		rect.Min.X = max(rect.Min.X, bounds.Min.X)
		rect.Max.X = min(rect.Max.X, bounds.Max.X)
		rect.Max.Y = min(rect.Max.Y, bounds.Max.Y)
	}
	if rect.Dx() < leastWide {
		if dragged&leftEdge != 0 {
			rect.Min.X = rect.Max.X - leastWide
		} else {
			rect.Max.X = rect.Min.X + leastWide
		}
	}
	if rect.Dy() < leastHeight {
		rect.Max.Y = rect.Min.Y + leastHeight
	}
	return rect
}

// light lights the panel's edge while the mouse is on a band of it, or
// drags one.
func (panel *Panel) light() {
	lit := panel.resize.hovered != 0 || panel.resize.dragging != 0
	if lit == panel.lighted {
		return
	}
	panel.lighted = lit
	if lit {
		panel.edge.SetBackgroundImage(panel.lit)
		return
	}
	panel.edge.SetBackgroundImage(panel.plain)
}

// Lit says whether the panel's edge is lit, as over a band of it.
func (panel *Panel) Lit() bool { return panel.lighted }

// CursorAt is the mouse cursor over the panel: the resize arrows over a
// band of its edge, or while one is dragged.
func (panel *Panel) CursorAt(point stdimage.Point) pixframe.Cursor {
	at := panel.resize.dragging
	if at == 0 {
		at = panel.edgesAt(point)
	}
	switch {
	case at&bottomEdge != 0 && at&leftEdge != 0:
		return pixframe.CursorResizeCornerLeft
	case at&bottomEdge != 0 && at&rightEdge != 0:
		return pixframe.CursorResizeCornerRight
	case at&bottomEdge != 0:
		return pixframe.CursorResizeVertical
	case at != 0:
		return pixframe.CursorResize
	}
	return pixframe.CursorDefault
}
