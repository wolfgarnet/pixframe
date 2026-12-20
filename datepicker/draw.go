package datepicker

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// rows is how many weeks the grid of days shows: six, so its size never
// changes from month to month.
const rows = 6

// layout is where the parts of the picker are.
type layout struct {
	box      stdimage.Rectangle
	left     float64
	titleTop float64
	// The header: ‹, the month's name and the year as one label, ›. month
	// and year are where a click opens their grids; label is the whole.
	previous, next stdimage.Rectangle
	label          stdimage.Rectangle
	month, year    stdimage.Rectangle
	// heads is the row of weekday names; grid the days, cell wide and
	// tall each; weeks the column of week numbers, empty without them.
	// area is heads and grid together: the months' and years' grids take
	// it all.
	heads   stdimage.Rectangle
	grid    stdimage.Rectangle
	weeks   stdimage.Rectangle
	area    stdimage.Rectangle
	cell    float64
	lineTop float64
	// The buttons: Today at the left; Cancel at the right, and for a
	// range or a set, Clear and Cancel left of Confirm.
	today   stdimage.Rectangle
	cancel  stdimage.Rectangle
	clear   stdimage.Rectangle
	confirm stdimage.Rectangle
}

func (picker *Picker) scale() float64 { return picker.kit.Factor() }

func (picker *Picker) textHeight() float64 {
	metrics := (*picker.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

func (picker *Picker) lineHeight() float64 { return math.Ceil(picker.textHeight() * 1.4) }

func (picker *Picker) padding() float64 { return 16 * picker.scale() }

func (picker *Picker) gap() float64 { return 8 * picker.scale() }

func (picker *Picker) inset() float64 { return 6 * picker.scale() }

func (picker *Picker) advance(value string) float64 { return text.Advance(value, *picker.face) }

// cellSize is a day's side: room for two figures, or "Wk", and air.
func (picker *Picker) cellSize() float64 {
	return math.Round(max(picker.lineHeight()*1.5, picker.advance("Wk")+2*picker.inset()))
}

// columns is how many columns the grid of days has: the week's seven,
// and the week numbers'.
func (picker *Picker) columns() int {
	if picker.request.WeekNumbers {
		return 8
	}
	return 7
}

// boxWidth is as wide as the grid, the title, the buttons, and the
// longest line the foot can show, so the box doesn't change its width
// while it is open.
func (picker *Picker) boxWidth() float64 {
	options := picker.request
	widest := float64(picker.columns()) * picker.cellSize()
	lines := []string{options.title(), "Wednesday 30 September 2026", "30 Sep 2026 can't be picked"}
	if options.confirmed() {
		lines = append(lines, "28 Sep 2026 – 30 Sep 2027 · 368 days", "A range can't take in 30 Sep 2026", "Pick the last day first")
	}
	if options.MaxDays > 0 {
		lines = append(lines, options.tooMany())
	}
	if !options.Min.IsZero() {
		lines = append(lines, options.Why(options.Min.AddDays(-1)))
	}
	if !options.Max.IsZero() {
		lines = append(lines, options.Why(options.Max.AddDays(1)))
	}
	for _, weekday := range options.DisabledWeekdays {
		lines = append(lines, weekday.Plural()+" can't be picked")
	}
	for _, line := range lines {
		widest = max(widest, picker.advance(line))
	}
	buttons := picker.buttonWidth("Today") + picker.gap() + picker.buttonWidth("Cancel")
	if options.confirmed() {
		buttons += 2*picker.gap() + picker.buttonWidth("Clear") + picker.buttonWidth("Confirm")
	}
	widest = max(widest, buttons)
	return math.Ceil(widest + 2*picker.padding())
}

func (picker *Picker) buttonWidth(name string) float64 {
	return picker.advance(name) + 4*picker.inset()
}

// layOut places the picker in the middle of the bounds. From the top: the
// title, the header, the weekday names, the days, the line at the foot,
// and the buttons.
func (picker *Picker) layOut() layout {
	bounds := stdimage.Rect(0, 0, int(1024*picker.scale()), int(768*picker.scale()))
	if picker.Bounds != nil {
		if given := picker.Bounds(); !given.Empty() {
			bounds = given
		}
	}
	line, gap, cell := picker.lineHeight(), picker.gap(), picker.cellSize()
	width := picker.width
	if width == 0 {
		width = picker.boxWidth()
	}
	height := 2*picker.padding() + 3*line + 3*gap + line + rows*cell
	if picker.showsTitle() {
		height += line + gap
	}
	left := math.Round(float64(bounds.Min.X) + (float64(bounds.Dx())-width)/2)
	top := math.Round(float64(bounds.Min.Y) + (float64(bounds.Dy())-height)/2)
	if under, ok := picker.under(); ok {
		left, top = placeBeneath(under, bounds, width, height)
	}
	inner := left + picker.padding()
	right := left + width - picker.padding()
	result := layout{
		box:      rectangle(left, top, left+width, top+height),
		left:     inner,
		titleTop: top + picker.padding(),
		cell:     cell,
	}

	headerTop := result.titleTop
	if picker.showsTitle() {
		headerTop += line + gap
	}
	result.previous = rectangle(inner, headerTop, inner+line, headerTop+line)
	result.next = rectangle(right-line, headerTop, right, headerTop+line)
	middle := left + width/2
	monthName, yearName := picker.headerParts()
	if yearName == "" {
		// One part: the months' grid's year, or the years' span.
		half := picker.advance(monthName)/2 + picker.inset()
		result.label = rectangle(middle-half, headerTop, middle+half, headerTop+line)
		if picker.view == Months {
			result.year = result.label
		}
	} else {
		monthWidth := picker.advance(monthName) + 2*picker.inset()
		yearWidth := picker.advance(yearName) + 2*picker.inset()
		start := middle - (monthWidth+yearWidth)/2
		result.month = rectangle(start, headerTop, start+monthWidth, headerTop+line)
		result.year = rectangle(start+monthWidth, headerTop, start+monthWidth+yearWidth, headerTop+line)
		result.label = result.month.Union(result.year)
	}

	gridWidth := float64(picker.columns()) * cell
	gridLeft := math.Round(middle - gridWidth/2)
	headsTop := headerTop + line + gap
	daysLeft := gridLeft
	if picker.request.WeekNumbers {
		daysLeft += cell
	}
	result.heads = rectangle(daysLeft, headsTop, gridLeft+gridWidth, headsTop+line)
	result.grid = rectangle(daysLeft, headsTop+line, gridLeft+gridWidth, headsTop+line+rows*cell)
	if picker.request.WeekNumbers {
		result.weeks = rectangle(gridLeft, headsTop+line, daysLeft, headsTop+line+rows*cell)
	}
	result.area = rectangle(gridLeft, headsTop, gridLeft+gridWidth, headsTop+line+rows*cell)

	result.lineTop = float64(result.grid.Max.Y) + gap
	buttonTop := result.lineTop + line + gap
	edge := right
	if picker.request.confirmed() {
		result.confirm = rectangle(edge-picker.buttonWidth("Confirm"), buttonTop, edge, buttonTop+line)
		edge = float64(result.confirm.Min.X) - gap
	}
	result.cancel = rectangle(edge-picker.buttonWidth("Cancel"), buttonTop, edge, buttonTop+line)
	if picker.request.confirmed() {
		edge = float64(result.cancel.Min.X) - gap
		result.clear = rectangle(edge-picker.buttonWidth("Clear"), buttonTop, edge, buttonTop+line)
	}
	result.today = rectangle(inner, buttonTop, inner+picker.buttonWidth("Today"), buttonTop+line)
	return result
}

// under is what a picker shown Beneath hangs from, and false when it is
// a modal: shown so, or given nothing to hang from.
func (picker *Picker) under() (stdimage.Rectangle, bool) {
	if picker.request.Show != Beneath || picker.request.Under == nil {
		return stdimage.Rectangle{}, false
	}
	under := picker.request.Under()
	return under, !under.Empty()
}

// Beneath says whether the picker hangs from something rather than being
// a modal.
func (picker *Picker) Beneath() bool {
	_, ok := picker.under()
	return ok
}

// showsTitle says whether the title heads the picker: always in a modal;
// beneath something, only one the app gave, as what it hangs from says
// what it is for.
func (picker *Picker) showsTitle() bool {
	return !picker.Beneath() || picker.request.Title != ""
}

// placeBeneath is where a box hangs from under: below it, or above it
// when it doesn't fit below and more of it fits above; its left edge at
// under's, moved in to stay inside the bounds.
func placeBeneath(under stdimage.Rectangle, bounds stdimage.Rectangle, width float64, height float64) (float64, float64) {
	below := float64(bounds.Max.Y - under.Max.Y)
	above := float64(under.Min.Y - bounds.Min.Y)
	top := float64(under.Max.Y)
	if below < height && above > below {
		top = float64(under.Min.Y) - height
	}
	top = max(float64(bounds.Min.Y), min(top, float64(bounds.Max.Y)-height))
	left := max(float64(bounds.Min.X), min(float64(under.Min.X), float64(bounds.Max.X)-width))
	return math.Round(left), math.Round(top)
}

// headerParts is what the header says: the month's name and the year in
// the days; the year alone over the months; the span over the years.
func (picker *Picker) headerParts() (string, string) {
	switch picker.view {
	case Months:
		return fmt.Sprint(picker.year), ""
	case Years:
		return fmt.Sprintf("%d – %d", picker.firstYear, picker.firstYear+gridSize-1), ""
	}
	return picker.month.Month.String(), fmt.Sprint(picker.month.Year)
}

func rectangle(left float64, top float64, right float64, bottom float64) stdimage.Rectangle {
	return stdimage.Rect(int(math.Round(left)), int(math.Round(top)), int(math.Round(right)), int(math.Round(bottom)))
}

// dayRect is where the grid of days has its day of an index, 0 to 41.
func (layout layout) dayRect(index int) stdimage.Rectangle {
	left := float64(layout.grid.Min.X) + float64(index%7)*layout.cell
	top := float64(layout.grid.Min.Y) + float64(index/7)*layout.cell
	return rectangle(left, top, left+layout.cell, top+layout.cell)
}

// cellRect is where the grid of months or years has its cell of an
// index, 0 to 11.
func (layout layout) cellRect(index int) stdimage.Rectangle {
	width := float64(layout.area.Dx()) / gridColumns
	height := float64(layout.area.Dy()) / (gridSize / gridColumns)
	left := float64(layout.area.Min.X) + float64(index%gridColumns)*width
	top := float64(layout.area.Min.Y) + float64(index/gridColumns)*height
	return rectangle(left, top, left+width, top+height)
}

// targetKind is what a point of the picker is on.
type targetKind int

const (
	onNothing targetKind = iota
	onPrevious
	onNext
	onMonth
	onYear
	onDay
	onCell
	onToday
	onCancel
	onClear
	onConfirm
)

// target is what a point is on: date for a day, cell for a month or a
// year in its grid. active says a click there does something.
type target struct {
	kind   targetKind
	date   Date
	cell   int
	active bool
}

// targetAt is what a point is on.
func (picker *Picker) targetAt(point stdimage.Point) target {
	layout := picker.layOut()
	switch {
	case point.In(layout.today):
		return target{kind: onToday, active: true}
	case point.In(layout.cancel):
		return target{kind: onCancel, active: true}
	case point.In(layout.clear):
		return target{kind: onClear, active: true}
	case point.In(layout.confirm):
		return target{kind: onConfirm, active: picker.CanConfirm()}
	case point.In(layout.previous):
		return target{kind: onPrevious, active: picker.CanStep(-1)}
	case point.In(layout.next):
		return target{kind: onNext, active: picker.CanStep(1)}
	case point.In(layout.month):
		return target{kind: onMonth, active: true}
	case point.In(layout.year):
		return target{kind: onYear, active: true}
	}
	if picker.view != Days {
		if !point.In(layout.area) {
			return target{}
		}
		for index := range gridSize {
			if point.In(layout.cellRect(index)) {
				allowed := picker.MonthAllowed(index)
				if picker.view == Years {
					allowed = picker.YearAllowed(index)
				}
				return target{kind: onCell, cell: index, active: allowed}
			}
		}
		return target{}
	}
	if !point.In(layout.grid) {
		return target{}
	}
	column := int(float64(point.X-layout.grid.Min.X) / layout.cell)
	row := int(float64(point.Y-layout.grid.Min.Y) / layout.cell)
	if column < 0 || column >= 7 || row < 0 || row >= rows {
		return target{}
	}
	date := picker.FirstShown().AddDays(row*7 + column)
	return target{kind: onDay, date: date, active: picker.request.Allowed(date)}
}

func (picker *Picker) draw(screen *ebiten.Image) {
	if !picker.open {
		return
	}
	theme := picker.kit.Theme
	layout := picker.layOut()
	border := int(max(1, math.Round(picker.scale())))
	if !picker.Beneath() {
		fill(screen, screen.Bounds(), theme.Overlay)
	}
	fill(screen, layout.box.Inset(-border), theme.Border)
	fill(screen, layout.box, theme.HeaderBackground)
	if picker.showsTitle() {
		picker.drawText(screen, picker.request.title(), layout.left, layout.titleTop, theme.Text)
	}

	hovered := picker.targetAt(picker.pointer)
	picker.drawHeader(screen, layout, hovered)
	if picker.view == Days {
		picker.drawDays(screen, layout)
	} else {
		picker.drawGrid(screen, layout)
	}

	line, problem := picker.Line()
	colour := theme.Dim
	if problem {
		colour = theme.Problem
	}
	picker.drawText(screen, line, layout.left, layout.lineTop, colour)

	for _, button := range []struct {
		box  stdimage.Rectangle
		name string
		kind targetKind
	}{{layout.today, "Today", onToday}, {layout.cancel, "Cancel", onCancel}, {layout.clear, "Clear", onClear}, {layout.confirm, "Confirm", onConfirm}} {
		if button.box.Empty() {
			continue
		}
		background, edge, colour := theme.Raised, theme.Border, theme.Text
		if hovered.kind == button.kind && hovered.active {
			background = theme.ButtonHover
		}
		if button.kind == onConfirm {
			// The main button: lit once there is something to confirm.
			edge = theme.Accent
			if !picker.CanConfirm() {
				edge, colour = theme.Border, theme.Dim
			}
		}
		fill(screen, button.box.Inset(-border), edge)
		fill(screen, button.box, background)
		picker.drawCentred(screen, button.name, button.box, colour)
	}
}

// drawHeader draws ‹, the label and ›, what the mouse is on lit.
func (picker *Picker) drawHeader(screen *ebiten.Image, layout layout, hovered target) {
	theme := picker.kit.Theme
	lit := map[targetKind]stdimage.Rectangle{
		onPrevious: layout.previous, onNext: layout.next, onMonth: layout.month, onYear: layout.year,
	}
	if box, ok := lit[hovered.kind]; ok && hovered.active {
		fill(screen, box, theme.ListFocused)
	}
	for _, arrow := range []struct {
		box       stdimage.Rectangle
		direction int
	}{{layout.previous, -1}, {layout.next, 1}} {
		colour := theme.Text
		if !picker.CanStep(arrow.direction) {
			colour = theme.Dim
		}
		picker.drawChevron(screen, arrow.box, arrow.direction, colour)
	}
	monthName, yearName := picker.headerParts()
	if yearName == "" {
		picker.drawCentred(screen, monthName, layout.label, theme.Text)
		return
	}
	picker.drawCentred(screen, monthName, layout.month, theme.Text)
	picker.drawCentred(screen, yearName, layout.year, theme.Text)
}

// drawDays draws the weekday names, the week numbers and the days: the
// days picked, and a range's ends, filled; the days inside a range
// shaded; the cursor lit; today ringed; days of other months muted; and
// days that can't be picked muted and struck out.
func (picker *Picker) drawDays(screen *ebiten.Image, layout layout) {
	theme := picker.kit.Theme
	options := picker.request
	start := options.weekStart()
	for column := range 7 {
		box := rectangle(float64(layout.heads.Min.X)+float64(column)*layout.cell, float64(layout.heads.Min.Y),
			float64(layout.heads.Min.X)+float64(column+1)*layout.cell, float64(layout.heads.Max.Y))
		picker.drawCentred(screen, start.next(column).Short(), box, theme.Dim)
	}
	if options.WeekNumbers {
		box := rectangle(float64(layout.weeks.Min.X), float64(layout.heads.Min.Y), float64(layout.weeks.Max.X), float64(layout.heads.Max.Y))
		picker.drawCentred(screen, "Wk", box, theme.Dim)
	}
	first := picker.FirstShown()
	today := picker.today()
	previewFirst, previewLast, _ := picker.Preview()
	border := float32(max(1, math.Round(picker.scale())))
	for index := range rows * 7 {
		date := first.AddDays(index)
		box := layout.dayRect(index)
		if options.WeekNumbers && index%7 == 0 {
			// Each row has one Thursday, and ISO numbers a week by it.
			thursday := date.AddDays((int(Thursday) - int(date.Weekday()) + 7) % 7)
			weekBox := rectangle(float64(layout.weeks.Min.X), float64(box.Min.Y), float64(layout.weeks.Max.X), float64(box.Max.Y))
			picker.drawCentred(screen, fmt.Sprint(thursday.Week()), weekBox, theme.Dim)
		}
		inner := box.Inset(int(math.Max(1, math.Round(picker.scale()))))
		end, inside := picker.mark(date, previewFirst, previewLast)
		if inside {
			// The days between a range's ends join up: shaded the cell's
			// full width, so the range reads as one band.
			fill(screen, rectangle(float64(box.Min.X), float64(inner.Min.Y), float64(box.Max.X), float64(inner.Max.Y)), theme.ListSelected)
		}
		switch {
		case end && date == picker.cursor:
			fill(screen, inner, theme.PickedHover)
		case end:
			fill(screen, inner, theme.Picked)
		case date == picker.cursor:
			fill(screen, inner, theme.ListFocused)
		}
		if date == today {
			vector.StrokeRect(screen, float32(inner.Min.X)+border/2, float32(inner.Min.Y)+border/2,
				float32(inner.Dx())-border, float32(inner.Dy())-border, border, theme.Accent, false)
		}
		allowed := options.Allowed(date)
		colour := theme.Text
		if !allowed || !date.SameMonth(picker.month) {
			colour = theme.Dim
		}
		picker.drawCentred(screen, fmt.Sprint(date.Day), box, colour)
		if !allowed {
			middle := float32(box.Min.Y+box.Max.Y) / 2
			reach := float32(picker.advance("00"))/2 + border
			centre := float32(box.Min.X+box.Max.X) / 2
			vector.StrokeLine(screen, centre-reach, middle, centre+reach, middle, border, theme.Dim, false)
		}
	}
}

// drawGrid draws the months or the years: the one shown filled, the
// cursor lit, those with no day in bounds muted.
func (picker *Picker) drawGrid(screen *ebiten.Image, layout layout) {
	theme := picker.kit.Theme
	for index := range gridSize {
		box := layout.cellRect(index).Inset(int(picker.inset()))
		name := time.Month(index + 1).String()[:3]
		shown := picker.view == Months && picker.year == picker.month.Year && index == int(picker.month.Month)-1
		allowed := picker.MonthAllowed(index)
		if picker.view == Years {
			name = fmt.Sprint(picker.firstYear + index)
			shown = picker.firstYear+index == picker.month.Year
			allowed = picker.YearAllowed(index)
		}
		switch {
		case shown && index == picker.cell:
			fill(screen, box, theme.PickedHover)
		case shown:
			fill(screen, box, theme.Picked)
		case index == picker.cell:
			fill(screen, box, theme.ListFocused)
		}
		colour := theme.Text
		if !allowed {
			colour = theme.Dim
		}
		picker.drawCentred(screen, name, box, colour)
	}
}

// drawChevron draws ‹ or › in a box: drawn, as not every face has them.
func (picker *Picker) drawChevron(screen *ebiten.Image, box stdimage.Rectangle, direction int, colour color.Color) {
	width := float32(max(1.5, 2*picker.scale()))
	centreX := float32(box.Min.X+box.Max.X) / 2
	centreY := float32(box.Min.Y+box.Max.Y) / 2
	reach := float32(box.Dy()) / 5
	tip := centreX + float32(direction)*reach/2
	back := centreX - float32(direction)*reach/2
	vector.StrokeLine(screen, back, centreY-reach, tip, centreY, width, colour, true)
	vector.StrokeLine(screen, tip, centreY, back, centreY+reach, width, colour, true)
}

// drawText draws a line of text in a line's height from top.
func (picker *Picker) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	picker.drawAt(screen, value, left, top+(picker.lineHeight()-picker.textHeight())/2, colour)
}

// drawCentred draws text in the middle of a box.
func (picker *Picker) drawCentred(screen *ebiten.Image, value string, box stdimage.Rectangle, colour color.Color) {
	left := float64(box.Min.X) + (float64(box.Dx())-picker.advance(value))/2
	top := float64(box.Min.Y) + (float64(box.Dy())-picker.textHeight())/2
	picker.drawAt(screen, value, left, top, colour)
}

func (picker *Picker) drawAt(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	options := &picker.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *picker.face, options)
}

// DrawIcon draws a small calendar in a box, for a button that opens a
// picker: a page with its top bar and two rings. Drawn, as faces seldom
// have one.
func DrawIcon(screen *ebiten.Image, box stdimage.Rectangle, scale float64, colour color.Color) {
	side := float32(box.Dy()) * 0.5
	width := float32(max(1, math.Round(scale)))
	left := float32(box.Min.X) + (float32(box.Dx())-side)/2
	top := float32(box.Min.Y) + (float32(box.Dy())-side)/2 + width
	vector.StrokeRect(screen, left, top, side, side-width, width, colour, false)
	vector.FillRect(screen, left, top, side, side/4, colour, false)
	for _, ring := range []float32{0.3, 0.7} {
		x := left + side*ring
		vector.StrokeLine(screen, x, top-2*width, x, top+width, width, colour, false)
	}
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
