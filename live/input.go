package live

import (
	stdimage "image"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
)

// pointerState is what the mouse did last.
type pointerState struct {
	// at is where it is, and inside whether that is on the graph.
	at     stdimage.Point
	inside bool
	// pressed says it went down on the plot, at fromX, with fromEnd at the
	// right edge and the plot fromWidth wide; dragging that it has moved
	// far enough since to drag through time.
	pressed   bool
	dragging  bool
	fromX     int
	fromEnd   time.Time
	fromWidth float64
	// legend is the legend entry it went down on, -1 for none.
	legend int
}

// dragStart is how far the mouse moves, pressed, before it drags: a
// click alone doesn't pause the graph.
const dragStart = 3

// Register gives the graph Escape, to follow the clock again, and the
// hand over its legend.
func (view *View) Register(window *pixframe.Window) {
	view.window = window
	window.AddCursor(view.CursorAt)
	window.AddEscape(view.Escape)
}

// Escape follows the clock again when the graph is paused, and says
// whether it did. A graph with no place on screen takes no Escape.
func (view *View) Escape() bool {
	if view.widget.Rect.Empty() || !view.paused {
		return false
	}
	view.Follow()
	return true
}

// CursorAt is the hand over a legend entry, which a click hides or shows.
func (view *View) CursorAt(point stdimage.Point) pixframe.Cursor {
	if !point.In(view.widget.Rect) || view.covered(point) {
		return pixframe.CursorDefault
	}
	if view.legendAt(point) >= 0 {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

// legendAt is the series whose legend entry is at a point, or -1.
func (view *View) legendAt(point stdimage.Point) int {
	laid := view.layout(view.counts.Now())
	for _, entry := range laid.legend {
		if entry.area.contains(float64(point.X), float64(point.Y)) {
			return entry.series
		}
	}
	return -1
}

// watchKeys reads this tick's keys.
func (view *View) watchKeys() {
	for _, character := range ebiten.AppendInputChars(nil) {
		view.Typed(character)
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowLeft, ebiten.KeyArrowRight} {
		if repeated(key) {
			view.Key(key)
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyHome, ebiten.KeyEnd} {
		if inpututil.IsKeyJustPressed(key) {
			view.Key(key)
		}
	}
}

// repeated says whether a key was pressed this tick, or is held long
// enough to repeat.
func repeated(key ebiten.Key) bool {
	duration := inpututil.KeyPressDuration(key)
	if duration == 1 {
		return true
	}
	delay, interval := ebiten.TPS()*2/5, max(1, ebiten.TPS()/25)
	return duration > delay && (duration-delay)%interval == 0
}

// Key acts on a key: ← and → move back and forth by a tenth of the span,
// pausing the graph; Home goes to the oldest kept; End follows the clock.
func (view *View) Key(key ebiten.Key) {
	switch key {
	case ebiten.KeyArrowLeft:
		view.move(-view.options.Span / 10)
	case ebiten.KeyArrowRight:
		view.move(view.options.Span / 10)
	case ebiten.KeyHome:
		view.ShowUntil(time.Time{})
	case ebiten.KeyEnd:
		view.Follow()
	}
}

// Typed acts on a character: + shows a shorter span, - a longer.
func (view *View) Typed(character rune) {
	switch character {
	case '+', '=':
		view.ZoomAt(-1, view.mouseFromRight())
	case '-', '_':
		view.ZoomAt(1, view.mouseFromRight())
	}
}

// Zoom steps through the spans, shorter by -1 or longer by 1, keeping
// the time at the right edge.
func (view *View) Zoom(by int) { view.ZoomAt(by, 0) }

// ZoomAt steps through the spans, shorter by -1 or longer by 1, keeping
// the time at a place on the plot where it is: fromRight is how far the
// place is from the plot's right edge, as a part of its width, 0 at the
// edge and 1 at the left. A place left of the edge moves the edge, so
// zooming in there pauses the graph, and zooming out to now follows it
// again.
func (view *View) ZoomAt(by int, fromRight float64) {
	span := view.options.Span
	at := 0
	for index, candidate := range view.spans {
		if candidate <= span {
			at = index
		}
	}
	if view.spans[at] < span && by < 0 {
		// Between two spans, a step shorter is the one just under.
		by++
	}
	view.zoomTo(view.spans[max(0, min(len(view.spans)-1, at+by))], fromRight)
}

// wheelZoom is how much a notch of the wheel changes the span.
const wheelZoom = 1.2

// ZoomBy changes the span by a factor, smaller to show less, as the
// wheel does: any span from the shortest of Spans to the longest, in
// whole seconds. It keeps the time at a place on the plot as ZoomAt does.
func (view *View) ZoomBy(factor float64, fromRight float64) {
	if factor <= 0 {
		return
	}
	next := time.Duration(float64(view.options.Span) * factor).Round(time.Second)
	next = max(view.spans[0], min(view.spans[len(view.spans)-1], next))
	view.zoomTo(next, fromRight)
}

// zoomTo shows a span, keeping the time fromRight of the way in from
// the right edge where it is. Past now, the edge stops at now and the
// graph follows.
func (view *View) zoomTo(next time.Duration, fromRight float64) {
	span := view.options.Span
	fromRight = max(0, min(1, fromRight))
	if fromRight > 0 && next != span {
		end := view.end(view.counts.Now())
		kept := end.Add(-time.Duration(fromRight * float64(span)))
		view.paused, view.pausedEnd = true, kept.Add(time.Duration(fromRight*float64(next)))
	}
	view.SetSpan(next)
}

// mouseFromRight is how far the mouse is from the plot's right edge, as a
// part of its width, while it is on the plot; else 0, the edge itself.
func (view *View) mouseFromRight() float64 {
	if !view.pointer.inside {
		return 0
	}
	plot := view.layout(view.counts.Now()).plot
	x, y := float64(view.pointer.at.X), float64(view.pointer.at.Y)
	if !plot.contains(x, y) || plot.width() <= 0 {
		return 0
	}
	return (plot.right - x) / plot.width()
}

// move moves the time at the right edge, pausing the graph; reaching now,
// it follows the clock again.
func (view *View) move(by time.Duration) {
	view.ShowUntil(view.end(view.counts.Now()).Add(by))
}

// watchMouse reads this tick's mouse.
func (view *View) watchMouse() {
	point := stdimage.Pt(ebiten.CursorPosition())
	if view.covered(point) && !view.pointer.pressed {
		view.pointer.inside = false
		return
	}
	if point.In(view.widget.Rect) {
		if horizontal, vertical := ebiten.Wheel(); horizontal != 0 || vertical != 0 {
			view.Wheel(horizontal, vertical, pixframe.HeldModifiers().Control)
		}
	}
	view.Pointer(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft), inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft))
}

// covered says whether something lying over the graph has a point: a
// strip of its own, or what floats over the window.
func (view *View) covered(point stdimage.Point) bool {
	return view.Covered != nil && view.Covered(point) || view.window.Covered(point)
}

// Wheel acts on the wheel over the graph: up or left goes back in time,
// down or right forward, a twentieth of the span a notch; with Control,
// up shows less time and down more, a fifth a notch, smoothly, about the
// mouse.
func (view *View) Wheel(horizontal float64, vertical float64, control bool) {
	if control {
		if vertical != 0 {
			view.ZoomBy(math.Pow(wheelZoom, -vertical), view.mouseFromRight())
		}
		return
	}
	notches := horizontal - vertical
	view.move(time.Duration(notches * float64(view.options.Span) / 20))
}

// Pointer acts on the mouse at a point: a press on the plot dragged
// sideways moves through time, as a page is dragged; a click on a legend
// entry hides or shows its series. What the mouse is over shows in a
// tooltip.
func (view *View) Pointer(point stdimage.Point, pressed bool, released bool) {
	state := &view.pointer
	state.at, state.inside = point, point.In(view.widget.Rect)
	if state.pressed {
		moved := point.X - state.fromX
		if !state.dragging && (moved >= dragStart || moved <= -dragStart) {
			state.dragging = true
		}
		if state.dragging && state.fromWidth > 0 {
			// Dragged right, the graph moves right: earlier times come in.
			view.ShowUntil(state.fromEnd.Add(-time.Duration(float64(moved) / state.fromWidth * float64(view.options.Span))))
		}
		if released {
			state.pressed, state.dragging = false, false
		}
		return
	}
	if !state.inside {
		state.legend = -1
		return
	}
	now := view.counts.Now()
	if pressed {
		state.legend = view.legendAt(point)
		laid := view.layout(now)
		if state.legend < 0 && laid.plot.contains(float64(point.X), float64(point.Y)) {
			state.pressed, state.fromX, state.fromEnd, state.fromWidth = true, point.X, view.end(now), laid.plot.width()
		}
	}
	if released {
		if series := view.legendAt(point); series >= 0 && series == state.legend {
			name := view.data.Series[series].Name
			view.SetHidden(name, !view.hidden[name])
		}
		state.legend = -1
	}
}
