package tree

import (
	"encoding/json"
	stdimage "image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/widgets"
)

var testColumns = []table.Column{
	{Name: "Name", Kind: table.Text},
	{Name: "Size", Kind: table.Integer},
}

func file(name string, size int64) *Row {
	return &Row{Cells: []table.Cell{table.TextCell(name), table.IntegerCell(size)}}
}

func folder(name string, children ...*Row) *Row {
	var size int64
	for _, child := range children {
		size += int64(child.cell(1).Number)
	}
	row := file(name, size)
	row.Children = children
	return row
}

// testTree is a small file system, 600 by 400:
//
//	etc/ hosts 10, motd 5
//	usr/ bin/ tool 300; lib/ (lazy: a.so 70, b.so 20)
//	README 40
func testTree(t *testing.T) *Tree {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	tree := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face}, testColumns)
	lib := file("lib", 90)
	lib.Lazy = true
	tree.Children = func(row *Row) []*Row {
		if row.cell(0).Text == "lib" {
			return []*Row{file("b.so", 20), file("a.so", 70)}
		}
		return nil
	}
	tree.SetRows([]*Row{
		folder("etc", file("motd", 5), file("hosts", 10)),
		folder("usr", folder("bin", file("tool", 300)), lib),
		file("README", 40),
	})
	tree.SetLocation(stdimage.Rect(0, 0, 600, 400))
	return tree
}

// names are the names of the rows shown, indented by depth.
func names(tree *Tree) []string {
	var shown []string
	for _, row := range tree.Shown() {
		indent := ""
		for range row.Depth() {
			indent += "  "
		}
		shown = append(shown, indent+row.cell(0).Text)
	}
	return shown
}

func TestFoldingAndOpening(t *testing.T) {
	tree := testTree(t)
	assert.Equal(t, []string{"etc", "usr", "README"}, names(tree))
	tree.Open(tree.Rows()[0], true)
	assert.Equal(t, []string{"etc", "  motd", "  hosts", "usr", "README"}, names(tree))
	assert.True(t, tree.Opened(tree.Rows()[0]))
	tree.Open(tree.Rows()[0], false)
	assert.Equal(t, []string{"etc", "usr", "README"}, names(tree))

	tree.OpenAll(nil)
	assert.Equal(t, []string{"etc", "  motd", "  hosts", "usr", "  bin", "    tool", "  lib", "    b.so", "    a.so", "README"}, names(tree))
	tree.FoldAll()
	assert.Equal(t, []string{"etc", "usr", "README"}, names(tree))
	tree.Open(tree.Rows()[1], true)
	assert.Equal(t, []string{"etc", "usr", "  bin", "  lib", "README"}, names(tree), "what was open under it stays folded")
	assert.False(t, tree.Opened(tree.Rows()[0]))
}

// A lazy row's children are asked for when it first opens, and once.
func TestLazyChildren(t *testing.T) {
	tree := testTree(t)
	asked := 0
	made := tree.Children
	tree.Children = func(row *Row) []*Row {
		asked++
		return made(row)
	}
	lib := tree.Rows()[1].Children[1]
	assert.True(t, lib.Opens())
	assert.Empty(t, lib.Children)
	tree.Open(lib, true)
	assert.Equal(t, []string{"etc", "usr", "  bin", "  lib", "    b.so", "    a.so", "README"}, names(tree), "opening a row opens those it is under")
	tree.Open(lib, false)
	tree.Open(lib, true)
	assert.Equal(t, 1, asked)
	assert.Equal(t, lib, lib.Children[0].Parent())
	assert.Equal(t, 2, lib.Children[0].Depth())
}

// Siblings sort among themselves; folders first when asked.
func TestSort(t *testing.T) {
	tree := testTree(t)
	tree.OpenAll(nil)
	tree.SortBy(0, false)
	assert.Equal(t, []string{"etc", "  hosts", "  motd", "README", "usr", "  bin", "    tool", "  lib", "    a.so", "    b.so"}, names(tree))
	tree.SortBy(1, true)
	assert.Equal(t, []string{"usr", "  bin", "    tool", "  lib", "    a.so", "    b.so", "README", "etc", "  hosts", "  motd"}, names(tree))
	tree.FoldersFirst = true
	tree.SortBy(0, false)
	assert.Equal(t, []string{"etc", "  hosts", "  motd", "usr", "  bin", "    tool", "  lib", "    a.so", "    b.so", "README"}, names(tree))
	tree.Rows()[2].Folder = true
	tree.FoldAll()
	tree.SortBy(0, true)
	assert.Equal(t, []string{"usr", "README", "etc"}, names(tree), "an empty folder is a folder too")
	tree.SortBy(-1, false)
	column, _ := tree.Sorting()
	assert.Equal(t, -1, column)
}

// A filter shows the rows that match and those they are under, open,
// and leaves what the user opened as it was.
func TestFilter(t *testing.T) {
	tree := testTree(t)
	tree.Open(tree.Rows()[1].Children[1], true)
	tree.FoldAll()
	tree.SetFilter("o")
	assert.Equal(t, []string{"etc", "  motd", "  hosts", "usr", "  bin", "    tool", "  lib", "    b.so", "    a.so"}, names(tree))
	tree.SetFilter("TOOL")
	assert.Equal(t, []string{"usr", "  bin", "    tool"}, names(tree))
	tree.SetFilter("a*so")
	assert.Equal(t, []string{"usr", "  lib", "    a.so"}, names(tree))
	tree.SetFilter("")
	assert.Equal(t, []string{"etc", "usr", "README"}, names(tree))
}

// The cursor stays on its row as lines come and go, or goes to the
// nearest row above it that shows.
func TestCursorKeepsItsRow(t *testing.T) {
	tree := testTree(t)
	tree.OpenAll(nil)
	tool := tree.Rows()[1].Children[0].Children[0]
	tree.SetCursor(tool)
	tree.Open(tree.Rows()[0], false)
	assert.Equal(t, tool, tree.Cursor())
	tree.Open(tree.Rows()[1], false)
	assert.Equal(t, tree.Rows()[1], tree.Cursor(), "folded away, the cursor goes up to what shows")

	tree.FoldAll()
	tree.SetCursor(tool)
	assert.Equal(t, tool, tree.Cursor(), "putting it on a row opens what it is under")
	assert.Equal(t, []string{"usr", "bin", "tool"}, tree.Path(tool))
	assert.Equal(t, tool, tree.Find([]string{"usr", "bin", "tool"}))
	assert.Nil(t, tree.Find([]string{"usr", "nope"}))
}

func TestKeys(t *testing.T) {
	tree := testTree(t)
	var none pixframe.Modifiers
	var activated []string
	press := func(keys ...ebiten.Key) string {
		for _, key := range keys {
			tree.Key(key, none)
		}
		return tree.Cursor().cell(0).Text
	}
	assert.Equal(t, "usr", press(ebiten.KeyArrowDown))
	assert.Equal(t, "usr", press(ebiten.KeyArrowRight), "→ opens")
	assert.True(t, tree.Opened(tree.Rows()[1]))
	assert.Equal(t, "bin", press(ebiten.KeyArrowRight), "→ on an open row goes to its first child")
	assert.Equal(t, "usr", press(ebiten.KeyArrowLeft), "← on a folded row goes to its parent")
	assert.Equal(t, "usr", press(ebiten.KeyArrowLeft), "← on an open row folds it")
	assert.False(t, tree.Opened(tree.Rows()[1]))
	assert.Equal(t, "README", press(ebiten.KeyEnd))
	assert.Equal(t, "etc", press(ebiten.KeyHome))
	assert.Equal(t, "README", press(ebiten.KeyPageDown))
	assert.Equal(t, "README", press(ebiten.KeyArrowRight), "→ on a row that doesn't open does nothing")

	assert.Equal(t, "etc", press(ebiten.KeyHome, ebiten.KeyEnter), "Enter opens without OnActivate")
	assert.True(t, tree.Opened(tree.Rows()[0]))
	tree.OnActivate = func(row *Row) { activated = append(activated, row.cell(0).Text) }
	press(ebiten.KeyArrowDown, ebiten.KeyEnter)
	assert.Equal(t, []string{"motd"}, activated)

	tree.Typed('*')
	tree.Key(ebiten.KeyHome, none)
	tree.Key(ebiten.KeyArrowDown, none)
	tree.Key(ebiten.KeyArrowDown, none)
	tree.Key(ebiten.KeyArrowDown, none)
	tree.Typed('*')
	assert.Contains(t, names(tree), "    a.so", "* opens all under the row")
	tree.Typed('-')
	assert.Equal(t, []string{"etc", "usr", "README"}, names(tree), "- folds every row")
}

// A letter jumps to the next name starting with it; letters typed
// quickly after go on with the name.
func TestJumpByName(t *testing.T) {
	tree := testTree(t)
	tree.OpenAll(nil)
	clock := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tree.now = func() time.Time { return clock }
	tree.Typed('t')
	assert.Equal(t, "tool", tree.Cursor().cell(0).Text)
	clock = clock.Add(2 * time.Second)
	tree.Typed('b')
	assert.Equal(t, "b.so", tree.Cursor().cell(0).Text, "the next after the cursor")
	clock = clock.Add(2 * time.Second)
	tree.Typed('b')
	assert.Equal(t, "bin", tree.Cursor().cell(0).Text, "the same letter again steps on, round from the start")
	clock = clock.Add(2 * time.Second)
	tree.Typed('m')
	clock = clock.Add(100 * time.Millisecond)
	tree.Typed('o')
	assert.Equal(t, "motd", tree.Cursor().cell(0).Text, "from the start round again")
	clock = clock.Add(2 * time.Second)
	tree.Typed('r')
	assert.Equal(t, "README", tree.Cursor().cell(0).Text, "ignoring case")
}

func TestOnCursor(t *testing.T) {
	tree := testTree(t)
	var told []string
	tree.OnCursor = func(row *Row) { told = append(told, row.cell(0).Text) }
	tree.tellCursor()
	tree.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	tree.tellCursor()
	tree.tellCursor()
	assert.Equal(t, []string{"etc", "usr"}, told)
}

func TestMouse(t *testing.T) {
	tree := testTree(t)
	line := func(at int) int { return int(tree.lineHeight()*float64(at+1) + tree.lineHeight()/2) }
	nameX := int(tree.nameStart(tree.Rows()[1]) + 4*tree.character())
	arrowX := int(tree.nameStart(tree.Rows()[1]) + tree.character()/2)

	tree.Pointer(stdimage.Pt(nameX, line(1)), true, false)
	tree.Pointer(stdimage.Pt(nameX, line(1)), false, true)
	assert.Equal(t, "usr", tree.Cursor().cell(0).Text)
	assert.False(t, tree.Opened(tree.Rows()[1]), "a press on the name only picks")

	tree.Pointer(stdimage.Pt(arrowX, line(1)), true, false)
	assert.True(t, tree.Opened(tree.Rows()[1]), "a press on the arrow opens")
	tree.Pointer(stdimage.Pt(arrowX, line(1)), true, false)
	assert.False(t, tree.Opened(tree.Rows()[1]), "and folds")

	var activated []string
	tree.OnActivate = func(row *Row) { activated = append(activated, row.cell(0).Text) }
	tree.Pointer(stdimage.Pt(nameX, line(2)), true, false)
	tree.Pointer(stdimage.Pt(nameX, line(2)), true, false)
	assert.Equal(t, []string{"README"}, activated, "a double click activates")
	tree.pointer.ticks += 100
	tree.Pointer(stdimage.Pt(nameX, line(2)), true, false)
	assert.Len(t, activated, 1, "two presses far apart don't")

	header := int(tree.lineHeight() / 2)
	sizeX := int(tree.gutter() + tree.columnWidth(0) + 10)
	tree.Pointer(stdimage.Pt(sizeX, header), true, false)
	tree.Pointer(stdimage.Pt(sizeX, header), false, true)
	column, descending := tree.Sorting()
	assert.Equal(t, 1, column, "a click on a name sorts")
	assert.False(t, descending)
	assert.Equal(t, []string{"etc", "README", "usr"}, names(tree))
}

func TestDragAColumnsEdge(t *testing.T) {
	tree := testTree(t)
	before, set := tree.ColumnWidth(0)
	require.False(t, set)
	edge := int(tree.gutter() + tree.columnWidth(0))
	header := int(tree.lineHeight() / 2)
	require.Equal(t, 0, tree.edgeAt(stdimage.Pt(edge, header)))
	tree.Pointer(stdimage.Pt(edge, header), true, false)
	tree.Pointer(stdimage.Pt(edge+int(5*tree.character()), header), false, true)
	after, set := tree.ColumnWidth(0)
	assert.True(t, set)
	assert.Equal(t, before+5, after)
}

// State keeps what is open, the sort, the filter, the cursor and the
// widths, as JSON, and puts them back on new rows, making lazy rows on
// the way.
func TestState(t *testing.T) {
	tree := testTree(t)
	tree.Open(tree.Rows()[1].Children[1], true)
	tree.SetCursor(tree.Rows()[1].Children[1].Children[1])
	tree.SortBy(1, true)
	tree.SetColumnWidth(0, 30)
	data, err := json.Marshal(tree.State())
	require.NoError(t, err)

	again := testTree(t)
	var state State
	require.NoError(t, json.Unmarshal(data, &state))
	assert.Equal(t, [][]string{{"usr"}, {"usr", "lib"}}, state.Open)
	again.SetState(state)
	assert.Equal(t, names(tree), names(again))
	assert.Equal(t, "a.so", again.Cursor().cell(0).Text)
	width, _ := again.ColumnWidth(0)
	assert.Equal(t, 30, width)
	column, descending := again.Sorting()
	assert.Equal(t, 1, column)
	assert.True(t, descending)

	again.SetState(State{Open: [][]string{{"nope"}}, Sort: 9, Cursor: []string{"gone"}})
	assert.Equal(t, -1, func() int { column, _ := again.Sorting(); return column }(), "what it hasn't is left out")
}

func TestEscapeClearsTheFilter(t *testing.T) {
	tree := testTree(t)
	assert.False(t, tree.Escape())
	tree.StartFilter()
	tree.SetFilter("tool")
	assert.True(t, tree.Escape())
	assert.Equal(t, "", tree.Filter())
	assert.False(t, tree.Filtering())
}

// Scrolling keeps the cursor in view through many rows.
func TestManyRows(t *testing.T) {
	tree := testTree(t)
	var rows []*Row
	for index := range 2000 {
		rows = append(rows, file(string(rune('a'+index%26))+"file", int64(index)))
	}
	tree.SetRows([]*Row{folder("big", rows...)})
	tree.OpenAll(nil)
	tree.tick()
	tree.Key(ebiten.KeyEnd, pixframe.Modifiers{})
	tree.tick()
	assert.Equal(t, len(tree.lines)-tree.pageRows(), tree.top)
	tree.scroll(-100000, 0)
	assert.Equal(t, 0, tree.top)
}

// Drawn, a tree with signs, notes, struck rows and colours draws
// without fault, wider than it is.
func TestRender(t *testing.T) {
	tree := testTree(t)
	tree.Rows()[0].Sign, tree.Rows()[0].Colour = "+", tree.kit.Theme.Link
	tree.Rows()[2].Struck, tree.Rows()[2].Note = true, "deleted"
	tree.OpenAll(nil)
	tree.SetLocation(stdimage.Rect(0, 0, 120, 120))
	screen := ebiten.NewImage(200, 200)
	tree.Render(screen)
	tree.fitBars()
	assert.True(t, tree.acrossShown)
	assert.True(t, tree.downShown)
	assert.Contains(t, tree.footer(), "10 shown")
}

func TestSetColumnsKeepsWhatIsByName(t *testing.T) {
	shown := testTree(t)
	shown.SetColumns([]table.Column{{Name: "name"}, {Name: "size", Kind: table.Integer}})
	shown.SetRows([]*Row{{Cells: []table.Cell{table.TextCell("a"), table.IntegerCell(1)}}})
	shown.SortBy(1, true)
	shown.SetColumnWidth(1, 12)
	shown.SetColumns([]table.Column{{Name: "size", Kind: table.Integer}, {Name: "name"}, {Name: "owner"}})
	assert.Empty(t, shown.Rows())
	column, descending := shown.Sorting()
	assert.Equal(t, 0, column, "the sort follows its column")
	assert.True(t, descending)
	width, ok := shown.ColumnWidth(0)
	assert.True(t, ok)
	assert.Equal(t, 12, width)
	assert.Len(t, shown.Columns(), 3)
}

func TestAPressOpensAFolder(t *testing.T) {
	tree := testTree(t)
	name := stdimage.Pt(150, int(1.5*tree.lineHeight()))
	tree.Pointer(name, true, false)
	assert.False(t, tree.Opened(tree.Rows()[0]), "only its arrow, unless told")
	tree.PressOpens = true
	tree.Rows()[0].Folder = true
	tree.Pointer(name, true, false)
	assert.True(t, tree.Opened(tree.Rows()[0]))
	tree.Pointer(name, true, false)
	assert.False(t, tree.Opened(tree.Rows()[0]), "and again, however soon")
	tree.Rows()[0].Folder = false
	tree.Pointer(name, true, false)
	assert.False(t, tree.Opened(tree.Rows()[0]), "what opens but is no folder keeps to its arrow")
}
