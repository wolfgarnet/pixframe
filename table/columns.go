package table

import (
	"fmt"
	"slices"
)

// kindNames are the kinds as JSON writes them, in their order.
var kindNames = []string{"text", "date", "time", "integer", "decimal", "float", "id"}

// String is the kind's name, as JSON writes it.
func (kind Kind) String() string {
	if kind >= 0 && int(kind) < len(kindNames) {
		return kindNames[kind]
	}
	return fmt.Sprintf("kind %d", int(kind))
}

// MarshalText writes the kind by name, so columns read as plain data.
func (kind Kind) MarshalText() ([]byte, error) {
	if kind < 0 || int(kind) >= len(kindNames) {
		return nil, fmt.Errorf("table: no kind %d", int(kind))
	}
	return []byte(kindNames[kind]), nil
}

// UnmarshalText reads a kind by name: "text", "integer", "date", ….
func (kind *Kind) UnmarshalText(text []byte) error {
	index := slices.Index(kindNames, string(text))
	if index < 0 {
		return fmt.Errorf("table: %q is no kind of column: one of %v", string(text), kindNames)
	}
	*kind = Kind(index)
	return nil
}

// SetColumns gives the table other columns, as when a source brings back
// another set. What the user set by column (sorts, filters, the group
// and its folds, widths) stays for a column of the same name; the rows
// and marks go: give the rows after.
func (table *Table) SetColumns(columns []Column) {
	state := table.State()
	place := map[int]int{}
	for from, column := range table.columns {
		if to := slices.IndexFunc(columns, func(other Column) bool { return other.Name == column.Name }); to >= 0 {
			place[from] = to
		}
	}
	moved := State{Filter: state.Filter, Group: -1, Wrap: state.Wrap,
		ColumnFilters: map[int]ColumnFilter{}, Widths: map[int]int{}}
	for _, sort := range state.Sorts {
		if to, ok := place[sort.Column]; ok {
			moved.Sorts = append(moved.Sorts, Sort{Column: to, Descending: sort.Descending})
		}
	}
	for from, filter := range state.ColumnFilters {
		if to, ok := place[from]; ok {
			moved.ColumnFilters[to] = filter
		}
	}
	for from, width := range state.Widths {
		if to, ok := place[from]; ok {
			moved.Widths[to] = width
		}
	}
	if to, ok := place[state.Group]; ok {
		moved.Group, moved.Folded = to, state.Folded
	}
	table.columns = columns
	table.SetRows(nil)
	table.SetState(moved)
}
