package widgets

import (
	stdimage "image"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// BarSize is a scrollbar's thickness before scaling.
const BarSize = scrollBar

// Span is what a scrollbar shows: its track on the screen, how much
// there is, how much shows, and how far it is scrolled, all in one unit,
// as lines or pixels.
type Span struct {
	Track stdimage.Rectangle
	Total float64
	Shown float64
	At    float64
}

// Bar is a scrollbar drawn by hand, for a widget that scrolls itself: its
// thumb is as long as the part shown, and dragged it scrolls. It keeps
// only whether it is held; the widget gives it its Span each time.
type Bar struct {
	Vertical bool
	kit      Kit
	dragging bool
	grabbed  int
}

// Bar makes a scrollbar, up and down or across.
func (kit Kit) Bar(vertical bool) *Bar { return &Bar{Vertical: vertical, kit: kit} }

// along is a rectangle's length the way the bar runs, and where it
// starts.
func (bar *Bar) along(rect stdimage.Rectangle) (int, int) {
	if bar.Vertical {
		return rect.Dy(), rect.Min.Y
	}
	return rect.Dx(), rect.Min.X
}

func (bar *Bar) coordinate(point stdimage.Point) int {
	if bar.Vertical {
		return point.Y
	}
	return point.X
}

// Needed says whether there is more than shows, so the bar is drawn.
func (span Span) Needed() bool { return span.Total > span.Shown && !span.Track.Empty() }

// Thumb is the thumb in its track, or empty when all shows.
func (bar *Bar) Thumb(span Span) stdimage.Rectangle {
	if !span.Needed() {
		return stdimage.Rectangle{}
	}
	length, start := bar.along(span.Track)
	thumb := min(length, max(int(float64(length)*span.Shown/span.Total), int(16*bar.kit.Factor())))
	room := float64(length - thumb)
	offset := start + int(room*min(max(span.At/(span.Total-span.Shown), 0), 1))
	if bar.Vertical {
		return stdimage.Rect(span.Track.Min.X, offset, span.Track.Max.X, offset+thumb)
	}
	return stdimage.Rect(offset, span.Track.Min.Y, offset+thumb, span.Track.Max.Y)
}

// Press is a press at a point: on the thumb it takes it; elsewhere in the
// track the thumb jumps there, taken by its middle. It says where to
// scroll to, and whether the press was the bar's.
func (bar *Bar) Press(point stdimage.Point, span Span) (float64, bool) {
	if !span.Needed() || !point.In(span.Track) {
		return span.At, false
	}
	thumb := bar.Thumb(span)
	_, start := bar.along(thumb)
	bar.dragging = true
	bar.grabbed = bar.coordinate(point) - start
	if !point.In(thumb) {
		length, _ := bar.along(thumb)
		bar.grabbed = length / 2
		return bar.Drag(point, span), true
	}
	return span.At, true
}

// Drag is the thumb held moved to a point: it says where to scroll to.
func (bar *Bar) Drag(point stdimage.Point, span Span) float64 {
	if !bar.dragging || !span.Needed() {
		return span.At
	}
	thumbLength, _ := bar.along(bar.Thumb(span))
	length, start := bar.along(span.Track)
	room := length - thumbLength
	if room <= 0 {
		return span.At
	}
	offset := min(max(bar.coordinate(point)-bar.grabbed-start, 0), room)
	return float64(offset) / float64(room) * (span.Total - span.Shown)
}

// Dragging says whether the thumb is held.
func (bar *Bar) Dragging() bool { return bar.dragging }

// Release lets the thumb go.
func (bar *Bar) Release() { bar.dragging = false }

// Draw draws the track and the thumb, darker while held; nothing when
// all shows.
func (bar *Bar) Draw(screen *ebiten.Image, span Span) {
	if !span.Needed() {
		return
	}
	theme := bar.kit.Theme
	track, thumb := span.Track, bar.Thumb(span)
	vector.FillRect(screen, float32(track.Min.X), float32(track.Min.Y), float32(track.Dx()), float32(track.Dy()), theme.ScrollTrack, false)
	shade := theme.ScrollThumb
	if bar.dragging {
		shade = theme.Dim
	}
	vector.FillRect(screen, float32(thumb.Min.X), float32(thumb.Min.Y), float32(thumb.Dx()), float32(thumb.Dy()), shade, false)
}
