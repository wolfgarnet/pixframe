// Package chart shows data as charts: bars, lines, areas, scatter plots,
// box plots, donuts and pies, drawn in the theme's colours. The app gives
// it typed data, as it gives a table rows; the chart works out scales,
// ticks and statistics itself.
package chart

import (
	"fmt"
	"image/color"
	"strings"
	"time"

	"github.com/wolfgarnet/goreview/coreframe/detail"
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
