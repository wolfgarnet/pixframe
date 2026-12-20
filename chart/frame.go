package chart

import (
	"cmp"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/wolfgarnet/pixframe/detail"
)

// periodLimit is the most periods a time axis spans, so a stray date
// can't make millions of them.
const periodLimit = 1000

// frame is a chart's series lined up on X. On categories, times and bars'
// numbers, every series has a cell a category, in the same order, and X
// is the category's place; a series with no value there has a cell not
// present. On a line chart's numbers, each series has its points sorted
// by X, and X is the number.
type frame struct {
	// categories name the places along X; nil on a line chart's numbers.
	categories []string
	cells      [][]cell
	// window says a line chart's numbers are shown from low to high, as
	// zoomed to, rather than to round ends around them.
	window    bool
	low, high float64
}

// cell is a series' value at a place on X. A box plot's cell has the
// values there instead, and their summary.
type cell struct {
	x, y    float64
	present bool
	link    *detail.Link
	values  []float64
	summary *Summary
}

// numeric says whether X is a line of numbers rather than categories.
func (chart Chart) numeric() bool {
	return chart.X == Numbers && (chart.Kind == Lines || chart.Kind == Area || chart.Kind == Scatter)
}

// frameOf lines a chart's series up on X. Two points of a series at one
// place add up, as two sales of a month do; for a box plot they are the
// values its box sums up.
func frameOf(chart Chart) frame {
	if chart.Kind == Box {
		return boxFrameOf(chart)
	}
	if chart.numeric() {
		result := frame{cells: make([][]cell, len(chart.Series))}
		for index, series := range chart.Series {
			cells := make([]cell, 0, len(series.Points))
			for _, point := range series.Points {
				cells = append(cells, cell{x: point.X, y: point.Y, present: true, link: point.Link})
			}
			slices.SortStableFunc(cells, func(left cell, right cell) int { return cmp.Compare(left.x, right.x) })
			result.cells[index] = cells
		}
		return result
	}
	categories, place := chart.categoriesOf()
	result := frame{categories: categories, cells: make([][]cell, len(chart.Series))}
	for index, series := range chart.Series {
		cells := make([]cell, len(categories))
		for at := range cells {
			cells[at].x = float64(at)
		}
		for _, point := range series.Points {
			at, ok := place(point)
			if !ok {
				continue
			}
			cells[at].y += point.Y
			if !cells[at].present {
				cells[at].link = point.Link
			}
			cells[at].present = true
		}
		result.cells[index] = cells
	}
	return result
}

// categoriesOf are the names of the places along X, and where a point
// falls among them. Categories keep the order they first come in; times
// are every period from the first to the last; numbers go from least.
func (chart Chart) categoriesOf() ([]string, func(Point) (int, bool)) {
	switch chart.X {
	case Times:
		var first, last time.Time
		for _, series := range chart.Series {
			for _, point := range series.Points {
				if first.IsZero() || point.Time.Before(first) {
					first = point.Time
				}
				if last.IsZero() || point.Time.After(last) {
					last = point.Time
				}
			}
		}
		if first.IsZero() {
			return nil, func(Point) (int, bool) { return 0, false }
		}
		starts := chart.Period.Periods(first, last, periodLimit)
		labels := make([]string, len(starts))
		// A period is known by its first day as the calendar reads it,
		// not by its time.Time: points in other zones than the first, as
		// summer and winter time, have other locations and instants for
		// the same day, and would match no period.
		places := make(map[string]int, len(starts))
		for index, start := range starts {
			labels[index] = chart.Period.Label(start)
			places[start.Format(time.DateOnly)] = index
		}
		return labels, func(point Point) (int, bool) {
			at, ok := places[chart.Period.Start(point.Time).Format(time.DateOnly)]
			return at, ok
		}
	case Numbers:
		var numbers []float64
		for _, series := range chart.Series {
			for _, point := range series.Points {
				numbers = append(numbers, point.X)
			}
		}
		slices.Sort(numbers)
		numbers = slices.Compact(numbers)
		labels := make([]string, len(numbers))
		for index, number := range numbers {
			// Plain, as such numbers are mostly names: years, levels.
			labels[index] = strconv.FormatFloat(number, 'f', -1, 64)
		}
		return labels, func(point Point) (int, bool) {
			return slices.BinarySearch(numbers, point.X)
		}
	}
	var labels []string
	places := map[string]int{}
	for _, series := range chart.Series {
		for _, point := range series.Points {
			if _, ok := places[point.Label]; !ok {
				places[point.Label] = len(labels)
				labels = append(labels, point.Label)
			}
		}
	}
	return labels, func(point Point) (int, bool) {
		at, ok := places[point.Label]
		return at, ok
	}
}

// boxFrameOf lines a box plot's series up: each place's points are the
// values of one box. A series' Values, with no place, are a box named for
// the series, and so is its Summary.
func boxFrameOf(chart Chart) frame {
	placed := chart
	placed.Series = make([]Series, len(chart.Series))
	for index, series := range chart.Series {
		points := slices.Clone(series.Points)
		for _, value := range series.Values {
			points = append(points, Point{Label: series.Name, Y: value})
		}
		if series.Summary != nil {
			// No value, only the place: Summarize leaves it out.
			points = append(points, Point{Label: series.Name, Y: math.NaN()})
		}
		placed.Series[index] = Series{Name: series.Name, Points: points}
	}
	if placed.X == Numbers {
		placed.X = Categories
		for _, series := range placed.Series {
			for at, point := range series.Points {
				if point.Label == "" {
					series.Points[at].Label = strconv.FormatFloat(point.X, 'f', -1, 64)
				}
			}
		}
	}
	categories, place := placed.categoriesOf()
	result := frame{categories: categories, cells: make([][]cell, len(placed.Series))}
	for index, series := range placed.Series {
		cells := make([]cell, len(categories))
		for _, point := range series.Points {
			at, ok := place(point)
			if !ok {
				continue
			}
			cells[at].values = append(cells[at].values, point.Y)
			if cells[at].link == nil {
				cells[at].link = point.Link
			}
		}
		for at := range cells {
			cells[at].x = float64(at)
			if summary, ok := Summarize(cells[at].values); ok {
				cells[at].summary = &summary
			}
		}
		if own := chart.Series[index].Summary; own != nil {
			if at := slices.Index(categories, series.Name); at >= 0 {
				given := *own
				cells[at].summary = &given
			}
		}
		for at := range cells {
			cells[at].present = cells[at].summary != nil
			if cells[at].present {
				cells[at].y = cells[at].summary.Median
			}
		}
		result.cells[index] = cells
	}
	return result
}
