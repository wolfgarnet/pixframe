package widgets

import (
	stdimage "image"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
)

// enteringRise is how far under its place a widget comes in from, before
// scaling.
const enteringRise = 10

// Entering shows one widget coming in: faded and a little under its place at
// first, less so each frame, until it is there. Its place is its own from the
// start, so nothing around it moves, and it can be pressed at once.
//
// Its beginning is a time rather than its making, so that an app that makes
// its widgets again meanwhile gives the same one, and it goes on.
type Entering struct {
	*widget.Container
	kit    Kit
	began  time.Time
	length time.Duration
	// now is the clock.
	now func() time.Time
	// buffer is what the widget is drawn to while it comes in, nil after.
	buffer *ebiten.Image
}

// Entering has a widget come in, from when it began and for so long. A length
// of 0 shows it as it is, as for those who want no movement. It takes the
// widget's place, with its layout data.
func (kit Kit) Entering(child widget.PreferredSizeLocateableWidget, began time.Time, length time.Duration) *Entering {
	entering := &Entering{kit: kit, began: began, length: length, now: time.Now}
	entering.Container = widget.NewContainer(
		widget.ContainerOpts.Layout(filling{}),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(child.GetWidget().LayoutData)),
	)
	entering.AddChild(child)
	return entering
}

// Done says it is in its place.
func (entering *Entering) Done() bool { return entering.share() >= 1 }

// share is how far in it is, from 0 to 1: fast at first, and slower as it
// arrives.
func (entering *Entering) share() float64 {
	passed := entering.now().Sub(entering.began)
	if entering.length <= 0 || passed >= entering.length {
		return 1
	}
	left := 1 - float64(max(0, passed))/float64(entering.length)
	return 1 - left*left*left
}

// Render draws it where it has come to.
func (entering *Entering) Render(screen *ebiten.Image) {
	share := entering.share()
	if share >= 1 {
		if entering.buffer != nil {
			entering.buffer.Deallocate()
			entering.buffer = nil
		}
		entering.Container.Render(screen)
		return
	}
	// Widgets draw where they are in the window, so the buffer has its bounds.
	if entering.buffer == nil || entering.buffer.Bounds() != screen.Bounds() {
		if entering.buffer != nil {
			entering.buffer.Deallocate()
		}
		entering.buffer = ebiten.NewImageWithOptions(screen.Bounds(), nil)
	} else {
		entering.buffer.Clear()
	}
	entering.Container.Render(entering.buffer)
	shown := entering.GetWidget().Rect.Intersect(screen.Bounds())
	if shown.Empty() {
		return
	}
	options := &ebiten.DrawImageOptions{}
	options.GeoM.Translate(float64(shown.Min.X), float64(shown.Min.Y)+(1-share)*enteringRise*entering.kit.Factor())
	options.ColorScale.ScaleAlpha(float32(share))
	screen.DrawImage(entering.buffer.SubImage(shown).(*ebiten.Image), options)
}

// filling gives its one widget all there is.
type filling struct{}

// PreferredSize is part of ebitenui's layout interface.
func (filling) PreferredSize(widgets []widget.PreferredSizeLocateableWidget) (int, int) {
	if len(widgets) == 0 {
		return 0, 0
	}
	return widgets[0].PreferredSize()
}

// Layout is part of ebitenui's layout interface.
func (filling) Layout(widgets []widget.PreferredSizeLocateableWidget, rect stdimage.Rectangle) {
	for _, child := range widgets {
		child.SetLocation(rect)
	}
}
