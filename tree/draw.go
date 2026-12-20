package tree

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/widgets"
)

// geometry -----------------------------------------------------------

func (tree *Tree) lineHeight() float64 {
	metrics := (*tree.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
}

// character is a character's width; the face is monospaced.
func (tree *Tree) character() float64 { return text.Advance("0", *tree.face) }

func (tree *Tree) padding() float64 { return 8 * tree.kit.Factor() }

// gutter is the width left of the columns, for the rows' signs.
func (tree *Tree) gutter() float64 { return 2*tree.character() + tree.padding() }

// columnWidth is a column's width, its padding included.
func (tree *Tree) columnWidth(column int) float64 {
	width, _ := tree.ColumnWidth(column)
	return float64(width)*tree.character() + 2*tree.padding()
}

// columnSpan is where a column starts and ends, from the first's start,
// before scrolling.
func (tree *Tree) columnSpan(column int) (float64, float64) {
	start := 0.0
	for index := range column {
		start += tree.columnWidth(index)
	}
	return start, start + tree.columnWidth(column)
}

// contentWidth is the width of every column.
func (tree *Tree) contentWidth() float64 {
	if len(tree.columns) == 0 {
		return 0
	}
	_, end := tree.columnSpan(len(tree.columns) - 1)
	return end
}

// barSize is a scrollbar's thickness on the screen.
func (tree *Tree) barSize() int { return max(2, int(math.Round(widgets.BarSize*tree.kit.Factor()))) }

// viewWidth is the room the columns have.
func (tree *Tree) viewWidth() float64 {
	width := float64(tree.widget.Rect.Dx()) - tree.gutter()
	if tree.downShown {
		width -= float64(tree.barSize())
	}
	return width
}

// pageRows is how many lines show between the names and the footer.
func (tree *Tree) pageRows() int {
	height := float64(tree.widget.Rect.Dy()) - 2*tree.lineHeight()
	if tree.acrossShown {
		height -= float64(tree.barSize())
	}
	return max(1, int(height/tree.lineHeight()))
}

func (tree *Tree) inHeader(point stdimage.Point) bool {
	return float64(point.Y-tree.widget.Rect.Min.Y) < tree.lineHeight()
}

// lineAt is the line at y, or -1.
func (tree *Tree) lineAt(y int) int {
	row := int(math.Floor((float64(y-tree.widget.Rect.Min.Y) - tree.lineHeight()) / tree.lineHeight()))
	if row < 0 || row >= tree.pageRows() || tree.top+row >= len(tree.lines) {
		return -1
	}
	return tree.top + row
}

// columnAt is the column at a point's x, or -1 in the gutter or past the
// last column.
func (tree *Tree) columnAt(point stdimage.Point) int {
	position := float64(point.X-tree.widget.Rect.Min.X) - tree.gutter()
	if position < 0 {
		return -1
	}
	position += tree.left
	for index := range tree.columns {
		if start, end := tree.columnSpan(index); position >= start && position < end {
			return index
		}
	}
	return -1
}

// edgeAt is the column whose right edge is at a point in the names, to
// drag to resize it, or -1.
func (tree *Tree) edgeAt(point stdimage.Point) int {
	if !point.In(tree.widget.Rect) || !tree.inHeader(point) {
		return -1
	}
	position := float64(point.X-tree.widget.Rect.Min.X) - tree.gutter() + tree.left
	reach := max(3, 4*tree.kit.Factor())
	for index := len(tree.columns) - 1; index >= 0; index-- {
		if _, end := tree.columnSpan(index); math.Abs(position-end) <= reach {
			return index
		}
	}
	return -1
}

// nameStart is where a row's arrow starts, on screen, in its line.
func (tree *Tree) nameStart(row *Row) float64 {
	return float64(tree.widget.Rect.Min.X) + tree.gutter() - tree.left + tree.padding() + float64(row.depth*indent)*tree.character()
}

// onArrow says whether a point is on the arrow of the row at a line.
func (tree *Tree) onArrow(at int, point stdimage.Point) bool {
	row := tree.lines[at]
	if !row.Opens() {
		return false
	}
	start := tree.nameStart(row)
	x := float64(point.X)
	return x >= start-tree.character()/2 && x < start+1.5*tree.character()
}

// scrollbars --------------------------------------------------------

// fitBars settles which bars show.
func (tree *Tree) fitBars() {
	if tree.downBar == nil {
		tree.downBar, tree.acrossBar = tree.kit.Bar(true), tree.kit.Bar(false)
	}
	tree.downShown, tree.acrossShown = false, false
	tree.downShown = len(tree.lines) > tree.pageRows()
	tree.acrossShown = tree.contentWidth() > tree.viewWidth()
	if tree.acrossShown && !tree.downShown {
		tree.downShown = len(tree.lines) > tree.pageRows()
	}
	tree.keepLeftInRange()
	tree.keepTopInRange()
}

func (tree *Tree) footerTop() int { return tree.widget.Rect.Max.Y - int(tree.lineHeight()) }

// downSpan is the bar at the right: the lines, a page of them shown.
func (tree *Tree) downSpan() widgets.Span {
	if !tree.downShown {
		return widgets.Span{}
	}
	rect := tree.widget.Rect
	bottom := tree.footerTop()
	if tree.acrossShown {
		bottom -= tree.barSize()
	}
	track := stdimage.Rect(rect.Max.X-tree.barSize(), rect.Min.Y+int(tree.lineHeight()), rect.Max.X, bottom)
	return widgets.Span{Track: track, Total: float64(len(tree.lines)), Shown: float64(tree.pageRows()), At: float64(tree.top)}
}

// acrossSpan is the bar under the rows: the columns' width, the room
// they have shown.
func (tree *Tree) acrossSpan() widgets.Span {
	if !tree.acrossShown {
		return widgets.Span{}
	}
	rect := tree.widget.Rect
	right := rect.Max.X
	if tree.downShown {
		right -= tree.barSize()
	}
	bottom := tree.footerTop()
	track := stdimage.Rect(rect.Min.X+int(tree.gutter()), bottom-tree.barSize(), right, bottom)
	return widgets.Span{Track: track, Total: tree.contentWidth(), Shown: tree.viewWidth(), At: tree.left}
}

func (tree *Tree) onBar(point stdimage.Point) bool {
	down, across := tree.downSpan(), tree.acrossSpan()
	return down.Needed() && point.In(down.Track) || across.Needed() && point.In(across.Track)
}

// barPress acts on a press on a bar, saying whether it was one's.
func (tree *Tree) barPress(point stdimage.Point) bool {
	if at, ok := tree.downBar.Press(point, tree.downSpan()); ok {
		tree.top = int(math.Round(at))
		tree.keepTopInRange()
		return true
	}
	if at, ok := tree.acrossBar.Press(point, tree.acrossSpan()); ok {
		tree.left = at
		tree.keepLeftInRange()
		return true
	}
	return false
}

// barDrag moves the thumb held, and lets it go when released; it says
// whether one was held.
func (tree *Tree) barDrag(point stdimage.Point, released bool) bool {
	switch {
	case tree.downBar.Dragging():
		tree.top = int(math.Round(tree.downBar.Drag(point, tree.downSpan())))
		tree.keepTopInRange()
		if released {
			tree.downBar.Release()
		}
	case tree.acrossBar.Dragging():
		tree.left = tree.acrossBar.Drag(point, tree.acrossSpan())
		tree.keepLeftInRange()
		if released {
			tree.acrossBar.Release()
		}
	default:
		return false
	}
	return true
}

// drawing ------------------------------------------------------------

// Render is part of ebitenui's widget interface. Only the lines on show
// are drawn.
func (tree *Tree) Render(screen *ebiten.Image) {
	tree.widget.Render(screen)
	theme := tree.kit.Theme
	rect := tree.widget.Rect
	if rect.Empty() {
		return
	}
	tree.fitBars()
	canvas := screen.SubImage(rect).(*ebiten.Image)
	fill(canvas, rect, theme.Background)
	height := tree.lineHeight()
	left := float64(rect.Min.X) + tree.gutter()
	right := rect.Max.X
	if tree.downShown {
		right -= tree.barSize()
	}
	columns := canvas.SubImage(stdimage.Rect(int(left), rect.Min.Y, right, rect.Max.Y)).(*ebiten.Image)

	// The names, with the sort's arrow.
	fill(canvas, stdimage.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+int(height)), theme.HeaderBackground)
	for index, column := range tree.columns {
		name := column.Name
		if index == tree.sortColumn {
			name += map[bool]string{false: " ▲", true: " ▼"}[tree.descending]
		}
		tree.drawCell(columns, index, name, float64(rect.Min.Y), theme.Dim, 0)
	}
	divider := max(1, int(math.Round(tree.kit.Factor())))
	edge := tree.pointer.resizing
	if edge < 0 {
		edge = tree.edgeAt(tree.pointer.point)
	}
	if edge >= 0 {
		_, end := tree.columnSpan(edge)
		x := int(left+end-tree.left) - divider
		fill(columns, stdimage.Rect(x, rect.Min.Y, x+2*divider, rect.Min.Y+int(height)), theme.Accent)
	}

	hoverShade := tint(theme.ListFocused, theme.Background, 0.6)
	hovered := -1
	if point := tree.pointer.point; point.In(rect) && !tree.inHeader(point) && !tree.covered(point) {
		hovered = tree.lineAt(point.Y)
	}
	stripe := max(2, int(math.Round(3*tree.kit.Factor())))
	for slot := range tree.pageRows() {
		at := tree.top + slot
		if at >= len(tree.lines) {
			break
		}
		top := float64(rect.Min.Y) + float64(slot+1)*height
		band := stdimage.Rect(rect.Min.X, int(top), rect.Max.X, int(top+height))
		switch {
		case at == tree.cursor:
			fill(canvas, band, theme.ListFocused)
			fill(canvas, stdimage.Rect(rect.Min.X, band.Min.Y, rect.Min.X+stripe, band.Max.Y), theme.Accent)
		case at == hovered:
			fill(canvas, band, hoverShade)
		}
		tree.drawRow(canvas, columns, tree.lines[at], top)
	}

	tree.downBar.Draw(canvas, tree.downSpan())
	tree.acrossBar.Draw(canvas, tree.acrossSpan())
	footer := float64(rect.Max.Y) - height
	fill(canvas, stdimage.Rect(rect.Min.X, int(footer), rect.Max.X, rect.Max.Y), theme.HeaderBackground)
	tree.drawText(canvas, tree.footer(), float64(rect.Min.X)+tree.padding(), footer, theme.Dim)
}

// drawRow draws a row: its sign in the gutter, its name indented after
// its arrow, its cells, its note, and a line through them when struck.
func (tree *Tree) drawRow(canvas *ebiten.Image, columns *ebiten.Image, row *Row, top float64) {
	theme := tree.kit.Theme
	colour := theme.Text
	if row.Colour != nil {
		colour = row.Colour
	}
	if row.Sign != "" {
		tree.drawText(canvas, cut(row.Sign, 2), float64(tree.widget.Rect.Min.X)+tree.padding(), top, colour)
	}
	if row.Opens() {
		arrow := map[bool]string{false: "►", true: "▼"}[tree.showsOpen(row)]
		tree.drawText(columns, arrow, tree.nameStart(row), top, theme.Dim)
	}
	for index := range tree.columns {
		lead := 0
		if index == 0 {
			lead = row.depth*indent + 2
		}
		tree.drawCell(columns, index, row.cell(index).Text, top, colour, lead)
	}
	origin := float64(tree.widget.Rect.Min.X) + tree.gutter() - tree.left
	_, last := tree.columnSpan(len(tree.columns) - 1)
	if row.Struck {
		start := tree.nameStart(row) + 2*tree.character()
		y := tree.textTop(top) + tree.textHeight()/2
		vector.FillRect(columns, float32(start), float32(y), float32(origin+last-tree.padding()-start), float32(max(1, math.Round(tree.kit.Factor()))), colour, false)
	}
	if row.Note != "" {
		tree.drawText(columns, row.Note, origin+last+tree.padding(), top, theme.Dim)
	}
}

// drawCell draws a value in a column, after lead characters, cut to fit:
// numbers to the right, the rest to the left.
func (tree *Tree) drawCell(columns *ebiten.Image, column int, value string, top float64, colour color.Color, lead int) {
	start, end := tree.columnSpan(column)
	origin := float64(tree.widget.Rect.Min.X) + tree.gutter() - tree.left
	characters := max(1, int((end-start-2*tree.padding())/tree.character())-lead)
	value = cut(value, characters)
	x := origin + start + tree.padding() + float64(lead)*tree.character()
	if numeric(tree.columns[column].Kind) {
		x = origin + end - tree.padding() - text.Advance(value, *tree.face)
	}
	tree.drawText(columns, value, x, top, colour)
}

func numeric(kind table.Kind) bool {
	return kind == table.Integer || kind == table.Decimal || kind == table.Float
}

// footer says how many rows show, and the filter.
func (tree *Tree) footer() string {
	parts := []string{fmt.Sprintf("%d shown", len(tree.lines))}
	switch {
	case tree.filtering:
		parts = append(parts, "Filter: "+tree.filter+"│")
	case tree.filter != "":
		parts = append(parts, "Filter: "+tree.filter+" (Escape clears)")
	}
	if row := tree.Cursor(); row != nil && row.depth > 0 {
		parts = append(parts, strings.Join(tree.Path(row), " › "))
	}
	return strings.Join(parts, "  ·  ")
}

// cut shortens a value to characters, ending it with … when cut.
func cut(value string, characters int) string {
	runes := []rune(value)
	if len(runes) <= characters {
		return value
	}
	return string(runes[:max(0, characters-1)]) + "…"
}

func (tree *Tree) drawText(screen *ebiten.Image, value string, x float64, top float64, colour color.Color) {
	options := &tree.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(x), math.Round(tree.textTop(top)))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *tree.face, options)
}

// textHeight is the height of the text in a line.
func (tree *Tree) textHeight() float64 {
	metrics := (*tree.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

// textTop is where the text of a line starting at top starts, centred in
// it.
func (tree *Tree) textTop(top float64) float64 {
	return top + (tree.lineHeight()-tree.textHeight())/2
}

// tint is colour laid amount (0 to 1) of the way over background.
func tint(colour color.Color, background color.Color, amount float64) color.Color {
	top := color.NRGBAModel.Convert(colour).(color.NRGBA)
	top.A = uint8(math.Round(float64(top.A) * amount))
	return look.Over(top, background)
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
