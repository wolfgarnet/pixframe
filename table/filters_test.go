package table

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe"
)

// shownNames are the names of the rows shown, in order.
func shownNames(table *Table) []string {
	var names []string
	for _, row := range table.Shown() {
		names = append(names, table.Rows()[row].Cells[0].Text)
	}
	return names
}

func number(value float64) *float64 { return &value }

// A column filter keeps the rows whose cell passes every part of it that is set.
func TestColumnFilter(t *testing.T) {
	tests := []struct {
		name   string
		column int
		filter ColumnFilter
		shown  []string
	}{
		{"values left out", 1, ColumnFilter{Exclude: []string{"Blue"}}, []string{"Ada", "Dan"}},
		{"contains, ignoring case", 0, ColumnFilter{Contains: "AN"}, []string{"Dan"}},
		{"contains, * for any text", 0, ColumnFilter{Contains: "d*N"}, []string{"Dan"}},
		{"at least", 2, ColumnFilter{Least: number(7.5)}, []string{"carl", "Ada", "Dan"}},
		{"at most", 2, ColumnFilter{Most: number(7.5)}, []string{"carl", "bea"}},
		{"days, both ends included", 3, ColumnFilter{FirstDay: day(2), LastDay: day(3)}, []string{"carl", "bea"}},
		{"from a day", 3, ColumnFilter{FirstDay: day(3)}, []string{"carl", "Dan"}},
		{"a range on a text column keeps nothing", 1, ColumnFilter{Least: number(1)}, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			table, _, _ := testTable(t)
			table.SetColumnFilter(test.column, test.filter)
			assert.Equal(t, test.shown, shownNames(table))
			assert.Equal(t, test.filter, table.ColumnFilter(test.column))
		})
	}
}

// Contains looks for the text anywhere, ignoring case; * matches any text, parts in their order.
func TestContains(t *testing.T) {
	const text = "Leave Earned DenmarkVacationAccrual"
	tests := []struct {
		pattern string
		matches bool
	}{
		{"vacation", true},
		{"VACATION", true},
		{"leave*accrual", true},
		{"*vacation*", true},
		{"earned*leave", false},
		{"liability", false},
		{"*", true},
		{"", true},
	}
	for _, test := range tests {
		t.Run(test.pattern, func(t *testing.T) {
			assert.Equal(t, test.matches, Contains(text, test.pattern))
		})
	}
}

// Column filters add to each other and to the text filter, stay when the rows change, and show in the
// footer. Escape clears the text filter first, then the column filters, then the marks.
func TestColumnFiltersTogether(t *testing.T) {
	table, _, _ := testTable(t)
	table.SetColumnFilter(1, ColumnFilter{Exclude: []string{"Blue"}})
	table.SetColumnFilter(2, ColumnFilter{Least: number(11)})
	assert.Equal(t, []string{"Dan"}, shownNames(table))
	table.SetFilter("ada")
	assert.Empty(t, shownNames(table))
	assert.Equal(t, "0 of 4 rows  ·  Filter: ada (Escape clears)  ·  Filtered by Team, Hours (f changes, Escape clears)", table.footer(), "nothing to add up")

	table.SetRows(table.Rows())
	table.SetFilter("")
	assert.Equal(t, []string{"Dan"}, shownNames(table), "the rows changed, the filters stay")
	table.SetColumnFilter(2, ColumnFilter{})
	assert.Equal(t, []string{"Ada", "Dan"}, shownNames(table), "an empty filter stops filtering by the column")

	table.Mark(0, true)
	table.SetFilter("a")
	assert.True(t, table.Escape())
	assert.Equal(t, []string{"Ada", "Dan"}, shownNames(table), "the text filter first")
	assert.True(t, table.Escape())
	assert.Len(t, shownNames(table), 4, "then the column filters")
	assert.Equal(t, []int{0}, table.Marked())
	assert.True(t, table.Escape())
	assert.Empty(t, table.Marked(), "then the marks")
	assert.False(t, table.Escape())
}

// f opens the app's form of column filters, when it gives one.
func TestFOpensTheFilterForm(t *testing.T) {
	table, _, _ := testTable(t)
	table.Typed('f')
	opened := 0
	table.OnFilterForm = func() { opened++ }
	table.Typed('f')
	assert.Equal(t, 1, opened)
}

// The app's row filter keeps the rows its Keep says, with the other filters; it is worked out anew when set
// again, shows in the footer, and Escape clears it with the column filters. It is not in the State.
func TestRowFilter(t *testing.T) {
	table, _, _ := testTable(t)
	var window pixframe.Window
	table.Register(&window)
	kept := map[int]bool{0: true, 1: true}
	keep := func(row int) bool { return kept[row] }
	table.SetRowFilter(RowFilter{Name: "Near the office", Keep: keep})
	assert.Equal(t, []string{"carl", "Ada"}, shownNames(table))
	assert.Equal(t, "Near the office", table.RowFilter().Name)
	assert.Equal(t, "2 of 4 rows  ·  Near the office (Escape clears)  ·  Sum: Hours 17.50", table.footer())

	kept[3] = true
	assert.Len(t, shownNames(table), 2, "Keep is asked when the rows shown are worked out")
	table.SetRowFilter(RowFilter{Name: "Near the office", Keep: keep})
	assert.Equal(t, []string{"carl", "Ada", "Dan"}, shownNames(table))

	table.SetColumnFilter(1, ColumnFilter{Exclude: []string{"Blue"}})
	assert.Equal(t, []string{"Ada", "Dan"}, shownNames(table), "with the column filters")
	table.SetFilter("ada")
	assert.Equal(t, []string{"Ada"}, shownNames(table), "and the text filter")
	assert.NotContains(t, fmt.Sprint(table.State()), "office")

	assert.True(t, window.Escape())
	assert.NotNil(t, table.RowFilter().Keep, "the text filter goes first")
	assert.True(t, window.Escape())
	assert.Nil(t, table.RowFilter().Keep)
	assert.Empty(t, table.RowFilter().Name)
	assert.Len(t, shownNames(table), 4)

	table.SetRowFilter(RowFilter{Name: "None", Keep: keep})
	table.SetRowFilter(RowFilter{Name: "Nothing to keep by"})
	assert.Len(t, shownNames(table), 4, "no Keep stops it")
	assert.Equal(t, RowFilter{}, table.RowFilter())

	t.Run("alone, Escape clears it", func(t *testing.T) {
		table, _, _ := testTable(t)
		var window pixframe.Window
		table.Register(&window)
		table.SetRowFilter(RowFilter{Name: "None", Keep: func(int) bool { return false }})
		assert.Empty(t, shownNames(table))
		assert.True(t, window.Escape())
		assert.Len(t, shownNames(table), 4)
	})
}
