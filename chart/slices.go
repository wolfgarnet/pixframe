package chart

import (
	"math"
	"strconv"
)

// sliceLimit is the most slices a donut or pie shows: past it, slices
// are too thin to compare, and the rest fold into Other.
const sliceLimit = 6

// slicesOf turns a donut's or pie's chart into a series a slice, so the
// legend, hiding and colours work on slices as they do on series. One
// series is sliced by its places; several are a slice each, their values
// added up. Values below zero have no share of a whole and are left out.
func slicesOf(chart Chart) Chart {
	sliced := chart
	sliced.Series = nil
	add := func(name string, value float64, from Point, colour Series) {
		if value <= 0 || math.IsNaN(value) || math.IsInf(value, 0) {
			return
		}
		point := from
		point.Label, point.Y = name, value
		sliced.Series = append(sliced.Series, Series{Name: name, Points: []Point{point}, Colour: colour.Colour, Rest: colour.Rest})
	}
	if len(chart.Series) == 1 {
		single := chart
		single.Kind = Bars // lined up as bars are: a value a place
		data := frameOf(single)
		for index, name := range data.categories {
			current := data.cells[0][index]
			if current.present {
				add(name, current.y, Point{Link: current.link}, Series{})
			}
		}
		return foldTo(sliced, sliceLimit)
	}
	for _, series := range chart.Series {
		total := 0.0
		for _, point := range series.Points {
			total += point.Y
		}
		for _, value := range series.Values {
			total += value
		}
		add(series.Name, total, Point{}, series)
	}
	return foldTo(sliced, sliceLimit)
}

// sliceMark is a slice: its series, and the angles it runs between,
// clockwise from twelve o'clock, in radians.
type sliceMark struct {
	series     int
	start, end float64
	value      float64
	share      float64
}

// middle is the angle through the slice's middle.
func (mark sliceMark) middle() float64 { return (mark.start + mark.end) / 2 }

// holeShare is how much of a donut's radius its hole takes.
const holeShare = 0.58

// laySlices places a donut's or pie's slices in the area below the
// legend, a circle as large as fits.
func (result *layout) laySlices(chart Chart, data frame, hidden map[int]bool, area box, measure metrics) {
	total := sliceTotal(data, hidden)
	if total <= 0 {
		result.message = "Nothing to show"
		return
	}
	radius := min(area.width(), area.height())/2 - 6*measure.scale
	if radius < 3*measure.line {
		result.message = "Too small to show"
		return
	}
	result.centreX, result.centreY = (area.left+area.right)/2, (area.top+area.bottom)/2
	result.radius = radius
	if chart.Kind == Donut {
		result.hole = radius * holeShare
	}
	result.plot = box{result.centreX - radius, result.centreY - radius, result.centreX + radius, result.centreY + radius}
	angle := 0.0
	for series := range data.cells {
		value := sliceValue(data, series)
		if hidden[series] || value <= 0 {
			continue
		}
		share := value / total
		result.slices = append(result.slices, sliceMark{
			series: series, start: angle, end: angle + share*2*math.Pi, value: value, share: share,
		})
		angle += share * 2 * math.Pi
	}
	result.total = total
}

// sliceAt is the slice at a point: within the circle, out of the hole,
// at its angle; -1 for none.
func (result *layout) sliceAt(x float64, y float64) int {
	distance := math.Hypot(x-result.centreX, y-result.centreY)
	if distance > result.radius || distance < result.hole {
		return -1
	}
	angle := clockAngle(x-result.centreX, y-result.centreY)
	for _, mark := range result.slices {
		if angle >= mark.start && angle < mark.end {
			return mark.series
		}
	}
	return -1
}

// clockAngle is a direction's angle clockwise from twelve o'clock, from
// 0 to 2π, as slices are laid.
func clockAngle(across float64, down float64) float64 {
	angle := math.Atan2(across, -down)
	if angle < 0 {
		angle += 2 * math.Pi
	}
	return angle
}

// point is where an angle at a distance from the centre falls on screen.
func (result *layout) pointAt(angle float64, distance float64) (float64, float64) {
	return result.centreX + distance*math.Sin(angle), result.centreY - distance*math.Cos(angle)
}

// formatShare writes a share of a whole as a percentage, a decimal only
// below ten.
func formatShare(share float64) string {
	percent := share * 100
	if percent < 10 && percent != math.Trunc(percent) {
		return strconv.FormatFloat(percent, 'f', 1, 64) + "%"
	}
	return strconv.FormatFloat(math.Round(percent), 'f', 0, 64) + "%"
}

// sliceTotal is what the slices shown add up to.
func sliceTotal(data frame, hidden map[int]bool) float64 {
	total := 0.0
	for series := range data.cells {
		if !hidden[series] {
			total += sliceValue(data, series)
		}
	}
	return total
}

// sliceValue is a slice's value: its series' one value, at its own place.
func sliceValue(data frame, series int) float64 {
	value := 0.0
	for _, current := range data.cells[series] {
		if current.present {
			value += current.y
		}
	}
	return value
}
