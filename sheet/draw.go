package sheet

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/datepicker"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

func (sheet *Sheet) scale() float64 { return max(sheet.kit.Factor(), 1) }

func (sheet *Sheet) lineHeight() float64 {
	metrics := (*sheet.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
}

func (sheet *Sheet) textHeight() float64 {
	metrics := (*sheet.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

func (sheet *Sheet) character() float64 { return text.Advance("0", *sheet.mono) }

// inset is the space left of text in its cell.
func (sheet *Sheet) inset() float64 { return 6 * sheet.scale() }

// rowHeight is a row's height without a problem under it.
func (sheet *Sheet) rowHeight() int { return int(sheet.lineHeight() + 4*sheet.scale()) }

// barWidth is the modified mark's bar at a row's left edge.
func (sheet *Sheet) barWidth() int { return max(2, int(3*sheet.scale())) }

// height is a row's height: with its problem under it, when it has one.
func (sheet *Sheet) height(index int) int {
	height := sheet.rowHeight()
	if sheet.entries[index].problem != "" {
		height += int(sheet.lineHeight())
	}
	return height
}

// contentHeight is all the rows' height.
func (sheet *Sheet) contentHeight() int {
	total := 0
	for index := range sheet.entries {
		total += sheet.height(index)
	}
	return total
}

// helpHeight is the help's room at the sheet's foot.
func (sheet *Sheet) helpHeight() int {
	return int(float64(max(1, sheet.helpLines))*sheet.lineHeight() + 2*sheet.scale())
}

// findHeight is the find field's room at the sheet's head.
func (sheet *Sheet) findHeight() int { return sheet.rowHeight() + int(2*sheet.scale()) }

// findBox is the find field.
func (sheet *Sheet) findBox() stdimage.Rectangle {
	rect := sheet.widget.Rect
	gap := int(3 * sheet.scale())
	return stdimage.Rect(rect.Min.X+gap, rect.Min.Y+gap, rect.Max.X-gap, rect.Min.Y+sheet.findHeight()-gap)
}

// area is where the rows are: the sheet less its find field and help
// line.
func (sheet *Sheet) area() stdimage.Rectangle {
	rect := sheet.widget.Rect
	top := min(rect.Max.Y, rect.Min.Y+sheet.findHeight())
	return stdimage.Rect(rect.Min.X, top, rect.Max.X, max(top, rect.Max.Y-sheet.helpHeight()))
}

// indent is how far a row is set in under its group.
func (sheet *Sheet) indent(depth int) float64 { return float64(depth) * 14 * sheet.scale() }

// marker is a group's fold marker.
func marker(open bool) string {
	if open {
		return "▼"
	}
	return "►"
}

// removeBox is an item heading's "×", which removes it.
func (sheet *Sheet) removeBox(index int) stdimage.Rectangle {
	row := sheet.rowBox(index)
	size := sheet.rowHeight()
	right := row.Max.X - int(sheet.inset())
	return stdimage.Rect(right-size, row.Min.Y, right, row.Min.Y+size)
}

// removable says whether a row is an item with a "×".
func (sheet *Sheet) removable(index int) bool {
	return index >= 0 && index < len(sheet.entries) && sheet.entries[index].item() && !sheet.entries[index].parent.ReadOnly
}

// nameWidth is the names' column: as wide as the longest, within a
// pane's and two fifths of the sheet.
func (sheet *Sheet) nameWidth() int {
	widest := 0.0
	for _, entry := range sheet.entries {
		// A heading spans its row, so its name needn't fit the column.
		if !entry.folds() && !entry.adder {
			widest = max(widest, sheet.indent(entry.depth)+text.Advance(entry.label()+" •", *sheet.face))
		}
	}
	floor := float64(widgets.PropertyNameWidth) * sheet.scale()
	ceiling := max(floor, float64(sheet.widget.Rect.Dx())*2/5)
	return int(min(max(widest+3*sheet.inset(), floor), ceiling))
}

// top is a row's top on the screen, scrolled.
func (sheet *Sheet) top(index int) int {
	y := sheet.area().Min.Y - sheet.offset
	for at := range index {
		y += sheet.height(at)
	}
	return y
}

// rowBox is a row's whole box; valueBox its value's cell.
func (sheet *Sheet) rowBox(index int) stdimage.Rectangle {
	area := sheet.area()
	top := sheet.top(index)
	right := area.Max.X
	if sheet.contentHeight() > area.Dy() {
		right -= sheet.barSize() // the bar's room
	}
	return stdimage.Rect(area.Min.X, top, right, top+sheet.height(index))
}

// barSize is the scrollbar's thickness on the screen.
func (sheet *Sheet) barSize() int { return max(2, int(math.Round(widgets.BarSize*sheet.scale()))) }

// span is what the scrollbar shows: the rows' height, the room for them,
// and how far they are scrolled.
func (sheet *Sheet) span() widgets.Span {
	area := sheet.area()
	if sheet.contentHeight() <= area.Dy() {
		return widgets.Span{}
	}
	return widgets.Span{Track: stdimage.Rect(area.Max.X-sheet.barSize(), area.Min.Y, area.Max.X, area.Max.Y),
		Total: float64(sheet.contentHeight()), Shown: float64(area.Dy()), At: float64(sheet.offset)}
}

func (sheet *Sheet) valueBox(index int) stdimage.Rectangle {
	row := sheet.rowBox(index)
	return stdimage.Rect(row.Min.X+sheet.nameWidth(), row.Min.Y, row.Max.X-int(sheet.inset()), row.Min.Y+sheet.rowHeight())
}

// fieldBox is the open field, in its row's value cell, clear of a date's
// calendar button.
func (sheet *Sheet) fieldBox(index int) stdimage.Rectangle {
	cell := sheet.valueBox(index)
	if calendar := sheet.calendarBox(index); !calendar.Empty() {
		cell.Max.X = calendar.Min.X
	}
	return cell.Inset(int(2 * sheet.scale()))
}

// listBox is the open list: under its row's value, or over it where there
// is no room below.
func (sheet *Sheet) listBox() stdimage.Rectangle {
	if sheet.dropped < 0 {
		return stdimage.Rectangle{}
	}
	cell := sheet.valueBox(sheet.dropped)
	height := int(float64(len(sheet.entries[sheet.dropped].Choices)) * sheet.lineHeight())
	box := stdimage.Rect(cell.Min.X, cell.Max.Y, cell.Max.X, cell.Max.Y+height)
	if box.Max.Y > sheet.widget.Rect.Max.Y && cell.Min.Y-height >= sheet.widget.Rect.Min.Y {
		box = stdimage.Rect(cell.Min.X, cell.Min.Y-height, cell.Max.X, cell.Min.Y)
	}
	return box
}

// optionAt is the option of the open list at a point, or -1.
func (sheet *Sheet) optionAt(point stdimage.Point) int {
	box := sheet.listBox()
	if !point.In(box) {
		return -1
	}
	return min(int(float64(point.Y-box.Min.Y)/sheet.lineHeight()), len(sheet.entries[sheet.dropped].Choices)-1)
}

// rowAt is the row at a point, or -1.
func (sheet *Sheet) rowAt(point stdimage.Point) int {
	if !point.In(sheet.area()) {
		return -1
	}
	for index := range sheet.entries {
		if point.In(sheet.rowBox(index)) {
			return index
		}
	}
	return -1
}

// pageRows is about how many rows fit, for page up and down.
func (sheet *Sheet) pageRows() int { return sheet.area().Dy() / max(1, sheet.rowHeight()) }

// keepShown scrolls so a row shows.
func (sheet *Sheet) keepShown(index int) {
	area := sheet.area()
	if area.Empty() {
		return
	}
	box := sheet.rowBox(index)
	switch {
	case box.Min.Y < area.Min.Y:
		sheet.offset -= area.Min.Y - box.Min.Y
	case box.Max.Y > area.Max.Y:
		sheet.offset += box.Max.Y - area.Max.Y
	}
	sheet.clampOffset()
}

// Scroll moves the rows by pixels, down for more, within them.
func (sheet *Sheet) Scroll(pixels int) {
	sheet.offset += pixels
	sheet.clampOffset()
}

func (sheet *Sheet) clampOffset() {
	sheet.measure()
	sheet.offset = min(max(sheet.offset, 0), max(0, sheet.contentHeight()-sheet.area().Dy()))
}

// kindHint says what a row's value is, for the help line.
func kindHint(row Row) string {
	bounds := ""
	if row.bounded() {
		bounds = " from " + strconv.FormatFloat(row.Min, 'f', -1, 64) + " to " + strconv.FormatFloat(row.Max, 'f', -1, 64)
	}
	switch row.Kind {
	case Integer:
		return "A whole number" + bounds
	case Decimal:
		if bounds != "" {
			return "A number" + bounds
		}
		return "A number, as 12.50"
	case Slider:
		return "A number" + bounds + ", in steps of " + strconv.FormatFloat(row.step(), 'f', -1, 64) + "; ← → move it"
	case Duration:
		return "A duration, as 20s or 1m30s"
	case Colour:
		return "A colour, as #rrggbb; Enter picks it by eye"
	case Date:
		return "A date, as 2026-12-10"
	case ID:
		return "An ID, without spaces"
	case Choice:
		return "One of " + strings.Join(row.Choices, ", ")
	case Checklist:
		return "Any of " + strings.Join(row.Choices, ", ")
	case Toggle:
		return "Yes or no"
	}
	return ""
}

// structureHint says what a group, a list, an item or "+ Add" is, for the
// help line.
func structureHint(each *entry) string {
	switch {
	case each.adder:
		return "Adds an item to " + each.parent.label()
	case each.item():
		if each.parent.ReadOnly {
			return each.summary()
		}
		return each.summary() + "; Delete removes it"
	case each.Kind == Group:
		return each.summary() + "; Enter or ← → fold"
	case each.Kind == List:
		return each.summary() + "; Enter or ← → fold"
	}
	return ""
}

// helped is the row the help is about: the one under the mouse, or the
// marked one, or -1.
func (sheet *Sheet) helped() int {
	if sheet.hovered >= 0 {
		return sheet.hovered
	}
	return sheet.marked
}

// Help is what the help at the foot says: the row under the mouse's, or the
// marked row's, description and what its value is.
func (sheet *Sheet) Help() string {
	if index := sheet.helped(); index >= 0 {
		return helpOf(sheet.entries[index])
	}
	return ""
}

func helpOf(marked *entry) string {
	row := marked.Row
	var parts []string
	if row.Description != "" {
		parts = append(parts, row.Description)
	}
	if marked.folds() || marked.adder {
		return strings.Join(append(parts, structureHint(marked)), " · ")
	}
	if hint := kindHint(row); hint != "" {
		parts = append(parts, hint)
	}
	if row.Required {
		parts = append(parts, "needed")
	}
	switch {
	case row.Inherits != nil && row.Value == "":
		parts = append(parts, "from "+row.Inherits.From+" until overridden")
	case row.Inherits != nil && !row.ReadOnly:
		parts = append(parts, "its own; Delete resets it to "+row.Inherits.From+"'s")
	case row.Fallback != "" && row.Value == "":
		parts = append(parts, "not set, it is "+row.Fallback)
	case row.Fallback != "" && !row.ReadOnly && !row.Required:
		parts = append(parts, "Delete unsets it")
	}
	if row.ReadOnly {
		parts = append(parts, "shown only")
	}
	return strings.Join(parts, " · ")
}

// shown is a row's value as its cell reads, and whether it is a hint
// rather than a value.
func shown(row Row) (string, bool) {
	switch {
	case row.Kind == Checklist:
		picked := form.Values{"": row.Value}.Picked("")
		switch len(picked) {
		case 0:
			return "none", true
		case len(row.Choices):
			return fmt.Sprintf("all %d", len(picked)), false
		}
		return strings.Join(picked, ", "), false
	case row.Value == "" && row.Hint != "":
		return row.Hint, true
	}
	return row.Value, false
}

// Render draws the rows, the open field or list, and the help line.
func (sheet *Sheet) Render(screen *ebiten.Image) {
	rect := sheet.widget.Rect
	if rect.Empty() {
		return
	}
	theme := sheet.kit.Theme
	sheet.clampOffset()
	fill(screen, rect, theme.Background)
	area := sheet.area()
	canvas := screen.SubImage(area).(*ebiten.Image)
	border := max(1, int(math.Round(sheet.scale())))
	for index := range sheet.entries {
		box := sheet.rowBox(index)
		if box.Max.Y < area.Min.Y || box.Min.Y > area.Max.Y {
			continue
		}
		sheet.drawRow(canvas, index, box, border)
	}
	if sheet.editing >= 0 {
		sheet.drawField(canvas, border)
	}
	sheet.bar.Draw(screen, sheet.span())
	if len(sheet.entries) == 0 && sheet.Query() != "" {
		sheet.drawText(canvas, "Nothing has “"+sheet.Query()+"” in its name", *sheet.face,
			float64(area.Min.X)+sheet.inset(), float64(area.Min.Y)+2*sheet.scale(), theme.Dim)
	}
	sheet.drawFind(screen, border)
	help := stdimage.Rect(rect.Min.X, area.Max.Y, rect.Max.X, rect.Max.Y)
	sheet.drawHelp(screen, help, border)
	if sheet.dropped >= 0 {
		sheet.drawList(screen, border)
	}
}

// drawRow draws a row: its lit background, its modified bar, its name,
// its value, a line under it, and its problem.
func (sheet *Sheet) drawRow(canvas *ebiten.Image, index int, box stdimage.Rectangle, border int) {
	theme := sheet.kit.Theme
	entry := sheet.entries[index]
	top := float64(box.Min.Y) + 2*sheet.scale()
	switch {
	case index == sheet.marked && sheet.focused:
		fill(canvas, box, theme.ListSelected)
	case index == sheet.marked || index == sheet.hovered:
		fill(canvas, box, theme.Raised)
	}
	// A folded group shows what is modified in it.
	modified := entry.modified() || entry.folds() && !entry.open && entry.holdsModified()
	if modified {
		fill(canvas, stdimage.Rect(box.Min.X, box.Min.Y, box.Min.X+sheet.barWidth(), box.Max.Y), theme.Accent)
	}
	nameLeft := float64(box.Min.X) + sheet.inset() + float64(sheet.barWidth()) + sheet.indent(entry.depth)
	if entry.folds() || entry.adder {
		sheet.drawHeading(canvas, index, box, nameLeft, top, modified, border)
		return
	}
	nameColour := theme.Dim
	if modified {
		nameColour = theme.Text
	}
	label := entry.label()
	sheet.drawText(canvas, label, *sheet.face, nameLeft, top, nameColour)
	if modified {
		sheet.drawText(canvas, " •", *sheet.face, nameLeft+text.Advance(label, *sheet.face), top, theme.Accent)
	}
	cell := sheet.valueBox(index)
	valueLeft := float64(cell.Min.X) + sheet.inset()
	inCell := canvas.SubImage(cell).(*ebiten.Image)
	value, hint := shown(entry.Row)
	colour := theme.Text
	if hint || entry.ReadOnly {
		colour = theme.Dim
	}
	if button := sheet.buttonBox(index); !button.Empty() {
		sheet.drawButton(canvas, button, entry.buttonLabel(), border)
		cell.Max.X = button.Min.X
		inCell = canvas.SubImage(cell).(*ebiten.Image)
	}
	if calendar := sheet.calendarBox(index); !calendar.Empty() {
		iconColour := theme.Dim
		if index == sheet.hovered {
			iconColour = theme.Text
		}
		datepicker.DrawIcon(canvas, calendar, sheet.scale(), iconColour)
		cell.Max.X = calendar.Min.X
		inCell = canvas.SubImage(cell).(*ebiten.Image)
	}
	unset := ""
	switch {
	case entry.Value != "" || index == sheet.editing:
	case entry.Inherits != nil:
		inherited, _ := shown(Row{Kind: entry.Kind, Value: entry.Inherits.Value, Choices: entry.Choices})
		if entry.Kind == Toggle {
			inherited = yesNo(entry.Inherits.Value == Yes)
		}
		unset = inherited + " · from " + entry.Inherits.From
	case entry.Fallback != "":
		unset = "Not set · " + entry.Fallback
	}
	switch {
	case unset != "":
		if entry.Kind == Colour {
			valueLeft = sheet.drawSwatch(inCell, cell, entry.Inherits.Value)
		}
		sheet.drawText(inCell, unset, *sheet.face, valueLeft, top, theme.Dim)
	case entry.Kind == Colour:
		left := sheet.drawSwatch(inCell, cell, entry.Value)
		sheet.drawText(inCell, entry.Value, *sheet.mono, left, top, colour)
	case entry.Kind == Slider && index != sheet.editing:
		number := entry.Value
		if index == sheet.sliding {
			number = sheet.slid
		}
		sheet.drawSlider(inCell, index, number, colour)
	case entry.Kind == Toggle:
		sheet.drawToggle(inCell, cell, entry.Value == Yes)
	case entry.Kind == Choice || entry.Kind == Checklist:
		sheet.drawText(inCell, value, *sheet.face, valueLeft, top, colour)
		if !entry.ReadOnly {
			arrow := "▼"
			sheet.drawText(inCell, arrow, *sheet.face, float64(cell.Max.X)-sheet.inset()-text.Advance(arrow, *sheet.face), top, theme.Dim)
		}
	case index != sheet.editing:
		sheet.drawText(inCell, value, *sheet.mono, valueLeft, top, colour)
	}
	fill(canvas, stdimage.Rect(box.Min.X, box.Max.Y-border, box.Max.X, box.Max.Y), theme.Border)
	if entry.problem != "" {
		sheet.drawText(canvas, entry.problem, *sheet.face, valueLeft, top+float64(sheet.rowHeight())-2*sheet.scale(), theme.Problem)
	}
}

// drawHeading draws a group's or a list's heading: its fold marker, its
// name and what it holds; an item's "×"; or "+ Add".
func (sheet *Sheet) drawHeading(canvas *ebiten.Image, index int, box stdimage.Rectangle, left float64, top float64, modified bool, border int) {
	theme := sheet.kit.Theme
	entry := sheet.entries[index]
	if entry.adder {
		sheet.drawText(canvas, entry.label(), *sheet.face, left, top, theme.Accent)
		return
	}
	open := entry.open || sheet.Query() != ""
	sign := marker(open) + " "
	sheet.drawText(canvas, sign, *sheet.face, left, top, theme.Dim)
	left += text.Advance(sign, *sheet.face)
	label := entry.label()
	sheet.drawText(canvas, label, *sheet.face, left, top, theme.Text)
	left += text.Advance(label, *sheet.face)
	if modified {
		sheet.drawText(canvas, " •", *sheet.face, left, top, theme.Accent)
		left += text.Advance(" •", *sheet.face)
	}
	right := float64(box.Max.X) - sheet.inset()
	if sheet.removable(index) {
		remove := sheet.removeBox(index)
		colour := theme.Dim
		if sheet.hovered == index && sheet.hoveredRemove {
			colour = theme.Problem
		}
		sheet.drawText(canvas, "×", *sheet.face, float64(remove.Min.X)+(float64(remove.Dx())-text.Advance("×", *sheet.face))/2, top, colour)
		right = float64(remove.Min.X)
	}
	if !open || entry.Kind == List {
		summary := entry.summary()
		if at := right - sheet.inset() - text.Advance(summary, *sheet.face); at > left+sheet.inset() {
			sheet.drawText(canvas, summary, *sheet.face, at, top, theme.Dim)
		}
	}
	fill(canvas, stdimage.Rect(box.Min.X, box.Max.Y-border, box.Max.X, box.Max.Y), theme.Border)
}

// drawFind draws the find field at the sheet's head: what it holds, or
// what it is for, faint.
func (sheet *Sheet) drawFind(screen *ebiten.Image, border int) {
	theme := sheet.kit.Theme
	box := sheet.findBox()
	if box.Empty() {
		return
	}
	edge := theme.Border
	if sheet.finding && sheet.focused {
		edge = theme.Accent
	}
	fill(screen, box.Inset(-border), edge)
	fill(screen, box, theme.Background)
	inside := screen.SubImage(box).(*ebiten.Image)
	left := float64(box.Min.X) + sheet.inset()
	top := float64(box.Min.Y) + (float64(box.Dy())-sheet.lineHeight())/2
	value := sheet.Query()
	if value == "" && !sheet.finding {
		sheet.drawText(inside, "Find a setting · ctrl+f", *sheet.face, left, top, theme.Dim)
		return
	}
	sheet.drawText(inside, value, *sheet.mono, left, top, theme.Text)
	if sheet.finding {
		x := left + float64(utf8.RuneCountInString(value[:sheet.query.Caret()]))*sheet.character()
		fill(inside, stdimage.Rect(int(x), box.Min.Y+border, int(x)+border, box.Max.Y-border), theme.Text)
	}
}

// drawToggle draws a switch at a cell's left: lit and to the right when
// yes.
func (sheet *Sheet) drawToggle(canvas *ebiten.Image, cell stdimage.Rectangle, yes bool) {
	theme := sheet.kit.Theme
	height := float32(sheet.textHeight() * 0.9)
	width := height * 1.9
	left := float32(float64(cell.Min.X) + sheet.inset())
	top := float32(cell.Min.Y) + (float32(cell.Dy())-height)/2
	track := theme.Border
	knobX := left + height/2
	if yes {
		track = theme.Accent
		knobX = left + width - height/2
	}
	radius := height / 2
	vector.FillRect(canvas, left+radius, top, width-height, height, track, true)
	vector.FillCircle(canvas, left+radius, top+radius, radius, track, true)
	vector.FillCircle(canvas, left+width-radius, top+radius, radius, track, true)
	vector.FillCircle(canvas, knobX, top+radius, radius-float32(2*sheet.scale()), theme.Text, true)
	sheet.drawText(canvas, yesNo(yes), *sheet.face, float64(left+width)+sheet.inset(), float64(cell.Min.Y)+2*sheet.scale(), theme.Dim)
}

// yesNo is a toggle's value as it reads.
func yesNo(yes bool) string {
	if yes {
		return "Yes"
	}
	return "No"
}

// drawSwatch draws a colour's swatch at a cell's left, and says where the
// text after it starts.
func (sheet *Sheet) drawSwatch(canvas *ebiten.Image, cell stdimage.Rectangle, value string) float64 {
	size := int(sheet.textHeight())
	left := cell.Min.X + int(sheet.inset())
	top := cell.Min.Y + (cell.Dy()-size)/2
	swatch := stdimage.Rect(left, top, left+size, top+size)
	fill(canvas, swatch.Inset(-1), sheet.kit.Theme.Border)
	if colour, err := look.ParseColour(value); err == nil {
		fill(canvas, swatch, colour)
	}
	return float64(swatch.Max.X) + sheet.inset()
}

// drawSlider draws a slider's track, filled to its knob, and its number.
func (sheet *Sheet) drawSlider(canvas *ebiten.Image, index int, number string, colour color.Color) {
	theme := sheet.kit.Theme
	row := sheet.entries[index].Row
	track := sheet.sliderTrack(index)
	value, err := strconv.ParseFloat(number, 64)
	if err != nil {
		value = row.Min
	}
	along := 0.0
	if row.bounded() {
		along = min(max((value-row.Min)/(row.Max-row.Min), 0), 1)
	}
	middle := float32(track.Min.Y + track.Dy()/2)
	thickness := float32(max(2, 3*sheet.scale()))
	knobX := float32(track.Min.X) + float32(along)*float32(track.Dx())
	vector.FillRect(canvas, float32(track.Min.X), middle-thickness/2, float32(track.Dx()), thickness, theme.Border, true)
	vector.FillRect(canvas, float32(track.Min.X), middle-thickness/2, knobX-float32(track.Min.X), thickness, theme.Accent, true)
	vector.FillCircle(canvas, knobX, middle, float32(track.Dy())/2, theme.Text, true)
	sheet.drawText(canvas, number, *sheet.mono, float64(track.Max.X)+float64(track.Dy())/2+sheet.inset(),
		float64(sheet.valueBox(index).Min.Y)+2*sheet.scale(), colour)
}

// drawButton draws a row's Override or Reset.
func (sheet *Sheet) drawButton(canvas *ebiten.Image, box stdimage.Rectangle, label string, border int) {
	theme := sheet.kit.Theme
	fill(canvas, box, theme.Border)
	fill(canvas, box.Inset(border), theme.Raised)
	left := float64(box.Min.X) + (float64(box.Dx())-text.Advance(label, *sheet.face))/2
	sheet.drawText(canvas, label, *sheet.face, left, float64(box.Min.Y)+(float64(box.Dy())-sheet.lineHeight())/2, theme.Text)
}

// drawField draws the open field over its row's value: the text in the
// mono face, the selection, the caret.
func (sheet *Sheet) drawField(canvas *ebiten.Image, border int) {
	theme := sheet.kit.Theme
	box := sheet.fieldBox(sheet.editing)
	edge := theme.Accent
	if sheet.entries[sheet.editing].problem != "" {
		edge = theme.Problem
	}
	fill(canvas, box.Inset(-border), edge)
	fill(canvas, box, theme.Background)
	inside := canvas.SubImage(box).(*ebiten.Image)
	value := sheet.field.String()
	start := sheet.scrolled(box)
	left := float64(box.Min.X) + sheet.inset()
	top := float64(box.Min.Y) + (float64(box.Dy())-sheet.lineHeight())/2
	if from, to := sheet.field.Selection(); from != to {
		fromColumn := utf8.RuneCountInString(value[:from]) - start
		toColumn := utf8.RuneCountInString(value[:to]) - start
		fill(inside, stdimage.Rect(int(left+float64(fromColumn)*sheet.character()), box.Min.Y+border,
			int(left+float64(toColumn)*sheet.character()), box.Max.Y-border), theme.Selection)
	}
	sheet.drawText(inside, string([]rune(value)[start:]), *sheet.mono, left, top, theme.Text)
	x := left + float64(sheet.caretColumn()-start)*sheet.character()
	fill(inside, stdimage.Rect(int(x), box.Min.Y+border, int(x)+border, box.Max.Y-border), theme.Text)
}

// scrolled is the first character shown in the field, so its caret shows.
func (sheet *Sheet) scrolled(box stdimage.Rectangle) int {
	columns := max(1, int((float64(box.Dx())-2*sheet.inset())/sheet.character()))
	return max(0, sheet.caretColumn()-columns+1)
}

// caretColumn is the column of the field's caret.
func (sheet *Sheet) caretColumn() int {
	return utf8.RuneCountInString(sheet.field.String()[:sheet.field.Caret()])
}

// drawList draws the open list over the sheet: the lit option on the
// selection colour, the value or the picks marked.
func (sheet *Sheet) drawList(screen *ebiten.Image, border int) {
	theme := sheet.kit.Theme
	box := sheet.listBox()
	fill(screen, box.Inset(-border), theme.Accent)
	fill(screen, box, theme.Raised)
	entry := sheet.entries[sheet.dropped]
	picked := sheet.Values().Picked(entry.path)
	for index, choice := range entry.Choices {
		top := float64(box.Min.Y) + float64(index)*sheet.lineHeight()
		if index == sheet.option {
			fill(screen, stdimage.Rect(box.Min.X, int(top), box.Max.X, int(top+sheet.lineHeight())), theme.ListSelected)
		}
		mark := "  "
		if choice == entry.Value || entry.Kind == Checklist && slices.Contains(picked, choice) {
			mark = "√ "
		}
		sheet.drawText(screen, mark+choice, *sheet.face, float64(box.Min.X)+sheet.inset(), top, theme.Text)
	}
}

// drawText draws a line of text with its top at top, centred in a line's
// height.
func (sheet *Sheet) drawText(screen *ebiten.Image, value string, face text.Face, left float64, top float64, colour color.Color) {
	options := &sheet.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top+(sheet.lineHeight()-sheet.textHeight())/2))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, face, options)
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
