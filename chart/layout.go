package chart

import (
	"math"
)

// box is a rectangle in pixels, not rounded: marks are drawn smooth.
type box struct {
	left, top, right, bottom float64
}

func (area box) width() float64  { return area.right - area.left }
func (area box) height() float64 { return area.bottom - area.top }

func (area box) contains(x float64, y float64) bool {
	return x >= area.left && x < area.right && y >= area.top && y < area.bottom
}

// grown is the box larger by by on every side.
func (area box) grown(by float64) box {
	return box{area.left - by, area.top - by, area.right + by, area.bottom + by}
}

// metrics measure text in the window's face, so the layout can be worked
// out, and tested, without drawing.
type metrics struct {
	// width is a text's width in pixels.
	width func(value string) float64
	// line is a line's height.
	line  float64
	scale float64
}

// side is which way a bar's data end faces: its rounded end, away from
// zero.
type side int

const (
	endUp side = iota
	endDown
	endRight
	endLeft
)

// bar is a bar or a stacked bar's segment, of a series at a category.
type bar struct {
	series, index int
	area          box
	end           side
	// rounded says the data end is rounded: a bar's, and a stack's last
	// segment's either way from zero.
	rounded bool
}

// linePoint is a line's point, of a series at a cell.
type linePoint struct {
	series, index int
	x, y          float64
}

// label is a text placed on the chart: x is its left, middle or right
// by align, y its line's top.
type label struct {
	text  string
	x, y  float64
	align alignment
}

type alignment int

const (
	alignStart alignment = iota
	alignCentre
	alignEnd
)

// legendEntry is a series' place in the legend: its swatch, and the whole
// entry, which a click hides or shows the series by.
type legendEntry struct {
	series         int
	area, swatch   box
	nameX, nameTop float64
	// name is the series' name, and a slice's share of the whole.
	name string
}

// legendNames are the legend's texts: the series' names, and a slice's
// share of the slices shown.
func legendNames(chart Chart, data frame, hidden map[int]bool) []string {
	names := make([]string, len(chart.Series))
	total := 0.0
	if chart.Kind.Slices() {
		total = sliceTotal(data, hidden)
	}
	for index, series := range chart.Series {
		names[index] = series.Name
		if total > 0 && !hidden[index] {
			names[index] += "  " + formatShare(sliceValue(data, index)/total)
		}
	}
	return names
}

// layout is everything placed on a chart, from its data and its area:
// what Render draws and what the mouse is matched against.
type layout struct {
	title  *label
	legend []legendEntry
	xLabel *label
	yLabel *label
	plot   box
	// along says the values run along the bottom and the categories down
	// the side, for bars laid along.
	along bool
	value Scale
	// valueTicks are where the value axis' ticks fall, along it, with
	// their labels; grid lines go across the plot there.
	valueTicks  []float64
	valueLabels []label
	// zero is where zero falls on the value axis, when it is on it.
	zero    float64
	hasZero bool
	// bands are the categories' stretches along the category axis; on a
	// line chart's numbers, x lays numbers along it instead.
	bands          []Band
	x              *Scale
	categoryLabels []label
	// barNames are the series' names up under the bars, each label's x
	// the bar's middle and y the top of the room under the plot, which
	// is nameRoom deep.
	barNames []label
	nameRoom float64
	bars     []bar
	lines    [][]linePoint
	boxes    []boxMark
	// A donut's or pie's slices, round a centre within a radius, out of
	// a hole; total is what the slices shown add up to.
	slices           []sliceMark
	centreX, centreY float64
	radius, hole     float64
	total            float64
	// kind is the chart's kind: how marks are drawn and found.
	kind Kind
	// base is where an area's fill fades to: zero, or the plot's edge
	// nearest it.
	base float64
	// message is shown instead of a chart that can't be drawn yet, or
	// has nothing to show.
	message string
	// fixed says the value axis is the chart's YRange, its ends as
	// given.
	fixed bool
}

// Units before scaling.
const (
	padding     = 12
	tickGap     = 6
	barGap      = 2
	cornerSize  = 4
	legendGap   = 16
	maxBandFill = 0.75
)

// horizontal says whether the categories run down the side: bars and
// boxes laid along.
func (chart Chart) horizontal() bool {
	return chart.Horizontal && (chart.Kind == Bars || chart.Kind == StackedBars || chart.Kind == Box)
}

// banded says whether a kind's marks fill a share of each category's
// stretch, rather than sit at its middle.
func (kind Kind) banded() bool {
	return kind == Bars || kind == StackedBars || kind == Box
}

// fromZero says whether a kind's marks start at zero, so its scale must
// take zero in.
func (kind Kind) fromZero() bool {
	return kind == Bars || kind == StackedBars || kind == Area
}

// lay works out a chart's layout in an area, leaving out the series
// hidden. Bars named under them are laid twice: first to see whether
// they are wide enough for the names, then with room for them.
func lay(chart Chart, data frame, hidden map[int]bool, area box, measure metrics) layout {
	result := layWith(chart, data, hidden, area, measure, 0)
	if room := result.nameRoomFor(chart, hidden, area, measure); room > 0 {
		return layWith(chart, data, hidden, area, measure, room)
	}
	return result
}

// nameRoomFor is how deep the room under the plot is for the bars' names:
// the longest shown, up to a third of the chart; none when the chart
// doesn't name its bars or they are too narrow for a line of text.
func (result *layout) nameRoomFor(chart Chart, hidden map[int]bool, area box, measure metrics) float64 {
	if !chart.BarNames || chart.Kind != Bars || result.along || len(result.bands) == 0 {
		return 0
	}
	shown := 0
	widest := 0.0
	for index, series := range chart.Series {
		if !hidden[index] && !series.Line {
			shown++
			widest = max(widest, measure.width(series.Name))
		}
	}
	slot := result.bands[0]
	if shown > 1 {
		slot = slot.Split(shown, barGap*measure.scale)[0]
	}
	if shown == 0 || slot.Width < measure.line*0.8 {
		return 0
	}
	return min(widest, area.height()/3) + tickGap*measure.scale
}

// layWith lays a chart out with room under the plot for the bars' names.
func layWith(chart Chart, data frame, hidden map[int]bool, area box, measure metrics, nameRoom float64) layout {
	scale := measure.scale
	inner := area.grown(-padding * scale)
	result := layout{kind: chart.Kind, nameRoom: nameRoom}
	if inner.width() <= 0 || inner.height() <= 0 {
		return result
	}
	top := inner.top
	if chart.Title != "" {
		result.title = &label{text: chart.Title, x: inner.left, y: top}
		top += measure.line * 1.3
	}
	if len(chart.Series) >= 2 {
		result.legend, top = layLegend(legendNames(chart, data, hidden), inner, top, measure)
	}
	if chart.Kind.Slices() {
		result.laySlices(chart, data, hidden, box{inner.left, top, inner.right, inner.bottom}, measure)
		return result
	}
	if chart.YLabel != "" {
		result.yLabel = &label{text: chart.YLabel, x: inner.left, y: top}
		top += measure.line
	}
	bottom := inner.bottom
	if chart.XLabel != "" {
		bottom -= measure.line
		result.xLabel = &label{text: chart.XLabel, x: inner.right, y: bottom, align: alignEnd}
	}
	low, high, found := valueReach(chart, data, hidden)
	if !found {
		result.message = "Nothing to show"
		return result
	}
	if chart.Kind.fromZero() {
		low, high = WithZero(low, high)
	}
	if fixed := chart.YRange; fixed != nil && fixed.Most > fixed.Least {
		low, high, result.fixed = fixed.Least, fixed.Most, true
	}
	gap := tickGap * scale
	if chart.horizontal() {
		result.along = true
		result.layAlong(chart, data, box{inner.left, top, inner.right, bottom}, low, high, measure)
	} else {
		result.layUp(chart, data, box{inner.left, top, inner.right, bottom}, low, high, measure)
	}
	if result.plot.width() <= gap || result.plot.height() <= gap {
		return layout{kind: chart.Kind, title: result.title, legend: result.legend, message: "Too small to show"}
	}
	result.placeMarks(chart, data, hidden, measure)
	return result
}

// layLegend flows the series' names along under the title, as many lines
// as they take. It gives the entries and where the chart goes on below.
func layLegend(names []string, inner box, top float64, measure metrics) ([]legendEntry, float64) {
	scale := measure.scale
	swatch := math.Round(measure.line * 0.55)
	x, y := inner.left, top
	var entries []legendEntry
	for index, name := range names {
		width := swatch + 6*scale + measure.width(name)
		if x > inner.left && x+width > inner.right {
			x, y = inner.left, y+measure.line
		}
		middle := y + measure.line/2
		entries = append(entries, legendEntry{
			series: index,
			area:   box{x, y, x + width, y + measure.line},
			swatch: box{x, middle - swatch/2, x + swatch, middle + swatch/2},
			nameX:  x + swatch + 6*scale, nameTop: y, name: name,
		})
		x += width + legendGap*scale
	}
	return entries, y + measure.line*1.4
}

// valueReach is the least and most value shown: a stack's sums for
// stacked bars, else every value. False when no value is shown.
func valueReach(chart Chart, data frame, hidden map[int]bool) (float64, float64, bool) {
	low, high := math.Inf(1), math.Inf(-1)
	if chart.Kind == StackedBars {
		for index := range data.categories {
			above, below := 0.0, 0.0
			seen := false
			for series, cells := range data.cells {
				if hidden[series] || !cells[index].present {
					continue
				}
				seen = true
				if chart.Series[series].Line {
					low, high = min(low, cells[index].y), max(high, cells[index].y)
					continue
				}
				if value := cells[index].y; value >= 0 {
					above += value
				} else {
					below += value
				}
			}
			if seen {
				low, high = min(low, below), max(high, above)
			}
		}
	} else {
		for series, cells := range data.cells {
			if hidden[series] {
				continue
			}
			for _, current := range cells {
				switch {
				case current.summary != nil:
					least, most := current.summary.Reach()
					low, high = min(low, least), max(high, most)
				case current.present:
					low, high = min(low, current.y), max(high, current.y)
				}
			}
		}
	}
	return low, high, !math.IsInf(low, 1)
}

// tickCount is how many ticks fit along length, a tick every spacing.
func tickCount(length float64, spacing float64) int {
	return max(2, min(9, int(length/spacing)+1))
}

// layUp lays the values up the side and the categories, or a line
// chart's numbers, along the bottom.
func (result *layout) layUp(chart Chart, data frame, area box, low float64, high float64, measure metrics) {
	scale := measure.scale
	gap := tickGap * scale
	plotBottom := area.bottom - measure.line - gap - result.nameRoom
	result.value = result.scaleOf(low, high, tickCount(plotBottom-area.top, measure.line*2.4))
	labels := result.value.Labels()
	labelWidth := 0.0
	for _, text := range labels {
		labelWidth = max(labelWidth, measure.width(text))
	}
	// Room on the right for half the last label along the bottom.
	result.plot = box{area.left + labelWidth + gap, area.top + measure.line/2, area.right - measure.width("0000")/2, plotBottom}
	plot := result.plot
	for index, tick := range result.value.Ticks() {
		y := result.value.At(tick, plot.bottom, plot.top)
		result.valueTicks = append(result.valueTicks, y)
		result.valueLabels = append(result.valueLabels, label{text: labels[index], x: plot.left - gap, y: y - measure.line/2, align: alignEnd})
	}
	if result.value.Low <= 0 && result.value.High >= 0 {
		result.zero, result.hasZero = result.value.At(0, plot.bottom, plot.top), true
	}
	labelTop := plot.bottom + gap + result.nameRoom
	if data.categories == nil {
		result.x = numberScale(data, plot.width(), measure)
		ticks, texts := result.x.Ticks(), result.x.Labels()
		for index, tick := range ticks {
			result.categoryLabels = append(result.categoryLabels, label{
				text: texts[index], x: result.x.At(tick, plot.left, plot.right), y: labelTop, align: alignCentre,
			})
		}
		return
	}
	result.bands = Bands(len(data.categories), plot.left, plot.right, bandGap(chart))
	widest := 0.0
	for _, text := range data.categories {
		widest = max(widest, measure.width(text))
	}
	spacing := plot.width() / float64(max(1, len(data.categories)))
	every := Every(len(data.categories), int(plot.width()/(widest+2*gap)))
	room := spacing*float64(every) - gap
	for index, text := range data.categories {
		if index%every != 0 {
			continue
		}
		result.categoryLabels = append(result.categoryLabels, label{
			text: shorten(text, room, measure.width), x: result.bands[index].Middle(), y: labelTop, align: alignCentre,
		})
	}
}

// layAlong lays the categories down the side and the values along the
// bottom, for bars laid along.
func (result *layout) layAlong(chart Chart, data frame, area box, low float64, high float64, measure metrics) {
	scale := measure.scale
	gap := tickGap * scale
	widest := 0.0
	for _, text := range data.categories {
		widest = max(widest, measure.width(text))
	}
	labelWidth := min(widest, area.width()*0.3)
	plotLeft := area.left + labelWidth + gap
	plotRight := area.right - measure.width("0000")/2
	result.value = result.scaleOf(low, high, tickCount(plotRight-plotLeft, measure.width("0000000")))
	result.plot = box{plotLeft, area.top, plotRight, area.bottom - measure.line - gap}
	plot := result.plot
	labels := result.value.Labels()
	for index, tick := range result.value.Ticks() {
		x := result.value.At(tick, plot.left, plot.right)
		result.valueTicks = append(result.valueTicks, x)
		result.valueLabels = append(result.valueLabels, label{text: labels[index], x: x, y: plot.bottom + gap, align: alignCentre})
	}
	if result.value.Low <= 0 && result.value.High >= 0 {
		result.zero, result.hasZero = result.value.At(0, plot.left, plot.right), true
	}
	result.bands = Bands(len(data.categories), plot.top, plot.bottom, bandGap(chart))
	every := Every(len(data.categories), int(plot.height()/measure.line))
	for index, text := range data.categories {
		if index%every != 0 {
			continue
		}
		result.categoryLabels = append(result.categoryLabels, label{
			text: shorten(text, labelWidth, measure.width), x: plot.left - gap, y: result.bands[index].Middle() - measure.line/2, align: alignEnd,
		})
	}
}

// scaleOf is the value axis' scale over low to high: round ends, or a
// fixed range's own, ticked at round steps within them.
func (result *layout) scaleOf(low float64, high float64, count int) Scale {
	nice := Nice(low, high, count)
	if !result.fixed {
		return nice
	}
	return Scale{Low: low, High: high, Step: nice.Step}
}

// bandGap is the part of a category's stretch left between bars and
// boxes: none for lines and points, which sit in the middle.
func bandGap(chart Chart) float64 {
	if !chart.Kind.banded() {
		return 0
	}
	return 1 - maxBandFill
}

// numberScale lays a line chart's numbers along its width.
func numberScale(data frame, width float64, measure metrics) *Scale {
	if data.window {
		// Zoomed: the stretch itself, ticked at round steps within it.
		nice := Nice(data.low, data.high, tickCount(width, measure.width("00000000")))
		return &Scale{Low: data.low, High: data.high, Step: nice.Step}
	}
	low, high := math.Inf(1), math.Inf(-1)
	for _, cells := range data.cells {
		for _, current := range cells {
			low, high = min(low, current.x), max(high, current.x)
		}
	}
	if math.IsInf(low, 1) {
		low, high = 0, 1
	}
	scale := Nice(low, high, tickCount(width, measure.width("00000000")))
	return &scale
}

// shorten cuts a text to fit a width, ending it with an ellipsis.
func shorten(text string, room float64, width func(string) float64) string {
	if width(text) <= room {
		return text
	}
	runes := []rune(text)
	for cut := len(runes) - 1; cut > 0; cut-- {
		shortened := string(runes[:cut]) + "…"
		if width(shortened) <= room {
			return shortened
		}
	}
	return ""
}

// placeMarks places the bars and lines of the series shown.
func (result *layout) placeMarks(chart Chart, data frame, hidden map[int]bool, measure metrics) {
	scale := measure.scale
	var shown, bars, lines []int
	for series := range data.cells {
		if hidden[series] {
			continue
		}
		shown = append(shown, series)
		if chart.Series[series].Line {
			lines = append(lines, series)
		} else {
			bars = append(bars, series)
		}
	}
	// Lines over the bars grow from zero, as the bars do.
	overLines := func() {
		result.placeLines(data, lines)
		result.base = result.valueAt(max(result.value.Low, min(result.value.High, 0)))
	}
	switch chart.Kind {
	case Bars:
		result.placeBars(data, bars, scale)
		result.placeBarNames(chart, bars, scale, measure)
		overLines()
	case StackedBars:
		result.placeStacks(data, bars, scale)
		overLines()
	case Lines, Area, Scatter:
		result.placeLines(data, shown)
		result.base = result.valueAt(max(result.value.Low, min(result.value.High, 0)))
	case Box:
		result.placeBoxes(data, shown, scale)
	}
}

// valueAt is where a value falls on the value axis; past a fixed range,
// at its edge.
func (result *layout) valueAt(value float64) float64 {
	if result.fixed {
		value = max(result.value.Low, min(result.value.High, value))
	}
	if result.along {
		return result.value.At(value, result.plot.left, result.plot.right)
	}
	return result.value.At(value, result.plot.bottom, result.plot.top)
}

// span is a bar from one value to another across a band: a box either
// way the plot runs.
func (result *layout) span(band Band, from float64, to float64) box {
	start, end := result.valueAt(from), result.valueAt(to)
	if result.along {
		return box{min(start, end), band.Start, max(start, end), band.Start + band.Width}
	}
	return box{band.Start, min(start, end), band.Start + band.Width, max(start, end)}
}

// endOf is the way a bar of a value faces.
func (result *layout) endOf(value float64) side {
	switch {
	case result.along && value < 0:
		return endLeft
	case result.along:
		return endRight
	case value < 0:
		return endDown
	}
	return endUp
}

func (result *layout) placeBars(data frame, shown []int, scale float64) {
	for index, band := range result.bands {
		parts := []Band{band}
		if len(shown) > 1 {
			parts = band.Split(len(shown), barGap*scale)
		}
		for place, series := range shown {
			current := data.cells[series][index]
			if !current.present || current.y == 0 {
				continue
			}
			result.bars = append(result.bars, bar{
				series: series, index: index, area: result.span(parts[place], 0, current.y),
				end: result.endOf(current.y), rounded: true,
			})
		}
	}
}

// placeBarNames puts each shown series' name under its bar in every
// category, cut to the room; with no room, none.
func (result *layout) placeBarNames(chart Chart, shown []int, scale float64, measure metrics) {
	if result.nameRoom <= 0 {
		return
	}
	gap := tickGap * scale
	for _, band := range result.bands {
		parts := []Band{band}
		if len(shown) > 1 {
			parts = band.Split(len(shown), barGap*scale)
		}
		for place, series := range shown {
			result.barNames = append(result.barNames, label{
				text: shorten(chart.Series[series].Name, result.nameRoom-gap, measure.width),
				x:    parts[place].Middle(), y: result.plot.bottom + gap,
			})
		}
	}
}

// placeStacks stacks each category's values from zero, those above zero
// up and those below down, a gap between segments.
func (result *layout) placeStacks(data frame, shown []int, scale float64) {
	gap := barGap * scale
	pixelsPerUnit := math.Abs(result.valueAt(1) - result.valueAt(0))
	for index, band := range result.bands {
		above, below := 0.0, 0.0
		lastAbove, lastBelow := -1, -1
		for _, series := range shown {
			current := data.cells[series][index]
			if !current.present || current.y == 0 {
				continue
			}
			from := &above
			if current.y < 0 {
				from = &below
			}
			start, end := *from, *from+current.y
			*from = end
			area := result.span(band, start, end)
			if start != 0 && pixelsPerUnit*math.Abs(current.y) > gap {
				area = trimStart(area, result.endOf(current.y), gap)
			}
			result.bars = append(result.bars, bar{series: series, index: index, area: area, end: result.endOf(current.y)})
			if current.y > 0 {
				lastAbove = len(result.bars) - 1
			} else {
				lastBelow = len(result.bars) - 1
			}
		}
		for _, last := range []int{lastAbove, lastBelow} {
			if last >= 0 {
				result.bars[last].rounded = true
			}
		}
	}
}

// trimStart takes by pixels off a bar's end nearest zero, opposite its
// data end, for the gap between stacked segments.
func trimStart(area box, end side, by float64) box {
	switch end {
	case endUp:
		area.bottom -= by
	case endDown:
		area.top += by
	case endRight:
		area.left += by
	case endLeft:
		area.right -= by
	}
	return area
}

// placeLines places each series' points; a cell with no value breaks its
// line in two.
func (result *layout) placeLines(data frame, shown []int) {
	for _, series := range shown {
		var run []linePoint
		for index, current := range data.cells[series] {
			if !current.present {
				if len(run) > 0 {
					result.lines = append(result.lines, run)
				}
				run = nil
				continue
			}
			point := linePoint{series: series, index: index, x: result.xAt(current, index), y: result.valueAt(current.y)}
			if result.along {
				// Over bars laid along: the categories run down.
				point.x, point.y = result.valueAt(current.y), result.bands[index].Middle()
			}
			run = append(run, point)
		}
		if len(run) > 0 {
			result.lines = append(result.lines, run)
		}
	}
}

// xAt is where a cell falls along the bottom: its category's middle, or
// its number.
func (result *layout) xAt(current cell, index int) float64 {
	if result.x != nil {
		return result.x.At(current.x, result.plot.left, result.plot.right)
	}
	return result.bands[index].Middle()
}

// boxMark is a box plot's box, of a series at a category: where its
// numbers fall on the value axis, across a stretch of the category axis.
type boxMark struct {
	series, index             int
	across                    Band
	low, q1, median, q3, high float64
	outliers                  []float64
}

// area is the box from the first quartile to the third.
func (mark boxMark) area(along bool) box {
	if along {
		return box{min(mark.q1, mark.q3), mark.across.Start, max(mark.q1, mark.q3), mark.across.Start + mark.across.Width}
	}
	return box{mark.across.Start, min(mark.q1, mark.q3), mark.across.Start + mark.across.Width, max(mark.q1, mark.q3)}
}

// reach is the box with its whiskers, where the mouse finds it.
func (mark boxMark) reach(along bool) box {
	if along {
		return box{min(mark.low, mark.high), mark.across.Start, max(mark.low, mark.high), mark.across.Start + mark.across.Width}
	}
	return box{mark.across.Start, min(mark.low, mark.high), mark.across.Start + mark.across.Width, max(mark.low, mark.high)}
}

// placeBoxes places a box a series in each category, side by side as
// grouped bars are.
func (result *layout) placeBoxes(data frame, shown []int, scale float64) {
	for index, band := range result.bands {
		parts := []Band{band}
		if len(shown) > 1 {
			parts = band.Split(len(shown), 3*barGap*scale)
		}
		for place, series := range shown {
			summary := data.cells[series][index].summary
			if summary == nil {
				continue
			}
			mark := boxMark{
				series: series, index: index, across: parts[place],
				low: result.valueAt(summary.Low), q1: result.valueAt(summary.Q1), median: result.valueAt(summary.Median),
				q3: result.valueAt(summary.Q3), high: result.valueAt(summary.High),
			}
			for _, outlier := range summary.Outliers {
				mark.outliers = append(mark.outliers, result.valueAt(outlier))
			}
			result.boxes = append(result.boxes, mark)
		}
	}
}
