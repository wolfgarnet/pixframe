package table

import (
	"fmt"
	stdimage "image"
	"math"
	"slices"
	"strconv"
	"time"
	"unicode"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/notice"
	"github.com/wolfgarnet/pixframe/widgets"
)

// pointerState is what the mouse did last: where it was, and the line
// and column it went down on.
type pointerState struct {
	point stdimage.Point
	// pressedLine is the line pressed, -1 for none; pressedColumn its
	// column, -1 for the gutter; header says the press was on the names.
	pressedLine   int
	pressedColumn int
	header        bool
	// dragging says a press on a mark goes on down the gutter, marking
	// as it did (or unmarking); dragLine is the line it was on last.
	dragging bool
	dragMark bool
	dragLine int
	// resizing is the column whose edge is dragged, -1 for none; from is
	// where the drag started, and width the column's characters then.
	resizing int
	from     int
	width    int
}

// Register gives the table its keys while nothing else takes them; while
// its filter is typed, it takes them. Escape clears the filter, then the
// column filters, then the marks, before the window's own Escape.
func (table *Table) Register(window *pixframe.Window) {
	table.window = window
	window.AddKeyTaker(table.Filtering)
	window.AddEscape(table.Escape)
	window.AddCursor(table.CursorAt)
}

// CursorAt is the hand over what a click opens or does: a column's name,
// a link, a group's header, and a row's mark or arrow.
func (table *Table) CursorAt(point stdimage.Point) pixframe.Cursor {
	if table.pointer.resizing >= 0 {
		return pixframe.CursorResize
	}
	if !point.In(table.widget.Rect) && table.edgeAt(point) < 0 || table.covered(point) {
		return pixframe.CursorDefault
	}
	if table.onColumnsIcon(point) {
		return pixframe.CursorPointer
	}
	if table.edgeAt(point) >= 0 {
		return pixframe.CursorResize
	}
	if !point.In(table.widget.Rect) {
		return pixframe.CursorDefault
	}
	if table.onBar(point) || table.downBar.Dragging() || table.acrossBar.Dragging() {
		return pixframe.CursorPointer
	}
	if table.inHeader(point) {
		if table.columnAt(point) >= 0 {
			return pixframe.CursorPointer
		}
		return pixframe.CursorDefault
	}
	at := table.lineAt(point.Y)
	if at < 0 {
		return pixframe.CursorDefault
	}
	if _, _, ok := table.copyAt(point); ok {
		return pixframe.CursorPointer
	}
	current := table.lines[at]
	column := table.columnAt(point)
	switch {
	case current.kind == groupLine:
		return pixframe.CursorPointer
	case current.kind == detailLine:
		if current.field.Link != nil {
			return pixframe.CursorPointer
		}
	case column >= 0:
		if table.link(current.row, column) != nil {
			return pixframe.CursorPointer
		}
	case float64(point.X-table.widget.Rect.Min.X) < table.gutter():
		if table.inMarkGutter(point.X) || table.rows[current.row].Detail != nil {
			return pixframe.CursorPointer
		}
	}
	return pixframe.CursorDefault
}

// Filtering says whether the filter is being typed.
func (table *Table) Filtering() bool { return table.filtering }

// StartFilter starts typing the filter, as / does.
func (table *Table) StartFilter() { table.filtering = true }

// Escape stops typing the filter and clears it; with no filter, it clears
// the column filters and the app's row filter, then the marks, showing
// every row again. It says
// whether it did any. A
// table with no place on screen, swapped out of the layout, takes no
// Escape.
func (table *Table) Escape() bool {
	if table.widget.Rect.Empty() {
		return false
	}
	if table.filtering || table.filter != "" {
		table.filtering = false
		table.SetFilter("")
		return true
	}
	if len(table.columnFilters) > 0 || table.rowFilter.Keep != nil {
		table.rowFilter = RowFilter{}
		table.ClearColumnFilters()
		return true
	}
	if len(table.marked) == 0 && !table.onlyMarked {
		return false
	}
	table.ClearMarks()
	table.ShowOnlyMarked(false)
	return true
}

// GetWidget is part of ebitenui's widget interface.
func (table *Table) GetWidget() *widget.Widget { return table.widget }

// SetLocation is part of ebitenui's widget interface.
func (table *Table) SetLocation(rect stdimage.Rectangle) {
	table.widget.Rect = rect
	table.fitBars()
	if rect.Empty() {
		// Swapped out of the layout, it stops typing its filter, keeping
		// it: else it would hold the window's keys from a page not shown.
		table.filtering = false
	}
}

// PreferredSize is part of ebitenui's widget interface: as large as the
// layout makes it.
func (table *Table) PreferredSize() (int, int) { return 0, 0 }

// Validate is part of ebitenui's widget interface.
func (table *Table) Validate() {}

// Update is part of ebitenui's widget interface. The keys go to the table
// unless a text box or an overlay has them.
func (table *Table) Update(updateObject *widget.UpdateObject) {
	table.widget.Update(updateObject)
	table.tick()
	if table.window != nil && table.window.TakesKeys() && !table.filtering {
		table.tip.Hover("", "", stdimage.Point{}, table.clock())
		return
	}
	table.watchKeys()
	table.watchMouse()
	on, label := table.tipAt(table.pointer.point)
	table.tip.Hover(on, label, table.pointer.point, table.clock())
}

// tipAt is what has a tip at a point, and the tip: a column's name, or an
// open field's label; "" for none, or while a drag is on.
func (table *Table) tipAt(point stdimage.Point) (string, string) {
	if !point.In(table.widget.Rect) || table.covered(point) || table.pointer.dragging || table.pointer.resizing >= 0 ||
		table.onColumnsIcon(point) || table.edgeAt(point) >= 0 {
		return "", ""
	}
	if table.inHeader(point) {
		if column := table.columnAt(point); column >= 0 {
			return "column " + strconv.Itoa(column), table.columns[column].Tip
		}
		return "", ""
	}
	at := table.lineAt(point.Y)
	if at < 0 || table.lines[at].kind != detailLine || !table.lines[at].first {
		return "", ""
	}
	current := table.lines[at]
	origin := float64(table.widget.Rect.Min.X) + table.gutter() - table.left + table.padding()
	label := text.Advance(cut(current.field.Label, current.labels-labelGap), *table.face)
	if x := float64(point.X); x < origin || x >= origin+label {
		return "", ""
	}
	return fmt.Sprintf("field %d %d", current.row, current.fieldIndex), current.field.Tip
}

// clock is the time now.
func (table *Table) clock() time.Time {
	if table.now != nil {
		return table.now()
	}
	return time.Now()
}

// watchKeys reads this tick's keys.
func (table *Table) watchKeys() {
	if table.filtering {
		for _, character := range ebiten.AppendInputChars(nil) {
			table.SetFilter(table.filter + string(character))
		}
		switch {
		case inpututil.IsKeyJustPressed(ebiten.KeyBackspace) && table.filter != "":
			runes := []rune(table.filter)
			table.SetFilter(string(runes[:len(runes)-1]))
		case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter),
			inpututil.IsKeyJustPressed(ebiten.KeyArrowDown), inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
			table.filtering = false
		}
		return
	}
	modifiers := pixframe.HeldModifiers()
	if modifiers.Control {
		// Control turns typed characters off, so shortcuts go by key.
		for _, key := range []ebiten.Key{ebiten.KeyC, ebiten.KeyA} {
			if inpututil.IsKeyJustPressed(key) {
				table.Key(key, modifiers)
			}
		}
		return
	}
	for _, character := range ebiten.AppendInputChars(nil) {
		table.Typed(character)
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight,
		ebiten.KeyPageUp, ebiten.KeyPageDown, ebiten.KeyHome, ebiten.KeyEnd} {
		if repeated(key) {
			table.Key(key, modifiers)
		}
	}
	// Enter opens and closes, so a held Enter must not do it over and
	// over.
	for _, key := range []ebiten.Key{ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyContextMenu, ebiten.KeyF10} {
		if inpututil.IsKeyJustPressed(key) {
			table.Key(key, modifiers)
		}
	}
}

// repeated says whether a key was pressed this tick, or is held long
// enough to repeat.
func repeated(key ebiten.Key) bool {
	duration := inpututil.KeyPressDuration(key)
	if duration == 1 {
		return true
	}
	delay, interval := ebiten.TPS()*2/5, max(1, ebiten.TPS()/25)
	return duration > delay && (duration-delay)%interval == 0
}

// Key acts on a key: the arrows move the cursor and pick a column (←
// back to the whole row), Page Up and Down, Home and End move by more,
// and Enter opens what the cursor is on: the picked cell's link, else the
// row, or a group. With Shift, moving up or down marks on the way; Ctrl+C
// copies and Ctrl+A marks every row shown. A key with Alt is the app's,
// as Alt+← for back, so the table does nothing with it. The Menu key and
// Shift+F10 tell OnContext.
func (table *Table) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if len(table.lines) == 0 || modifiers.Alt {
		return
	}
	if modifiers.Control {
		switch key {
		case ebiten.KeyC:
			table.Copy()
		case ebiten.KeyA:
			table.MarkShown()
		}
		return
	}
	if key == ebiten.KeyContextMenu || key == ebiten.KeyF10 && modifiers.Shift {
		table.context()
		return
	}
	if modifiers.Shift {
		if by := map[ebiten.Key]int{ebiten.KeyArrowUp: -1, ebiten.KeyArrowDown: 1,
			ebiten.KeyPageUp: -table.pageRows(), ebiten.KeyPageDown: table.pageRows()}[key]; by != 0 {
			table.ExtendMarks(by)
			return
		}
	}
	switch key {
	case ebiten.KeyArrowUp:
		table.moveCursor(-1)
	case ebiten.KeyArrowDown:
		table.moveCursor(1)
	case ebiten.KeyPageUp:
		table.moveCursor(-table.pageRows())
	case ebiten.KeyPageDown:
		table.moveCursor(table.pageRows())
	case ebiten.KeyHome:
		table.moveCursor(-len(table.lines))
	case ebiten.KeyEnd:
		table.moveCursor(len(table.lines))
	case ebiten.KeyArrowLeft:
		table.cell = max(-1, table.cell-1)
		table.keepCellShown()
	case ebiten.KeyArrowRight:
		table.cell = min(len(table.columns)-1, table.cell+1)
		table.keepCellShown()
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		table.open(table.cursor, table.cell)
	}
}

// Typed acts on a character: space marks the row and moves on, or on a
// group's header marks the group; = marks the rows with the picked cell's
// value, i turns the marks over, m shows only the marked rows or all; /
// starts the filter, f opens the form of column filters when the app gives
// one, s sorts by the picked column (up, down, then not), S adds it to
// the sort as the next column (up, down, then out),
// g groups by it, or ungroups, and + and - open and close every group.
// Any other goes to OnTyped.
func (table *Table) Typed(character rune) {
	if character == 'S' {
		table.cycleSort(table.cell, true)
		return
	}
	switch unicode.ToLower(character) {
	case ' ':
		current, ok := table.cursorLine()
		switch {
		case ok && current.kind == rowLine:
			table.Mark(current.row, !table.marked[current.row])
		case ok && current.kind == groupLine:
			table.MarkGroup(current.group)
		}
		table.moveCursor(1)
	case '=':
		table.MarkSame()
	case 'i':
		table.InvertMarks()
	case 'm':
		table.ShowOnlyMarked(!table.onlyMarked)
	case '/':
		table.StartFilter()
	case 'f':
		if table.OnFilterForm != nil {
			table.OnFilterForm()
		}
	case 's':
		table.cycleSort(table.cell, false)
	case 'g':
		switch {
		case table.cell < 0:
		case table.groupColumn == table.cell:
			table.GroupBy(-1)
		default:
			table.GroupBy(table.cell)
		}
	case '+':
		table.folded = map[string]bool{}
		table.rebuild()
	case '-':
		for _, current := range table.lines {
			if current.kind == groupLine {
				table.folded[current.group] = true
			}
		}
		table.rebuild()
	default:
		if table.OnTyped != nil {
			table.OnTyped(character)
		}
	}
}

// cycleSort sorts by a column alone up, then down, then not at all. Adding,
// it is the next column sorted by, then down, then out of the sort, the
// others kept.
func (table *Table) cycleSort(column int, adding bool) {
	if column < 0 {
		return
	}
	at := table.sortOf(column)
	if !adding {
		switch {
		case at != 0 || len(table.sorts) > 1:
			table.SortBy(column, false)
		case !table.sorts[0].Descending:
			table.SortBy(column, true)
		default:
			table.SortBy(-1, false)
		}
		return
	}
	sorts := table.Sorts()
	switch {
	case at < 0:
		sorts = append(sorts, Sort{Column: column})
	case !sorts[at].Descending:
		sorts[at].Descending = true
	default:
		sorts = slices.Delete(sorts, at, at+1)
	}
	table.SortByColumns(sorts)
}

// Copy copies the picked cell, or with none picked the row, or a group's
// text, to the kit's clipboard, and says so.
func (table *Table) Copy() {
	current, ok := table.cursorLine()
	if !ok {
		return
	}
	var value string
	switch {
	case current.kind == groupLine:
		value = current.group
	case current.kind == detailLine:
		value = current.field.OutValue()
	case table.cell >= 0:
		value = table.cellOf(current.row, table.cell).OutText()
	default:
		value = table.RowText(current.row)
	}
	table.kit.Copy(value, table.notices())
}

// notices are the window's, once the table is registered.
func (table *Table) notices() *notice.Board {
	if table.window == nil {
		return nil
	}
	return &table.window.Notices
}

// open acts on a line and a column, as Enter or a click: a link opens, a
// group folds or opens, and a row with a detail expands or closes.
func (table *Table) open(at int, column int) {
	if at < 0 || at >= len(table.lines) {
		return
	}
	current := table.lines[at]
	switch current.kind {
	case groupLine:
		table.Fold(current.group, !table.folded[current.group])
	case detailLine:
		if current.field.Link != nil && table.OnLink != nil {
			table.OnLink(*current.field.Link)
		}
	case rowLine:
		if link := table.link(current.row, column); link != nil && table.OnLink != nil {
			table.OnLink(*link)
			return
		}
		_, open := table.expanded[current.row]
		table.Expand(current.row, !open)
	}
}

// cursorLine is the line the cursor is on.
func (table *Table) cursorLine() (line, bool) {
	if table.cursor < 0 || table.cursor >= len(table.lines) {
		return line{}, false
	}
	return table.lines[table.cursor], true
}

// Cursor is the row the cursor is on, its place in Rows, or -1 on a
// group's line.
func (table *Table) Cursor() int {
	current, ok := table.cursorLine()
	if !ok || current.kind == groupLine {
		return -1
	}
	return current.row
}

// moveCursor moves the cursor by lines, a wrapped field's lines counting
// as one: the cursor stays on a field's first line.
func (table *Table) moveCursor(by int) {
	for ; by > 0; by-- {
		next := table.cursor + 1
		for next < len(table.lines) && table.continues(next) {
			next++
		}
		if next >= len(table.lines) {
			break
		}
		table.cursor = next
	}
	for ; by < 0 && table.cursor > 0; by++ {
		table.cursor = table.fieldStart(table.cursor - 1)
	}
	table.keepCursorShown()
}

// continues says whether a line goes on a wrapped field from the line
// above.
func (table *Table) continues(at int) bool {
	return table.lines[at].kind == detailLine && !table.lines[at].first
}

// fieldStart is the first line of the field line at belongs to; any other
// line is its own.
func (table *Table) fieldStart(at int) int {
	for at > 0 && at < len(table.lines) && table.continues(at) {
		at--
	}
	return at
}

// fieldEnd is the last line of the field that starts at line at.
func (table *Table) fieldEnd(at int) int {
	for at+1 < len(table.lines) && table.continues(at+1) {
		at++
	}
	return at
}

// tick wraps the open rows' values again when the table's width changes,
// keeps the lines on show in range as the table and its lines change size, and scrolls to the cursor when it moved by itself. The
// wheel scrolls past the cursor, so the cursor isn't followed
// otherwise.
func (table *Table) tick() {
	table.fitBars()
	if len(table.expanded) > 0 && table.textColumns() != table.wrappedAt {
		table.rebuild()
	}
	if table.revealCursor {
		table.revealCursor = false
		table.keepCursorShown()
		return
	}
	table.keepTopInRange()
}

// keepCursorShown scrolls the cursor's line into view, and as much of a
// wrapped field under it as fits.
func (table *Table) keepCursorShown() {
	rows := table.pageRows()
	end := table.cursor
	if table.cursor >= 0 && table.cursor < len(table.lines) {
		end = table.fieldEnd(table.cursor)
	}
	if table.cursor < table.top {
		table.top = table.cursor
	} else if end >= table.top+rows {
		table.top = min(table.cursor, end-rows+1)
	}
	table.keepTopInRange()
}

// keepTopInRange keeps the first line on show where a page of lines
// still fits below it.
func (table *Table) keepTopInRange() {
	table.top = max(0, min(table.top, len(table.lines)-table.pageRows()))
}

// keepCellShown scrolls sideways so the picked column shows.
func (table *Table) keepCellShown() {
	if table.cell < 0 || table.wrap {
		table.left = 0
		return
	}
	start, end := table.columnSpan(table.cell)
	width := table.viewWidth()
	if start < table.left {
		table.left = start
	} else if end > table.left+width {
		table.left = end - width
	}
}

// covered says whether something lying over the table has a point.
func (table *Table) covered(point stdimage.Point) bool {
	return table.Covered != nil && table.Covered(point) || table.window.Covered(point)
}

// watchMouse reads this tick's mouse.
func (table *Table) watchMouse() {
	point := stdimage.Pt(ebiten.CursorPosition())
	released := inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft)
	outside := !point.In(table.widget.Rect) || table.covered(point)
	if outside && !table.pointer.dragging && table.pointer.resizing < 0 && !table.downBar.Dragging() && !table.acrossBar.Dragging() {
		table.pointer.point = point
		return
	}
	if horizontal, vertical := ebiten.Wheel(); horizontal != 0 || vertical != 0 {
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			horizontal, vertical = vertical, 0
		}
		table.scroll(-int(math.Copysign(math.Ceil(math.Abs(vertical)), vertical)), -horizontal*40*table.kit.Factor())
	}
	table.Pointer(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft), released, pixframe.HeldModifiers())
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		table.ContextPress(point)
	}
}

// ContextPress acts on a right press: on a row, or a field of one shown
// open, it puts the cursor there and tells OnContext. Not on the names,
// a group's header, or below the rows.
func (table *Table) ContextPress(point stdimage.Point) {
	if table.OnContext == nil || !point.In(table.widget.Rect) || table.inHeader(point) {
		return
	}
	at := table.lineAt(point.Y)
	if at < 0 || table.lines[at].kind == groupLine {
		return
	}
	table.cursor = table.fieldStart(at)
	if column := table.columnAt(point); column >= 0 {
		table.cell = column
	}
	table.OnContext(table.lines[at].row, point)
}

// context tells OnContext of the cursor's row, as the Menu key does: the
// point is below the start of its line.
func (table *Table) context() {
	row := table.Cursor()
	if table.OnContext == nil || row < 0 {
		return
	}
	table.keepCursorShown()
	line := table.cursor - table.top
	x := float64(table.widget.Rect.Min.X) + table.gutter() + 2*table.character()
	y := float64(table.widget.Rect.Min.Y) + float64(line+2)*table.slotHeight()
	table.OnContext(row, stdimage.Pt(int(x), int(y)))
}

// scroll moves the lines on show by rows, and the columns by pixels.
func (table *Table) scroll(rows int, pixels float64) {
	table.top = max(0, min(table.top+rows, len(table.lines)-table.pageRows()))
	if table.wrap {
		return
	}
	table.left += pixels
	table.keepLeftInRange()
}

// keepLeftInRange keeps the columns scrolled no further than shows the
// last one's end.
func (table *Table) keepLeftInRange() {
	if table.wrap {
		table.left = 0
		return
	}
	table.left = max(0, min(table.left, table.contentWidth()-table.viewWidth()))
}

// Pointer acts on the mouse: a click on a column's name sorts by it, a
// press on a line puts the cursor there and picks its column, or in the
// gutter the whole row. A click on a link opens it, on a group folds it,
// and on the gutter's arrow opens the row. A plain cell is only picked, so
// picking cells leaves rows as they are. A press on the gutter's mark
// marks the row, and dragged on marks those passed; Shift+click marks
// from the anchor to the row, and Ctrl+click marks or unmarks a row
// anywhere on it, dragged on those passed too, or a group on its header.
// A press on the edge right of a column's name drags it wider or
// narrower, a character at a time.
func (table *Table) Pointer(point stdimage.Point, pressed bool, released bool, modifiers pixframe.Modifiers) {
	table.pointer.point = point
	if table.barDrag(point, released) {
		return
	}
	if pressed && table.barPress(point) {
		return
	}
	if table.pointer.resizing >= 0 {
		moved := int(math.Round(float64(point.X-table.pointer.from) / table.character()))
		table.SetColumnWidth(table.pointer.resizing, max(minWidth, table.pointer.width+moved))
		if released {
			table.pointer.resizing = -1
		}
		return
	}
	if pressed && table.onColumnsIcon(point) {
		table.OnColumns()
		return
	}
	if pressed {
		if edge := table.edgeAt(point); edge >= 0 {
			table.pointer.resizing, table.pointer.from = edge, point.X
			table.pointer.width, _ = table.ColumnWidth(edge)
			table.pointer.pressedLine, table.pointer.header = -1, false
			return
		}
	}
	if table.pointer.dragging {
		if at := table.lineAt(point.Y); at >= 0 {
			table.markLines(table.pointer.dragLine, at, table.pointer.dragMark)
			table.pointer.dragLine = at
			table.marksChanged()
		}
		if released {
			table.pointer.dragging = false
		}
		return
	}
	if pressed && table.markPress(point, modifiers) {
		return
	}
	if pressed && table.copyPress(point) {
		return
	}
	if pressed {
		table.pointer.pressedLine, table.pointer.pressedColumn, table.pointer.header = -1, -1, false
		if table.inHeader(point) {
			table.pointer.header = true
			table.pointer.pressedColumn = table.columnAt(point)
			return
		}
		at := table.lineAt(point.Y)
		if at < 0 {
			return
		}
		table.cursor = table.fieldStart(at)
		table.pointer.pressedLine = at
		table.pointer.pressedColumn = table.columnAt(point)
		// The gutter picks the whole row, so it copies whole.
		table.cell = table.pointer.pressedColumn
		if current := table.lines[at]; current.kind == rowLine {
			table.anchor = current.row
		}
	}
	if !released {
		return
	}
	pressedLine, pressedColumn, header := table.pointer.pressedLine, table.pointer.pressedColumn, table.pointer.header
	table.pointer.pressedLine, table.pointer.header = -1, false
	if header {
		if column := table.columnAt(point); column >= 0 && column == pressedColumn {
			table.cycleSort(column, pixframe.HeldModifiers().Shift)
		}
		return
	}
	at := table.lineAt(point.Y)
	if at < 0 || at != pressedLine {
		return
	}
	column := table.columnAt(point)
	if column != pressedColumn {
		return
	}
	current := table.lines[at]
	if current.kind == rowLine {
		switch {
		case column >= 0 && table.link(current.row, column) == nil:
			return
		case column < 0 && table.inMarkGutter(point.X):
			return
		}
	}
	table.open(at, column)
}

// copyAt is the line and column of the copy icon at a point, if there is
// one there: in a Copy column's cell under the mouse, when it has text.
func (table *Table) copyAt(point stdimage.Point) (int, int, bool) {
	at, column, box := table.copyIcon()
	if box.Empty() || !point.In(box) {
		return -1, -1, false
	}
	return at, column, true
}

// hovered is the line under the mouse and its column there, -1 for the
// gutter; -1 lines when the mouse is off the lines.
func (table *Table) hovered() (int, int) {
	point := table.pointer.point
	if !point.In(table.widget.Rect) || table.inHeader(point) {
		return -1, -1
	}
	at := table.lineAt(point.Y)
	if at < 0 {
		return -1, -1
	}
	return at, table.columnAt(point)
}

// copyIcon is the line, column and box of the copy icon on show: in the
// cell under the mouse, at its right end, when its column has Copy and it
// has text. The box is empty when there is none.
func (table *Table) copyIcon() (int, int, stdimage.Rectangle) {
	point := table.pointer.point
	if !point.In(table.widget.Rect) || table.inHeader(point) {
		return -1, -1, stdimage.Rectangle{}
	}
	at, column := table.lineAt(point.Y), table.columnAt(point)
	if at < 0 || column < 0 || !table.columns[column].Copy || table.lines[at].kind != rowLine {
		return -1, -1, stdimage.Rectangle{}
	}
	if table.cellOf(table.lines[at].row, column).OutText() == "" {
		return -1, -1, stdimage.Rectangle{}
	}
	band, _, end := table.columnPlace(column)
	right := float64(table.widget.Rect.Min.X) + table.gutter() - table.left + end - table.padding()
	top := float64(table.widget.Rect.Min.Y) + float64(at-table.top+1)*table.slotHeight() + float64(band)*table.lineHeight()
	return at, column, widgets.CopyIconBox(right-table.textHeight(), table.textTop(top), table.textHeight())
}

// copyPress copies the cell whose copy icon a press is on, picking it,
// and says whether it did.
func (table *Table) copyPress(point stdimage.Point) bool {
	at, column, ok := table.copyAt(point)
	if !ok {
		return false
	}
	table.cursor, table.cell = at, column
	table.pointer.pressedLine = -1
	table.Copy()
	return true
}

// startDrag marks or unmarks a row, and goes on doing so over the rows
// the mouse passes until it is let go.
func (table *Table) startDrag(at int, row int) {
	table.cursor = at
	marked := !table.marked[row]
	table.Mark(row, marked)
	table.pointer.dragging, table.pointer.dragMark, table.pointer.dragLine = true, marked, at
}

// markPress acts on a press that marks: Shift or Control held, or on the
// gutter's mark. It says whether it did.
func (table *Table) markPress(point stdimage.Point, modifiers pixframe.Modifiers) bool {
	if table.inHeader(point) {
		return false
	}
	at := table.lineAt(point.Y)
	if at < 0 {
		return false
	}
	current := table.lines[at]
	table.pointer.pressedLine = -1
	switch {
	case modifiers.Shift:
		table.MarkTo(at)
	case modifiers.Control && current.kind == groupLine:
		table.cursor = at
		table.MarkGroup(current.group)
	case modifiers.Control && current.kind == rowLine:
		table.startDrag(at, current.row)
	case current.kind == rowLine && table.columnAt(point) < 0 && table.inMarkGutter(point.X):
		table.cell = -1
		table.startDrag(at, current.row)
	default:
		return false
	}
	return true
}
