package table

import (
	"maps"
	"slices"
)

// State is how the user has the table: everything but its columns and
// rows. It is plain data, so it can be kept, or sent to another process
// with the rows, and a table built again as the user left it.
type State struct {
	Sorts         []Sort               `json:"sorts,omitempty"`
	Filter        string               `json:"filter,omitempty"`
	ColumnFilters map[int]ColumnFilter `json:"columnFilters,omitempty"`
	// Group is the column grouped by, -1 for none; Folded the groups
	// closed.
	Group  int      `json:"group"`
	Folded []string `json:"folded,omitempty"`
	Wrap   bool     `json:"wrap,omitempty"`
	// Widths are the widths in characters the columns were dragged to.
	Widths map[int]int `json:"widths,omitempty"`
	// Marked are the rows marked, by their place in the rows.
	Marked     []int `json:"marked,omitempty"`
	OnlyMarked bool  `json:"onlyMarked,omitempty"`
}

// State is how the user has the table now.
func (table *Table) State() State {
	return State{
		Sorts:         table.Sorts(),
		Filter:        table.filter,
		ColumnFilters: maps.Clone(table.columnFilters),
		Group:         table.groupColumn,
		Folded:        slices.Sorted(maps.Keys(table.folded)),
		Wrap:          table.wrap,
		Widths:        maps.Clone(table.resized),
		Marked:        slices.Sorted(maps.Keys(table.marked)),
		OnlyMarked:    table.onlyMarked,
	}
}

// SetState puts the table as a State has it. Give it after SetRows, which
// clears the marks. Columns and rows a state names that the table hasn't
// are left out.
func (table *Table) SetState(state State) {
	table.sorts = nil
	table.SortByColumns(state.Sorts)
	table.filter = state.Filter
	table.columnFilters = map[int]ColumnFilter{}
	for column, filter := range state.ColumnFilters {
		if column >= 0 && column < len(table.columns) && !filter.empty() {
			table.columnFilters[column] = filter
		}
	}
	table.groupColumn = -1
	if state.Group >= 0 && state.Group < len(table.columns) {
		table.groupColumn = state.Group
	}
	table.folded = map[string]bool{}
	for _, group := range state.Folded {
		table.folded[group] = true
	}
	table.resized = map[int]int{}
	for column, characters := range state.Widths {
		if column >= 0 && column < len(table.columns) && characters > 0 {
			table.resized[column] = max(minWidth, characters)
		}
	}
	table.marked = map[int]bool{}
	for _, row := range state.Marked {
		if row >= 0 && row < len(table.rows) {
			table.marked[row] = true
		}
	}
	table.onlyMarked = state.OnlyMarked
	table.rebuild()
	table.SetWrap(state.Wrap)
}

// Expanded says whether a row is open, showing its detail.
func (table *Table) Expanded(row int) bool {
	_, open := table.expanded[row]
	return open
}
