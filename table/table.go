// Package table shows rows of typed values: sorted by any column, filtered
// by text, grouped with totals, rows expanded to show more, rows marked,
// and values that link to more. It draws only the lines on show, so a
// result of thousands of rows costs no more than a screenful.
//
// The framework never sees the app's types: the app turns its data into
// columns of a kind and rows of cells, each with its text and, for numbers
// and times, a value to sort and add by.
package table

import (
	"cmp"
	"fmt"
	stdimage "image"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Kind is what a column holds. It decides how the column sorts and lines
// up: numbers to the right, the rest to the left.
type Kind int

const (
	Text Kind = iota
	Date
	Time
	Integer
	Decimal
	Float
	ID
)

// numeric says whether a kind is a number.
func (kind Kind) numeric() bool {
	return kind == Integer || kind == Decimal || kind == Float
}

// Column is a column's name and kind. Link, when set, makes its cells links
// to things of that kind, such as "employee". Sum adds its numbers up in
// each group's header.
type Column struct {
	Name string `json:"name"`
	Kind Kind   `json:"kind,omitzero"`
	Link string `json:"link,omitempty"`
	Sum  bool   `json:"sum,omitempty"`
	// Copy shows a copy icon in the cell under the mouse, and a click on
	// it copies the cell, as Ctrl+C does.
	Copy bool `json:"copy,omitempty"`
	// Format writes the column's sums, for numbers its cells write in a
	// way of their own: seconds as 1:02:03. Nil writes them with as many
	// decimals as the cells have. A func, it doesn't cross to an undocked
	// window, whose sums are written plainly.
	Format func(sum float64) string `json:"-"`
	// Tip, when set, says what the column is, as a tooltip while the
	// mouse rests on its name.
	Tip string `json:"tip,omitempty"`
}

// Cell is a value as shown, and what it sorts and adds by: Number for the
// numbers, Time for dates and times. A link's ID is Text, unless LinkID
// says otherwise. Out, when set, is what is copied and exported instead of
// Text, so a value can be read in full on screen and leave masked.
type Cell struct {
	Text   string
	Number float64
	Time   time.Time
	LinkID string
	Out    string
	// Tags, when set, are drawn in front of Text as "[resent, frozen]", the
	// names in the theme's tag colour. They are only drawn: the cell sorts,
	// groups, filters, copies and exports by its text alone.
	Tags []string
	// Warn draws the text in the theme's warning colour, link or not, to pick
	// out a value that wants a look. It changes nothing else.
	Warn bool
}

// shown is the cell as drawn: its tags, if any, then its text.
func (cell Cell) shown() string {
	return widgets.TagsPrefix(cell.Tags) + cell.Text
}

// OutText is the text the cell is copied and exported as.
func (cell Cell) OutText() string {
	if cell.Out != "" {
		return cell.Out
	}
	return cell.Text
}

// TextCell is a text or an ID.
func TextCell(value string) Cell { return Cell{Text: value} }

// IntegerCell is a whole number.
func IntegerCell(value int64) Cell {
	return Cell{Text: strconv.FormatInt(value, 10), Number: float64(value)}
}

// DecimalCell is a decimal as the app writes it, and its value to sort and
// add by: the app's own number type need not reach the framework.
func DecimalCell(shown string, value float64) Cell { return Cell{Text: shown, Number: value} }

// FloatCell is a float, written with as few digits as say it exactly.
func FloatCell(value float64) Cell {
	return Cell{Text: strconv.FormatFloat(value, 'f', -1, 64), Number: value}
}

// DateCell is a day, written as 2026-12-10.
func DateCell(value time.Time) Cell { return Cell{Text: value.Format(time.DateOnly), Time: value} }

// TimeCell is a moment, written as 2026-12-10 14:05:00.
func TimeCell(value time.Time) Cell { return Cell{Text: value.Format(time.DateTime), Time: value} }

// Row is a row's cells, one per column. Detail, when set, gives what the
// row shows when expanded; it is asked when the row opens.
type Row struct {
	Cells  []Cell
	Detail func() []detail.Field
}

// Table is the widget. Make it with New, give it rows with SetRows, and
// register it on the window.
type Table struct {
	// OnLink opens a link: a cell's, or one in an expanded row.
	OnLink func(link detail.Link)
	// OnFilterForm opens a form of filters by column, when set, as f does.
	OnFilterForm func()
	// OnTyped is given each character typed that the table has no use
	// for, so a key of the app's own works while the table has the keys.
	OnTyped func(character rune)
	// OnContext is told of a right press on a row, its place in Rows,
	// once the cursor is on it, with where the mouse is: to open a
	// context menu there. The Menu key and Shift+F10 tell it of the
	// cursor's row, the point below its start. A group's header has
	// none. Unset, a right press does nothing.
	OnContext func(row int, point stdimage.Point)
	// OnColumns, when set, puts an icon at the right end of the names,
	// and a click on it calls this: to pick the columns shown, as the
	// columns package does. The table's own columns are the app's.
	OnColumns func()
	// GroupLabel, when set, says what a group is in its header, after the
	// open or closed sign: given the group's text and its rows, as indexes
	// into the rows SetRows gave, in the order shown. Unset, or for an
	// empty text, the header is "Column: text · n rows".
	GroupLabel func(group string, rows []int) string
	// Covered says whether a point is under something lying over the
	// table that isn't the window's (Window.AddCover): the mouse there is
	// that thing's, unless a drag started on the table.
	Covered func(point stdimage.Point) bool
	// window gives the table its keys only when nothing else takes them,
	// and its notices say what was copied.
	window *pixframe.Window

	// tip is the tooltip of the column name or open field's label under
	// the mouse; now is the time, for its wait, nil for the clock's.
	tip widgets.Tip
	now func() time.Time

	widget  *widget.Widget
	kit     widgets.Kit
	face    *text.Face
	columns []Column
	rows    []Row

	// sorts are the columns sorted by, the first first; none for the
	// rows' own order.
	sorts []Sort
	// filter is the text rows must contain; filtering says it is being
	// typed.
	filter    string
	filtering bool
	// columnFilters filter by one column each, by its place in columns;
	// rowFilter is the app's own.
	columnFilters map[int]ColumnFilter
	rowFilter     RowFilter
	// groupColumn is the column grouped by, -1 for none; folded are the
	// groups closed, by their text.
	groupColumn int
	folded      map[string]bool
	// expanded are the rows open, with what they show; marked the rows
	// marked. Both by the row's place in rows.
	expanded map[int][]detail.Field
	marked   map[int]bool
	// anchor is the row a range of marks starts from, -1 for none;
	// onlyMarked shows only the marked rows.
	anchor     int
	onlyMarked bool

	// lines are what is on show, built again when anything above changes;
	// shown are the rows that pass the filter, in order.
	lines []line
	// nextStripe is whether the next row added to lines is shaded.
	nextStripe bool
	shown      []int
	// cursor is the line picked, cell the column picked in it (-1 for the
	// whole row); top the first line on show, left the columns scrolled
	// past, in pixels.
	cursor int
	cell   int
	top    int
	left   float64
	// revealCursor says the cursor moved without the keys or the mouse,
	// as when the lines are built again, so the next tick scrolls it
	// into view.
	revealCursor bool

	// widths are the columns' widths in characters, from their texts;
	// decimals the most decimals a column's values have, for its sums.
	widths   []int
	decimals []int
	// resized are the widths in characters the columns were dragged to,
	// by column; they outlast new rows, as the user chose them.
	resized map[int]int
	// wrappedAt is the characters an open row's label and value were wrapped to, so
	// they wrap again when the table's width changes.
	wrappedAt int
	// wrap lays the columns out in bands, one under the other, when they
	// don't fit the width, so a row takes as many lines as there are bands.
	wrap    bool
	pointer pointerState
	// downBar is the bar at the right, which scrolls the lines, and
	// acrossBar the one under the rows, which scrolls the columns;
	// downShown and acrossShown say they show.
	downBar     *widgets.Bar
	acrossBar   *widgets.Bar
	downShown   bool
	acrossShown bool
	options     text.DrawOptions
}

// lineKind is what a line of the table is.
type lineKind int

const (
	rowLine lineKind = iota
	groupLine
	detailLine
)

// line is a line on show: a row, a group's header, or a field of an
// expanded row.
type line struct {
	kind lineKind
	row  int
	// group is a group's text, its rows, their count, and their sums by
	// column.
	group string
	rows  []int
	count int
	sums  map[int]float64
	// field is an expanded row's field, and text the piece of its value on
	// this line: a long value wraps to the table's width, a line each,
	// the label on the first.
	field detail.Field
	text  string
	first bool
	// fieldIndex is the field's place in its row's fields, so the lines of
	// one field light up together.
	fieldIndex int
	// labels are the characters the row's labels take before its values.
	labels int
	// stripe says a row, and its open fields, are shaded: every other row
	// of a group is.
	stripe bool
}

// New makes a table of columns, with no rows.
func New(kit widgets.Kit, columns []Column) *Table {
	// Columns are sized and cut by counting characters: monospaced.
	face := kit.MonoFace()
	table := &Table{
		widget:        widget.NewWidget(),
		kit:           kit,
		face:          face,
		columns:       columns,
		groupColumn:   -1,
		folded:        map[string]bool{},
		columnFilters: map[int]ColumnFilter{},
		expanded:      map[int][]detail.Field{},
		marked:        map[int]bool{},
		resized:       map[int]int{},
		cell:          -1,
		anchor:        -1,
		pointer:       pointerState{pressedLine: -1, pressedColumn: -1, resizing: -1},
	}
	table.rebuild()
	return table
}

// SetRows puts new rows in the table: the sort, filters and grouping stay,
// the marks and open rows go.
func (table *Table) SetRows(rows []Row) {
	table.rows = rows
	table.expanded = map[int][]detail.Field{}
	table.marked = map[int]bool{}
	table.anchor, table.onlyMarked = -1, false
	table.widths, table.decimals = nil, nil
	for index, column := range table.columns {
		width := len([]rune(column.Name)) + 2 // room for the sort arrow
		decimals := 0
		for _, row := range rows {
			if index >= len(row.Cells) {
				continue
			}
			value := row.Cells[index].Text
			width = max(width, len([]rune(row.Cells[index].shown())))
			if dot := strings.LastIndexAny(value, ".,"); dot >= 0 && column.Kind == Decimal {
				decimals = max(decimals, len(value)-dot-1)
			}
		}
		table.widths = append(table.widths, min(width, maxWidth))
		table.decimals = append(table.decimals, decimals)
	}
	table.cursor, table.top = 0, 0
	table.rebuild()
}

// SetWrap turns wrapping the columns on or off. Wrapped, the columns that
// don't fit the width go on to a band below, every row and the names take
// that many lines, and nothing scrolls sideways.
func (table *Table) SetWrap(wrap bool) {
	table.wrap = wrap
	table.left = 0
	table.revealCursor = true
	table.fitBars()
}

// Wrapped says whether the columns wrap.
func (table *Table) Wrapped() bool { return table.wrap }

// maxWidth is the most characters a column is given; longer texts are cut,
// and show whole when the row is copied or expanded.
const maxWidth = 48

// minWidth is the fewest characters a column can be dragged to.
const minWidth = 3

// SetColumnWidth gives a column a width in characters, as dragging its
// edge does, or with 0 the width its texts ask for again. An app that
// keeps widths between runs reads them with ColumnWidth.
func (table *Table) SetColumnWidth(column int, characters int) {
	if column < 0 || column >= len(table.columns) {
		return
	}
	if characters <= 0 {
		delete(table.resized, column)
	} else {
		table.resized[column] = max(minWidth, characters)
	}
	table.fitBars()
}

// ColumnWidth is a column's width in characters, and whether it was set
// by hand rather than from its texts.
func (table *Table) ColumnWidth(column int) (int, bool) {
	if characters, ok := table.resized[column]; ok {
		return characters, true
	}
	if column < len(table.widths) {
		return table.widths[column], false
	}
	return len([]rune(table.columns[column].Name)) + 2, false
}

// Columns are the table's columns.
func (table *Table) Columns() []Column { return table.columns }

// Rows are the table's rows, in the order given.
func (table *Table) Rows() []Row { return table.rows }

// Shown are the places in Rows of the rows that pass the filters, in the
// order shown, folded groups included.
func (table *Table) Shown() []int { return table.shown }

// Marked are the places in Rows of the rows marked, in the order shown.
func (table *Table) Marked() []int {
	var marked []int
	for _, index := range table.shown {
		if table.marked[index] {
			marked = append(marked, index)
		}
	}
	return marked
}

// Sort is a column sorted by, and which way.
type Sort struct {
	Column     int  `json:"column"`
	Descending bool `json:"descending,omitempty"`
}

// SortBy sorts by a column alone, or with -1 puts the rows' own order
// back.
func (table *Table) SortBy(column int, descending bool) {
	if column < 0 {
		table.SortByColumns(nil)
		return
	}
	table.SortByColumns([]Sort{{Column: column, Descending: descending}})
}

// SortByColumns sorts by columns in turn: rows the first finds equal go
// by the second, and so on; rows equal by all keep their own order.
// Columns that aren't the table's, or come twice, are left out.
func (table *Table) SortByColumns(sorts []Sort) {
	table.sorts = nil
	for _, sort := range sorts {
		known := sort.Column >= 0 && sort.Column < len(table.columns)
		twice := slices.ContainsFunc(table.sorts, func(kept Sort) bool { return kept.Column == sort.Column })
		if known && !twice {
			table.sorts = append(table.sorts, sort)
		}
	}
	table.rebuild()
}

// Sorting is the first column sorted by, -1 for none, and whether
// descending.
func (table *Table) Sorting() (int, bool) {
	if len(table.sorts) == 0 {
		return -1, false
	}
	return table.sorts[0].Column, table.sorts[0].Descending
}

// Sorts are the columns sorted by, the first first.
func (table *Table) Sorts() []Sort { return slices.Clone(table.sorts) }

// sortOf is a column's place among the sorts, -1 for none.
func (table *Table) sortOf(column int) int {
	return slices.IndexFunc(table.sorts, func(sort Sort) bool { return sort.Column == column })
}

// SetFilter keeps the rows that contain text, ignoring case, where * in it
// matches any text (see Contains). "name:text" looks in the column of that
// name only, its spaces left out.
func (table *Table) SetFilter(filter string) {
	table.filter = filter
	table.rebuild()
}

// Filter is the filter in use.
func (table *Table) Filter() string { return table.filter }

// GroupBy groups the rows by a column's text, or with -1 ungroups them.
func (table *Table) GroupBy(column int) {
	table.groupColumn = column
	table.folded = map[string]bool{}
	table.rebuild()
}

// Grouping is the column grouped by, -1 for none.
func (table *Table) Grouping() int { return table.groupColumn }

// Expand opens a row to show its detail, or closes it.
func (table *Table) Expand(row int, open bool) {
	switch {
	case open && table.rows[row].Detail != nil:
		table.expanded[row] = table.rows[row].Detail()
	case !open:
		delete(table.expanded, row)
	}
	table.rebuild()
}

// Fold closes a group, or opens it.
func (table *Table) Fold(group string, closed bool) {
	if closed {
		table.folded[group] = true
	} else {
		delete(table.folded, group)
	}
	table.rebuild()
}

// Folded says whether a group is closed.
func (table *Table) Folded(group string) bool { return table.folded[group] }

// filterParts is the filter's column, -1 for any, and its text in lower
// case.
func (table *Table) filterParts() (int, string) {
	filter := strings.ToLower(strings.TrimSpace(table.filter))
	if name, rest, ok := strings.Cut(filter, ":"); ok {
		for index, column := range table.columns {
			if strings.ReplaceAll(strings.ToLower(column.Name), " ", "") == strings.TrimSpace(name) {
				return index, strings.TrimSpace(rest)
			}
		}
	}
	return -1, filter
}

// passes says whether a row passes the filter.
func (table *Table) passes(row Row, column int, filter string) bool {
	if filter == "" {
		return true
	}
	for index, cell := range row.Cells {
		if (column < 0 || column == index) && Contains(cell.Text, filter) {
			return true
		}
	}
	return false
}

// compare orders two rows by a column's kind.
func (table *Table) compare(left int, right int, column int) int {
	a, b := table.cellOf(left, column), table.cellOf(right, column)
	switch table.columns[column].Kind {
	case Integer, Decimal, Float:
		return cmp.Compare(a.Number, b.Number)
	case Date, Time:
		return a.Time.Compare(b.Time)
	case Text:
		return cmp.Compare(strings.ToLower(a.Text), strings.ToLower(b.Text))
	}
	return cmp.Compare(a.Text, b.Text)
}

// cellOf is a row's cell in a column, empty when the row is short.
func (table *Table) cellOf(row int, column int) Cell {
	cells := table.rows[row].Cells
	if column < len(cells) {
		return cells[column]
	}
	return Cell{}
}

// rebuild works out the rows shown and the lines on show, keeping the
// cursor on the same row where it can.
func (table *Table) rebuild() {
	keep := -1
	if table.cursor >= 0 && table.cursor < len(table.lines) {
		keep = table.lines[table.cursor].row
	}

	column, filter := table.filterParts()
	table.shown = table.shown[:0]
	for index, row := range table.rows {
		if table.passes(row, column, filter) && table.passesColumns(index) && (!table.onlyMarked || table.marked[index]) &&
			(table.rowFilter.Keep == nil || table.rowFilter.Keep(index)) {
			table.shown = append(table.shown, index)
		}
	}
	order := func(left int, right int) int {
		// Groups go first, the way their column is sorted, if it is.
		if table.groupColumn >= 0 {
			byGroup := table.compare(left, right, table.groupColumn)
			if at := table.sortOf(table.groupColumn); at >= 0 && table.sorts[at].Descending {
				byGroup = -byGroup
			}
			if byGroup != 0 {
				return byGroup
			}
		}
		for _, sort := range table.sorts {
			bySort := table.compare(left, right, sort.Column)
			if sort.Descending {
				bySort = -bySort
			}
			if bySort != 0 {
				return bySort
			}
		}
		return cmp.Compare(left, right)
	}
	slices.SortFunc(table.shown, order)

	table.lines = table.lines[:0]
	table.nextStripe = false
	table.wrappedAt = table.textColumns()
	for at := 0; at < len(table.shown); {
		if table.groupColumn < 0 {
			table.addRow(table.shown[at])
			at++
			continue
		}
		group := table.cellOf(table.shown[at], table.groupColumn).Text
		end := at
		sums := map[int]float64{}
		for end < len(table.shown) && table.cellOf(table.shown[end], table.groupColumn).Text == group {
			for index, column := range table.columns {
				if column.Sum && column.Kind.numeric() {
					sums[index] += table.cellOf(table.shown[end], index).Number
				}
			}
			end++
		}
		table.lines = append(table.lines, line{kind: groupLine, row: -1, group: group, rows: table.shown[at:end], count: end - at, sums: sums})
		table.nextStripe = false
		if !table.folded[group] {
			for _, index := range table.shown[at:end] {
				table.addRow(index)
			}
		}
		at = end
	}

	table.cursor = table.fieldStart(min(table.cursor, max(0, len(table.lines)-1)))
	table.revealCursor = true
	if keep >= 0 {
		for index, current := range table.lines {
			if current.kind == rowLine && current.row == keep {
				table.cursor = index
				break
			}
		}
	}
	table.fitBars()
}

// addRow adds a row's line, and its detail's when it is open.
func (table *Table) addRow(index int) {
	stripe := table.nextStripe
	table.nextStripe = !stripe
	table.lines = append(table.lines, line{kind: rowLine, row: index, stripe: stripe})
	fields := table.expanded[index]
	labels := table.labelColumns(fields)
	for fieldIndex, field := range fields {
		for at, piece := range table.fieldLines(field.Shown(), labels) {
			table.lines = append(table.lines, line{kind: detailLine, row: index, field: field, text: piece, first: at == 0, fieldIndex: fieldIndex, labels: labels, stripe: stripe})
		}
	}
}

// sumText writes a group's sum in a column with as many decimals as the
// column's values have, so a sum of money reads as money, not as float
// noise.
func (table *Table) sumText(column int, sum float64) string {
	if format := table.columns[column].Format; format != nil {
		return format(sum)
	}
	switch table.columns[column].Kind {
	case Integer:
		return strconv.FormatInt(int64(math.Round(sum)), 10)
	case Decimal:
		decimals := 0
		if column < len(table.decimals) {
			decimals = table.decimals[column]
		}
		return fmt.Sprintf("%.*f", decimals, sum)
	}
	return strconv.FormatFloat(sum, 'g', 10, 64)
}

// RowText is a row as text, its cells between tabs, for copying.
func (table *Table) RowText(row int) string {
	var cells []string
	for index := range table.columns {
		cells = append(cells, table.cellOf(row, index).OutText())
	}
	return strings.Join(cells, "\t")
}

// link is a cell's link, or nil when its column links nowhere.
func (table *Table) link(row int, column int) *detail.Link {
	if column < 0 || column >= len(table.columns) || table.columns[column].Link == "" {
		return nil
	}
	cell := table.cellOf(row, column)
	id := cell.Text
	if cell.LinkID != "" {
		id = cell.LinkID
	}
	if id == "" {
		return nil
	}
	return &detail.Link{Kind: table.columns[column].Link, ID: id}
}
