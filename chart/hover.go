package chart

import (
	"math"
)

// hover is what the mouse is on: a place along X, a cell's index, and a
// series at it; -1 for none. On categories, the place is the category and
// the tooltip shows every series there; on a line chart's numbers, and on
// a scatter plot, it is a point of one series.
type hover struct {
	index, series int
}

var noHover = hover{index: -1, series: -1}

// hoverAt is what is at a point: the category under it, and the bar or
// line point near it, within reach pixels.
func (result *layout) hoverAt(data frame, x float64, y float64, reach float64) hover {
	if result.message != "" || !result.plot.grown(reach).contains(x, y) {
		return noHover
	}
	if result.kind.Slices() {
		if series := result.sliceAt(x, y); series >= 0 {
			return hover{index: 0, series: series}
		}
		return noHover
	}
	if result.x != nil || result.kind == Scatter {
		return result.nearestPoint(x, y, 3*reach)
	}
	index := result.categoryAt(x, y)
	if index < 0 {
		return noHover
	}
	found := hover{index: index, series: -1}
	for _, placed := range result.bars {
		if placed.index == index && placed.area.grown(reach/2).contains(x, y) {
			found.series = placed.series
		}
	}
	for _, mark := range result.boxes {
		if mark.index == index && mark.reach(result.along).grown(reach/2).contains(x, y) {
			found.series = mark.series
		}
	}
	nearest := reach
	for _, run := range result.lines {
		for _, point := range run {
			// Along the value axis: up, or across for bars laid along.
			distance := math.Abs(point.y - y)
			if result.along {
				distance = math.Abs(point.x - x)
			}
			if point.index == index && distance <= nearest {
				found.series, nearest = point.series, distance
			}
		}
	}
	return found
}

// categoryAt is the category whose stretch, gaps shared out, holds a
// point along the category axis; -1 for none.
func (result *layout) categoryAt(x float64, y float64) int {
	if len(result.bands) == 0 {
		return -1
	}
	along, start, end := x, result.plot.left, result.plot.right
	if result.along {
		along, start, end = y, result.plot.top, result.plot.bottom
	}
	index := int(math.Floor((along - start) / (end - start) * float64(len(result.bands))))
	return max(0, min(len(result.bands)-1, index))
}

// nearestPoint is the line point nearest a point, within reach.
func (result *layout) nearestPoint(x float64, y float64, reach float64) hover {
	found, nearest := noHover, reach
	for _, run := range result.lines {
		for _, point := range run {
			if distance := math.Hypot(point.x-x, point.y-y); distance <= nearest {
				found, nearest = hover{index: point.index, series: point.series}, distance
			}
		}
	}
	return found
}

// legendAt is the series whose legend entry holds a point; -1 for none.
func (result *layout) legendAt(x float64, y float64) int {
	for _, entry := range result.legend {
		if entry.area.contains(x, y) {
			return entry.series
		}
	}
	return -1
}

// smoothControls are the two control points of each cubic between
// neighbouring points of a line, for a smooth curve through them that
// never swings past the values either side: monotone, as Fritsch and
// Carlson have it. Points go left to right.
func smoothControls(points []linePoint) [][4]float64 {
	count := len(points)
	if count < 2 {
		return nil
	}
	slopes := make([]float64, count-1)
	for index := range slopes {
		run := points[index+1].x - points[index].x
		if run == 0 {
			continue
		}
		slopes[index] = (points[index+1].y - points[index].y) / run
	}
	tangents := make([]float64, count)
	tangents[0], tangents[count-1] = slopes[0], slopes[count-2]
	for index := 1; index < count-1; index++ {
		before, after := slopes[index-1], slopes[index]
		if before*after <= 0 {
			continue // a peak or a trough stays flat
		}
		// The harmonic mean keeps the curve within its neighbours.
		tangents[index] = 2 / (1/before + 1/after)
	}
	controls := make([][4]float64, count-1)
	for index := range controls {
		from, to := points[index], points[index+1]
		third := (to.x - from.x) / 3
		controls[index] = [4]float64{
			from.x + third, from.y + tangents[index]*third,
			to.x - third, to.y - tangents[index+1]*third,
		}
	}
	return controls
}
