package datepicker

import (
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
	"github.com/wolfgarnet/pixframe/widgets"
)

var (
	none  = pixframe.Modifiers{}
	shift = pixframe.Modifiers{Shift: true}
)

// today is the tests' today: Sunday 20 December 2026.
var today = On(2026, time.December, 20)

func testPicker(t *testing.T) *Picker {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	picker := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face})
	picker.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 1000, 800) }
	picker.Today = func() Date { return today }
	return picker
}

// centre is the middle of a box.
func centre(box stdimage.Rectangle) stdimage.Point {
	return stdimage.Pt((box.Min.X+box.Max.X)/2, (box.Min.Y+box.Max.Y)/2)
}

// dayPoint is the middle of a day in the grid shown.
func dayPoint(t *testing.T, picker *Picker, date Date) stdimage.Point {
	t.Helper()
	index := 0
	for first := picker.FirstShown(); first.Before(date); first = first.AddDays(1) {
		index++
	}
	require.Less(t, index, rows*7, "the day is in the grid")
	return centre(picker.layOut().dayRect(index))
}

// click presses and lets go at a point.
func click(picker *Picker, point stdimage.Point) {
	picker.Pointer(point, true, false)
	picker.Pointer(point, false, true)
}

func TestOpensOnTheValueOrToday(t *testing.T) {
	tests := []struct {
		name    string
		options Options
		month   Date
		cursor  Date
	}{
		{"today", Options{}, On(2026, time.December, 1), today},
		{"the value", Options{Value: On(2027, time.March, 9)}, On(2027, time.March, 1), On(2027, time.March, 9)},
		{"a month given", Options{Month: On(2027, time.February, 14)}, On(2027, time.February, 1), On(2027, time.February, 20)},
		{"within the bounds", Options{Min: On(2027, time.January, 5)}, On(2027, time.January, 1), On(2027, time.January, 5)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			picker := testPicker(t)
			picker.Open(test.options, nil)
			assert.True(t, picker.IsOpen())
			assert.Equal(t, test.month, picker.Month())
			assert.Equal(t, test.cursor, picker.Cursor())
			assert.Equal(t, Days, picker.View())
		})
	}
}

// The grid starts on the week's first day: Monday unless the options say.
func TestTheWeekStarts(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{}, nil)
	assert.Equal(t, On(2026, time.November, 30), picker.FirstShown(), "December 2026 starts on a Tuesday")

	picker.Open(Options{WeekStart: Sunday}, nil)
	assert.Equal(t, On(2026, time.November, 29), picker.FirstShown())

	picker.Open(Options{WeekStart: Tuesday}, nil)
	assert.Equal(t, On(2026, time.December, 1), picker.FirstShown())
}

func TestKeysMoveTheCursor(t *testing.T) {
	tests := []struct {
		name      string
		key       ebiten.Key
		modifiers pixframe.Modifiers
		want      Date
	}{
		{"a day back", ebiten.KeyArrowLeft, none, On(2026, time.December, 19)},
		{"a day on", ebiten.KeyArrowRight, none, On(2026, time.December, 21)},
		{"a week back", ebiten.KeyArrowUp, none, On(2026, time.December, 13)},
		{"a week on, into January", ebiten.KeyArrowDown, none, On(2026, time.December, 27)},
		{"a month back", ebiten.KeyPageUp, none, On(2026, time.November, 20)},
		{"a month on", ebiten.KeyPageDown, none, On(2027, time.January, 20)},
		{"a year back", ebiten.KeyPageUp, shift, On(2025, time.December, 20)},
		{"the week's start, a Monday", ebiten.KeyHome, none, On(2026, time.December, 14)},
		{"the week's end, a Sunday", ebiten.KeyEnd, none, On(2026, time.December, 20)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			picker := testPicker(t)
			picker.Open(Options{}, nil)
			picker.Key(test.key, test.modifiers)
			assert.Equal(t, test.want, picker.Cursor())
			assert.Equal(t, test.want.FirstOfMonth(), picker.Month(), "the month follows the cursor")
		})
	}

	picker := testPicker(t)
	picker.Open(Options{Value: On(2026, time.December, 31)}, nil)
	picker.Key(ebiten.KeyArrowRight, none)
	assert.Equal(t, On(2027, time.January, 1), picker.Cursor())
	assert.Equal(t, On(2027, time.January, 1), picker.Month(), "into the next month")
}

func TestKeysStayWithinTheBounds(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{Min: On(2026, time.December, 18), Max: On(2026, time.December, 22)}, nil)
	picker.Key(ebiten.KeyArrowUp, none)
	assert.Equal(t, On(2026, time.December, 18), picker.Cursor())
	picker.Key(ebiten.KeyPageDown, none)
	assert.Equal(t, On(2026, time.December, 22), picker.Cursor())
	assert.False(t, picker.CanStep(1), "no day of January is in bounds")
	assert.False(t, picker.CanStep(-1))
	picker.Next()
	assert.Equal(t, On(2026, time.December, 1), picker.Month(), "› does nothing")
}

func TestEnterPicksAndEscapeCancels(t *testing.T) {
	picker := testPicker(t)
	var got []Selection
	picker.Open(Options{}, func(selection Selection) { got = append(got, selection) })
	picker.Key(ebiten.KeyArrowRight, none)
	picker.Key(ebiten.KeyEnter, none)
	assert.False(t, picker.IsOpen())
	require.Len(t, got, 1)
	assert.Equal(t, On(2026, time.December, 21), got[0].Date)
	assert.Equal(t, "2026-12-21", got[0].Text())

	cancelled := false
	picker.Open(Options{Cancelled: func() { cancelled = true }}, func(selection Selection) { got = append(got, selection) })
	picker.Key(ebiten.KeyEscape, none)
	assert.False(t, picker.IsOpen())
	assert.True(t, cancelled)
	assert.Len(t, got, 1, "nothing picked")
}

// A day that can't be picked stays, and the foot says why.
func TestADayThatCantBePicked(t *testing.T) {
	picker := testPicker(t)
	picked := false
	picker.Open(Options{DisabledWeekdays: []Weekday{Saturday, Sunday}}, func(Selection) { picked = true })
	line, problem := picker.Line()
	assert.Equal(t, "Sundays can't be picked", line, "the cursor starts on today, a Sunday")
	assert.True(t, problem)

	picker.Key(ebiten.KeySpace, none)
	assert.True(t, picker.IsOpen())
	assert.False(t, picked)
	assert.Equal(t, "Sundays can't be picked", picker.Problem())

	picker.Key(ebiten.KeyArrowRight, none)
	assert.Equal(t, "", picker.Problem(), "moving clears it")
	line, problem = picker.Line()
	assert.Equal(t, "Monday 21 December 2026", line)
	assert.False(t, problem)
}

func TestTTypedGoesToToday(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{Value: On(2025, time.June, 3)}, nil)
	picker.ShowYears()
	picker.Typed('T')
	assert.Equal(t, today, picker.Cursor())
	assert.Equal(t, Days, picker.View())
}

func TestAClickPicksADay(t *testing.T) {
	picker := testPicker(t)
	var got Date
	picker.Open(Options{}, func(selection Selection) { got = selection.Date })
	click(picker, dayPoint(t, picker, On(2026, time.December, 3)))
	assert.False(t, picker.IsOpen())
	assert.Equal(t, On(2026, time.December, 3), got)

	// A muted day of the month after is picked too.
	picker.Open(Options{}, func(selection Selection) { got = selection.Date })
	click(picker, dayPoint(t, picker, On(2027, time.January, 2)))
	assert.Equal(t, On(2027, time.January, 2), got)
}

func TestTheMouseMarksAndMoves(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{}, nil)
	point := dayPoint(t, picker, On(2026, time.December, 9))
	picker.Pointer(point, false, false)
	assert.Equal(t, On(2026, time.December, 9), picker.Cursor())
	assert.Equal(t, pixframe.CursorPointer, picker.CursorAt(point))

	layout := picker.layOut()
	click(picker, centre(layout.next))
	assert.Equal(t, On(2027, time.January, 1), picker.Month())
	click(picker, centre(layout.previous))
	click(picker, centre(layout.previous))
	assert.Equal(t, On(2026, time.November, 1), picker.Month())

	picker.Wheel(-1)
	assert.Equal(t, On(2026, time.December, 1), picker.Month(), "the wheel down steps on")

	click(picker, centre(picker.layOut().cancel))
	assert.False(t, picker.IsOpen())
}

// A press outside the box does nothing: the picker is a modal.
func TestAPressOutsideStays(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{}, nil)
	click(picker, stdimage.Pt(2, 2))
	assert.True(t, picker.IsOpen())
}

func TestTheMonthsGrid(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{}, nil)
	click(picker, centre(picker.layOut().month))
	require.Equal(t, Months, picker.View())
	assert.Equal(t, 11, picker.Cell(), "on December")

	picker.Key(ebiten.KeyArrowUp, none)
	assert.Equal(t, 7, picker.Cell(), "August, a row up")
	picker.Key(ebiten.KeyPageDown, none)
	assert.Equal(t, 2027, picker.Year())
	assert.Equal(t, On(2026, time.December, 1), picker.Month(), "the month shown waits for a choice")
	picker.Key(ebiten.KeyEnter, none)
	assert.Equal(t, Days, picker.View())
	assert.Equal(t, On(2027, time.August, 1), picker.Month())
	assert.Equal(t, On(2027, time.August, 20), picker.Cursor())

	// Escape goes back to the days as they were.
	picker.ShowMonths()
	picker.Next()
	picker.Key(ebiten.KeyEscape, none)
	assert.True(t, picker.IsOpen())
	assert.Equal(t, Days, picker.View())
	assert.Equal(t, On(2027, time.August, 1), picker.Month())

	// A click on a month goes to it.
	picker.ShowMonths()
	click(picker, centre(picker.layOut().cellRect(1)))
	assert.Equal(t, On(2027, time.February, 1), picker.Month())
	assert.Equal(t, On(2027, time.February, 20), picker.Cursor())
}

func TestTheYearsGrid(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{}, nil)
	click(picker, centre(picker.layOut().year))
	require.Equal(t, Years, picker.View())
	assert.Equal(t, 2016, picker.FirstYear())
	assert.Equal(t, 10, picker.Cell(), "on 2026")
	picker.Previous()
	assert.Equal(t, 2004, picker.FirstYear())
	click(picker, centre(picker.layOut().cellRect(3)))
	assert.Equal(t, Days, picker.View())
	assert.Equal(t, On(2007, time.December, 1), picker.Month(), "the month stays")

	// From the months' grid, a year goes back to the months.
	picker.ShowMonths()
	click(picker, centre(picker.layOut().year))
	require.Equal(t, Years, picker.View())
	picker.Key(ebiten.KeyArrowRight, none)
	picker.Key(ebiten.KeyEnter, none)
	assert.Equal(t, Months, picker.View())
	assert.Equal(t, 2008, picker.Year())
}

// Months and years with no day in bounds can't be chosen.
func TestTheGridsKeepTheBounds(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{Min: On(2026, time.March, 15), Max: On(2027, time.February, 10)}, nil)
	picker.ShowMonths()
	assert.False(t, picker.MonthAllowed(1), "February 2026")
	assert.True(t, picker.MonthAllowed(2), "March 2026")
	picker.Choose(1)
	assert.Equal(t, Months, picker.View(), "refused")

	picker.ShowDays()
	picker.ShowYears()
	assert.False(t, picker.YearAllowed(2028-picker.FirstYear()))
	picker.Choose(2027 - picker.FirstYear())
	assert.Equal(t, On(2027, time.February, 1), picker.Month(), "December 2027 is out, so its nearest month")
	assert.Equal(t, On(2027, time.February, 10), picker.Cursor())
}

// The box keeps its width while the line at its foot changes, and makes
// room for week numbers.
func TestTheBoxKeepsItsWidth(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{Min: On(2026, time.December, 18), DisabledWeekdays: []Weekday{Sunday}}, nil)
	width := picker.layOut().box.Dx()
	picker.Key(ebiten.KeySpace, none)
	assert.NotEmpty(t, picker.Problem())
	assert.Equal(t, width, picker.layOut().box.Dx())

	picker.Open(Options{WeekNumbers: true}, nil)
	layout := picker.layOut()
	assert.False(t, layout.weeks.Empty())
	assert.Equal(t, layout.grid.Min.X, layout.weeks.Max.X, "the week numbers are left of the days")
	assert.True(t, layout.area.In(layout.box))
}
