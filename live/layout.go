package live

import (
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/chart"
)

// Units before scaling, as chart's.
const (
	padding   = 12
	tickGap   = 6
	legendGap = 16
	barGap    = 1
)

// box is a rectangle in pixels, not rounded: marks are drawn smooth.
type box struct {
	left, top, right, bottom float64
}

func (area box) width() float64  { return area.right - area.left }
func (area box) height() float64 { return area.bottom - area.top }

func (area box) grown(by float64) box {
	return box{area.left - by, area.top - by, area.right + by, area.bottom + by}
}

// metrics measure text in the window's face, so the layout can be worked
// out, and tested, without drawing.
type metrics struct {
	width func(value string) float64
	line  float64
	scale float64
}

// label is a text placed on the graph: x is its left, middle or right by
// align, y its line's top.
type label struct {
	text  string
	x, y  float64
	align text.Align
}

// legendEntry is a series' swatch and name, and the whole entry, which a
// click hides or shows the series by.
type legendEntry struct {
	series int
	area   box
	swatch box
	name   label
	hidden bool
}

func (area box) contains(x float64, y float64) bool {
	return x >= area.left && x < area.right && y >= area.top && y < area.bottom
}

// point is a place on the plot.
type point struct{ x, y float64 }

// line is a series' line, or a stacked area's top edge, a point a
// stretch; lower is an area's bottom edge, a point each under the top's.
// Filling says the last point is a stretch still counting.
type line struct {
	series  int
	points  []point
	lower   []point
	filling bool
}

// bar is a series' part of a stretch's stacked bar.
type bar struct {
	series  int
	area    box
	filling bool
}

// layout is everything placed on the graph: what Render draws.
type layout struct {
	title  *label
	legend []legendEntry
	yLabel *label
	plot   box
	// valueTicks are where the values' grid lines go, and timeTicks the
	// times', with their labels.
	valueTicks  []float64
	valueLabels []label
	timeTicks   []float64
	timeLabels  []label
	lines       []line
	bars        []bar
	message     string
	// status says the graph is paused, at the right of the title's line.
	status *label
	// hovered is the stretch the mouse is over, -1 for none, and cross
	// where a line down through it goes: at its point, or a bar's middle.
	hovered int
	cross   float64
}

// scene is what a layout is worked out from.
type scene struct {
	data Stretches
	// hidden say which series are hidden, in their order.
	hidden []bool
	kind   Kind
	title  string
	// yLabel says what a value is: "per 30 seconds".
	yLabel string
	// end is the time at the right edge, span the time shown, top the
	// value at the plot's top.
	end  time.Time
	span time.Duration
	top  float64
	// message, when set, is said over the plot, as "No events yet";
	// status, when set, at the right of the title's line.
	message string
	status  string
	// mouse is where the mouse is, nil when off the graph.
	mouse *point
}

// lay works out the graph's layout in an area.
func lay(input scene, area box, measure metrics) layout {
	scale := measure.scale
	inner := area.grown(-padding * scale)
	result := layout{hovered: -1}
	if inner.width() <= 0 || inner.height() <= 0 {
		return result
	}
	top := inner.top
	if input.status != "" {
		result.status = &label{text: input.status, x: inner.right, y: top, align: text.AlignEnd}
	}
	if input.title != "" || input.status != "" {
		result.title = &label{text: input.title, x: inner.left, y: top}
		top += measure.line * 1.3
	}
	if len(input.data.Series) >= 2 {
		result.legend, top = layLegend(input.data.Series, input.hidden, inner, top, measure)
	}
	if input.yLabel != "" {
		result.yLabel = &label{text: input.yLabel, x: inner.left, y: top}
		top += measure.line
	}
	gap := tickGap * scale
	plotBottom := inner.bottom - measure.line - gap

	// Values up the side, from zero to the top.
	values := chart.Nice(0, input.top, max(2, min(9, int((plotBottom-top)/(measure.line*2.4))+1)))
	labels := values.Labels()
	labelWidth := 0.0
	for _, text := range labels {
		labelWidth = max(labelWidth, measure.width(text))
	}
	result.plot = box{inner.left + labelWidth + gap, top + measure.line/2, inner.right, plotBottom}
	plot := result.plot
	if plot.width() <= gap || plot.height() <= gap {
		return layout{title: result.title, status: result.status, legend: result.legend, message: "Too small to show", hovered: -1}
	}
	valueAt := func(value float64) float64 { return plot.bottom - value/input.top*plot.height() }
	for index, tick := range values.Ticks() {
		if tick > input.top*(1+1e-9) {
			break
		}
		y := valueAt(tick)
		result.valueTicks = append(result.valueTicks, y)
		result.valueLabels = append(result.valueLabels, label{text: labels[index], x: plot.left - gap, y: y - measure.line/2, align: text.AlignEnd})
	}

	// Time along the bottom, now at the right edge.
	start := input.end.Add(-input.span)
	timeAt := func(at time.Time) float64 {
		return plot.right - float64(input.end.Sub(at))/float64(input.span)*plot.width()
	}
	fits := func(step time.Duration) int {
		return int(plot.width() / (measure.width(clockSample(step)) + 4*gap))
	}
	for _, tick := range clockTicks(start, input.end, fits) {
		x := timeAt(tick.at)
		result.timeTicks = append(result.timeTicks, x)
		// A label that would pass the plot's ends is moved in.
		half := measure.width(tick.text) / 2
		middle := min(max(x, plot.left+half), plot.right-half)
		result.timeLabels = append(result.timeLabels, label{text: tick.text, x: middle, y: plot.bottom + gap, align: text.AlignCenter})
	}

	result.message = input.message
	result.placeMarks(input, timeAt, valueAt, scale)
	if input.mouse != nil && input.message == "" {
		result.hover(input, *input.mouse, timeAt)
	}
	return result
}

// hover finds the stretch under the mouse, while it is on the plot.
func (result *layout) hover(input scene, mouse point, timeAt func(time.Time) float64) {
	plot := result.plot
	data := input.data
	if !plot.contains(mouse.x, mouse.y) || data.Count == 0 || data.Step <= 0 {
		return
	}
	at := input.end.Add(-time.Duration((plot.right - mouse.x) / plot.width() * float64(input.span)))
	index := int(floorDivide(int64(at.Sub(data.Start)), int64(data.Step)))
	if index < 0 || index >= data.Count {
		return
	}
	result.hovered = index
	if input.kind == Bars {
		from := data.StretchStart(index)
		result.cross = (timeAt(from) + timeAt(minTime(from.Add(data.Step), input.end))) / 2
		return
	}
	result.cross = stretchX(data, index, input.end, timeAt)
}

// stretchX is where a stretch's point goes along the plot: its middle,
// but for the stretch still counting, where the clock is, so a line runs
// to now.
func stretchX(data Stretches, index int, end time.Time, timeAt func(time.Time) float64) float64 {
	middle := data.StretchStart(index).Add(data.Step / 2)
	if index == data.Count-1 && data.Filling {
		return timeAt(minTime(middle, end))
	}
	return timeAt(middle)
}

// layLegend flows the series' names along under the title, as many lines
// as they take. It gives the entries and where the graph goes on below.
func layLegend(series []SeriesCounts, hidden []bool, inner box, top float64, measure metrics) ([]legendEntry, float64) {
	scale := measure.scale
	swatch := math.Round(measure.line * 0.55)
	x, y := inner.left, top
	var entries []legendEntry
	for index, each := range series {
		width := swatch + 6*scale + measure.width(each.Name)
		if x > inner.left && x+width > inner.right {
			x, y = inner.left, y+measure.line
		}
		middle := y + measure.line/2
		entries = append(entries, legendEntry{
			series: index,
			area:   box{x, y, x + width, y + measure.line},
			swatch: box{x, middle - swatch/2, x + swatch, middle + swatch/2},
			name:   label{text: each.Name, x: x + swatch + 6*scale, y: y},
			hidden: index < len(hidden) && hidden[index],
		})
		x += width + legendGap*scale
	}
	return entries, y + measure.line*1.4
}

// placeMarks places the lines, areas or bars. Lines are drawn each from
// zero; areas and bars stack, each series on those before it. A line's
// point is at its stretch's middle, but the stretch still counting has
// its point where the clock is, so the line runs to now.
func (result *layout) placeMarks(input scene, timeAt func(time.Time) float64, valueAt func(float64) float64, scale float64) {
	data := input.data
	if data.Count == 0 || len(data.Series) == 0 {
		return
	}
	last := data.Count - 1
	pointX := func(index int) float64 { return stretchX(data, index, input.end, timeAt) }
	base := make([]float64, data.Count)
	for series, each := range data.Series {
		if series < len(input.hidden) && input.hidden[series] {
			continue
		}
		switch input.kind {
		case Lines:
			points := make([]point, data.Count)
			for index, value := range each.Values {
				points[index] = point{pointX(index), valueAt(value)}
			}
			result.lines = append(result.lines, line{series: series, points: points, filling: data.Filling})
		case Area:
			upper, lower := make([]point, data.Count), make([]point, data.Count)
			for index, value := range each.Values {
				x := pointX(index)
				lower[index] = point{x, valueAt(base[index])}
				base[index] += value
				upper[index] = point{x, valueAt(base[index])}
			}
			result.lines = append(result.lines, line{series: series, points: upper, lower: lower, filling: data.Filling})
		case Bars:
			gap := barGap * scale
			for index, value := range each.Values {
				if value == 0 {
					continue
				}
				from := data.StretchStart(index)
				to := from.Add(data.Step)
				filling := index == last && data.Filling
				if filling {
					to = minTime(to, input.end)
				}
				left, right := timeAt(from)+gap, timeAt(to)-gap
				if right <= left {
					right = left + max(1, scale)
				}
				bottom := valueAt(base[index])
				base[index] += value
				result.bars = append(result.bars, bar{series: series, area: box{left, valueAt(base[index]), right, bottom}, filling: filling})
			}
		}
	}
}

func minTime(left time.Time, right time.Time) time.Time {
	if right.Before(left) {
		return right
	}
	return left
}
