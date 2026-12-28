// Package chart shows data as charts: bars, lines, areas, scatter plots,
// box plots, donuts and pies, drawn in the theme's colours. The app gives
// it typed data, as it gives a table rows; the chart works out scales,
// ticks and statistics itself.
package chart

import (
	"cmp"
	"fmt"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/detail"
)

// Kind is which chart: how the series are drawn.
type Kind int

const (
	Bars Kind = iota
	StackedBars
	Lines
	Area
	Scatter
	Box
	Donut
	Pie
)

// kindNames are the kinds as forms and settings write them, in Kind's
// order.
var kindNames = []string{"bars", "stacked bars", "lines", "area", "scatter", "box plot", "donut", "pie"}

// Kinds are every kind, in the order a form offers them.
func Kinds() []Kind {
	kinds := make([]Kind, len(kindNames))
	for index := range kinds {
		kinds[index] = Kind(index)
	}
	return kinds
}

func (kind Kind) String() string {
	if kind < 0 || int(kind) >= len(kindNames) {
		return fmt.Sprintf("kind %d", int(kind))
	}
	return kindNames[kind]
}

// ParseKind reads a kind as String writes it.
func ParseKind(name string) (Kind, error) {
	wanted := strings.Join(strings.Fields(strings.ToLower(name)), " ")
	for index, known := range kindNames {
		if known == wanted {
			return Kind(index), nil
		}
	}
	return 0, fmt.Errorf("%q is not a chart; use %s", name, strings.Join(kindNames, ", "))
}

// Slices says whether a kind shows parts of a whole, with no axes.
func (kind Kind) Slices() bool { return kind == Donut || kind == Pie }

// Axis is what X holds: places on a line of numbers, periods of time, or
// named categories, each spaced evenly.
type Axis int

const (
	Categories Axis = iota
	Times
	Numbers
)

// Chart is what is shown: its kind, its words and its series.
type Chart struct {
	Kind Kind
	// Title says what the chart shows, not what to conclude from it.
	Title  string
	XLabel string
	YLabel string
	// X is what the points' X holds. Times are grouped by Period.
	X      Axis
	Period Period
	// Horizontal lays bars and box plots along, not up.
	Horizontal bool
	// Smooth curves lines through their points, never past the values
	// either side, rather than drawing them straight.
	Smooth bool
	// BarNames writes each bar's series name up under it, between it and
	// its category's label, for bars side by side read without the
	// legend. Bars too narrow for a line of text go without.
	BarNames bool
	// YRange, when given, is the value axis' extent, its ticks within
	// it; values past it are drawn at its edge. Nil works the axis out
	// from the values.
	YRange *Range
	Series []Series
	// Format writes a value in tooltips and the table view; nil writes it
	// as a number to its own precision. Axes label their ticks to the
	// ticks' step.
	Format func(value float64) string
}

// Series is one named set of values, drawn in one colour.
type Series struct {
	Name string
	// Points are bars', lines', areas', scatter plots' and slices' values.
	Points []Point
	// Values are a box plot's raw values; the box is worked out from them.
	// Summary is the box when only its numbers are known.
	Values  []float64
	Summary *Summary
	// Colour is the series' own colour; nil takes its slot's.
	Colour color.Color
	// Rest says the series is those past the colours folded into one,
	// named Other and drawn in a quiet colour.
	Rest bool
	// Line draws the series as a line over the bars, in a bars or a
	// stacked bars chart: through its categories' middles, its points
	// on it, out of the bars and the stacks. Other kinds leave it out of
	// account.
	Line bool
}

// Range is a stretch of values, from Least to Most.
type Range struct {
	Least float64
	Most  float64
}

// otherName names the series the rest fold into.
const otherName = "Other"

// Fold keeps a chart to as many series as there are colours: past them,
// the largest keep their own, in their order, and the rest fold into one,
// Other, their points and values together. Points at one place add up,
// so a folded series is their sum; a box plot's box takes in all their
// values. A summary given can't be folded and is left out.
func Fold(chart Chart) Chart {
	return foldTo(chart, Slots)
}

// foldTo keeps a chart to limit series, as Fold does.
func foldTo(chart Chart, limit int) Chart {
	if len(chart.Series) <= limit {
		return chart
	}
	sizes := make([]float64, len(chart.Series))
	for index, series := range chart.Series {
		for _, point := range series.Points {
			sizes[index] += math.Abs(point.Y)
		}
		for _, value := range series.Values {
			sizes[index] += math.Abs(value)
		}
	}
	keep := largest(sizes, limit-1)
	folded := chart
	folded.Series = nil
	rest := Series{Name: otherName, Rest: true}
	for index, series := range chart.Series {
		if keep[index] {
			folded.Series = append(folded.Series, series)
			continue
		}
		rest.Points = append(rest.Points, series.Points...)
		rest.Values = append(rest.Values, series.Values...)
	}
	folded.Series = append(folded.Series, rest)
	return folded
}

// largest are the places of the count largest sizes; the earlier of two
// the same size goes first.
func largest(sizes []float64, count int) map[int]bool {
	order := make([]int, len(sizes))
	for index := range order {
		order[index] = index
	}
	slices.SortStableFunc(order, func(left int, right int) int { return cmp.Compare(sizes[right], sizes[left]) })
	kept := map[int]bool{}
	for _, index := range order[:min(count, len(order))] {
		kept[index] = true
	}
	return kept
}

// Point is a value at a place on X. Which of X, Time and Label is the
// place depends on the chart's Axis; Label also names a slice.
type Point struct {
	X     float64
	Time  time.Time
	Label string
	Y     float64
	// Link opens more about the point, as a table cell's link does.
	Link *detail.Link
}
