// Package tree shows rows of typed values that hold rows of their own:
// folded and opened, sorted among their siblings, filtered by text, a row
// marked with a sign and a colour of the app's. Its columns and cells are
// the table's. It draws only the lines on show, and asks for a row's
// children when it is first opened, so a tree too big to make at once
// costs what is opened of it.
package tree

import (
	"cmp"
	stdimage "image"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Row is a row's cells, one per column, and the rows under it. Lazy says
// it has rows under it not made yet: the tree asks Tree.Children for them
// when it is first opened. Key names it among its siblings, for State;
// left empty, its first cell's text does. Sign is a short mark before it,
// as "+" for added, in Colour; Colour is its text's too, nil for the
// theme's. Struck draws a line through it, as for what was deleted. Note
// is dim text after its last cell. Value is the app's, never looked at.
// Folder says it is a folder even with nothing in it, for FoldersFirst.
type Row struct {
	Cells    []table.Cell
	Children []*Row
	Lazy     bool
	Folder   bool
	Key      string
	Sign     string
	Colour   color.Color
	Struck   bool
	Note     string
	Value    any

	parent *Row
	depth  int
	open   bool
}

// Parent is the row this one is under, nil for a root.
func (row *Row) Parent() *Row { return row.parent }

// Depth is how deep the row is: 0 for a root.
func (row *Row) Depth() int { return row.depth }

// Opens says whether the row has rows under it, made or not.
func (row *Row) Opens() bool { return len(row.Children) > 0 || row.Lazy }

// key is the row's name among its siblings.
func (row *Row) key() string {
	if row.Key != "" || len(row.Cells) == 0 {
		return row.Key
	}
	return row.Cells[0].Text
}

// cell is the row's cell in a column, empty when the row is short.
func (row *Row) cell(column int) table.Cell {
	if column >= 0 && column < len(row.Cells) {
		return row.Cells[column]
	}
	return table.Cell{}
}

// Tree is the widget. Make it with New, give it rows with SetRows, and
// register it on the window.
type Tree struct {
	// Children makes a Lazy row's children, the first time it opens.
	Children func(row *Row) []*Row
	// OnActivate acts on a row, as Enter or a double click; unset, they
	// open and fold it.
	OnActivate func(row *Row)
	// OnCursor is told when the cursor moves to another row, nil when
	// there is none.
	OnCursor func(row *Row)
	// Keys says whether the tree takes the keys now, for an owner with
	// more than one tree on show, where only one should. Nil, the
	// default, is always.
	Keys func() bool
	// OnPress is told of a press of a mouse button in the tree, so an
	// owner can give it the keys.
	OnPress func()
	// OnContext is told of a right press on a row, once the cursor is on
	// it, with where the mouse is: to open a context menu there. The Menu
	// key and Shift+F10 tell it of the cursor's row, the point below its
	// start. Unset, a right press does nothing.
	OnContext func(row *Row, point stdimage.Point)
	// FoldersFirst puts rows that open before those that don't, among
	// their siblings, however they are sorted.
	FoldersFirst bool
	// PressOpens has a press anywhere on a Folder open or fold it, not only
	// one on its arrow.
	PressOpens bool
	// Covered says whether a point is under something lying over the
	// tree that isn't the window's (Window.AddCover).
	Covered func(point stdimage.Point) bool

	window  *pixframe.Window
	widget  *widget.Widget
	kit     widgets.Kit
	face    *text.Face
	columns []table.Column
	roots   []*Row

	// sortColumn is the column siblings sort by, -1 for their own order.
	sortColumn int
	descending bool
	// filter is the text rows must contain; filtering says it is being
	// typed.
	filter    string
	filtering bool

	// lines are the rows on show, in order; cursor the line picked, top
	// the first line on show, left the columns scrolled past in pixels.
	lines  []*Row
	cursor int
	top    int
	left   float64
	// told is the row OnCursor was last told of.
	told *Row
	// revealCursor says the cursor moved by itself, so the next tick
	// scrolls it into view.
	revealCursor bool
	// widths are the columns' widths in characters, from their texts;
	// resized those dragged to, by column.
	widths  []int
	resized map[int]int
	// jump is the start of a name typed to jump to, and when its last
	// letter came.
	jump   string
	jumped time.Time
	now    func() time.Time

	pointer     pointerState
	downBar     *widgets.Bar
	acrossBar   *widgets.Bar
	downShown   bool
	acrossShown bool
	options     text.DrawOptions
}

// New makes a tree of columns, with no rows. The first column holds the
// rows' names, indented by depth.
func New(kit widgets.Kit, columns []table.Column) *Tree {
	tree := &Tree{
		widget:     widget.NewWidget(),
		kit:        kit,
		face:       kit.MonoFace(),
		columns:    columns,
		sortColumn: -1,
		resized:    map[int]int{},
		pointer:    pointerState{pressedLine: -1, pressedColumn: -1, resizing: -1, lastLine: -1},
	}
	tree.rebuild()
	return tree
}

// SetRows puts new rows in the tree, all folded but those the rows say
// are open (see Open): the sort and filter stay.
func (tree *Tree) SetRows(roots []*Row) {
	tree.roots = roots
	tree.widths = nil
	tree.link(roots, nil)
	tree.cursor, tree.top, tree.told = 0, 0, nil
	tree.rebuild()
}

// SetColumns gives the tree other columns, as when a source brings back
// another set. The sort and the widths stay for a column of the same
// name; the rows go: give them after.
func (tree *Tree) SetColumns(columns []table.Column) {
	place := func(from int) int {
		if from < 0 || from >= len(tree.columns) {
			return -1
		}
		return slices.IndexFunc(columns, func(other table.Column) bool { return other.Name == tree.columns[from].Name })
	}
	resized := map[int]int{}
	for from, width := range tree.resized {
		if to := place(from); to >= 0 {
			resized[to] = width
		}
	}
	tree.sortColumn = place(tree.sortColumn)
	if tree.sortColumn < 0 {
		tree.descending = false
	}
	tree.resized = resized
	tree.columns = columns
	tree.SetRows(nil)
}

// Refresh takes in rows the app changed in place: rows added, taken
// away or changed under rows already given.
func (tree *Tree) Refresh() {
	tree.link(tree.roots, nil)
	tree.rebuild()
}

// link sets the rows' parents and depths, and widens the columns to
// their texts.
func (tree *Tree) link(rows []*Row, parent *Row) {
	for _, row := range rows {
		row.parent = parent
		row.depth = 0
		if parent != nil {
			row.depth = parent.depth + 1
		}
		tree.measure(row)
		tree.link(row.Children, row)
	}
}

// maxWidth is the most characters a column is given; the names' column
// may have more, for their indents.
const (
	maxWidth     = 48
	maxNameWidth = 72
	minWidth     = 3
	// indent is the characters a level indents its names by.
	indent = 2
)

// measure widens the columns to a row's texts.
func (tree *Tree) measure(row *Row) {
	if tree.widths == nil {
		for _, column := range tree.columns {
			tree.widths = append(tree.widths, len([]rune(column.Name))+2)
		}
	}
	for index := range tree.columns {
		width := len([]rune(row.cell(index).Text))
		most := maxWidth
		if index == 0 {
			// The name, after its indent and its arrow.
			width += row.depth*indent + 2
			most = maxNameWidth
		}
		tree.widths[index] = max(tree.widths[index], min(width, most))
	}
}

// Columns are the tree's columns.
func (tree *Tree) Columns() []table.Column { return tree.columns }

// Rows are the rows at the tree's root, in the order given.
func (tree *Tree) Rows() []*Row { return tree.roots }

// Shown are the rows on show, in order: those open, or with a filter
// those that match and the rows they are under.
func (tree *Tree) Shown() []*Row { return slices.Clone(tree.lines) }

// Open opens a row to show the rows under it, making them first when it
// is Lazy, or folds it. The rows it is under are opened too, so it
// shows.
func (tree *Tree) Open(row *Row, open bool) {
	if open {
		tree.load(row)
		for above := row.parent; above != nil; above = above.parent {
			above.open = true
		}
	}
	row.open = open && row.Opens()
	tree.rebuild()
}

// Opened says whether a row is open.
func (tree *Tree) Opened(row *Row) bool { return row.open }

// OpenAll opens a row and every row under it, making those not made;
// nil opens the whole tree.
func (tree *Tree) OpenAll(row *Row) {
	var openAll func(rows []*Row)
	openAll = func(rows []*Row) {
		for _, each := range rows {
			tree.load(each)
			each.open = each.Opens()
			openAll(each.Children)
		}
	}
	if row == nil {
		openAll(tree.roots)
	} else {
		openAll([]*Row{row})
	}
	tree.rebuild()
}

// FoldAll folds every row, so only the roots show.
func (tree *Tree) FoldAll() {
	var fold func(rows []*Row)
	fold = func(rows []*Row) {
		for _, each := range rows {
			each.open = false
			fold(each.Children)
		}
	}
	fold(tree.roots)
	tree.rebuild()
}

// load makes a Lazy row's children, once.
func (tree *Tree) load(row *Row) {
	if !row.Lazy {
		return
	}
	row.Lazy = false
	if tree.Children != nil {
		row.Children = tree.Children(row)
	}
	tree.link(row.Children, row)
}

// SortBy sorts each row's children by a column, or with -1 puts their
// own order back.
func (tree *Tree) SortBy(column int, descending bool) {
	if column < 0 || column >= len(tree.columns) {
		column, descending = -1, false
	}
	tree.sortColumn, tree.descending = column, descending
	tree.rebuild()
}

// Sorting is the column sorted by, -1 for none, and whether descending.
func (tree *Tree) Sorting() (int, bool) { return tree.sortColumn, tree.descending }

// SetFilter shows only the rows whose cells contain text, ignoring case,
// where * matches any text, and the rows they are under, open. Only rows
// made are looked in: a Lazy row's children are not made for a filter.
func (tree *Tree) SetFilter(filter string) {
	tree.filter = filter
	tree.rebuild()
}

// Filter is the filter in use.
func (tree *Tree) Filter() string { return tree.filter }

// matches says whether a row passes the filter.
func (tree *Tree) matches(row *Row, filter string) bool {
	for _, cell := range row.Cells {
		if table.Contains(cell.Text, filter) {
			return true
		}
	}
	return false
}

// compare orders two siblings: those that open first, when asked, then
// by the column sorted by, as its kind sorts.
func (tree *Tree) compare(left *Row, right *Row) int {
	if leftFolder, rightFolder := left.Opens() || left.Folder, right.Opens() || right.Folder; tree.FoldersFirst && leftFolder != rightFolder {
		if leftFolder {
			return -1
		}
		return 1
	}
	if tree.sortColumn < 0 {
		return 0
	}
	a, b := left.cell(tree.sortColumn), right.cell(tree.sortColumn)
	var order int
	switch tree.columns[tree.sortColumn].Kind {
	case table.Integer, table.Decimal, table.Float:
		order = cmp.Compare(a.Number, b.Number)
	case table.Date, table.Time:
		order = a.Time.Compare(b.Time)
	case table.Text:
		order = cmp.Compare(strings.ToLower(a.Text), strings.ToLower(b.Text))
	default:
		order = cmp.Compare(a.Text, b.Text)
	}
	if tree.descending {
		order = -order
	}
	return order
}

// rebuild works out the lines on show, keeping the cursor on its row, or
// on the nearest row above it that shows.
func (tree *Tree) rebuild() {
	var keep *Row
	if tree.cursor >= 0 && tree.cursor < len(tree.lines) {
		keep = tree.lines[tree.cursor]
	}
	filter := strings.ToLower(strings.TrimSpace(tree.filter))
	// kept are the rows a filter keeps: those that match, and those
	// over them.
	var kept map[*Row]bool
	if filter != "" {
		kept = map[*Row]bool{}
		var find func(rows []*Row) bool
		find = func(rows []*Row) bool {
			found := false
			for _, row := range rows {
				if find(row.Children) || tree.matches(row, filter) {
					kept[row] = true
					found = true
				}
			}
			return found
		}
		find(tree.roots)
	}
	tree.lines = tree.lines[:0]
	var add func(rows []*Row)
	add = func(rows []*Row) {
		if tree.sortColumn >= 0 || tree.FoldersFirst {
			rows = slices.Clone(rows)
			slices.SortStableFunc(rows, tree.compare)
		}
		for _, row := range rows {
			if kept != nil && !kept[row] {
				continue
			}
			tree.lines = append(tree.lines, row)
			if row.open || kept != nil {
				add(row.Children)
			}
		}
	}
	add(tree.roots)

	tree.cursor = min(tree.cursor, max(0, len(tree.lines)-1))
	for row := keep; row != nil; row = row.parent {
		if at := slices.Index(tree.lines, row); at >= 0 {
			tree.cursor = at
			break
		}
	}
	tree.revealCursor = true
	tree.fitBars()
}

// Cursor is the row the cursor is on, nil when none shows.
func (tree *Tree) Cursor() *Row {
	if tree.cursor < 0 || tree.cursor >= len(tree.lines) {
		return nil
	}
	return tree.lines[tree.cursor]
}

// SetCursor puts the cursor on a row, opening the rows it is under so it
// shows.
func (tree *Tree) SetCursor(row *Row) {
	if row == nil {
		return
	}
	if row.parent != nil {
		tree.Open(row.parent, true)
	}
	if at := slices.Index(tree.lines, row); at >= 0 {
		tree.cursor = at
		tree.revealCursor = true
	}
}

// Settle has the row the cursor is on now be no news to OnCursor: for an app
// that put it there itself.
func (tree *Tree) Settle() { tree.told = tree.Cursor() }

// Path is a row's keys from its root down to it.
func (tree *Tree) Path(row *Row) []string {
	var path []string
	for ; row != nil; row = row.parent {
		path = append(path, row.key())
	}
	slices.Reverse(path)
	return path
}

// Find is the row at a path of keys, making Lazy rows' children on the
// way; nil when there is none.
func (tree *Tree) Find(path []string) *Row {
	rows := tree.roots
	var found *Row
	for at, key := range path {
		found = nil
		for _, row := range rows {
			if row.key() == key {
				found = row
				break
			}
		}
		if found == nil {
			return nil
		}
		if at < len(path)-1 {
			tree.load(found)
			rows = found.Children
		}
	}
	return found
}

// RowText is a row as text, its cells between tabs, for copying.
func (tree *Tree) RowText(row *Row) string {
	var cells []string
	for index := range tree.columns {
		cells = append(cells, row.cell(index).OutText())
	}
	return strings.Join(cells, "\t")
}

// tellCursor tells OnCursor when the cursor is on another row.
func (tree *Tree) tellCursor() {
	row := tree.Cursor()
	if row == tree.told {
		return
	}
	tree.told = row
	if tree.OnCursor != nil {
		tree.OnCursor(row)
	}
}
