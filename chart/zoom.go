package chart

import (
	stdimage "image"
	"math"
)

// Zooming shows part of a chart's X: a stretch of numbers on a line
// chart, a run of categories otherwise, the value axis fitted to what is
// shown. The view keeps the whole chart's frame in full and shows data,
// the part zoomed to.

// zoomLimit is how far in numbers can be zoomed: a thousandth of the
// whole.
const zoomLimit = 1000

// zoomStep is how much a notch of the wheel zooms in.
const zoomStep = 0.8

// Zoomed says whether part of the chart is shown.
func (view *View) Zoomed() bool { return view.zoomed }

// ResetZoom shows the whole chart again.
func (view *View) ResetZoom() {
	if !view.zoomed {
		return
	}
	view.zoomed = false
	view.data = view.full
	view.changed()
}

// ZoomAt zooms by a factor about a point on the chart, which stays where
// it is: below 1 in, above out. Out to the whole chart, it is shown as
// it was. A pie or donut, and a chart with nothing to show, don't zoom.
func (view *View) ZoomAt(point stdimage.Point, factor float64) {
	laid := view.layout()
	if laid.message != "" || view.chart.Kind.Slices() || factor <= 0 {
		return
	}
	share, ok := laid.shareAlong(point)
	if !ok {
		return
	}
	if laid.x != nil {
		fullLow, fullHigh := numberExtent(view.full)
		low, high := laid.x.Low, laid.x.High
		if view.zoomed {
			low, high = view.from, view.to
		}
		at := low + share*(high-low)
		low, high = at-(at-low)*factor, at+(high-at)*factor
		whole := fullHigh - fullLow
		if high-low >= whole || whole <= 0 {
			view.ResetZoom()
			return
		}
		if span := high - low; span < whole/zoomLimit {
			low, high = at-share*whole/zoomLimit, at+(1-share)*whole/zoomLimit
		}
		view.showNumbers(low, high)
		return
	}
	count := len(view.full.categories)
	first, shown := 0.0, float64(count)
	if view.zoomed {
		first, shown = view.from, view.to-view.from
	}
	at := first + share*shown
	wanted := math.Round(shown * factor)
	switch {
	case factor < 1 && wanted >= shown:
		wanted = shown - 1
	case factor > 1 && wanted <= shown:
		wanted = shown + 1
	}
	if wanted >= float64(count) {
		view.ResetZoom()
		return
	}
	wanted = math.Max(wanted, math.Min(2, float64(count)))
	view.showCategories(math.Round(at-share*wanted), wanted)
}

// Pan moves what is shown along X by pixels, as a drag does: a drag to
// the right shows what is to the left. Only a zoomed chart pans.
func (view *View) Pan(pixels float64) {
	if !view.zoomed {
		return
	}
	laid := view.layout()
	length := laid.plot.width()
	if laid.along {
		length = laid.plot.height()
	}
	if length <= 0 {
		return
	}
	if laid.x != nil {
		shift := -pixels / length * (view.to - view.from)
		view.showNumbers(view.from+shift, view.to+shift)
		return
	}
	shown := view.to - view.from
	view.panned -= pixels / length * shown
	if steps := math.Trunc(view.panned); steps != 0 {
		view.panned -= steps
		view.showCategories(view.from+steps, shown)
	}
}

// showNumbers shows a line chart's numbers from low to high, kept within
// the whole chart's.
func (view *View) showNumbers(low float64, high float64) {
	fullLow, fullHigh := numberExtent(view.full)
	span := high - low
	low = math.Max(fullLow, math.Min(low, fullHigh-span))
	high = low + span
	view.zoomed, view.from, view.to = true, low, high
	shown := frame{cells: make([][]cell, len(view.full.cells)), window: true, low: low, high: high}
	for series, cells := range view.full.cells {
		for _, current := range cells {
			if current.x >= low && current.x <= high {
				shown.cells[series] = append(shown.cells[series], current)
			}
		}
	}
	view.data = shown
	view.changed()
}

// showCategories shows count categories from first, kept within the
// whole chart's.
func (view *View) showCategories(first float64, count float64) {
	total := len(view.full.categories)
	start := int(math.Max(0, math.Min(first, float64(total)-count)))
	end := min(total, start+int(count))
	view.zoomed, view.from, view.to = true, float64(start), float64(end)
	shown := frame{categories: view.full.categories[start:end], cells: make([][]cell, len(view.full.cells))}
	for series, cells := range view.full.cells {
		part := make([]cell, end-start)
		copy(part, cells[start:end])
		for at := range part {
			part[at].x = float64(at)
		}
		shown.cells[series] = part
	}
	view.data = shown
	view.changed()
}

// changed says the data shown changed: laid out again, nothing hovered.
func (view *View) changed() {
	view.hovered, view.keyed = noHover, false
	view.version++
}

// numberExtent is the least and most X of a line chart's numbers.
func numberExtent(data frame) (float64, float64) {
	low, high := math.Inf(1), math.Inf(-1)
	for _, cells := range data.cells {
		for _, current := range cells {
			low, high = min(low, current.x), max(high, current.x)
		}
	}
	if math.IsInf(low, 1) {
		return 0, 1
	}
	return low, high
}

// shareAlong is how far along X a point is on the plot, 0 to 1, and
// whether it is on the plot.
func (result *layout) shareAlong(point stdimage.Point) (float64, bool) {
	x, y := float64(point.X), float64(point.Y)
	if !result.plot.contains(x, y) {
		return 0, false
	}
	if result.along {
		return (y - result.plot.top) / result.plot.height(), true
	}
	return (x - result.plot.left) / result.plot.width(), true
}

// watchZoom zooms on the wheel over the plot and pans on a drag along
// it. It says whether the mouse is dragging, so a release ends the drag
// rather than clicking.
func (view *View) watchZoom(point stdimage.Point, pressed bool, held bool, wheel float64) bool {
	if wheel != 0 && !view.dragging {
		view.ZoomAt(point, math.Pow(zoomStep, wheel))
	}
	switch {
	case pressed && point.In(view.widget.Rect):
		view.pressedAt, view.dragFrom, view.panned = point, point, 0
		view.pressing = true
	case held && view.pressing:
		reach := int(view.reach())
		if !view.dragging && view.zoomed && (abs(point.X-view.pressedAt.X) > reach || abs(point.Y-view.pressedAt.Y) > reach) {
			view.dragging = true
		}
		if view.dragging {
			moved := point.X - view.dragFrom.X
			if view.layout().along {
				moved = point.Y - view.dragFrom.Y
			}
			view.Pan(float64(moved))
			view.dragFrom = point
		}
	case !held:
		dragged := view.dragging
		view.pressing, view.dragging = false, false
		return dragged
	}
	return view.dragging
}
