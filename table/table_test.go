package table

import (
	stdimage "image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe"
	"github.com/wolfgarnet/goreview/coreframe/detail"
	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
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
func testTable(t *testing.T) (*Table, *[]detail.Link, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	table := New(widgets.Kit{Theme: &theme, Scale: 1}, &face, testColumns)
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
	var copies []string
	table.OnLink = func(link detail.Link) { links = append(links, link) }
	table.OnCopy = func(value string) { copies = append(copies, value) }
	return table, &links, &copies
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
	table.Key(ebiten.KeyEnter)
	assert.Len(t, table.lines, 4, "Enter on a group opens it")

	table.GroupBy(-1)
	assert.Len(t, table.lines, 4)
}

func TestKeys(t *testing.T) {
	table, links, copies := testTable(t)
	table.Key(ebiten.KeyArrowDown)
	assert.Equal(t, 1, table.Cursor())

	table.Key(ebiten.KeyEnter)
	assert.Len(t, table.lines, 6, "Enter on the whole row opens it")
	assert.Equal(t, detailLine, table.lines[2].kind)
	table.Key(ebiten.KeyArrowDown)
	table.Key(ebiten.KeyArrowDown)
	table.Key(ebiten.KeyEnter)
	assert.Equal(t, []detail.Link{{Kind: "team", ID: "Red"}}, *links, "a link in an open row")

	table.Key(ebiten.KeyHome)
	for range 5 {
		table.Key(ebiten.KeyArrowRight)
	}
	assert.Equal(t, 4, table.cell, "stops at the last column")
	table.Key(ebiten.KeyEnter)
	assert.Equal(t, detail.Link{Kind: "employee", ID: "e3-long"}, (*links)[1], "a cell's link, by its LinkID")

	table.Copy()
	table.Key(ebiten.KeyArrowLeft)
	table.Key(ebiten.KeyArrowLeft)
	table.Copy()
	for range 4 {
		table.Key(ebiten.KeyArrowLeft)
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

func TestCursorStaysOnItsRow(t *testing.T) {
	table, _, _ := testTable(t)
	table.Key(ebiten.KeyArrowDown) // Ada
	table.SortBy(0, true)
	assert.Equal(t, 1, table.Cursor())
	assert.Equal(t, 3, table.cursor)
	table.SetFilter("zzz")
	assert.Equal(t, -1, table.Cursor())
	table.Key(ebiten.KeyArrowDown)
	table.Key(ebiten.KeyEnter)
}

func TestMouse(t *testing.T) {
	table, links, _ := testTable(t)
	height := int(table.lineHeight())
	middle := func(column int) int {
		start, end := table.columnSpan(column)
		return int(table.gutter() + (start+end)/2)
	}
	header := stdimage.Pt(middle(0), height/2)
	table.Pointer(header, true, false)
	table.Pointer(header, false, true)
	column, _ := table.Sorting()
	assert.Equal(t, 0, column, "a click on a name sorts by it")

	second := height + height + height/2
	link := stdimage.Pt(middle(4), second)
	table.Pointer(link, true, false)
	table.Pointer(link, false, true)
	assert.Equal(t, []detail.Link{{Kind: "employee", ID: "e2-long"}}, *links)
	assert.Equal(t, 1, table.cursor)

	mark := stdimage.Pt(int(table.padding())+2, second)
	table.Pointer(mark, true, false)
	table.Pointer(mark, false, true)
	assert.Equal(t, []int{2}, table.Marked(), "a click on the gutter marks")

	elsewhere := stdimage.Pt(middle(0), height/2+height*3)
	table.Pointer(stdimage.Pt(middle(0), second), true, false)
	table.Pointer(elsewhere, false, true)
	assert.Len(t, table.lines, 4, "pressed on one row, let go on another: nothing opens")
}

func TestEscapeClearsTheFilter(t *testing.T) {
	table, _, _ := testTable(t)
	var window coreframe.Window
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

func TestFooter(t *testing.T) {
	table, _, _ := testTable(t)
	assert.Equal(t, "4 rows", table.footer())
	table.SetFilter("red")
	table.Mark(1, true)
	assert.Equal(t, "2 of 4 rows  ·  1 marked  ·  Filter: red (Escape clears)", table.footer())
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
	table.Pointer(cell, true, false)
	table.Pointer(cell, false, true)
	table.Copy()
	gutter := stdimage.Pt(int(table.gutter())-5, height+height/2)
	table.Pointer(gutter, true, false)
	table.Pointer(gutter, false, true)
	table.Copy()
	assert.Equal(t, []string{"Blue", "carl\tBlue\t7.50\t2026-01-03\te3-l"}, *copies)
	assert.Len(t, table.lines, 6, "a click on a plain cell only picks it; on the arrow, the row opens")
}

func TestAClickOnAGroupFoldsItOnce(t *testing.T) {
	table, _, _ := testTable(t)
	table.GroupBy(1)
	height := int(table.lineHeight())
	header := stdimage.Pt(40, height+height/2)
	table.Pointer(header, true, false)
	for range 10 {
		table.Pointer(header, false, false) // held
	}
	table.Pointer(header, false, true)
	for range 10 {
		table.Pointer(header, false, false)
	}
	assert.Equal(t, []string{"Ada", "Dan"}, names(table))
	assert.Len(t, table.lines, 4)
}

func TestGroupLabel(t *testing.T) {
	assert.Equal(t, "Day: 2026-01-01 · 2 rows", groupLabel("Day", line{group: "2026-01-01", count: 2}))
	assert.Equal(t, "Team: (none) · 1 row", groupLabel("Team", line{count: 1}))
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
		expected coreframe.Cursor
	}{
		{"a column's name", stdimage.Pt(middle(0), height/2), coreframe.CursorPointer},
		{"a plain cell", stdimage.Pt(middle(0), height+height/2), coreframe.CursorDefault},
		{"a link", stdimage.Pt(middle(4), height+height/2), coreframe.CursorPointer},
		{"a row's mark", stdimage.Pt(int(table.padding())+2, height+height/2), coreframe.CursorPointer},
		{"below the rows", stdimage.Pt(middle(0), height*7), coreframe.CursorDefault},
		{"outside", stdimage.Pt(900, 10), coreframe.CursorDefault},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.expected, table.CursorAt(test.point))
		})
	}
}
