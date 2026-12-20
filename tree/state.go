package tree

import (
	"maps"
	"slices"
	"strings"
)

// State is how the user has the tree: the rows open, the sort, the
// filter, the row the cursor is on and the columns' widths. It is plain
// data, so it can be kept between runs and the tree shown again as the
// user left it. Rows are named by their paths of keys (see Row.Key).
type State struct {
	Open       [][]string  `json:"open,omitempty"`
	Sort       int         `json:"sort"`
	Descending bool        `json:"descending,omitempty"`
	Filter     string      `json:"filter,omitempty"`
	Cursor     []string    `json:"cursor,omitempty"`
	Widths     map[int]int `json:"widths,omitempty"`
}

// State is how the user has the tree now.
func (tree *Tree) State() State {
	state := State{Sort: tree.sortColumn, Descending: tree.descending, Filter: tree.filter, Widths: maps.Clone(tree.resized)}
	var walk func(rows []*Row)
	walk = func(rows []*Row) {
		for _, row := range rows {
			if row.open {
				state.Open = append(state.Open, tree.Path(row))
				walk(row.Children)
			}
		}
	}
	walk(tree.roots)
	slices.SortFunc(state.Open, func(left []string, right []string) int {
		return strings.Compare(strings.Join(left, "\x00"), strings.Join(right, "\x00"))
	})
	if row := tree.Cursor(); row != nil {
		state.Cursor = tree.Path(row)
	}
	return state
}

// SetState puts the tree as a State has it, after SetRows. Rows it names
// that the tree hasn't are left out; Lazy rows on the way are made.
func (tree *Tree) SetState(state State) {
	tree.sortColumn, tree.descending = -1, false
	if state.Sort >= 0 && state.Sort < len(tree.columns) {
		tree.sortColumn, tree.descending = state.Sort, state.Descending
	}
	tree.filter = state.Filter
	tree.resized = map[int]int{}
	for column, characters := range state.Widths {
		if column >= 0 && column < len(tree.columns) && characters > 0 {
			tree.resized[column] = max(minWidth, characters)
		}
	}
	for _, path := range state.Open {
		if row := tree.Find(path); row != nil {
			tree.load(row)
			row.open = row.Opens()
		}
	}
	tree.rebuild()
	if len(state.Cursor) > 0 {
		tree.SetCursor(tree.Find(state.Cursor))
	}
}
