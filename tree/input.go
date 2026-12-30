package tree

import (
	stdimage "image"
	"math"
	"strings"
	"time"
	"unicode"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/notice"
)

// pointerState is what the mouse did last.
type pointerState struct {
	point stdimage.Point
	// pressedLine is the line pressed, -1 for none; pressedColumn its
	// column; header says the press was on the names.
	pressedLine   int
	pressedColumn int
	header        bool
	// resizing is the column whose edge is dragged, -1 for none; from is
	// where the drag started, and width the column's characters then.
	resizing int
	from     int
	width    int
	// lastLine and lastTick are the last press on a line, for a double
	// click; ticks counts the tree's ticks.
	lastLine int
	lastTick int
	ticks    int
}

// doubleClickTicks is the most ticks, of 60 a second, between the presses
// of a double click.
const doubleClickTicks = 30

// jumpPause is how long after a letter the next starts a new name to
// jump to, rather than going on with the last.
const jumpPause = time.Second

// Register gives the tree its keys while nothing else takes them; while
// its filter is typed, it takes them. Escape clears the filter before
// the window's own Escape.
func (tree *Tree) Register(window *pixframe.Window) {
	tree.window = window
	window.AddKeyTaker(tree.Filtering)
	window.AddEscape(tree.Escape)
	window.AddCursor(tree.CursorAt)
}

// CursorAt is the hand over what a click does: a column's name and a
// row's arrow.
func (tree *Tree) CursorAt(point stdimage.Point) pixframe.Cursor {
	if tree.pointer.resizing >= 0 {
		return pixframe.CursorResize
	}
	if !point.In(tree.widget.Rect) || tree.covered(point) {
		return pixframe.CursorDefault
	}
	if tree.edgeAt(point) >= 0 {
		return pixframe.CursorResize
	}
	if tree.onBar(point) || tree.inHeader(point) && tree.columnAt(point) >= 0 {
		return pixframe.CursorPointer
	}
	if at := tree.lineAt(point.Y); at >= 0 && tree.onArrow(at, point) {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

// Filtering says whether the filter is being typed.
func (tree *Tree) Filtering() bool { return tree.filtering }

// StartFilter starts typing the filter, as / does.
func (tree *Tree) StartFilter() { tree.filtering = true }

// Escape stops typing the filter and clears it, and says whether it did.
// A tree with no place on screen takes no Escape.
func (tree *Tree) Escape() bool {
	if tree.widget.Rect.Empty() || !tree.filtering && tree.filter == "" {
		return false
	}
	tree.filtering = false
	tree.SetFilter("")
	return true
}

// GetWidget is part of ebitenui's widget interface.
func (tree *Tree) GetWidget() *widget.Widget { return tree.widget }

// SetLocation is part of ebitenui's widget interface.
func (tree *Tree) SetLocation(rect stdimage.Rectangle) {
	tree.widget.Rect = rect
	tree.fitBars()
	if rect.Empty() {
		// Out of the layout, it must not hold the window's keys.
		tree.filtering = false
	}
}

// PreferredSize is part of ebitenui's widget interface: as large as the
// layout makes it.
func (tree *Tree) PreferredSize() (int, int) { return 0, 0 }

// Validate is part of ebitenui's widget interface.
func (tree *Tree) Validate() {}

// Update is part of ebitenui's widget interface. The keys go to the tree
// unless a text box or an overlay has them, and the mouse unless an overlay
// does.
func (tree *Tree) Update(updateObject *widget.UpdateObject) {
	tree.widget.Update(updateObject)
	tree.tick()
	if tree.window != nil && tree.window.TopOverlay() != nil && !tree.filtering {
		return
	}
	taken := tree.window != nil && tree.window.TakesKeys() && !tree.filtering
	if !taken && (tree.Keys == nil || tree.Keys()) {
		tree.watchKeys()
	}
	tree.watchMouse()
	tree.tellCursor()
}

// tick keeps what is on show in range, and scrolls to the cursor when it
// moved by itself.
func (tree *Tree) tick() {
	tree.pointer.ticks++
	tree.fitBars()
	if tree.revealCursor {
		tree.revealCursor = false
		tree.keepCursorShown()
	}
	tree.keepTopInRange()
}

func (tree *Tree) clock() time.Time {
	if tree.now != nil {
		return tree.now()
	}
	return time.Now()
}

// watchKeys reads this tick's keys.
func (tree *Tree) watchKeys() {
	if tree.filtering {
		for _, character := range ebiten.AppendInputChars(nil) {
			tree.SetFilter(tree.filter + string(character))
		}
		switch {
		case repeated(ebiten.KeyBackspace) && tree.filter != "":
			runes := []rune(tree.filter)
			tree.SetFilter(string(runes[:len(runes)-1]))
		case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter),
			inpututil.IsKeyJustPressed(ebiten.KeyArrowDown), inpututil.IsKeyJustPressed(ebiten.KeyArrowUp):
			tree.filtering = false
		}
		return
	}
	modifiers := pixframe.HeldModifiers()
	if modifiers.Control {
		if inpututil.IsKeyJustPressed(ebiten.KeyC) {
			tree.Key(ebiten.KeyC, modifiers)
		}
		return
	}
	for _, character := range ebiten.AppendInputChars(nil) {
		tree.Typed(character)
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight,
		ebiten.KeyPageUp, ebiten.KeyPageDown, ebiten.KeyHome, ebiten.KeyEnd} {
		if repeated(key) {
			tree.Key(key, modifiers)
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyContextMenu, ebiten.KeyF10} {
		if inpututil.IsKeyJustPressed(key) {
			tree.Key(key, modifiers)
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

// Key acts on a key: ↑ and ↓ move the cursor, Page Up and Down, Home and
// End by more; → opens the row, or on an open one goes to its first
// child; ← folds it, or on a folded one goes to its parent; Enter
// activates it. Ctrl+C copies it. The Menu key and Shift+F10 tell
// OnContext. A key with Alt is the app's.
func (tree *Tree) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if len(tree.lines) == 0 || modifiers.Alt {
		return
	}
	row := tree.Cursor()
	if modifiers.Control {
		if key == ebiten.KeyC {
			tree.Copy()
		}
		return
	}
	switch key {
	case ebiten.KeyArrowUp:
		tree.moveCursor(-1)
	case ebiten.KeyArrowDown:
		tree.moveCursor(1)
	case ebiten.KeyPageUp:
		tree.moveCursor(-tree.pageRows())
	case ebiten.KeyPageDown:
		tree.moveCursor(tree.pageRows())
	case ebiten.KeyHome:
		tree.moveCursor(-len(tree.lines))
	case ebiten.KeyEnd:
		tree.moveCursor(len(tree.lines))
	case ebiten.KeyArrowRight:
		switch {
		case row.Opens() && !tree.showsOpen(row):
			tree.Open(row, true)
		case row.Opens():
			tree.moveCursor(1)
		}
	case ebiten.KeyArrowLeft:
		switch {
		case tree.showsOpen(row) && tree.filter == "":
			tree.Open(row, false)
		case row.parent != nil:
			tree.SetCursor(row.parent)
		}
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		tree.activate(row)
	case ebiten.KeyContextMenu:
		tree.context()
	case ebiten.KeyF10:
		if modifiers.Shift {
			tree.context()
		}
	}
}

// showsOpen says whether a row shows the rows under it: it is open, or
// a filter opens it.
func (tree *Tree) showsOpen(row *Row) bool {
	at := tree.lineOf(row)
	return at >= 0 && at+1 < len(tree.lines) && tree.lines[at+1].parent == row
}

// lineOf is a row's line, -1 when it doesn't show.
func (tree *Tree) lineOf(row *Row) int {
	for at, shown := range tree.lines {
		if shown == row {
			return at
		}
	}
	return -1
}

// activate acts on a row: OnActivate, or with none, it opens or folds.
func (tree *Tree) activate(row *Row) {
	if row == nil {
		return
	}
	if tree.OnActivate != nil {
		tree.OnActivate(row)
		return
	}
	if row.Opens() {
		tree.Open(row, !row.open)
	}
}

// Typed acts on a character: / starts the filter, * opens all under the
// row, - folds every row; a letter or digit jumps to the next row whose
// name starts with it, or, typed quickly after, with the letters typed.
func (tree *Tree) Typed(character rune) {
	switch character {
	case '/':
		tree.StartFilter()
		return
	case '*':
		if row := tree.Cursor(); row != nil {
			tree.OpenAll(row)
		}
		return
	case '-':
		tree.FoldAll()
		return
	}
	if !unicode.IsPrint(character) || unicode.IsSpace(character) {
		return
	}
	now := tree.clock()
	if now.Sub(tree.jumped) > jumpPause {
		tree.jump = ""
	}
	tree.jumped = now
	tree.jump += strings.ToLower(string(character))
	tree.jumpTo(tree.jump)
}

// jumpTo puts the cursor on the next row whose name starts with prefix:
// from the cursor's own row while more letters are typed, so the name
// grows, and from the row after it for a first letter, so the same
// letter steps through the names that start with it.
func (tree *Tree) jumpTo(prefix string) {
	count := len(tree.lines)
	from := tree.cursor
	if len([]rune(prefix)) == 1 {
		from++
	}
	for step := range count {
		at := (from + step) % count
		if strings.HasPrefix(strings.ToLower(tree.lines[at].cell(0).Text), prefix) {
			tree.cursor = at
			tree.keepCursorShown()
			return
		}
	}
}

// Copy copies the cursor's row, its cells between tabs, to the kit's
// clipboard, and says so.
func (tree *Tree) Copy() {
	if row := tree.Cursor(); row != nil {
		tree.kit.Copy(tree.RowText(row), tree.notices())
	}
}

func (tree *Tree) notices() *notice.Board {
	if tree.window == nil {
		return nil
	}
	return &tree.window.Notices
}

// moveCursor moves the cursor by lines.
func (tree *Tree) moveCursor(by int) {
	tree.cursor = max(0, min(tree.cursor+by, len(tree.lines)-1))
	tree.keepCursorShown()
}

// keepCursorShown scrolls the cursor's line into view.
func (tree *Tree) keepCursorShown() {
	rows := tree.pageRows()
	if tree.cursor < tree.top {
		tree.top = tree.cursor
	} else if tree.cursor >= tree.top+rows {
		tree.top = tree.cursor - rows + 1
	}
	tree.keepTopInRange()
}

// keepTopInRange keeps the first line on show where a page of lines
// still fits below it.
func (tree *Tree) keepTopInRange() {
	tree.top = max(0, min(tree.top, len(tree.lines)-tree.pageRows()))
}

// keepLeftInRange keeps the columns scrolled no further than shows the
// last one's end.
func (tree *Tree) keepLeftInRange() {
	tree.left = max(0, min(tree.left, tree.contentWidth()-tree.viewWidth()))
}

// covered says whether something lying over the tree has a point.
func (tree *Tree) covered(point stdimage.Point) bool {
	return tree.Covered != nil && tree.Covered(point) || tree.window != nil && tree.window.Covered(point)
}

// watchMouse reads this tick's mouse.
func (tree *Tree) watchMouse() {
	point := stdimage.Pt(ebiten.CursorPosition())
	outside := !point.In(tree.widget.Rect) || tree.covered(point)
	if outside && tree.pointer.resizing < 0 && !tree.downBar.Dragging() && !tree.acrossBar.Dragging() {
		tree.pointer.point = point
		return
	}
	if !outside && tree.OnPress != nil && (inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) ||
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight)) {
		tree.OnPress()
	}
	if horizontal, vertical := ebiten.Wheel(); horizontal != 0 || vertical != 0 {
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			horizontal, vertical = vertical, 0
		}
		tree.scroll(-int(math.Copysign(math.Ceil(math.Abs(vertical)), vertical)), -horizontal*40*tree.kit.Factor())
	}
	tree.Pointer(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft), inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft))
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		tree.ContextPress(point)
	}
}

// ContextPress acts on a right press: on a row, it puts the cursor there
// and tells OnContext. Not on the names, or below the rows.
func (tree *Tree) ContextPress(point stdimage.Point) {
	if tree.OnContext == nil || !point.In(tree.widget.Rect) || tree.inHeader(point) {
		return
	}
	at := tree.lineAt(point.Y)
	if at < 0 {
		return
	}
	tree.cursor = at
	tree.tellCursor()
	tree.OnContext(tree.lines[at], point)
}

// context tells OnContext of the cursor's row, as the Menu key does: the
// point is below the start of its text.
func (tree *Tree) context() {
	row := tree.Cursor()
	if tree.OnContext == nil || row == nil {
		return
	}
	tree.keepCursorShown()
	tree.tellCursor()
	line := tree.cursor - tree.top
	x := float64(tree.widget.Rect.Min.X) + tree.gutter() + 2*tree.character()
	y := float64(tree.widget.Rect.Min.Y) + float64(line+2)*tree.lineHeight()
	tree.OnContext(row, stdimage.Pt(int(x), int(y)))
}

// scroll moves the lines on show by rows, and the columns by pixels.
func (tree *Tree) scroll(rows int, pixels float64) {
	tree.top += rows
	tree.keepTopInRange()
	tree.left += pixels
	tree.keepLeftInRange()
}

// Pointer acts on the mouse: a press on a line puts the cursor there, on
// its arrow opens or folds it, and a second press soon after on the same
// line activates it. A click on a column's name sorts by it: up, down,
// then not. A press on the edge right of a name drags the column wider
// or narrower.
func (tree *Tree) Pointer(point stdimage.Point, pressed bool, released bool) {
	tree.pointer.point = point
	if tree.barDrag(point, released) {
		return
	}
	if pressed && tree.barPress(point) {
		return
	}
	if tree.pointer.resizing >= 0 {
		moved := int(math.Round(float64(point.X-tree.pointer.from) / tree.character()))
		tree.SetColumnWidth(tree.pointer.resizing, max(minWidth, tree.pointer.width+moved))
		if released {
			tree.pointer.resizing = -1
		}
		return
	}
	if pressed {
		if edge := tree.edgeAt(point); edge >= 0 {
			tree.pointer.resizing, tree.pointer.from = edge, point.X
			tree.pointer.width, _ = tree.ColumnWidth(edge)
			return
		}
		tree.press(point)
	}
	if released && tree.pointer.header {
		tree.pointer.header = false
		if column := tree.columnAt(point); column >= 0 && column == tree.pointer.pressedColumn {
			tree.cycleSort(column)
		}
	}
}

// press acts on a press on the names or a line.
func (tree *Tree) press(point stdimage.Point) {
	tree.pointer.header = false
	if !point.In(tree.widget.Rect) {
		return
	}
	if tree.inHeader(point) {
		tree.pointer.header = true
		tree.pointer.pressedColumn = tree.columnAt(point)
		return
	}
	at := tree.lineAt(point.Y)
	if at < 0 {
		return
	}
	row := tree.lines[at]
	tree.cursor = at
	if tree.onArrow(at, point) || tree.PressOpens && row.Folder && row.Opens() {
		tree.Open(row, !tree.showsOpen(row))
		tree.pointer.lastLine = -1
		return
	}
	if at == tree.pointer.lastLine && tree.pointer.ticks-tree.pointer.lastTick <= doubleClickTicks {
		tree.pointer.lastLine = -1
		tree.activate(row)
		return
	}
	tree.pointer.lastLine, tree.pointer.lastTick = at, tree.pointer.ticks
}

// cycleSort sorts by a column up, then down, then not at all.
func (tree *Tree) cycleSort(column int) {
	switch {
	case tree.sortColumn != column:
		tree.SortBy(column, false)
	case !tree.descending:
		tree.SortBy(column, true)
	default:
		tree.SortBy(-1, false)
	}
}

// SetColumnWidth gives a column a width in characters, as dragging its
// edge does, or with 0 the width its texts ask for again.
func (tree *Tree) SetColumnWidth(column int, characters int) {
	if column < 0 || column >= len(tree.columns) {
		return
	}
	if characters <= 0 {
		delete(tree.resized, column)
	} else {
		tree.resized[column] = max(minWidth, characters)
	}
	tree.fitBars()
}

// ColumnWidth is a column's width in characters, and whether it was set
// by hand rather than from its texts.
func (tree *Tree) ColumnWidth(column int) (int, bool) {
	if characters, ok := tree.resized[column]; ok {
		return characters, true
	}
	if column < len(tree.widths) {
		return tree.widths[column], false
	}
	return len([]rune(tree.columns[column].Name)) + 2, false
}
