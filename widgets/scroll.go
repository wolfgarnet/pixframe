package widgets

import (
	stdimage "image"
	"image/color"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Sizes before scaling: a scroll's bar and the gap left of it; how far
// one notch of the wheel scrolls.
const (
	scrollBar   = 5
	scrollGap   = 3
	scrollNotch = 40
)

// Scroll shows a column in the room it is given and scrolls it when it is
// longer: by the wheel over it, or by dragging the bar at its right,
// which shows only then. Ctrl+wheel doesn't scroll: it is left to what
// is under the mouse, to zoom. It asks for little height of its own, so a grid
// that stretches it gives it what is left rather than what the column
// would like.
type Scroll struct {
	*widget.Container
	kit     Kit
	view    *widget.ScrollContainer
	content *widget.Container
	// dragging says the bar is held, grabbed how far down the thumb it
	// was taken.
	dragging bool
	grabbed  int
}

// Scroll wraps a column to scroll it.
func (kit Kit) Scroll(content *widget.Container) *Scroll {
	scroll := &Scroll{kit: kit, content: content}
	scroll.view = widget.NewScrollContainer(
		widget.ScrollContainerOpts.Content(content),
		widget.ScrollContainerOpts.StretchContentWidth(),
		widget.ScrollContainerOpts.Padding(kit.Insets(0, scrollBar+scrollGap, 0, 0)),
		// Clear behind, so the column shows on what holds it.
		widget.ScrollContainerOpts.Image(&widget.ScrollContainerImage{
			Idle: image.NewNineSliceColor(color.NRGBA{}),
			Mask: image.NewNineSliceColor(kit.Theme.Background),
		}),
		widget.ScrollContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			StretchHorizontal: true,
			StretchVertical:   true,
		})),
	)
	scroll.Container = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	scroll.Container.AddChild(scroll.view)
	return scroll
}

// PreferredSize is the column's width and a little height: what the
// scroll gets is what is left where it is put.
func (scroll *Scroll) PreferredSize() (int, int) {
	width, _ := scroll.view.PreferredSize()
	return width, int(scrollNotch * scroll.kit.Factor())
}

// Content is the column scrolled.
func (scroll *Scroll) Content() *widget.Container { return scroll.content }

// overflow is how much longer the column is than the room it has; 0 when
// it fits.
func (scroll *Scroll) overflow() int {
	_, height := scroll.content.PreferredSize()
	return max(0, height-scroll.view.ViewRect().Dy())
}

// Offset is how far down the column is scrolled, in pixels.
func (scroll *Scroll) Offset() int {
	return int(scroll.view.ScrollTop * float64(scroll.overflow()))
}

// ScrollBy scrolls by pixels, down for more, kept within the column.
func (scroll *Scroll) ScrollBy(pixels int) {
	overflow := scroll.overflow()
	if overflow == 0 {
		scroll.view.ScrollTop = 0
		return
	}
	offset := min(max(scroll.Offset()+pixels, 0), overflow)
	scroll.view.ScrollTop = float64(offset) / float64(overflow)
}

// thumb is the bar's thumb, and the track it moves in; empty when the
// column fits.
func (scroll *Scroll) thumb() (stdimage.Rectangle, stdimage.Rectangle) {
	overflow := scroll.overflow()
	rect := scroll.GetWidget().Rect
	if overflow == 0 || rect.Empty() {
		return stdimage.Rectangle{}, stdimage.Rectangle{}
	}
	width := int(scrollBar * scroll.kit.Factor())
	track := stdimage.Rect(rect.Max.X-width, rect.Min.Y, rect.Max.X, rect.Max.Y)
	height := track.Dy()
	length := max(height*height/(height+overflow), int(16*scroll.kit.Factor()))
	top := track.Min.Y + int(float64(height-length)*scroll.view.ScrollTop)
	return stdimage.Rect(track.Min.X, top, track.Max.X, top+length), track
}

// Update scrolls by the wheel over the scroll and by the bar dragged,
// before the column sees the mouse.
func (scroll *Scroll) Update(update *widget.UpdateObject) {
	point := stdimage.Pt(ebiten.CursorPosition())
	thumb, track := scroll.thumb()
	// Ctrl+wheel is a zoom and Shift+wheel a scroll sideways, left to
	// what is under the mouse, as a map in a page zooms and pans while
	// the page scrolls by the wheel alone.
	zooming := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	sideways := ebiten.IsKeyPressed(ebiten.KeyShift)
	if point.In(scroll.GetWidget().Rect) && !zooming && !sideways {
		if _, wheel := ebiten.Wheel(); wheel != 0 {
			scroll.ScrollBy(-int(wheel * scrollNotch * scroll.kit.Factor()))
		}
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && point.In(track) {
		scroll.Press(point)
	}
	if scroll.dragging {
		if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			scroll.Drag(point)
		} else {
			scroll.dragging = false
		}
	}
	if scroll.dragging || point.In(thumb) {
		input.SetCursorShape(input.CURSOR_POINTER)
	}
	scroll.Container.Update(update)
}

// Press is a press on the bar: on the thumb it takes it; above or below,
// the thumb jumps there and is taken by its middle.
func (scroll *Scroll) Press(point stdimage.Point) {
	thumb, track := scroll.thumb()
	if !point.In(track) {
		return
	}
	scroll.dragging = true
	scroll.grabbed = point.Y - thumb.Min.Y
	if !point.In(thumb) {
		scroll.grabbed = thumb.Dy() / 2
		scroll.Drag(point)
	}
}

// Drag moves the thumb held to a point.
func (scroll *Scroll) Drag(point stdimage.Point) {
	thumb, track := scroll.thumb()
	room := track.Dy() - thumb.Dy()
	if room <= 0 {
		return
	}
	top := min(max(point.Y-scroll.grabbed-track.Min.Y, 0), room)
	scroll.view.ScrollTop = float64(top) / float64(room)
}

// Render draws the column, and the bar while it is longer than the room.
func (scroll *Scroll) Render(screen *ebiten.Image) {
	scroll.Container.Render(screen)
	thumb, track := scroll.thumb()
	if thumb.Empty() {
		return
	}
	vector.FillRect(screen, float32(track.Min.X), float32(track.Min.Y), float32(track.Dx()), float32(track.Dy()), scroll.kit.Theme.ScrollTrack, false)
	shade := scroll.kit.Theme.ScrollThumb
	if scroll.dragging {
		shade = scroll.kit.Theme.Dim
	}
	vector.FillRect(screen, float32(thumb.Min.X), float32(thumb.Min.Y), float32(thumb.Dx()), float32(thumb.Dy()), shade, false)
}
