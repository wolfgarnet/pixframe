package table

import (
	"fmt"
	"github.com/ebitenui/ebitenui/widget"
	stdimage "image"
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

var testColumns = []Column{
	{Name: "Name", Kind: Text},
	{Name: "Team", Kind: Text},
	{Name: "Hours", Kind: Decimal, Sum: true},
	{Name: "Started", Kind: Date},
	{Name: "Employee", Kind: ID, Link: "employee"},
}

func day(value int) time.Time { return time.Date(2026, 1, value, 0, 0, 0, 0, time.UTC) }

// testTable is a table of four people in two teams, 800 by 400, which
// records the links it opens and the values it copies.
// recorder is a clipboard that keeps what was copied.
type recorder struct{ copies []string }

func (clipboard *recorder) Write(value string) error {
	clipboard.copies = append(clipboard.copies, value)
	return nil
}

func (clipboard *recorder) Read() (string, error) { return "", nil }

// The wheel scrolls through thousands of rows past the cursor, which stays where it was; a change to
// the lines brings the cursor back into view.
func TestWheelScrollsPastTheCursor(t *testing.T) {
	table, _, _ := testTable(t)
	rows := make([]Row, 5000)
	for index := range rows {
		rows[index] = Row{Cells: []Cell{TextCell(fmt.Sprint("someone ", index)), TextCell("Red"), FloatCell(float64(index))}}
	}
	table.SetRows(rows)
	table.tick()
	for range 300 {
		table.scroll(10, 0)
		table.tick()
	}
	assert.Equal(t, 3000, table.top)
	assert.Equal(t, 0, table.cursor)

	table.scroll(100000, 0)
	table.tick()
	assert.Equal(t, len(table.lines)-table.pageRows(), table.top, "no further than the last page")

	table.SortBy(2, false)
	table.tick()
	assert.True(t, table.cursor >= table.top && table.cursor < table.top+table.pageRows(), "the cursor's row is shown again")
}

// Wrapped, the columns that don't fit the width go on to a band below:
// rows take that many lines, a click finds the column in the band it is
// in, and nothing scrolls sideways.
//   - the test table's five columns in a table too narrow for them
func TestWrappedColumns(t *testing.T) {
	table, _, _ := testTable(t)
	_, end := table.columnSpan(len(testColumns) - 1)
	width := table.gutter() + end*0.6
	table.SetLocation(stdimage.Rect(0, 0, int(width), 400))
	require.Equal(t, 1, table.bands())
	lines := table.pageRows()

	table.SetWrap(true)
	require.True(t, table.Wrapped())
	bands := table.bands()
	require.Greater(t, bands, 1)
	assert.Less(t, table.pageRows(), lines, "a row takes more lines")
	last, start, _ := table.columnPlace(len(testColumns) - 1)
	assert.Equal(t, bands-1, last)

	height := table.lineHeight()
	slot := table.slotHeight()
	point := stdimage.Pt(int(table.gutter()+start+table.padding()), int(slot+float64(last)*height+height/2))
	assert.Equal(t, len(testColumns)-1, table.columnAt(point), "the last column, in the last band")
	assert.Equal(t, 0, table.lineAt(point.Y), "on the first row")
	assert.Equal(t, 1, table.lineAt(int(2*slot+height/2)), "the next row starts a slot down")

	table.scroll(0, 500)
	assert.Zero(t, table.left, "nothing scrolls sideways")

	table.SetWrap(false)
	assert.Equal(t, 1, table.bands())
}

func testTable(t *testing.T) (*Table, *[]detail.Link, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	clipboard := &recorder{}
	table := New(widgets.Kit{Theme: &theme, Scale: 1, Clipboard: clipboard, Text: &face}, testColumns)
	row := func(name string, team string, hours float64, shown string, started int, id string) Row {
		return Row{
			Cells: []Cell{TextCell(name), TextCell(team), DecimalCell(shown, hours), DateCell(day(started)), {Text: id[:4], LinkID: id}},
			Detail: func() []detail.Field {
				return []detail.Field{{Label: "Full ID", Value: id}, {Label: "Team", Value: team, Link: &detail.Link{Kind: "team", ID: team}}}
			},
		}
	}
	table.SetRows([]Row{
		row("carl", "Blue", 7.5, "7.50", 3, "e3-long"),
		row("Ada", "Red", 10, "10.00", 1, "e1-long"),
		row("bea", "Blue", 2.25, "2.25", 2, "e2-long"),
		row("Dan", "Red", 12, "12.00", 4, "e4-long"),
	})
	table.SetLocation(stdimage.Rect(0, 0, 800, 400))
	var links []detail.Link
	table.OnLink = func(link detail.Link) { links = append(links, link) }
	return table, &links, &clipboard.copies
}

// names are the names of the rows shown, in order.
func names(table *Table) []string {
	var shown []string
	for _, current := range table.lines {
		if current.kind == rowLine {
			shown = append(shown, table.cellOf(current.row, 0).Text)
		}
	}
	return shown
}

func TestSort(t *testing.T) {
	tests := []struct {
		name       string
		column     int
		descending bool
		want       []string
	}{
		{"as given", -1, false, []string{"carl", "Ada", "bea", "Dan"}},
		{"text, ignoring case", 0, false, []string{"Ada", "bea", "carl", "Dan"}},
		{"text, down", 0, true, []string{"Dan", "carl", "bea", "Ada"}},
		{"decimals by value, not text", 2, false, []string{"bea", "carl", "Ada", "Dan"}},
		{"dates", 3, true, []string{"Dan", "carl", "bea", "Ada"}},
		{"ties keep the order given", 1, false, []string{"carl", "bea", "Ada", "Dan"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			table, _, _ := testTable(t)
			table.SortBy(test.column, test.descending)
			assert.Equal(t, test.want, names(table))
		})
	}
}

// Sorting by more than one column: the second orders what the first finds
// equal; Shift adds a column, then turns it down, then takes it out.
func TestSortByColumns(t *testing.T) {
	table, _, _ := testTable(t)
	table.SortByColumns([]Sort{{Column: 1}, {Column: 3}})
	assert.Equal(t, []string{"bea", "carl", "Ada", "Dan"}, names(table), "by team, then by the day started")
	table.SortByColumns([]Sort{{Column: 1}, {Column: 3, Descending: true}, {Column: 1}, {Column: 9}})
	assert.Equal(t, []Sort{{Column: 1}, {Column: 3, Descending: true}}, table.Sorts(), "twice and unknown left out")
	assert.Equal(t, []string{"carl", "bea", "Dan", "Ada"}, names(table))

	table.SortBy(-1, false)
	table.cell = 1
	table.Typed('s')
	table.cell = 3
	table.Typed('S')
	assert.Equal(t, []Sort{{Column: 1}, {Column: 3}}, table.Sorts(), "S adds the column")
	table.Typed('S')
	assert.Equal(t, []Sort{{Column: 1}, {Column: 3, Descending: true}}, table.Sorts(), "then turns it down")
	table.Typed('S')
	assert.Equal(t, []Sort{{Column: 1}}, table.Sorts(), "then takes it out")
	table.Typed('S')
	table.cell = 1
	table.Typed('s')
	assert.Equal(t, []Sort{{Column: 1}}, table.Sorts(), "s sorts by the column alone")
	column, descending := table.Sorting()
	assert.Equal(t, []any{1, false}, []any{column, descending})

	table.SortByColumns([]Sort{{Column: 3}, {Column: 1, Descending: true}})
	table.GroupBy(1)
	assert.Equal(t, []string{"Ada", "Dan", "bea", "carl"}, names(table),
		"groups go the way their column is sorted, wherever it is in the sort")
	table.Render(ebiten.NewImage(800, 400))
}

func TestFilter(t *testing.T) {
	tests := []struct {
		filter string
		want   []string
	}{
		{"", []string{"carl", "Ada", "bea", "Dan"}},
		{"RED", []string{"Ada", "Dan"}},
		{"a", []string{"carl", "Ada", "bea", "Dan"}},
		{"team:blue", []string{"carl", "bea"}},
		{"name:e", []string{"bea"}},
		{"name:c*l", []string{"carl"}},
		{"d*n", []string{"Dan"}},
		{"nowhere:x", nil},
	}
	for _, test := range tests {
		t.Run(test.filter, func(t *testing.T) {
			table, _, _ := testTable(t)
			table.SetFilter(test.filter)
			assert.Equal(t, test.want, names(table))
		})
	}
}

func TestSumFormat(t *testing.T) {
	columns := []Column{{Name: "Run", Kind: Text}, {Name: "Moving", Kind: Decimal, Sum: true,
		Format: func(sum float64) string { return fmt.Sprintf("%d:%02d", int(sum)/60, int(sum)%60) }}}
	table := New(widgets.Kit{Theme: &look.Dark, Scale: 1, Clipboard: &recorder{}}, columns)
	table.SetRows([]Row{
		{Cells: []Cell{TextCell("easy"), DecimalCell("30:00", 1800)}},
		{Cells: []Cell{TextCell("long"), DecimalCell("90:05", 5405)}},
	})
	assert.Equal(t, "Sum: Moving 120:05", table.sumsText(), "written by the column, not as seconds")
	table.GroupBy(0)
	assert.Equal(t, "30:00", table.sumText(1, table.lines[0].sums[1]), "and in a group's header")
}

func TestGroups(t *testing.T) {
	table, _, _ := testTable(t)
	table.SortBy(0, false)
	table.GroupBy(1)
	require.Equal(t, groupLine, table.lines[0].kind)
	assert.Equal(t, "Blue", table.lines[0].group)
	assert.Equal(t, 2, table.lines[0].count)
	assert.Equal(t, "9.75", table.sumText(2, table.lines[0].sums[2]), "as many decimals as the values")
	assert.Equal(t, []string{"bea", "carl", "Ada", "Dan"}, names(table), "sorted within each group")

	table.Fold("Blue", true)
	assert.Equal(t, []string{"Ada", "Dan"}, names(table))
	assert.Len(t, table.lines, 4, "a folded group keeps its header")
	table.Typed('+')
	assert.Len(t, table.lines, 6)
	table.Typed('-')
	assert.Len(t, table.lines, 2)

	table.cursor = 0
	table.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Len(t, table.lines, 4, "Enter on a group opens it")

	table.GroupBy(-1)
	assert.Len(t, table.lines, 4)
}

func TestKeys(t *testing.T) {
	table, links, copies := testTable(t)
	table.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	assert.Equal(t, 1, table.Cursor())

	table.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Len(t, table.lines, 6, "Enter on the whole row opens it")
	assert.Equal(t, detailLine, table.lines[2].kind)
	table.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	table.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	table.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, []detail.Link{{Kind: "team", ID: "Red"}}, *links, "a link in an open row")

	table.Key(ebiten.KeyHome, pixframe.Modifiers{})
	for range 5 {
		table.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	}
	assert.Equal(t, 4, table.cell, "stops at the last column")
	table.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{Alt: true})
	assert.Equal(t, 4, table.cell, "Alt+← is the app's")
	table.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, detail.Link{Kind: "employee", ID: "e3-long"}, (*links)[1], "a cell's link, by its LinkID")

	table.Copy()
	table.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	table.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	table.Copy()
	for range 4 {
		table.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	}
	assert.Equal(t, -1, table.cell)
	table.Copy()
	assert.Equal(t, []string{"e3-l", "7.50", "carl\tBlue\t7.50\t2026-01-03\te3-l"}, *copies)
}

func TestTypedKeys(t *testing.T) {
	table, _, _ := testTable(t)
	table.Typed(' ')
	table.Typed(' ')
	assert.Equal(t, []int{0, 1}, table.Marked(), "space marks and moves on")
	table.ClearMarks()
	table.SetFilter("blue")
	table.MarkShown()
	table.SetFilter("")
	assert.Equal(t, []int{0, 2}, table.Marked())

	table.cell = 2
	table.Typed('s')
	column, descending := table.Sorting()
	assert.Equal(t, []any{2, false}, []any{column, descending})
	table.Typed('S')
	column, descending = table.Sorting()
	assert.Equal(t, []any{2, true}, []any{column, descending})
	table.Typed('s')
	column, _ = table.Sorting()
	assert.Equal(t, -1, column, "the third time back to the order given")

	table.cell = 1
	table.Typed('g')
	assert.Equal(t, 1, table.Grouping())
	table.Typed('g')
	assert.Equal(t, -1, table.Grouping())

	table.Typed('/')
	assert.True(t, table.Filtering())
}

// A character the table has no use for goes to the app's OnTyped.
func TestOnTyped(t *testing.T) {
	table, _, _ := testTable(t)
	table.Typed('p')
	var typed []rune
	table.OnTyped = func(character rune) { typed = append(typed, character) }
	for _, character := range "pS fP" {
		table.Typed(character)
	}
	assert.Equal(t, []rune{'p', 'P'}, typed, "S sorts, space marks, f has no form: only p and P are the app's")
}

func TestCursorStaysOnItsRow(t *testing.T) {
	table, _, _ := testTable(t)
	table.Key(ebiten.KeyArrowDown, pixframe.Modifiers{}) // Ada
	table.SortBy(0, true)
	assert.Equal(t, 1, table.Cursor())
	assert.Equal(t, 3, table.cursor)
	table.SetFilter("zzz")
	assert.Equal(t, -1, table.Cursor())
	table.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	table.Key(ebiten.KeyEnter, pixframe.Modifiers{})
}

func TestMouse(t *testing.T) {
	table, links, _ := testTable(t)
	height := int(table.lineHeight())
	middle := func(column int) int {
		start, end := table.columnSpan(column)
		return int(table.gutter() + (start+end)/2)
	}
	header := stdimage.Pt(middle(0), height/2)
	table.Pointer(header, true, false, pixframe.Modifiers{})
	table.Pointer(header, false, true, pixframe.Modifiers{})
	column, _ := table.Sorting()
	assert.Equal(t, 0, column, "a click on a name sorts by it")

	second := height + height + height/2
	link := stdimage.Pt(middle(4), second)
	table.Pointer(link, true, false, pixframe.Modifiers{})
	table.Pointer(link, false, true, pixframe.Modifiers{})
	assert.Equal(t, []detail.Link{{Kind: "employee", ID: "e2-long"}}, *links)
	assert.Equal(t, 1, table.cursor)

	mark := stdimage.Pt(int(table.padding())+2, second)
	table.Pointer(mark, true, false, pixframe.Modifiers{})
	table.Pointer(mark, false, true, pixframe.Modifiers{})
	assert.Equal(t, []int{2}, table.Marked(), "a click on the gutter marks")

	elsewhere := stdimage.Pt(middle(0), height/2+height*3)
	table.Pointer(stdimage.Pt(middle(0), second), true, false, pixframe.Modifiers{})
	table.Pointer(elsewhere, false, true, pixframe.Modifiers{})
	assert.Len(t, table.lines, 4, "pressed on one row, let go on another: nothing opens")
}

func TestEscapeClearsTheFilter(t *testing.T) {
	table, _, _ := testTable(t)
	var window pixframe.Window
	table.Register(&window)
	assert.False(t, window.TakesKeys())
	table.StartFilter()
	assert.True(t, window.TakesKeys(), "typing the filter takes the keys")
	table.SetFilter("red")
	assert.True(t, window.Escape())
	assert.Empty(t, table.Filter())
	assert.False(t, table.Filtering())
	assert.Len(t, table.Shown(), 4)
}

// With the filter clear, Escape clears the marks and shows every row; then
// it is left for the window. A table off screen leaves it alone.
func TestEscapeClearsTheMarks(t *testing.T) {
	table, _, _ := testTable(t)
	var window pixframe.Window
	table.Register(&window)
	table.Mark(0, true)
	table.ShowOnlyMarked(true)
	table.SetFilter("ada")
	assert.True(t, window.Escape())
	assert.Len(t, table.Marked(), 1, "the filter goes first")
	assert.True(t, window.Escape())
	assert.Empty(t, table.Marked())
	assert.False(t, table.OnlyMarked())
	assert.False(t, window.Escape(), "nothing left to clear")

	table.Mark(0, true)
	table.SetLocation(stdimage.Rectangle{})
	assert.False(t, window.Escape(), "off screen")
	assert.Len(t, table.Marked(), 1)
}

func TestFooter(t *testing.T) {
	table, _, _ := testTable(t)
	assert.Equal(t, "4 rows  ·  Sum: Hours 31.75", table.footer())
	table.SetFilter("red")
	assert.Equal(t, "2 of 4 rows  ·  Filter: red (Escape clears)  ·  Sum: Hours 22.00", table.footer(), "the rows shown")
	table.Mark(1, true)
	assert.Equal(t, "2 of 4 rows  ·  1 marked  ·  Filter: red (Escape clears)  ·  Sum of marked: Hours 10.00", table.footer())
	table.SetFilter("nobody")
	assert.Equal(t, "0 of 4 rows  ·  1 marked  ·  Filter: nobody (Escape clears)", table.footer(), "nothing to add up")
}

func TestCut(t *testing.T) {
	assert.Equal(t, "short", cut("short", 5))
	assert.Equal(t, "shor…", cut("shorter", 5))
	assert.Equal(t, "æøå…", cut("æøåæøå", 4))
}

func TestThousandsOfRows(t *testing.T) {
	table, _, _ := testTable(t)
	rows := make([]Row, 20000)
	for index := range rows {
		rows[index] = Row{Cells: []Cell{TextCell("someone"), TextCell([]string{"Red", "Blue", "Green"}[index%3]), FloatCell(float64(index))}}
	}
	table.SetRows(rows)
	started := time.Now()
	table.SortBy(2, true)
	table.GroupBy(1)
	table.SetFilter("green")
	assert.Less(t, time.Since(started), time.Second)
	assert.Len(t, table.Shown(), 6666)
	assert.Equal(t, "Green", table.lines[0].group)
}

func TestTheGutterPicksTheWholeRow(t *testing.T) {
	table, _, copies := testTable(t)
	height := int(table.lineHeight())
	start, _ := table.columnSpan(1)
	cell := stdimage.Pt(int(table.gutter()+start)+5, height+height/2)
	table.Pointer(cell, true, false, pixframe.Modifiers{})
	table.Pointer(cell, false, true, pixframe.Modifiers{})
	table.Copy()
	gutter := stdimage.Pt(int(table.gutter())-5, height+height/2)
	table.Pointer(gutter, true, false, pixframe.Modifiers{})
	table.Pointer(gutter, false, true, pixframe.Modifiers{})
	table.Copy()
	assert.Equal(t, []string{"Blue", "carl\tBlue\t7.50\t2026-01-03\te3-l"}, *copies)
	assert.Len(t, table.lines, 6, "a click on a plain cell only picks it; on the arrow, the row opens")
}

func TestAClickOnAGroupFoldsItOnce(t *testing.T) {
	table, _, _ := testTable(t)
	table.GroupBy(1)
	height := int(table.lineHeight())
	header := stdimage.Pt(40, height+height/2)
	table.Pointer(header, true, false, pixframe.Modifiers{})
	for range 10 {
		table.Pointer(header, false, false, pixframe.Modifiers{}) // held
	}
	table.Pointer(header, false, true, pixframe.Modifiers{})
	for range 10 {
		table.Pointer(header, false, false, pixframe.Modifiers{})
	}
	assert.Equal(t, []string{"Ada", "Dan"}, names(table))
	assert.Len(t, table.lines, 4)
}

func TestGroupLabel(t *testing.T) {
	table, _, _ := testTable(t)
	table.GroupBy(1)
	assert.Equal(t, "Team: Blue · 2 rows", table.groupLabel(table.lines[0]))
	assert.Equal(t, "Team: (none) · 1 row", table.groupLabel(line{count: 1}))

	table.GroupLabel = func(group string, rows []int) string {
		var names []string
		for _, row := range rows {
			names = append(names, table.cellOf(row, 0).Text)
		}
		if group == "Red" {
			return ""
		}
		return group + ": " + strings.Join(names, ", ")
	}
	assert.Equal(t, "Blue: carl, bea", table.groupLabel(table.lines[0]), "the group's rows, in the order shown")
	assert.Equal(t, "Team: Red · 2 rows", table.groupLabel(table.lines[3]), "an empty text keeps the default")

	table.Fold("Red", true)
	assert.True(t, table.Folded("Red"))
	assert.False(t, table.Folded("Blue"))
}

func TestCursor(t *testing.T) {
	table, _, _ := testTable(t)
	height := int(table.lineHeight())
	middle := func(column int) int {
		start, end := table.columnSpan(column)
		return int(table.gutter() + (start+end)/2)
	}
	tests := []struct {
		name     string
		point    stdimage.Point
		expected pixframe.Cursor
	}{
		{"a column's name", stdimage.Pt(middle(0), height/2), pixframe.CursorPointer},
		{"a plain cell", stdimage.Pt(middle(0), height+height/2), pixframe.CursorDefault},
		{"a link", stdimage.Pt(middle(4), height+height/2), pixframe.CursorPointer},
		{"a row's mark", stdimage.Pt(int(table.padding())+2, height+height/2), pixframe.CursorPointer},
		{"below the rows", stdimage.Pt(middle(0), height*7), pixframe.CursorDefault},
		{"outside", stdimage.Pt(900, 10), pixframe.CursorDefault},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, table.CursorAt(test.point))
		})
	}
}

// rowPoint is a point on a line, in a column or, with -1, on the mark.
func rowPoint(table *Table, at int, column int) stdimage.Point {
	height := table.lineHeight()
	y := int(height*float64(at+1) + height/2)
	if column < 0 {
		return stdimage.Pt(int(table.padding())+2, y)
	}
	start, end := table.columnSpan(column)
	return stdimage.Pt(int(table.gutter()+(start+end)/2), y)
}

func click(table *Table, point stdimage.Point, modifiers pixframe.Modifiers) {
	table.Pointer(point, true, false, modifiers)
	table.Pointer(point, false, true, modifiers)
}

func TestShiftClickMarksARange(t *testing.T) {
	table, _, _ := testTable(t)
	click(table, rowPoint(table, 1, 0), pixframe.Modifiers{})
	click(table, rowPoint(table, 3, 0), pixframe.Modifiers{Shift: true})
	assert.Equal(t, []int{1, 2, 3}, table.Marked(), "from the row clicked to the one Shift+clicked")
	click(table, rowPoint(table, 0, 0), pixframe.Modifiers{Shift: true})
	assert.Equal(t, []int{0, 1, 2, 3}, table.Marked(), "the anchor stays")
	assert.Equal(t, 0, table.cursor)
	assert.Len(t, table.lines, 4, "nothing opens")
}

func TestARangePassesHeadersAndHiddenRows(t *testing.T) {
	table, _, _ := testTable(t)
	table.GroupBy(1) // Blue: carl, bea; Red: Ada, Dan
	table.Fold("Red", true)
	table.Fold("Red", false)
	table.Mark(0, true)
	table.SetFilter("a") // all four
	table.MarkTo(len(table.lines) - 1)
	assert.Equal(t, []int{0, 2, 1, 3}, table.Marked(), "every row, no header")

	table.ClearMarks()
	table.Fold("Blue", true)
	table.anchor = -1
	table.cursor = 0
	table.MarkTo(len(table.lines) - 1)
	assert.Equal(t, []int{1, 3}, table.Marked(), "a folded group's rows are not in a range")
}

func TestShiftArrowsMark(t *testing.T) {
	table, _, _ := testTable(t)
	table.ExtendMarks(1)
	table.ExtendMarks(1)
	assert.Equal(t, []int{0, 1, 2}, table.Marked())
	assert.Equal(t, 2, table.cursor)
	table.ExtendMarks(-table.pageRows())
	assert.Equal(t, 0, table.cursor)
}

func TestControlClickMarksAnywhere(t *testing.T) {
	table, links, _ := testTable(t)
	click(table, rowPoint(table, 2, 4), pixframe.Modifiers{Control: true})
	assert.Equal(t, []int{2}, table.Marked())
	assert.Empty(t, *links, "on a link, Ctrl+click marks rather than opens")
	click(table, rowPoint(table, 2, 0), pixframe.Modifiers{Control: true})
	assert.Empty(t, table.Marked())

	table.GroupBy(1)
	click(table, rowPoint(table, 0, 0), pixframe.Modifiers{Control: true})
	assert.Equal(t, []int{0, 2}, table.Marked(), "on a group, its rows")
	assert.Len(t, table.lines, 6, "and the group stays open")
}

func TestDragDownTheGutter(t *testing.T) {
	table, _, _ := testTable(t)
	table.Pointer(rowPoint(table, 0, -1), true, false, pixframe.Modifiers{})
	table.Pointer(rowPoint(table, 2, -1), false, false, pixframe.Modifiers{}) // past 1 in one go
	table.Pointer(rowPoint(table, 2, -1), false, true, pixframe.Modifiers{})
	assert.Equal(t, []int{0, 1, 2}, table.Marked())

	table.Pointer(rowPoint(table, 1, -1), true, false, pixframe.Modifiers{})
	table.Pointer(rowPoint(table, 3, 2), false, false, pixframe.Modifiers{}) // off the gutter
	table.Pointer(stdimage.Pt(900, 900), false, true, pixframe.Modifiers{})
	assert.Equal(t, []int{0}, table.Marked(), "starting on a marked row unmarks those passed, off the gutter too")
	table.Pointer(rowPoint(table, 2, -1), true, false, pixframe.Modifiers{})
	table.Pointer(rowPoint(table, 2, -1), false, true, pixframe.Modifiers{})
	table.Pointer(rowPoint(table, 3, -1), false, false, pixframe.Modifiers{})
	assert.Equal(t, []int{0, 2}, table.Marked(), "let go: the drag is over")
}

func TestMarkSameGroupInvertAndOnlyMarked(t *testing.T) {
	table, _, _ := testTable(t)
	table.cell = 1 // Team
	table.MarkSame()
	assert.Equal(t, []int{0, 2}, table.Marked(), "every Blue")
	table.cell = -1
	table.MarkSame()
	assert.Equal(t, []int{0, 2}, table.Marked(), "no cell picked: nothing")

	table.InvertMarks()
	assert.Equal(t, []int{1, 3}, table.Marked())

	table.ShowOnlyMarked(true)
	assert.Equal(t, []string{"Ada", "Dan"}, names(table))
	assert.Contains(t, table.footer(), "only marked shown")
	table.Typed(' ') // unmarks Ada, who goes
	assert.Equal(t, []string{"Dan"}, names(table))
	table.Typed('m')
	assert.Len(t, table.Shown(), 4)

	table.ClearMarks()
	table.GroupBy(1)
	table.cursor = 0
	table.Typed(' ')
	assert.Equal(t, []int{0, 2}, table.Marked(), "space on a group marks it")
	table.cursor = 0
	table.Typed(' ')
	assert.Empty(t, table.Marked(), "and again unmarks it")
	table.cursor = 0
	table.Typed('i')
	assert.Len(t, table.Marked(), 4)
}

func TestNewRowsEndOnlyMarked(t *testing.T) {
	table, _, _ := testTable(t)
	table.Mark(0, true)
	table.ShowOnlyMarked(true)
	table.SetRows(table.Rows())
	assert.False(t, table.OnlyMarked())
	assert.Len(t, table.Shown(), 4)
}

func TestControlDrag(t *testing.T) {
	table, _, _ := testTable(t)
	control := pixframe.Modifiers{Control: true}
	table.Pointer(rowPoint(table, 0, 2), true, false, control)
	table.Pointer(rowPoint(table, 2, 3), false, false, control)
	table.Pointer(rowPoint(table, 2, 3), false, true, control)
	assert.Equal(t, []int{0, 1, 2}, table.Marked(), "Ctrl held and dragged over cells marks the rows")
	assert.Equal(t, 0, table.cursor)
	table.Pointer(rowPoint(table, 1, 0), true, false, control)
	table.Pointer(rowPoint(table, 0, 0), false, true, pixframe.Modifiers{})
	assert.Equal(t, []int{2}, table.Marked(), "from a marked row, unmarks; Ctrl may be let go on the way")
}

func TestShortcutsThroughKey(t *testing.T) {
	table, _, copies := testTable(t)
	var window pixframe.Window
	table.Register(&window)
	table.Key(ebiten.KeyArrowDown, pixframe.Modifiers{Shift: true})
	assert.Equal(t, []int{0, 1}, table.Marked(), "Shift and an arrow marks")
	table.Key(ebiten.KeyA, pixframe.Modifiers{Control: true})
	assert.Len(t, table.Marked(), 4, "Ctrl+A marks every row shown")
	table.Key(ebiten.KeyC, pixframe.Modifiers{Control: true})
	assert.Equal(t, []string{"Ada\tRed\t10.00\t2026-01-01\te1-l"}, *copies, "Ctrl+C copies the row")
	assert.Equal(t, "Copied “Ada\tRed\t10.00\t2026-01-01\te1-l”", window.Notices.Notice(), "and says so")
}

func TestCopiesTheOutText(t *testing.T) {
	table, _, copies := testTable(t)
	table.SetRows([]Row{{
		Cells: []Cell{{Text: "Ada Lovelace", Out: "A** L*******"}, TextCell("Red"), DecimalCell("1.00", 1), DateCell(day(1)), TextCell("e1")},
		Detail: func() []detail.Field {
			return []detail.Field{{Label: "CPR", Value: "0101011234", Out: "010101****"}}
		},
	}})
	assert.Equal(t, "Ada Lovelace", table.cellOf(0, 0).Text, "the screen shows the value")
	table.Copy()
	table.cell = 0
	table.Copy()
	table.cell = -1
	table.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	table.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	table.Copy()
	assert.Equal(t, []string{"A** L*******\tRed\t1.00\t2026-01-01\te1", "A** L*******", "010101****"}, *copies)
}

// A Copy column shows a copy icon in the cell under the mouse; a click on
// it copies the cell, as Ctrl+C does, rather than opening its link. Other
// columns show none.
func TestCopyIcon(t *testing.T) {
	table, links, copies := testTable(t)
	columns := append([]Column{}, testColumns...)
	columns[4].Copy = true
	table.columns = columns
	height := int(table.lineHeight())
	second := height + height + height/2
	_, end := table.columnSpan(4)
	onIcon := stdimage.Pt(int(table.gutter()+end-table.padding())-2, second)

	table.Pointer(stdimage.Pt(int(table.gutter())+5, second), false, false, pixframe.Modifiers{})
	_, _, box := table.copyIcon()
	assert.True(t, box.Empty(), "no icon in a column without Copy")

	table.Pointer(onIcon, false, false, pixframe.Modifiers{})
	at, column, box := table.copyIcon()
	require.False(t, box.Empty())
	assert.Equal(t, 1, at)
	assert.Equal(t, 4, column)
	assert.Equal(t, pixframe.CursorPointer, table.CursorAt(onIcon))
	table.Covered = func(point stdimage.Point) bool { return point == onIcon }
	assert.Equal(t, pixframe.CursorDefault, table.CursorAt(onIcon), "covered, the icon is out of reach")
	table.Covered = nil

	table.Pointer(onIcon, true, false, pixframe.Modifiers{})
	table.Pointer(onIcon, false, true, pixframe.Modifiers{})
	assert.Equal(t, []string{"e1-l"}, *copies, "the cell's text, as Ctrl+C copies it")
	assert.Empty(t, *links, "the icon copies; it does not open the link")
	assert.Equal(t, 4, table.cell)

	screen := ebiten.NewImage(800, 400)
	table.Render(screen) // draws the icon without failing
}

// Every other row of a group is shaded, starting afresh in each group, and
// an open row's fields take its shade.
func TestStripes(t *testing.T) {
	table, _, _ := testTable(t)
	table.SortBy(0, false)
	stripes := func() []bool {
		var shaded []bool
		for _, current := range table.lines {
			shaded = append(shaded, current.stripe)
		}
		return shaded
	}
	assert.Equal(t, []bool{false, true, false, true}, stripes())

	table.GroupBy(1)
	assert.Equal(t, []bool{false, false, true, false, false, true}, stripes(), "each group starts unshaded")

	table.GroupBy(-1)
	table.Expand(table.lines[1].row, true)
	assert.Equal(t, []bool{false, true, true, true, false, true}, stripes(), "the fields of the second row are shaded as it is")
}

// The mouse's line and column are what is under it, none on the names or
// off the table.
func TestHovered(t *testing.T) {
	table, _, _ := testTable(t)
	table.Pointer(rowPoint(table, 2, 1), false, false, pixframe.Modifiers{})
	at, column := table.hovered()
	assert.Equal(t, []int{2, 1}, []int{at, column})

	table.Pointer(rowPoint(table, 1, -1), false, false, pixframe.Modifiers{})
	at, column = table.hovered()
	assert.Equal(t, []int{1, -1}, []int{at, column}, "the gutter")

	table.Pointer(stdimage.Pt(10, 2), false, false, pixframe.Modifiers{})
	at, _ = table.hovered()
	assert.Equal(t, -1, at, "the names")

	table.Pointer(stdimage.Pt(900, 50), false, false, pixframe.Modifiers{})
	at, _ = table.hovered()
	assert.Equal(t, -1, at, "off the table")
}

func TestTint(t *testing.T) {
	black, white := color.NRGBA{0, 0, 0, 0xff}, color.NRGBA{0xff, 0xff, 0xff, 0xff}
	assert.Equal(t, color.Color(color.NRGBA{0x80, 0x80, 0x80, 0xff}), tint(white, black, 0.5))
	assert.Equal(t, color.Color(black), tint(white, black, 0))
}

// An open row's long value wraps to the table's width, a line each, the label on the first; it wraps
// again when the width changes, a line break starts a new line, the cursor on any of its lines lights
// them all and Ctrl+C copies the value whole, and ↑ and ↓ step over it as one line.
func TestOpenRowWrapsLongValues(t *testing.T) {
	table, _, copies := testTable(t)
	long := strings.Repeat("word ", 60) + "end"
	table.SetRows([]Row{{Cells: []Cell{TextCell("someone")}, Detail: func() []detail.Field {
		return []detail.Field{{Label: "Note", Value: long}, {Label: "Lines", Value: "one\ntwo"}}
	}}})
	table.Expand(0, true)
	pieces := func(label string) []string {
		var shown []string
		for _, current := range table.lines {
			if current.kind == detailLine && current.field.Label == label {
				shown = append(shown, current.text)
			}
		}
		return shown
	}
	wide := pieces("Note")
	require.Greater(t, len(wide), 1, "a long value takes more than a line")
	assert.Equal(t, long, strings.Join(wide, " "), "nothing lost between the lines")
	for _, piece := range wide {
		assert.LessOrEqual(t, len(piece), table.wrappedAt-minimumLabelColumns)
	}
	assert.Equal(t, []string{"one", "two"}, pieces("Lines"))
	var firsts int
	for _, current := range table.lines {
		if current.first {
			firsts++
		}
	}
	assert.Equal(t, 2, firsts, "the label once a field")

	table.cursor = 2
	table.Copy()
	assert.Equal(t, long, (*copies)[len(*copies)-1], "any line copies the whole value")
	for at := range table.lines {
		lit := table.lines[at].kind == detailLine && table.lines[at].field.Label == "Note"
		assert.Equal(t, lit, table.sameLine(at, table.cursor), "the cursor lights every line of its field, and only those: line %d", at)
	}

	table.cursor = 0
	table.moveCursor(1)
	assert.Equal(t, "Note", table.lines[table.cursor].field.Label)
	table.moveCursor(1)
	assert.Equal(t, "Lines", table.lines[table.cursor].field.Label, "one step over a wrapped field")
	assert.True(t, table.lines[table.cursor].first)
	table.moveCursor(-1)
	assert.Equal(t, "Note", table.lines[table.cursor].field.Label)
	assert.True(t, table.lines[table.cursor].first, "and one step back, to its first line")
	table.moveCursor(5)
	assert.Equal(t, "Lines", table.lines[table.cursor].field.Label, "the last field is as far as it goes")
	assert.True(t, table.lines[table.cursor].first)

	table.SetLocation(stdimage.Rect(0, 0, 500, 400))
	table.tick()
	assert.Greater(t, len(pieces("Note")), len(wide), "narrower, it wraps again")
}

// An open row's labels take as many characters as its longest label and
// a gap, at least 24, so a long label doesn't run into its value; past a
// third of the table's width the label is cut instead.
func TestOpenRowLabelsFitTheLongest(t *testing.T) {
	table, _, _ := testTable(t)
	long := "TimeRegistrationSalaryType_v1"
	table.SetRows([]Row{
		{Cells: []Cell{TextCell("short")}, Detail: func() []detail.Field { return []detail.Field{{Label: "Note", Value: "x"}} }},
		{Cells: []Cell{TextCell("long")}, Detail: func() []detail.Field { return []detail.Field{{Label: "Note", Value: "x"}, {Label: long, Value: "y"}} }},
	})
	table.Expand(0, true)
	table.Expand(1, true)
	labels := map[string]int{}
	for _, current := range table.lines {
		if current.kind == detailLine {
			labels[table.cellOf(current.row, 0).Text] = current.labels
		}
	}
	assert.Equal(t, minimumLabelColumns, labels["short"], "short labels keep the usual place")
	assert.Equal(t, len(long)+labelGap, labels["long"], "the longest label and a gap, on every field of its row")

	table.SetLocation(stdimage.Rect(0, 0, 300, 400))
	table.tick()
	for _, current := range table.lines {
		if current.kind == detailLine {
			assert.Equal(t, minimumLabelColumns, current.labels, "narrow, the labels keep no more than their usual place")
		}
	}
}

// A column's edge in the names drags it wider or narrower by characters,
// sorts nothing, and the width outlasts new rows until set back.
func TestDragAColumnsEdge(t *testing.T) {
	table, _, _ := testTable(t)
	before, manual := table.ColumnWidth(0)
	require.False(t, manual)
	_, end := table.columnSpan(0)
	edge := stdimage.Pt(int(table.gutter()+end), int(table.lineHeight()/2))
	require.Equal(t, 0, table.edgeAt(edge))
	assert.Equal(t, pixframe.CursorResize, table.CursorAt(edge))
	assert.Equal(t, -1, table.edgeAt(stdimage.Pt(edge.X, edge.Y+int(table.slotHeight()))), "only in the names")

	step := int(table.character())
	table.Pointer(edge, true, false, pixframe.Modifiers{})
	table.Pointer(stdimage.Pt(edge.X+5*step, edge.Y+100), false, false, pixframe.Modifiers{})
	assert.Equal(t, pixframe.CursorResize, table.CursorAt(stdimage.Pt(edge.X+5*step, edge.Y+100)), "while dragged, off the edge")
	table.Pointer(stdimage.Pt(edge.X+5*step, edge.Y+100), false, true, pixframe.Modifiers{})
	width, manual := table.ColumnWidth(0)
	assert.Equal(t, before+5, width)
	assert.True(t, manual)
	column, _ := table.Sorting()
	assert.Equal(t, -1, column, "a drag sorts nothing")

	_, end = table.columnSpan(0)
	edge = stdimage.Pt(int(table.gutter()+end), edge.Y)
	table.Pointer(edge, true, false, pixframe.Modifiers{})
	table.Pointer(stdimage.Pt(edge.X-100*step, edge.Y), false, true, pixframe.Modifiers{})
	width, _ = table.ColumnWidth(0)
	assert.Equal(t, minWidth, width, "no narrower than a few characters")

	table.SetRows(table.Rows())
	width, _ = table.ColumnWidth(0)
	assert.Equal(t, minWidth, width, "kept through new rows")
	table.SetColumnWidth(0, 0)
	width, manual = table.ColumnWidth(0)
	assert.Equal(t, before, width)
	assert.False(t, manual)
}

// Narrowing columns brings a table scrolled sideways back into range.
func TestResizeKeepsTheScrollInRange(t *testing.T) {
	table, _, _ := testTable(t)
	table.SetLocation(stdimage.Rect(0, 0, 300, 400))
	table.scroll(0, 10000)
	require.Positive(t, table.left)
	for column := range testColumns {
		table.SetColumnWidth(column, minWidth)
	}
	assert.Zero(t, table.left)
}

// With OnColumns, a click on the icon at the names' right end calls it and doesn't sort; without, there is
// no icon and the same click sorts by the column under it.
func TestColumnsIcon(t *testing.T) {
	table, _, _ := testTable(t)
	table.SetLocation(stdimage.Rect(0, 0, 300, 400))
	opened := 0
	table.OnColumns = func() { opened++ }
	icon := table.columnsIcon()
	require.False(t, icon.Empty())
	point := icon.Min.Add(stdimage.Pt(icon.Dx()/2, icon.Dy()/2))
	assert.Equal(t, pixframe.CursorPointer, table.CursorAt(point))
	table.Pointer(point, true, false, pixframe.Modifiers{})
	table.Pointer(point, false, true, pixframe.Modifiers{})
	assert.Equal(t, 1, opened)
	assert.Empty(t, table.Sorts())

	table.OnColumns = nil
	assert.True(t, table.columnsIcon().Empty())
	table.Pointer(point, true, false, pixframe.Modifiers{})
	table.Pointer(point, false, true, pixframe.Modifiers{})
	assert.Equal(t, 1, opened)
	assert.NotEmpty(t, table.Sorts())
}

// TestWhatIsDrawnFollowsTheScale: a part reads the scale as it draws, so
// a scaling changed reaches a table made before it.
func TestWhatIsDrawnFollowsTheScale(t *testing.T) {
	theme := look.Dark
	scaling := widgets.NewScaling(1, nil)
	table := New(widgets.Kit{Theme: &theme, Scale: 1, Scaling: scaling}, testColumns)
	assert.Equal(t, 8.0, table.padding())
	scaling.Set(2)
	assert.Equal(t, 16.0, table.padding())
	assert.Equal(t, 2, table.barSize()/max(1, New(widgets.Kit{Theme: &theme, Scale: 1}, testColumns).barSize()), "bars too")
}

// A column's name and an open field's label show their tips once the
// mouse has rested on them; a value, a name without a tip and the edge
// between names show none.
func TestTips(t *testing.T) {
	table, _, _ := testTable(t)
	columns := append([]Column{}, testColumns...)
	columns[0].Tip = "Who it is"
	table.columns = columns
	table.SetRows([]Row{{Cells: []Cell{TextCell("someone")}, Detail: func() []detail.Field {
		return []detail.Field{{Label: "Full ID", Value: "e1", Tip: "The whole ID"}, {Label: "Team", Value: "Red"}}
	}}})
	table.Expand(0, true)
	height := int(table.lineHeight())
	left := int(table.gutter() + table.padding())

	_, onName := table.tipAt(stdimage.Pt(left, height/2))
	assert.Equal(t, "Who it is", onName)
	_, start := table.columnSpan(1)
	_, onOther := table.tipAt(stdimage.Pt(int(table.gutter()+start)+5, height/2))
	assert.Empty(t, onOther, "a column without a tip")

	fieldLine := 2*height + height/2 // the names, the row, then the first field
	on, onLabel := table.tipAt(stdimage.Pt(left+2, fieldLine))
	assert.Equal(t, "The whole ID", onLabel)
	valueX := left + int(float64(table.lines[1].labels)*table.character()) + 2
	_, onValue := table.tipAt(stdimage.Pt(valueX, fieldLine))
	assert.Empty(t, onValue, "the value is not the label")
	_, onTeam := table.tipAt(stdimage.Pt(left+2, fieldLine+height))
	assert.Empty(t, onTeam, "a field without a tip")

	// The wait, and starting it again on something else.
	began := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var tip widgets.Tip
	tip.Hover(on, onLabel, stdimage.Pt(left+2, fieldLine), began)
	assert.Empty(t, tip.Shown(began.Add(widgets.TooltipDelay/2)))
	tip.Hover(on, onLabel, stdimage.Pt(left+3, fieldLine), began.Add(widgets.TooltipDelay/2))
	assert.Equal(t, "The whole ID", tip.Shown(began.Add(widgets.TooltipDelay)), "moving on the same label keeps the wait")
	tip.Hover("column 0", onName, stdimage.Pt(left, height/2), began.Add(widgets.TooltipDelay))
	assert.Empty(t, tip.Shown(began.Add(widgets.TooltipDelay*3/2)), "a new thing waits again")
	tip.Hover("", "", stdimage.Point{}, began.Add(2*widgets.TooltipDelay))
	assert.Empty(t, tip.Shown(began.Add(5*widgets.TooltipDelay)))

	// Drawn without a fuss, through the deferred queue.
	table.now = func() time.Time { return began.Add(time.Hour) }
	table.tip.Hover("column 0", onName, stdimage.Pt(left, height/2), began)
	screen := ebiten.NewImage(800, 400)
	table.Render(screen)
	widget.RenderDeferred(screen)
}

// A table swapped out of the layout while its filter is typed stops
// typing it, keeping the filter: else it would hold the window's keys
// from a page not shown.
func TestHiddenTableLeavesTheKeys(t *testing.T) {
	table, _, _ := testTable(t)
	var window pixframe.Window
	table.Register(&window)
	table.StartFilter()
	table.SetFilter("red")
	require.True(t, window.TakesKeys())
	table.SetLocation(stdimage.Rectangle{})
	assert.False(t, window.TakesKeys())
	assert.Equal(t, "red", table.Filter(), "the filter kept")
	assert.Len(t, table.Shown(), 2)
}

// A cell's tags are drawn in front of its text and widen its column, but
// the cell sorts, filters, links and copies by its text alone; an open
// row's field tags are on its first line only.
func TestTags(t *testing.T) {
	table, _, _ := testTable(t)
	rows := table.Rows()
	rows[2].Cells[0].Tags = []string{"suspect", "resent"}
	rows[2].Detail = func() []detail.Field {
		return []detail.Field{{Label: "Full ID", Value: "e2-long", Tags: []string{"suspect"}}}
	}
	table.SetRows(rows)
	assert.Equal(t, len([]rune("[suspect, resent] bea")), table.widths[0], "the tags widen the column")
	table.SortBy(0, false)
	assert.Equal(t, []string{"Ada", "bea", "carl", "Dan"}, names(table), "sorted by the text")
	assert.Equal(t, "bea", table.Rows()[2].Cells[0].OutText(), "copied without the tags")

	table.SetFilter("suspect")
	assert.Empty(t, names(table), "the tags aren't filtered on")
	table.SetFilter("")

	table.Expand(2, true)
	var first line
	for _, current := range table.lines {
		if current.kind == detailLine && current.row == 2 && current.first {
			first = current
		}
	}
	assert.Equal(t, "[suspect] e2-long", first.text)
	table.Render(ebiten.NewImage(800, 400))
}

// A warned cell is drawn in the warning colour, over a link's colour too;
// the theme's Problem stands in when it has no warning colour.
func TestWarn(t *testing.T) {
	table, _, _ := testTable(t)
	theme := table.kit.Theme
	assert.Equal(t, theme.Warning, table.cellColour(Cell{Text: "yes", Warn: true}, false))
	assert.Equal(t, theme.Warning, table.cellColour(Cell{Text: "yes", Warn: true}, true), "over a link's colour")
	assert.Equal(t, theme.Link, table.cellColour(Cell{Text: "yes"}, true))
	assert.Equal(t, theme.Text, table.cellColour(Cell{Text: "no"}, false))

	bare := look.Dark
	bare.Warning = nil
	assert.Equal(t, bare.Problem, bare.WarningColour())

	rows := table.Rows()
	rows[1].Cells[0].Warn = true
	table.SetRows(rows)
	table.Render(ebiten.NewImage(800, 400))
}
