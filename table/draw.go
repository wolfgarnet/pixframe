package table

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// geometry -----------------------------------------------------------

func (table *Table) lineHeight() float64 {
	metrics := (*table.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
}

// character is a character's width; the face is monospaced.
func (table *Table) character() float64 { return text.Advance("0", *table.face) }

func (table *Table) padding() float64 { return 8 * table.kit.Factor() }

// gutter is the width left of the columns: a row's mark, and whether it
// opens.
func (table *Table) gutter() float64 { return 4*table.character() + table.padding() }

// inMarkGutter says whether x is on the gutter's mark.
func (table *Table) inMarkGutter(x int) bool {
	return float64(x-table.widget.Rect.Min.X) < table.padding()+2*table.character()
}

// columnWidth is a column's width, its padding included.
func (table *Table) columnWidth(column int) float64 {
	width, _ := table.ColumnWidth(column)
	return float64(width)*table.character() + 2*table.padding()
}

// edgeAt is the column whose right edge is at a point in the names, to
// drag to resize it, or -1. The edge is a few pixels either side of the
// line, in the band the point's height is in.
func (table *Table) edgeAt(point stdimage.Point) int {
	if !point.In(table.widget.Rect) || !table.inHeader(point) {
		return -1
	}
	position := float64(point.X-table.widget.Rect.Min.X) - table.gutter()
	if position < 0 {
		return -1
	}
	position += table.left
	band := int(math.Floor(float64(point.Y-table.widget.Rect.Min.Y) / table.lineHeight()))
	reach := max(3, 4*table.kit.Factor())
	for index := len(table.columns) - 1; index >= 0; index-- {
		if placed, _, end := table.columnPlace(index); placed == band && math.Abs(position-end) <= reach {
			return index
		}
	}
	return -1
}

// columnSpan is where a column starts and ends in its band, from the
// band's start, before scrolling.
func (table *Table) columnSpan(column int) (float64, float64) {
	_, start, end := table.columnPlace(column)
	return start, end
}

// columnPlace is a column's band, and where it starts and ends in it. Not
// wrapped, every column is in band 0, one after the other. Wrapped, a
// column that would pass the width starts the next band, and one wider
// than the width is cut to it.
func (table *Table) columnPlace(column int) (int, float64, float64) {
	available := table.viewWidth()
	wrapping := table.wrap && available > 0
	band, start := 0, 0.0
	for index := range column + 1 {
		width := table.columnWidth(index)
		if wrapping {
			width = min(width, available)
			if start > 0 && start+width > available {
				band, start = band+1, 0
			}
		}
		if index == column {
			return band, start, start + width
		}
		start += width
	}
	return band, start, start
}

// bands is how many lines a row takes: one, or with the columns wrapped
// as many as they need.
func (table *Table) bands() int {
	if len(table.columns) == 0 {
		return 1
	}
	band, _, _ := table.columnPlace(len(table.columns) - 1)
	return band + 1
}

// slotHeight is the height of a line of the table: a row, a group's
// header, an open row's field, or the names, each with every band.
func (table *Table) slotHeight() float64 { return float64(table.bands()) * table.lineHeight() }

// contentWidth is the width of every column.
func (table *Table) contentWidth() float64 {
	_, end := table.columnSpan(len(table.columns) - 1)
	return end
}

// pageRows is how many lines show between the names and the footer.
func (table *Table) pageRows() int {
	height := float64(table.widget.Rect.Dy()) - table.lineHeight()
	if table.acrossShown {
		height -= float64(table.barSize())
	}
	return max(1, int(height/table.slotHeight())-1)
}

func (table *Table) inHeader(point stdimage.Point) bool {
	return float64(point.Y-table.widget.Rect.Min.Y) < table.slotHeight()
}

// lineAt is the line at y, or -1.
func (table *Table) lineAt(y int) int {
	row := int(math.Floor((float64(y-table.widget.Rect.Min.Y) - table.slotHeight()) / table.slotHeight()))
	if row < 0 || row >= table.pageRows() || table.top+row >= len(table.lines) {
		return -1
	}
	return table.top + row
}

// columnAt is the column at a point, in the band its height is in, or -1
// in the gutter or past the band's last column.
func (table *Table) columnAt(point stdimage.Point) int {
	position := float64(point.X-table.widget.Rect.Min.X) - table.gutter()
	if position < 0 {
		return -1
	}
	position += table.left
	inSlot := math.Mod(float64(point.Y-table.widget.Rect.Min.Y), table.slotHeight())
	band := int(math.Floor(inSlot / table.lineHeight()))
	for index := range table.columns {
		if placed, start, end := table.columnPlace(index); placed == band && position >= start && position < end {
			return index
		}
	}
	return -1
}

// drawing ------------------------------------------------------------

// Render is part of ebitenui's widget interface. Only the lines on show
// are drawn.
func (table *Table) Render(screen *ebiten.Image) {
	table.widget.Render(screen)
	theme := table.kit.Theme
	rect := table.widget.Rect
	if rect.Empty() {
		return
	}
	table.fitBars()
	canvas := screen.SubImage(rect).(*ebiten.Image)
	fill(canvas, rect, theme.Background)
	height := table.slotHeight()
	left := float64(rect.Min.X) + table.gutter()
	wrapped := table.bands() > 1
	divider := max(1, int(math.Round(table.kit.Factor())))
	right := rect.Max.X
	if table.downShown {
		right -= table.barSize()
	}
	columns := canvas.SubImage(stdimage.Rect(int(left), rect.Min.Y, right, rect.Max.Y)).(*ebiten.Image)

	// The names, with the sort's arrow.
	fill(canvas, stdimage.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+int(height)), theme.HeaderBackground)
	for index, column := range table.columns {
		name := column.Name
		if at := table.sortOf(index); at >= 0 {
			name += map[bool]string{false: " ▲", true: " ▼"}[table.sorts[at].Descending]
			// With more than one, each says its turn.
			if len(table.sorts) > 1 {
				name += strconv.Itoa(at + 1)
			}
		}
		colour := theme.Dim
		if index == table.groupColumn {
			colour = theme.Strong
		}
		table.drawCell(columns, index, name, float64(rect.Min.Y), colour, false)
	}
	// The edge under the mouse, or being dragged, is lit, so it is seen
	// to be one.
	edge := table.pointer.resizing
	if edge < 0 {
		edge = table.edgeAt(table.pointer.point)
	}
	if edge >= 0 {
		placed, _, end := table.columnPlace(edge)
		x := int(left+end-table.left) - divider
		top := rect.Min.Y + int(float64(placed)*table.lineHeight())
		fill(columns, stdimage.Rect(x, top, x+2*divider, top+int(table.lineHeight())), theme.Accent)
	}

	table.drawColumnsIcon(canvas)

	// Shades of the theme's own colours, faint over the window's: every
	// other row, and the row under the mouse.
	zebra := tint(theme.Raised, theme.Background, 0.45)
	hoverShade := tint(theme.ListFocused, theme.Background, 0.6)
	hoverLine, hoverColumn := table.hovered()
	stripe := float64(max(2, int(math.Round(3*table.kit.Factor()))))
	for row := range table.pageRows() {
		at := table.top + row
		if at >= len(table.lines) {
			break
		}
		top := float64(rect.Min.Y) + float64(row+1)*height
		band := stdimage.Rect(rect.Min.X, int(top), rect.Max.X, int(top+height))
		current := table.lines[at]
		switch {
		case current.kind == groupLine:
			// A bar with a line above, so a group reads as a section.
			fill(canvas, band, theme.HeaderBackground)
			fill(canvas, stdimage.Rect(rect.Min.X, band.Min.Y, rect.Max.X, band.Min.Y+divider), theme.Border)
			fill(canvas, stdimage.Rect(rect.Min.X, band.Min.Y, rect.Min.X+int(stripe), band.Max.Y), theme.Accent)
		case table.marked[current.row]:
			fill(canvas, band, theme.ListMark)
		case table.sameLine(at, hoverLine):
			fill(canvas, band, hoverShade)
		case current.stripe:
			fill(canvas, band, zebra)
		}
		marked := current.kind != groupLine && table.marked[current.row]
		if table.sameLine(at, table.cursor) {
			// On a marked row the cursor is a frame, so the mark shows
			// under it the moment it is made.
			if !marked {
				fill(canvas, band, theme.ListFocused)
			}
			if table.cell >= 0 && current.kind == rowLine {
				placed, start, end := table.columnPlace(table.cell)
				cellTop := band.Min.Y + int(float64(placed)*table.lineHeight())
				fill(columns, stdimage.Rect(int(left+start-table.left), cellTop, int(left+end-table.left), cellTop+int(table.lineHeight())), theme.ListSelected)
			}
			if marked {
				frame(canvas, band, max(1, int(math.Round(2*table.kit.Factor()))), theme.Accent)
			}
			fill(canvas, stdimage.Rect(rect.Min.X, band.Min.Y, rect.Min.X+int(stripe), band.Max.Y), theme.Accent)
		}
		switch current.kind {
		case rowLine:
			hoveredColumn := -1
			if at == hoverLine {
				hoveredColumn = hoverColumn
			}
			table.drawRow(canvas, columns, current, top, hoveredColumn)
			if iconLine, iconColumn, box := table.copyIcon(); iconLine == at && !box.Empty() {
				paper := theme.Background
				switch {
				case at == table.cursor && table.cell == iconColumn:
					paper = theme.ListSelected
				case marked:
					paper = theme.ListMark
				case at == table.cursor:
					paper = theme.ListFocused
				}
				widgets.DrawCopyIcon(columns, box, theme.Accent, paper, table.kit.Factor())
			}
		case groupLine:
			table.drawGroup(canvas, columns, current, top)
		case detailLine:
			table.drawField(columns, current, top, at == hoverLine)
		}
		if wrapped {
			// A line between rows, as a row's bands are more than one line.
			fill(canvas, stdimage.Rect(rect.Min.X, band.Max.Y-divider, rect.Max.X, band.Max.Y), theme.Border)
		}
	}

	table.drawBars(canvas)
	footer := float64(rect.Max.Y) - table.lineHeight()
	fill(canvas, stdimage.Rect(rect.Min.X, int(footer), rect.Max.X, rect.Max.Y), theme.HeaderBackground)
	table.drawText(canvas, table.footer(), float64(rect.Min.X)+table.padding(), footer, theme.Dim, text.AlignStart)
	if table.window == nil || table.window.TopOverlay() == nil {
		table.tip.Draw(table.kit, table.clock())
	}
}

// columnsIcon is the box of the icon that picks the columns, at the
// right end of the names' first line, left of the bar that scrolls the
// lines; empty without OnColumns.
func (table *Table) columnsIcon() stdimage.Rectangle {
	rect := table.widget.Rect
	if table.OnColumns == nil || rect.Empty() {
		return stdimage.Rectangle{}
	}
	right := rect.Max.X
	if table.downShown {
		right -= table.barSize()
	}
	size := int(table.lineHeight())
	return stdimage.Rect(right-size, rect.Min.Y, right, rect.Min.Y+size)
}

// onColumnsIcon says whether a point is on the icon that picks the
// columns.
func (table *Table) onColumnsIcon(point stdimage.Point) bool {
	box := table.columnsIcon()
	return !box.Empty() && point.In(box) && !table.covered(point)
}

// drawColumnsIcon draws the icon that picks the columns: three lines, as
// a list, over the names' end, lit under the mouse.
func (table *Table) drawColumnsIcon(canvas *ebiten.Image) {
	box := table.columnsIcon()
	if box.Empty() {
		return
	}
	theme := table.kit.Theme
	divider := max(1, int(math.Round(table.kit.Factor())))
	paper, ink := theme.HeaderBackground, theme.Dim
	if table.onColumnsIcon(table.pointer.point) {
		paper, ink = theme.ListFocused, theme.Accent
	}
	fill(canvas, box, paper)
	fill(canvas, stdimage.Rect(box.Min.X, box.Min.Y, box.Min.X+divider, box.Max.Y), theme.Border)
	side := float64(box.Dy())
	left, right := float64(box.Min.X)+side*0.3, float64(box.Max.X)-side*0.3
	thickness := max(1, int(math.Round(1.5*table.kit.Factor())))
	for _, at := range []float64{0.32, 0.5, 0.68} {
		top := box.Min.Y + int(side*at) - thickness/2
		fill(canvas, stdimage.Rect(int(left), top, int(right), top+thickness), ink)
	}
}

// drawRow draws a row: its mark and whether it opens in the gutter, then
// its cells, links in the link colour and underlined under the mouse:
// hovered is the column the mouse is on, -1 for none.
func (table *Table) drawRow(canvas *ebiten.Image, columns *ebiten.Image, current line, top float64, hovered int) {
	theme := table.kit.Theme
	left := float64(table.widget.Rect.Min.X) + table.padding()
	if table.marked[current.row] {
		table.drawText(canvas, "●", left, top, theme.CheckMark, text.AlignStart)
	}
	if table.rows[current.row].Detail != nil {
		_, open := table.expanded[current.row]
		table.drawText(canvas, map[bool]string{false: "►", true: "▼"}[open], left+2*table.character(), top, theme.Dim, text.AlignStart)
	}
	for index := range table.columns {
		link := table.link(current.row, index) != nil
		cell := table.cellOf(current.row, index)
		table.drawTaggedCell(columns, index, cell.Tags, cell.Text, top, table.cellColour(cell, link), link && index == hovered)
	}
}

// cellColour is the colour a cell's text is drawn in: the warning colour
// for a warned cell, else the link colour for a link, else the text's.
func (table *Table) cellColour(cell Cell, link bool) color.Color {
	theme := table.kit.Theme
	switch {
	case cell.Warn:
		return theme.WarningColour()
	case link:
		return theme.Link
	}
	return theme.Text
}

// drawGroup draws a group's header: whether it is open, the column and
// its text, and the count, from the gutter on and not scrolled away; then
// its sums under their columns.
func (table *Table) drawGroup(canvas *ebiten.Image, columns *ebiten.Image, current line, top float64) {
	theme := table.kit.Theme
	left := float64(table.widget.Rect.Min.X) + table.padding()
	sign := map[bool]string{false: "▼ ", true: "► "}[table.folded[current.group]]
	table.drawText(canvas, sign+table.groupLabel(current), left, top, theme.Strong, text.AlignStart)
	for index, sum := range current.sums {
		table.drawCell(columns, index, table.sumText(index, sum), top, theme.Strong, false)
	}
}

// drawField draws a line of an open row's field, under the first column:
// the label on its first line, and its link underlined when the mouse is
// on the line.
func (table *Table) drawField(columns *ebiten.Image, current line, top float64, hovered bool) {
	theme := table.kit.Theme
	origin := float64(table.widget.Rect.Min.X) + table.gutter() - table.left + table.padding()
	if current.first {
		table.drawText(columns, cut(current.field.Label, current.labels-labelGap), origin, top, theme.Dim, text.AlignStart)
	}
	colour := theme.Text
	if current.field.Link != nil {
		colour = theme.Link
	}
	valueLeft := origin + float64(current.labels)*table.character()
	value := current.text
	if current.first && len(current.field.Tags) > 0 {
		var spans []widgets.TagSpan
		spans, value = widgets.SplitTags(value, current.field.Tags)
		valueLeft = table.drawTags(columns, spans, valueLeft, top)
	}
	table.drawText(columns, value, valueLeft, top, colour, text.AlignStart)
	if current.field.Link != nil && hovered {
		table.underline(columns, valueLeft, top, text.Advance(value, *table.face))
	}
}

// sameLine says whether line at is other, or a line of the same open
// field: a wrapped value lights up whole under the cursor and the mouse.
func (table *Table) sameLine(at int, other int) bool {
	if at == other {
		return true
	}
	if at < 0 || other < 0 || at >= len(table.lines) || other >= len(table.lines) {
		return false
	}
	this, that := table.lines[at], table.lines[other]
	return this.kind == detailLine && that.kind == detailLine && this.row == that.row && this.fieldIndex == that.fieldIndex
}

// An open row's labels take the characters of its longest label and a
// gap, at least minimumLabelColumns and at most a third of the table's
// width, so long labels don't run into their values and short ones line
// up as before. A label past the third is cut.
const (
	minimumLabelColumns = 24
	labelGap            = 2
)

// labelColumns are the characters an open row's labels take before its
// values start.
func (table *Table) labelColumns(fields []detail.Field) int {
	columns := minimumLabelColumns
	for _, field := range fields {
		columns = max(columns, len([]rune(field.Label))+labelGap)
	}
	if table.wrappedAt > 0 {
		columns = min(columns, max(minimumLabelColumns, table.wrappedAt/3))
	}
	return columns
}

// textColumns are the characters an open row's label and value have
// together: the table's width past the gutter, 0 while the table has no
// place.
func (table *Table) textColumns() int {
	width := float64(table.widget.Rect.Dx()) - table.gutter() - 2*table.padding()
	if table.widget.Rect.Empty() || width <= 0 {
		return 0
	}
	return max(1, int(width/table.character()))
}

// fieldLines are an open row's value as the lines it shows on: broken at
// its line breaks, and wrapped between words to the width rebuild found
// past the row's labels. A word longer than that stays whole.
func (table *Table) fieldLines(value string, labels int) []string {
	columns := 0
	if table.wrappedAt > 0 {
		columns = max(1, table.wrappedAt-labels)
	}
	var lines []string
	for _, paragraph := range strings.Split(value, "\n") {
		if columns == 0 {
			lines = append(lines, paragraph)
			continue
		}
		lines = append(lines, strings.Split(widgets.WrapWords(paragraph, float64(columns)*table.character()+0.5, *table.face), "\n")...)
	}
	return lines
}

// drawCell draws a value in a column, cut to fit: numbers to the right,
// the rest to the left; underlined says to underline it, as a link under
// the mouse.
func (table *Table) drawCell(columns *ebiten.Image, column int, value string, top float64, colour color.Color, underlined bool) {
	band, start, end := table.columnPlace(column)
	top += float64(band) * table.lineHeight()
	origin := float64(table.widget.Rect.Min.X) + table.gutter() - table.left
	characters := max(1, int((end-start-2*table.padding())/table.character()))
	value = cut(value, characters)
	width := text.Advance(value, *table.face)
	x := origin + start + table.padding()
	if table.columns[column].Kind.numeric() {
		x = origin + end - table.padding() - width
	}
	table.drawText(columns, value, x, top, colour, text.AlignStart)
	if underlined {
		table.underline(columns, x, top, width)
	}
}

// drawTaggedCell draws a cell's tags, the names in the tag colour, then its
// value as drawCell does, the two cut together to the column; only the
// value is underlined.
func (table *Table) drawTaggedCell(columns *ebiten.Image, column int, tags []string, value string, top float64, colour color.Color, underlined bool) {
	if len(tags) == 0 {
		table.drawCell(columns, column, value, top, colour, underlined)
		return
	}
	band, start, end := table.columnPlace(column)
	top += float64(band) * table.lineHeight()
	origin := float64(table.widget.Rect.Min.X) + table.gutter() - table.left
	characters := max(1, int((end-start-2*table.padding())/table.character()))
	whole := cut(widgets.TagsPrefix(tags)+value, characters)
	width := text.Advance(whole, *table.face)
	x := origin + start + table.padding()
	if table.columns[column].Kind.numeric() {
		x = origin + end - table.padding() - width
	}
	spans, rest := widgets.SplitTags(whole, tags)
	valueLeft := table.drawTags(columns, spans, x, top)
	table.drawText(columns, rest, valueLeft, top, colour, text.AlignStart)
	if underlined && rest != "" {
		table.underline(columns, valueLeft, top, text.Advance(rest, *table.face))
	}
}

// drawTags draws tags' runs from x, the names in the tag colour and their
// brackets and commas in the text colour, even in a link, and returns
// where they end.
func (table *Table) drawTags(canvas *ebiten.Image, spans []widgets.TagSpan, x float64, top float64) float64 {
	for _, span := range spans {
		ink := table.kit.Theme.Text
		if span.Tag {
			ink = table.kit.Theme.TagColour()
		}
		table.drawText(canvas, span.Text, x, top, ink, text.AlignStart)
		x += text.Advance(span.Text, *table.face)
	}
	return x
}

// groupLabel says what a group is: GroupLabel's text when it gives one,
// else "Market: North · 12 rows".
func (table *Table) groupLabel(current line) string {
	if table.GroupLabel != nil {
		if label := table.GroupLabel(current.group, current.rows); label != "" {
			return label
		}
	}
	column := table.columns[table.groupColumn].Name
	value := current.group
	if value == "" {
		value = "(none)"
	}
	rows := "rows"
	if current.count == 1 {
		rows = "row"
	}
	return fmt.Sprintf("%s: %s · %d %s", column, value, current.count, rows)
}

// footer says how many rows there are, shown and marked, and the filters.
func (table *Table) footer() string {
	parts := []string{fmt.Sprintf("%d rows", len(table.rows))}
	if len(table.shown) != len(table.rows) {
		parts[0] = fmt.Sprintf("%d of %d rows", len(table.shown), len(table.rows))
	}
	if marked := len(table.marked); marked > 0 {
		parts = append(parts, fmt.Sprintf("%d marked", marked))
	}
	if table.onlyMarked {
		parts = append(parts, "only marked shown (m shows all)")
	}
	switch {
	case table.filtering:
		parts = append(parts, "Filter: "+table.filter+"│")
	case table.filter != "":
		parts = append(parts, "Filter: "+table.filter+" (Escape clears)")
	}
	if names := table.filteredColumns(); len(names) > 0 {
		parts = append(parts, "Filtered by "+strings.Join(names, ", ")+" (f changes, Escape clears)")
	}
	if table.rowFilter.Keep != nil {
		parts = append(parts, table.rowFilter.Name+" (Escape clears)")
	}
	if sums := table.sumsText(); sums != "" {
		parts = append(parts, sums)
	}
	return strings.Join(parts, "  ·  ")
}

// sumsText totals each Sum column over the marked rows shown, or over every
// row shown when none is marked, so a filter and marks pick what is added
// up. It is empty for a table with no Sum column or nothing to add.
func (table *Table) sumsText() string {
	rows, label := table.Marked(), "Sum of marked: "
	if len(rows) == 0 {
		rows, label = table.shown, "Sum: "
	}
	if len(rows) == 0 {
		return ""
	}
	var sums []string
	for index, column := range table.columns {
		if !column.Sum || !column.Kind.numeric() {
			continue
		}
		total := 0.0
		for _, row := range rows {
			total += table.cellOf(row, index).Number
		}
		sums = append(sums, column.Name+" "+table.sumText(index, total))
	}
	if len(sums) == 0 {
		return ""
	}
	return label + strings.Join(sums, ", ")
}

// cut shortens a value to characters, ending it with … when cut.
func cut(value string, characters int) string {
	runes := []rune(value)
	if len(runes) <= characters {
		return value
	}
	return string(runes[:max(0, characters-1)]) + "…"
}

func (table *Table) underline(screen *ebiten.Image, x float64, top float64, width float64) {
	y := table.textTop(top) + table.textHeight()
	vector.FillRect(screen, float32(x), float32(y), float32(width), float32(max(1, math.Round(table.kit.Factor()))), table.kit.Theme.Link, false)
}

func (table *Table) drawText(screen *ebiten.Image, value string, x float64, top float64, colour color.Color, align text.Align) {
	options := &table.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(x), math.Round(table.textTop(top)))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	options.PrimaryAlign = align
	text.Draw(screen, value, *table.face, options)
}

// textHeight is the height of the text in a line.
func (table *Table) textHeight() float64 {
	metrics := (*table.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

// textTop is where the text of a line starting at top starts, centred in
// it.
func (table *Table) textTop(top float64) float64 {
	return top + (table.lineHeight()-table.textHeight())/2
}

// frame draws a rectangle's edge, width wide, inside it.
func frame(screen *ebiten.Image, rect stdimage.Rectangle, width int, colour color.Color) {
	fill(screen, stdimage.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+width), colour)
	fill(screen, stdimage.Rect(rect.Min.X, rect.Max.Y-width, rect.Max.X, rect.Max.Y), colour)
	fill(screen, stdimage.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+width, rect.Max.Y), colour)
	fill(screen, stdimage.Rect(rect.Max.X-width, rect.Min.Y, rect.Max.X, rect.Max.Y), colour)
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
