package chart

import "slices"

// grownTo is the layout's marks part of the way grown, 0 to 1, for a new
// chart's first moments: bars and lines rise from zero, boxes open out
// from their medians, slices sweep round. The mouse is matched against
// the whole layout, so what is found doesn't move as it grows.
func (result *layout) grownTo(progress float64) *layout {
	if progress >= 1 {
		return result
	}
	grown := *result
	toward := func(value float64, base float64) float64 { return base + (value-base)*progress }
	zero := result.zero
	if !result.hasZero {
		zero = result.plot.bottom
		if result.along {
			zero = result.plot.left
		}
	}
	grown.bars = slices.Clone(result.bars)
	for index := range grown.bars {
		area := &grown.bars[index].area
		if result.along {
			area.left, area.right = toward(area.left, zero), toward(area.right, zero)
		} else {
			area.top, area.bottom = toward(area.top, zero), toward(area.bottom, zero)
		}
	}
	grown.lines = make([][]linePoint, len(result.lines))
	for index, run := range result.lines {
		grown.lines[index] = slices.Clone(run)
		for at := range grown.lines[index] {
			point := &grown.lines[index][at]
			if result.along {
				point.x = toward(point.x, result.base)
			} else {
				point.y = toward(point.y, result.base)
			}
		}
	}
	grown.boxes = slices.Clone(result.boxes)
	for index := range grown.boxes {
		mark := &grown.boxes[index]
		mark.low, mark.q1 = toward(mark.low, mark.median), toward(mark.q1, mark.median)
		mark.q3, mark.high = toward(mark.q3, mark.median), toward(mark.high, mark.median)
		mark.outliers = slices.Clone(mark.outliers)
		for at := range mark.outliers {
			mark.outliers[at] = toward(mark.outliers[at], mark.median)
		}
	}
	grown.slices = slices.Clone(result.slices)
	for index := range grown.slices {
		grown.slices[index].start *= progress
		grown.slices[index].end *= progress
	}
	return &grown
}
