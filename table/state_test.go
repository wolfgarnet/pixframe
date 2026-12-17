package table

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestStateBuildsTheTableAgain(t *testing.T) {
	source, _, _ := testTable(t)
	least := 3.0
	source.SortByColumns([]Sort{{Column: 1}, {Column: 2, Descending: true}})
	source.SetFilter("a")
	source.SetColumnFilter(2, ColumnFilter{Least: &least})
	source.GroupBy(1)
	source.Fold("Red", true)
	source.SetColumnWidth(0, 20)
	source.Mark(0, true)
	source.Mark(3, true)
	source.ShowOnlyMarked(true)
	source.SetWrap(true)
	state := source.State()

	copied, _, _ := testTable(t)
	copied.SetRows(source.Rows())
	copied.SetState(state)
	assert.Equal(t, state, copied.State())
	assert.Equal(t, source.Shown(), copied.Shown())
	assert.Equal(t, source.Marked(), copied.Marked())
	width, set := copied.ColumnWidth(0)
	assert.Equal(t, 20, width)
	assert.True(t, set)
	assert.True(t, copied.Folded("Red"))
	assert.True(t, copied.Wrapped())
}

func TestStateLeavesOutWhatTheTableHasnt(t *testing.T) {
	table, _, _ := testTable(t)
	table.SetState(State{
		Sorts:         []Sort{{Column: 9}},
		ColumnFilters: map[int]ColumnFilter{9: {Contains: "x"}},
		Group:         9,
		Widths:        map[int]int{9: 10},
		Marked:        []int{1, 99},
	})
	state := table.State()
	assert.Empty(t, state.Sorts)
	assert.Empty(t, state.ColumnFilters)
	assert.Equal(t, -1, state.Group)
	assert.Empty(t, state.Widths)
	assert.Equal(t, []int{1}, state.Marked)
}

func TestExpanded(t *testing.T) {
	table, _, _ := testTable(t)
	assert.False(t, table.Expanded(1))
	table.Expand(1, true)
	assert.True(t, table.Expanded(1))
	table.Expand(1, false)
	assert.False(t, table.Expanded(1))
}
