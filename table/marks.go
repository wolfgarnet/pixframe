package table

// Marks are kept by the row's place in the rows given, so sorting,
// filtering and folding leave them be. A range runs over the lines as
// shown, rows only: group headers and open rows' fields are passed over,
// and rows filtered out or in a folded group are not in it.

// Modifiers are the keys held with a click.
type Modifiers struct {
	Shift   bool
	Control bool
}

// setMark marks or unmarks a row without building the lines again.
func (table *Table) setMark(row int, marked bool) {
	if marked {
		table.marked[row] = true
	} else {
		delete(table.marked, row)
	}
}

// marksChanged builds the lines again when they show only marked rows.
func (table *Table) marksChanged() {
	if table.onlyMarked {
		table.rebuild()
	}
}

// Mark marks a row, or unmarks it, and makes it the anchor of a range.
func (table *Table) Mark(row int, marked bool) {
	table.setMark(row, marked)
	table.anchor = row
	table.marksChanged()
}

// MarkShown marks every row that passes the filter.
func (table *Table) MarkShown() {
	for _, index := range table.shown {
		table.setMark(index, true)
	}
	table.marksChanged()
}

// ClearMarks unmarks every row.
func (table *Table) ClearMarks() {
	table.marked = map[int]bool{}
	table.marksChanged()
}

// InvertMarks marks the rows shown that are not, and unmarks those that
// are.
func (table *Table) InvertMarks() {
	for _, index := range table.shown {
		table.setMark(index, !table.marked[index])
	}
	table.marksChanged()
}

// ShowOnlyMarked shows only the marked rows, or every row again.
func (table *Table) ShowOnlyMarked(only bool) {
	table.onlyMarked = only
	table.rebuild()
}

// OnlyMarked says whether only the marked rows show.
func (table *Table) OnlyMarked() bool { return table.onlyMarked }

// lineOf is the line a row is on, or -1 when it doesn't show.
func (table *Table) lineOf(row int) int {
	for index, current := range table.lines {
		if current.kind == rowLine && current.row == row {
			return index
		}
	}
	return -1
}

// anchorLine is the line a range starts from: the anchor's, else the
// cursor's.
func (table *Table) anchorLine() int {
	if table.anchor >= 0 {
		if at := table.lineOf(table.anchor); at >= 0 {
			return at
		}
	}
	return table.cursor
}

// markLines marks or unmarks the rows on the lines from one to another,
// both included, in either order.
func (table *Table) markLines(from int, to int, marked bool) {
	if from > to {
		from, to = to, from
	}
	for at := max(0, from); at <= to && at < len(table.lines); at++ {
		if current := table.lines[at]; current.kind == rowLine {
			table.setMark(current.row, marked)
		}
	}
}

// MarkTo marks every row from the anchor to the line given, as
// Shift+click does; the anchor stays, so another Shift+click marks from
// it again.
func (table *Table) MarkTo(at int) {
	if at < 0 || at >= len(table.lines) {
		return
	}
	table.markLines(table.anchorLine(), at, true)
	table.cursor = at
	table.marksChanged()
}

// ExtendMarks moves the cursor by lines and marks every row from the
// anchor to it, as Shift and the arrows do. With no anchor, the row the
// cursor leaves is it.
func (table *Table) ExtendMarks(by int) {
	if len(table.lines) == 0 {
		return
	}
	if table.anchor < 0 || table.lineOf(table.anchor) < 0 {
		if current, ok := table.cursorLine(); ok && current.kind == rowLine {
			table.anchor = current.row
		}
	}
	table.moveCursor(by)
	table.MarkTo(table.cursor)
}

// MarkSame marks every row shown whose picked cell has the same text as
// the cursor's row: all of one employee's rows, say.
func (table *Table) MarkSame() {
	current, ok := table.cursorLine()
	if !ok || current.kind != rowLine || table.cell < 0 {
		return
	}
	value := table.cellOf(current.row, table.cell).Text
	for _, index := range table.shown {
		if table.cellOf(index, table.cell).Text == value {
			table.setMark(index, true)
		}
	}
	table.marksChanged()
}

// MarkGroup marks every row of a group, folded or not, or unmarks them
// when all are marked already.
func (table *Table) MarkGroup(group string) {
	if table.groupColumn < 0 {
		return
	}
	var rows []int
	all := true
	for _, index := range table.shown {
		if table.cellOf(index, table.groupColumn).Text == group {
			rows = append(rows, index)
			all = all && table.marked[index]
		}
	}
	for _, index := range rows {
		table.setMark(index, !all)
	}
	table.marksChanged()
}
