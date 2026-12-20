// Package datepicker asks for a date by showing a month to click in: the
// days in a grid of weeks, ‹ and › to step through the months, and the
// month's name and the year to click for a grid of months or of years to
// go to directly. Days that can't be picked are struck out. The keys do
// all the mouse does.
//
// Its options are plain data with JSON names, so a recipe can set them.
package datepicker

import (
	"fmt"
	stdimage "image"
	"time"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/widgets"
)

// View is what the calendar's grid shows.
type View int

const (
	// Days are the month's days, in weeks.
	Days View = iota
	// Months are the year's twelve months.
	Months
	// Years are twelve years.
	Years
)

// gridSize is how many months or years their grid shows: 3 rows of
// gridColumns.
const (
	gridSize    = 12
	gridColumns = 4
)

// Picker asks for a date in a modal. Make it with New, register it, and
// open it with Open.
type Picker struct {
	// Bounds is the area the picker is placed in; the window's, as a rule.
	Bounds func() stdimage.Rectangle
	// Today is today's date; the clock's, unless a test sets it.
	Today func() Date

	kit     widgets.Kit
	face    *text.Face
	options text.DrawOptions

	open    bool
	request Options
	picked  func(selection Selection)
	// month is the first of the month shown; cursor the day the keys and
	// the mouse are on.
	month  Date
	cursor Date
	view   View
	// cell is the month or year the keys are on in their grid, 0 to 11;
	// year is the year the months' grid shows, firstYear the first year
	// of the years' grid. The month shown changes only when one is
	// chosen, so Escape leaves it as it was. fromMonths says the years'
	// grid was opened from the months', and goes back to it.
	cell       int
	year       int
	firstYear  int
	fromMonths bool
	// anchor is a range's first day clicked, while its other end waits;
	// first and last are a range with both ends. dates are the days of a
	// set, in order.
	anchor, first, last Date
	dates               []Date
	// problem says why the last pick was refused, until the cursor moves.
	problem string
	// pointer is where the mouse was last: only a move marks by hovering.
	pointer stdimage.Point
	// quiet ignores characters for the first ticks: a character arrives a
	// tick after its key, and the key that opened the picker isn't for it.
	quiet int
	// width is the box's width, fixed for as long as it is open, so it
	// doesn't jump as the line at its foot changes.
	width float64
}

// quietTicks is how many ticks a picker just opened ignores typing.
const quietTicks = 2

// New makes a picker, closed.
func New(kit widgets.Kit) *Picker {
	return &Picker{kit: kit, face: kit.TextFace(), Today: Today}
}

// Register adds the picker to the window as an overlay over those added
// before it, placed in the window's bounds.
func (picker *Picker) Register(window *pixframe.Window) {
	if picker.Bounds == nil {
		picker.Bounds = window.Bounds
	}
	window.AddOverlay(pixframe.Overlay{
		Open:   picker.IsOpen,
		Update: picker.update,
		Draw:   picker.draw,
		Cursor: picker.CursorAt,
	})
}

// Open shows the picker. picked gets the day once one is picked, or the
// range or the days once confirmed; a cancel gives it nothing and tells
// options.Cancelled.
func (picker *Picker) Open(options Options, picked func(selection Selection)) {
	picker.open, picker.request, picker.picked = true, options, picked
	picker.view, picker.problem, picker.quiet = Days, "", quietTicks
	picker.anchor, picker.first, picker.last, picker.dates = Date{}, Date{}, Date{}, nil
	start := options.Value
	switch options.Mode {
	case Range:
		if !options.First.IsZero() && !options.Last.IsZero() {
			picker.first, picker.last = order(options.First, options.Last)
		}
		start = picker.first
	case Multiple:
		picker.dates = sortedDays(options.Dates)
		if len(picker.dates) > 0 {
			start = picker.dates[0]
		}
	}
	if start.IsZero() {
		start = picker.today()
	}
	picker.cursor = options.clamp(start)
	shown := options.Month
	if shown.IsZero() {
		shown = picker.cursor
	}
	picker.month = shown.FirstOfMonth()
	if !picker.cursor.SameMonth(picker.month) {
		picker.cursor = options.clamp(picker.cursor.inMonth(picker.month))
	}
	picker.pointer = stdimage.Pt(ebiten.CursorPosition())
	picker.width = picker.boxWidth()
}

// IsOpen says whether the picker is on show.
func (picker *Picker) IsOpen() bool { return picker.open }

// Close closes the picker without a pick, and without telling Cancelled.
func (picker *Picker) Close() {
	picker.open, picker.picked = false, nil
}

// Cancel closes the picker without a pick, and tells Cancelled.
func (picker *Picker) Cancel() {
	if !picker.open {
		return
	}
	cancelled := picker.request.Cancelled
	picker.Close()
	if cancelled != nil {
		cancelled()
	}
}

// Options are what the picker was opened with.
func (picker *Picker) Options() Options { return picker.request }

// Month is the first of the month shown.
func (picker *Picker) Month() Date { return picker.month }

// Cursor is the day the keys and the mouse are on.
func (picker *Picker) Cursor() Date { return picker.cursor }

// View is what the grid shows: days, months or years.
func (picker *Picker) View() View { return picker.view }

// Cell is the month or year the keys are on in their grid, 0 to 11.
func (picker *Picker) Cell() int { return picker.cell }

// FirstYear is the first year in the years' grid.
func (picker *Picker) FirstYear() int { return picker.firstYear }

// Problem says why the last pick was refused, or "".
func (picker *Picker) Problem() string { return picker.problem }

// Line is the line at the picker's foot: why the last pick was refused;
// why the day the cursor is on can't be picked, or a range can't reach
// it; or else what is picked, in words, or the day the cursor is on.
// problem says the line is a problem.
func (picker *Picker) Line() (line string, problem bool) {
	if picker.problem != "" {
		return picker.problem, true
	}
	if picker.view == Days {
		if why := picker.request.Why(picker.cursor); why != "" {
			return why, true
		}
		if !picker.anchor.IsZero() {
			first, last, why := picker.Preview()
			if why != "" {
				return why, true
			}
			return RangeWords(first, last), false
		}
	}
	switch picker.request.Mode {
	case Range:
		if !picker.first.IsZero() {
			return RangeWords(picker.first, picker.last), false
		}
		return "Pick the first day", false
	case Multiple:
		if count := len(picker.dates); count > 0 {
			return fmt.Sprintf("%d %s picked", count, plural(count, "day")), false
		}
		return "Pick the days", false
	}
	return picker.cursor.Words(), false
}

func (picker *Picker) today() Date {
	if picker.Today != nil {
		return picker.Today()
	}
	return Today()
}

// FirstShown is the first day in the grid of days: the start of the week
// the month starts in.
func (picker *Picker) FirstShown() Date {
	first := picker.month
	return first.AddDays(-picker.offset(first))
}

// offset is how many days into its week a date is.
func (picker *Picker) offset(date Date) int {
	return (int(date.Weekday()) - int(picker.request.weekStart()) + 7) % 7
}

// inMonth is the same day in another month, kept in that month.
func (date Date) inMonth(month Date) Date {
	return Date{Year: month.Year, Month: month.Month, Day: min(date.Day, month.daysInMonth())}
}

// MoveTo puts the cursor on a day, within the bounds, and shows its month.
func (picker *Picker) MoveTo(date Date) {
	picker.problem = ""
	picker.cursor = picker.request.clamp(date)
	picker.month = picker.cursor.FirstOfMonth()
}

// StepMonths shows the month a number of months on, or back when
// negative, the cursor with it. A month with no day in bounds is
// refused.
func (picker *Picker) StepMonths(months int) {
	month := picker.month.AddMonths(months)
	if !picker.request.monthInBounds(month) {
		return
	}
	picker.problem = ""
	picker.month = month
	picker.cursor = picker.request.clamp(picker.cursor.inMonth(month))
}

// CanStep says whether the month a number of months on has a day in
// bounds: ‹ and › are muted when it hasn't.
func (picker *Picker) CanStep(months int) bool {
	switch picker.view {
	case Months:
		return picker.request.yearInBounds(picker.year + months)
	case Years:
		if months < 0 {
			return picker.request.yearInBounds(picker.firstYear - 1)
		}
		return picker.request.yearInBounds(picker.firstYear + gridSize)
	}
	return picker.request.monthInBounds(picker.month.AddMonths(months))
}

// Previous steps back: a month, a year or twelve years, by the view.
func (picker *Picker) Previous() { picker.step(-1) }

// Next steps on: a month, a year or twelve years, by the view.
func (picker *Picker) Next() { picker.step(1) }

func (picker *Picker) step(direction int) {
	if !picker.CanStep(direction) {
		return
	}
	switch picker.view {
	case Days:
		picker.StepMonths(direction)
	case Months:
		picker.year += direction
	case Years:
		picker.firstYear += gridSize * direction
	}
}

// GoToday shows today's month with the cursor on today, as near as the
// bounds allow.
func (picker *Picker) GoToday() {
	picker.view = Days
	picker.MoveTo(picker.today())
}

// Pick picks a day, as a click on it does: one day closes the picker and
// gives the day; in a range it is the first day, or the last; in a set it
// is added or taken away. A day that can't be picked stays, and Problem
// says why.
func (picker *Picker) Pick(date Date) {
	if !picker.open {
		return
	}
	if why := picker.request.Why(date); why != "" {
		picker.MoveTo(date)
		picker.problem = why
		return
	}
	switch picker.request.Mode {
	case Range:
		picker.pickRangeEnd(date)
		return
	case Multiple:
		picker.toggle(date)
		return
	}
	picked := picker.picked
	picker.Close()
	if picked != nil {
		picked(Selection{Date: date})
	}
}

// ShowMonths shows the grid of months of the year shown, the cursor on
// the month shown.
func (picker *Picker) ShowMonths() {
	picker.year = picker.month.Year
	picker.view, picker.cell, picker.problem = Months, int(picker.month.Month)-1, ""
}

// ShowYears shows the grid of twelve years round the year shown, or the
// year of the months' grid, the cursor on it. Opened from the months'
// grid, a year chosen goes back to it.
func (picker *Picker) ShowYears() {
	year := picker.month.Year
	picker.fromMonths = picker.view == Months
	if picker.fromMonths {
		year = picker.year
	}
	picker.firstYear = year - ((year%gridSize)+gridSize)%gridSize
	picker.view, picker.cell, picker.problem = Years, year-picker.firstYear, ""
}

// Year is the year the months' grid shows.
func (picker *Picker) Year() int { return picker.year }

// ShowDays goes back to the days of the month shown.
func (picker *Picker) ShowDays() { picker.view = Days }

// MonthAllowed says whether a month of the grid, 0 to 11, has a day in
// bounds.
func (picker *Picker) MonthAllowed(cell int) bool {
	return picker.request.monthInBounds(Date{Year: picker.year, Month: time.Month(cell + 1), Day: 1})
}

// YearAllowed says whether a year of the grid, 0 to 11, has a day in
// bounds.
func (picker *Picker) YearAllowed(cell int) bool {
	return picker.request.yearInBounds(picker.firstYear + cell)
}

// Choose goes to a month or a year of the grid shown, 0 to 11, and back
// to the days, or from a year to the months' grid it was opened from.
// One with no day in bounds is refused.
func (picker *Picker) Choose(cell int) {
	if cell < 0 || cell >= gridSize {
		return
	}
	switch picker.view {
	case Months:
		if !picker.MonthAllowed(cell) {
			return
		}
		picker.month = Date{Year: picker.year, Month: time.Month(cell + 1), Day: 1}
	case Years:
		if !picker.YearAllowed(cell) {
			return
		}
		if picker.fromMonths {
			picker.year = picker.firstYear + cell
			picker.view, picker.cell = Months, int(picker.month.Month)-1
			return
		}
		month := Date{Year: picker.firstYear + cell, Month: picker.month.Month, Day: 1}
		// A year whose bounds leave out the month shown goes to the
		// nearest month that has a day in them.
		month = picker.request.clamp(month).FirstOfMonth()
		picker.month = month
	default:
		return
	}
	picker.view = Days
	picker.problem = ""
	picker.cursor = picker.request.clamp(picker.cursor.inMonth(picker.month))
}

// moveCell moves the cursor in the grid of months or years.
func (picker *Picker) moveCell(by int) {
	picker.cell = max(0, min(gridSize-1, picker.cell+by))
}

// Key acts on a key. In the days: the arrows move a day or a week, Page
// Up and Down a month (with Shift a year), Home and End to the week's
// ends, Enter or Space picks, Escape lets go of a range's first day or
// cancels, and Ctrl+Enter confirms a range or a set. In the grid of months or
// years: the arrows move, Page Up and Down step a year or twelve, Enter
// or Space goes to the one marked, and Escape back to the days.
func (picker *Picker) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if !picker.open || modifiers.Alt {
		return
	}
	if modifiers.Control {
		if key == ebiten.KeyEnter || key == ebiten.KeyNumpadEnter {
			picker.Confirm()
		}
		return
	}
	if picker.view != Days {
		picker.gridKey(key, modifiers)
		return
	}
	months := 1
	if modifiers.Shift {
		months = 12
	}
	switch key {
	case ebiten.KeyEscape:
		picker.Escape()
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeySpace:
		picker.Pick(picker.cursor)
	case ebiten.KeyArrowLeft:
		picker.MoveTo(picker.cursor.AddDays(-1))
	case ebiten.KeyArrowRight:
		picker.MoveTo(picker.cursor.AddDays(1))
	case ebiten.KeyArrowUp:
		picker.MoveTo(picker.cursor.AddDays(-7))
	case ebiten.KeyArrowDown:
		picker.MoveTo(picker.cursor.AddDays(7))
	case ebiten.KeyPageUp:
		picker.MoveTo(picker.cursor.AddMonths(-months))
	case ebiten.KeyPageDown:
		picker.MoveTo(picker.cursor.AddMonths(months))
	case ebiten.KeyHome:
		picker.MoveTo(picker.cursor.AddDays(-picker.offset(picker.cursor)))
	case ebiten.KeyEnd:
		picker.MoveTo(picker.cursor.AddDays(6 - picker.offset(picker.cursor)))
	}
}

func (picker *Picker) gridKey(key ebiten.Key, modifiers pixframe.Modifiers) {
	switch key {
	case ebiten.KeyEscape:
		picker.ShowDays()
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeySpace:
		picker.Choose(picker.cell)
	case ebiten.KeyArrowLeft:
		picker.moveCell(-1)
	case ebiten.KeyArrowRight:
		picker.moveCell(1)
	case ebiten.KeyArrowUp:
		picker.moveCell(-gridColumns)
	case ebiten.KeyArrowDown:
		picker.moveCell(gridColumns)
	case ebiten.KeyHome:
		picker.cell = 0
	case ebiten.KeyEnd:
		picker.cell = gridSize - 1
	case ebiten.KeyPageUp:
		picker.Previous()
	case ebiten.KeyPageDown:
		picker.Next()
	}
}

// Typed acts on a character: T goes to today. A character, not a key, so
// it is the letter T on any keyboard layout.
func (picker *Picker) Typed(character rune) {
	if picker.open && unicode.ToLower(character) == 't' {
		picker.GoToday()
	}
}

// Wheel steps through the months, or the years in their grids: up goes
// back.
func (picker *Picker) Wheel(delta float64) {
	switch {
	case delta > 0:
		picker.Previous()
	case delta < 0:
		picker.Next()
	}
}

// Pointer acts on the mouse: moving over a day or a cell marks it, and a
// press acts on what it is on. A press outside a modal does nothing; one
// outside a picker shown beneath something cancels, as a dropdown's
// list closes.
func (picker *Picker) Pointer(point stdimage.Point, pressed bool, released bool) {
	if !picker.open {
		return
	}
	if pressed && picker.Beneath() && !point.In(picker.layOut().box) {
		picker.Cancel()
		return
	}
	target := picker.targetAt(point)
	if point != picker.pointer {
		picker.hover(target)
	}
	picker.pointer = point
	if pressed {
		picker.press(target)
	}
}

// hover marks the day or cell under the mouse.
func (picker *Picker) hover(target target) {
	switch target.kind {
	case onDay:
		// A day of another month shown muted marks without moving the
		// month: the grid would jump under the mouse.
		if picker.request.inBounds(target.date) && target.date != picker.cursor {
			picker.problem = ""
			picker.cursor = target.date
		}
	case onCell:
		picker.cell = target.cell
	}
}

func (picker *Picker) press(target target) {
	switch target.kind {
	case onDay:
		picker.Pick(target.date)
	case onCell:
		picker.cell = target.cell
		picker.Choose(target.cell)
	case onPrevious:
		picker.Previous()
	case onNext:
		picker.Next()
	case onMonth:
		picker.ShowMonths()
	case onYear:
		picker.ShowYears()
	case onToday:
		picker.GoToday()
	case onCancel:
		picker.Cancel()
	case onClear:
		picker.Clear()
	case onConfirm:
		picker.Confirm()
	}
}

// CursorAt is the hand over what a click acts on.
func (picker *Picker) CursorAt(point stdimage.Point) pixframe.Cursor {
	if picker.open && picker.targetAt(point).active {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

func (picker *Picker) update() {
	if picker.quiet > 0 {
		picker.quiet--
		ebiten.AppendInputChars(nil) // read and let go
	} else {
		for _, character := range ebiten.AppendInputChars(nil) {
			picker.Typed(character)
			if !picker.open {
				return
			}
		}
	}
	modifiers := pixframe.HeldModifiers()
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeySpace} {
		if inpututil.IsKeyJustPressed(key) {
			picker.Key(key, modifiers)
			if !picker.open {
				return
			}
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowLeft, ebiten.KeyArrowRight, ebiten.KeyArrowUp, ebiten.KeyArrowDown,
		ebiten.KeyPageUp, ebiten.KeyPageDown, ebiten.KeyHome, ebiten.KeyEnd} {
		if repeated(key) {
			picker.Key(key, modifiers)
		}
	}
	if _, wheel := ebiten.Wheel(); wheel != 0 {
		picker.Wheel(wheel)
	}
	picker.Pointer(stdimage.Pt(ebiten.CursorPosition()),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft))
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
