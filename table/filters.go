package table

import (
	"slices"
	"strings"
	"time"
)

// ColumnFilter keeps the rows whose cell in one column passes every part
// of it that is set. Exclude leaves out the cells with one of its texts,
// so a text that turns up later shows. Contains keeps the cells whose text
// holds it, ignoring case, * matching any text (see the Contains function). Least and Most bound a number column's values,
// and FirstDay and LastDay a date or time column's days, both inclusive;
// nil or the zero time is open.
type ColumnFilter struct {
	Exclude  []string  `json:"exclude,omitempty"`
	Contains string    `json:"contains,omitempty"`
	Least    *float64  `json:"least,omitempty"`
	Most     *float64  `json:"most,omitempty"`
	FirstDay time.Time `json:"firstDay,omitzero"`
	LastDay  time.Time `json:"lastDay,omitzero"`
}

// empty says whether the filter keeps every row.
func (filter ColumnFilter) empty() bool {
	return len(filter.Exclude) == 0 && filter.Contains == "" && filter.Least == nil && filter.Most == nil &&
		filter.FirstDay.IsZero() && filter.LastDay.IsZero()
}

// passes says whether a cell of a column of kind passes the filter. A
// bound on a cell with no value, an empty date say, leaves it out.
func (filter ColumnFilter) passes(kind Kind, cell Cell) bool {
	if slices.Contains(filter.Exclude, cell.Text) {
		return false
	}
	if filter.Contains != "" && !Contains(cell.Text, filter.Contains) {
		return false
	}
	if filter.Least != nil || filter.Most != nil {
		if !kind.numeric() || cell.Text == "" ||
			(filter.Least != nil && cell.Number < *filter.Least) || (filter.Most != nil && cell.Number > *filter.Most) {
			return false
		}
	}
	if !filter.FirstDay.IsZero() || !filter.LastDay.IsZero() {
		if cell.Time.IsZero() {
			return false
		}
		// The day as shown, in the cell's own location, so a time late in
		// the evening counts to the day on screen.
		shown := cell.Time.Format(time.DateOnly)
		if (!filter.FirstDay.IsZero() && shown < filter.FirstDay.Format(time.DateOnly)) ||
			(!filter.LastDay.IsZero() && shown > filter.LastDay.Format(time.DateOnly)) {
			return false
		}
	}
	return true
}

// SetColumnFilter filters by a column, as well as by the text filter; the
// zero ColumnFilter stops filtering by it.
func (table *Table) SetColumnFilter(column int, filter ColumnFilter) {
	if filter.empty() {
		delete(table.columnFilters, column)
	} else {
		table.columnFilters[column] = filter
	}
	table.rebuild()
}

// ColumnFilter is the filter on a column, the zero ColumnFilter when there
// is none.
func (table *Table) ColumnFilter(column int) ColumnFilter { return table.columnFilters[column] }

// ClearColumnFilters stops filtering by any column.
func (table *Table) ClearColumnFilters() {
	table.columnFilters = map[int]ColumnFilter{}
	table.rebuild()
}

// RowFilter keeps the rows Keep says, beside the other filters: one the
// app works out from what isn't in a cell, as where a row's thing is.
// Name says in the footer what it keeps. Its Keep is asked of each row,
// by its place in Rows, whenever the rows shown are worked out.
type RowFilter struct {
	Name string
	Keep func(row int) bool
}

// SetRowFilter filters by the app's own test, as well as by the other
// filters; a RowFilter with no Keep stops it. Set it again when what Keep
// says has changed, so the rows shown are worked out anew.
func (table *Table) SetRowFilter(filter RowFilter) {
	if filter.Keep == nil {
		filter = RowFilter{}
	}
	table.rowFilter = filter
	table.rebuild()
}

// RowFilter is the app's own filter, the zero RowFilter when there is none.
// It is not in the State: a func can't be kept, so the app keeps what it
// is made of.
func (table *Table) RowFilter() RowFilter { return table.rowFilter }

// filteredColumns are the names of the columns filtered by, in order.
func (table *Table) filteredColumns() []string {
	var names []string
	for index, column := range table.columns {
		if _, ok := table.columnFilters[index]; ok {
			names = append(names, column.Name)
		}
	}
	return names
}

// passesColumns says whether a row passes every column filter.
func (table *Table) passesColumns(row int) bool {
	for column, filter := range table.columnFilters {
		if column < len(table.columns) && !filter.passes(table.columns[column].Kind, table.cellOf(row, column)) {
			return false
		}
	}
	return true
}

// Contains says whether text contains pattern, ignoring case, where * in
// the pattern matches any text: "leave*accrual" finds both words in that
// order anywhere in the text.
func Contains(text string, pattern string) bool {
	rest := strings.ToLower(text)
	for _, part := range strings.Split(strings.ToLower(pattern), "*") {
		index := strings.Index(rest, part)
		if index < 0 {
			return false
		}
		rest = rest[index+len(part):]
	}
	return true
}
