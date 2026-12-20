package chart

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/table"
)

// Setup says how a table's rows become a chart: the answers to "show as
// chart", by column name, so they outlive a query that adds a column. A
// data source gives one as its default; the dialog keeps the last given.
type Setup struct {
	// Kind is how it is drawn: "bars", "stacked bars", "lines", "area",
	// "scatter", "box plot", "donut" or "pie".
	Kind Kind `json:"kind" yaml:"kind"`
	// X is the column along the bottom: a date or time column by Period,
	// a text or ID column's values, or a number column's.
	X string `json:"x" yaml:"x"`
	// Period is the stretch a date or time X is counted by: "month",
	// "week", "day", "quarter" or "year".
	Period Period `json:"period" yaml:"period"`
	// Values are the number columns measured, a series each. Counting
	// needs none.
	Values []string `json:"values,omitempty" yaml:"values,omitempty"`
	// Split, when set, is a text or ID column whose values become series
	// of their own.
	Split string `json:"split,omitempty" yaml:"split,omitempty"`
	// Combine is how rows at one place on X make one value: "sum",
	// "count", "average", "least" or "most".
	Combine Combine `json:"combine" yaml:"combine"`
	// Title, when set, is the chart's title instead of one made from the
	// rest.
	Title string `json:"title,omitempty" yaml:"title,omitempty"`
}

// Combine is how rows that fall at one place on X make one value.
type Combine int

const (
	Sum Combine = iota
	Count
	Average
	Least
	Most
)

var combineNames = []string{"sum", "count", "average", "least", "most"}

func (combine Combine) String() string {
	if combine < 0 || int(combine) >= len(combineNames) {
		return fmt.Sprintf("combine %d", int(combine))
	}
	return combineNames[combine]
}

// ParseCombine reads a combine as String writes it.
func ParseCombine(name string) (Combine, error) {
	wanted := strings.ToLower(strings.TrimSpace(name))
	for index, known := range combineNames {
		if known == wanted {
			return Combine(index), nil
		}
	}
	return 0, fmt.Errorf("%q is not a way to combine values; use %s", name, strings.Join(combineNames, ", "))
}

// Settings files and saved answers write kinds, periods and combines by
// name, as people read them.

func (kind Kind) MarshalText() ([]byte, error) { return []byte(kind.String()), nil }

func (kind *Kind) UnmarshalText(data []byte) error {
	parsed, err := ParseKind(string(data))
	if err != nil {
		return err
	}
	*kind = parsed
	return nil
}

func (period Period) MarshalText() ([]byte, error) { return []byte(period.String()), nil }

func (period *Period) UnmarshalText(data []byte) error {
	parsed, err := ParsePeriod(string(data))
	if err != nil {
		return err
	}
	*period = parsed
	return nil
}

func (combine Combine) MarshalText() ([]byte, error) { return []byte(combine.String()), nil }

func (combine *Combine) UnmarshalText(data []byte) error {
	parsed, err := ParseCombine(string(data))
	if err != nil {
		return err
	}
	*combine = parsed
	return nil
}

// raw says whether a kind shows each row's value rather than one value a
// place: a scatter plot's points, a box plot's spread.
func (kind Kind) raw() bool { return kind == Scatter || kind == Box }

// Column kinds by what a chart does with them.

func timeKind(kind table.Kind) bool { return kind == table.Date || kind == table.Time }
func nameKind(kind table.Kind) bool { return kind == table.Text || kind == table.ID }
func numberKind(kind table.Kind) bool {
	return kind == table.Integer || kind == table.Decimal || kind == table.Float
}

// fitsX says whether a column can run along the bottom: every kind is a
// place.
func fitsX(kind table.Kind) bool { return timeKind(kind) || nameKind(kind) || numberKind(kind) }

// Check says what is wrong with a setup for a table's columns: a column
// it names that is gone or doesn't fit, or a kind this version doesn't
// draw. Nil when it can be charted.
func (setup Setup) Check(columns []table.Column) error {
	find := func(name string) (table.Column, bool) {
		for _, column := range columns {
			if column.Name == name {
				return column, true
			}
		}
		return table.Column{}, false
	}
	x, ok := find(setup.X)
	switch {
	case setup.X == "":
		return fmt.Errorf("no column along the bottom")
	case !ok:
		return fmt.Errorf("the table has no column %q", setup.X)
	case !fitsX(x.Kind):
		return fmt.Errorf("%s can't run along the bottom", setup.X)
	}
	if setup.Kind.raw() && setup.Combine == Count {
		return fmt.Errorf("a %s shows each value, so it needs a column to measure, not a count", setup.Kind)
	}
	if setup.Combine != Count && len(setup.Values) == 0 {
		return fmt.Errorf("no column to measure; pick one, or count rows")
	}
	if setup.Combine != Count {
		for _, name := range setup.Values {
			column, ok := find(name)
			switch {
			case !ok:
				return fmt.Errorf("the table has no column %q", name)
			case !numberKind(column.Kind):
				return fmt.Errorf("%s isn't a number column, so it can't be measured", name)
			case name == setup.X:
				return fmt.Errorf("%s can't both run along the bottom and be measured", name)
			}
		}
	}
	if setup.Kind.Slices() && (len(setup.Values) > 1 || setup.Split != "") {
		return fmt.Errorf("a %s shows one measure's parts: measure one column, split by none", setup.Kind)
	}
	if setup.Split != "" {
		column, ok := find(setup.Split)
		switch {
		case !ok:
			return fmt.Errorf("the table has no column %q", setup.Split)
		case !nameKind(column.Kind):
			return fmt.Errorf("%s isn't a text or ID column, so it can't split series", setup.Split)
		case setup.Split == setup.X:
			return fmt.Errorf("%s can't both run along the bottom and split series", setup.Split)
		}
	}
	return nil
}

// Guess is a setup for a table nobody has charted: along the bottom the
// first date column, else the first text or ID column, else the first
// column; measured the columns summed in groups, else the first number
// column; bars, by month.
func Guess(columns []table.Column) Setup {
	setup := Setup{Kind: Bars, Period: Month}
	for _, wanted := range []func(table.Kind) bool{timeKind, nameKind, fitsX} {
		for _, column := range columns {
			if setup.X == "" && wanted(column.Kind) {
				setup.X = column.Name
			}
		}
	}
	for _, column := range columns {
		if column.Sum && numberKind(column.Kind) && column.Name != setup.X {
			setup.Values = append(setup.Values, column.Name)
		}
	}
	if len(setup.Values) == 0 {
		for _, column := range columns {
			if numberKind(column.Kind) && column.Name != setup.X {
				setup.Values = []string{column.Name}
				break
			}
		}
	}
	if len(setup.Values) == 0 {
		setup.Combine = Count
	}
	return setup
}

// FromTable charts rows of a table by a setup: places are the rows' places
// in rows, as Table.Shown and Table.Marked give them. Rows at one place
// on X combine into one value a series, but for a scatter plot, which
// shows each row, and a box plot, whose box sums them up. Series split by
// a column are in the order of its values, so a series' colour stays when
// rows are filtered away. A row with nothing along the bottom is left
// out, and one with no value in a measured column is left out of that
// series.
func FromTable(columns []table.Column, rows []table.Row, places []int, setup Setup) (Chart, error) {
	if err := setup.Check(columns); err != nil {
		return Chart{}, fmt.Errorf("charting the table: %w", err)
	}
	index := func(name string) int {
		return slices.IndexFunc(columns, func(column table.Column) bool { return column.Name == name })
	}
	xColumn := columns[index(setup.X)]
	result := Chart{
		Kind: setup.Kind, Title: setup.Title, XLabel: setup.X, Period: setup.Period,
	}
	switch {
	case timeKind(xColumn.Kind):
		result.X = Times
	case numberKind(xColumn.Kind):
		result.X = Numbers
	default:
		result.X = Categories
	}
	measured := setup.Values
	if setup.Combine == Count {
		measured = []string{"Rows"}
	}
	if len(measured) == 1 {
		result.YLabel = measured[0]
	}
	if setup.Combine != Sum && !setup.Kind.raw() {
		result.YLabel = strings.TrimSpace(setup.Combine.String() + " " + strings.ToLower(result.YLabel))
		result.YLabel = strings.ToUpper(result.YLabel[:1]) + result.YLabel[1:]
	}
	if result.Title == "" {
		result.Title = titleOf(setup, result.YLabel, measured, result.X)
	}

	// The groups: a series' rows at a place.
	type key struct {
		series string
		place  string
	}
	type group struct {
		point  Point
		values []float64
	}
	groups := map[key]*group{}
	var order []key
	seriesNames := map[string]bool{}
	splitAt := -1
	if setup.Split != "" {
		splitAt = index(setup.Split)
	}
	xAt := index(setup.X)
	for _, place := range places {
		if place < 0 || place >= len(rows) {
			continue
		}
		cells := rows[place].Cells
		if xAt >= len(cells) {
			continue
		}
		x := cells[xAt]
		if x.Text == "" {
			continue // no place along the bottom
		}
		point := Point{Label: x.Text, X: x.Number, Time: x.Time}
		if xColumn.Link != "" && result.X == Categories {
			// A place that is a thing opens it, as its cell does.
			id := x.Text
			if x.LinkID != "" {
				id = x.LinkID
			}
			point.Link = &detail.Link{Kind: xColumn.Link, ID: id}
		}
		placeKey := x.Text
		switch result.X {
		case Times:
			if x.Time.IsZero() {
				continue
			}
			// By the calendar's day, so rows in other zones meet (see
			// categoriesOf).
			placeKey = setup.Period.Start(x.Time).Format(time.DateOnly)
		case Numbers:
			placeKey = fmt.Sprint(x.Number)
		}
		split := ""
		if splitAt >= 0 && splitAt < len(cells) {
			split = cells[splitAt].Text
		}
		for _, name := range measured {
			value := 1.0
			if setup.Combine != Count {
				at := index(name)
				if at >= len(cells) || cells[at].Text == "" {
					continue
				}
				value = cells[at].Number
			}
			series := seriesName(name, split, len(measured) > 1, splitAt >= 0)
			seriesNames[series] = true
			found := key{series: series, place: placeKey}
			current, ok := groups[found]
			if !ok {
				current = &group{point: point}
				groups[found] = current
				order = append(order, found)
			}
			current.values = append(current.values, value)
		}
	}
	names := make([]string, 0, len(seriesNames))
	for name := range seriesNames {
		names = append(names, name)
	}
	if splitAt >= 0 {
		slices.SortFunc(names, func(left string, right string) int { return cmp.Compare(strings.ToLower(left), strings.ToLower(right)) })
	} else {
		// Unsplit, the series are the columns, in the setup's order.
		slices.SortFunc(names, func(left string, right string) int {
			return cmp.Compare(slices.Index(measured, left), slices.Index(measured, right))
		})
	}
	// Past the colours, the series with least fold into one, from their
	// rows, so an average of the rest is the average of their rows.
	rest := len(names) > Slots
	if rest {
		sizes := make([]float64, len(names))
		for _, found := range order {
			at := slices.Index(names, found.series)
			for _, value := range groups[found].values {
				sizes[at] += math.Abs(value)
			}
		}
		keep := largest(sizes, Slots-1)
		var kept []string
		for index, name := range names {
			if keep[index] {
				kept = append(kept, name)
			}
		}
		var folded []key
		for _, found := range order {
			if slices.Contains(kept, found.series) {
				folded = append(folded, found)
				continue
			}
			into := key{series: otherName, place: found.place}
			current, ok := groups[into]
			if !ok {
				current = &group{point: groups[found].point}
				groups[into] = current
				folded = append(folded, into)
			}
			current.values = append(current.values, groups[found].values...)
		}
		names, order = append(kept, otherName), folded
	}
	bySeries := map[string][]Point{}
	for _, found := range order {
		current := groups[found]
		if setup.Kind.raw() {
			// Each value is a point: a scatter plot shows them all, a
			// box sums them up itself.
			for _, value := range current.values {
				point := current.point
				point.Y = value
				bySeries[found.series] = append(bySeries[found.series], point)
			}
			continue
		}
		current.point.Y = combineValues(setup.Combine, current.values)
		bySeries[found.series] = append(bySeries[found.series], current.point)
	}
	for index, name := range names {
		result.Series = append(result.Series, Series{Name: name, Points: bySeries[name], Rest: rest && index == len(names)-1})
	}
	return result, nil
}

// seriesName names a series: its column, its split's value, or both when
// there are several columns and a split.
func seriesName(column string, split string, several bool, splitting bool) string {
	switch {
	case splitting && several:
		return column + ", " + split
	case splitting:
		return split
	}
	return column
}

// combineValues makes one value of a place's values.
func combineValues(combine Combine, values []float64) float64 {
	switch combine {
	case Count:
		return float64(len(values))
	case Average:
		sum := 0.0
		for _, value := range values {
			sum += value
		}
		return sum / float64(len(values))
	case Least:
		return slices.Min(values)
	case Most:
		return slices.Max(values)
	}
	sum := 0.0
	for _, value := range values {
		sum += value
	}
	return sum
}

// titleOf makes a chart's title from its setup: what is measured, split
// how, by what; a time by its period: "Amount per Account by month".
func titleOf(setup Setup, measure string, measured []string, axis Axis) string {
	what := measure
	if what == "" {
		what = strings.Join(measured, ", ")
	}
	if setup.Split != "" {
		what += " per " + setup.Split
	}
	by := setup.X
	if axis == Times {
		by = setup.Period.String()
	}
	return what + " by " + by
}
