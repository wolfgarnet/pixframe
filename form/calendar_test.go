package form

import (
	stdimage "image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/datepicker"
)

var alt = pixframe.Modifiers{Alt: true}

func TestCheckDateRangesAndDates(t *testing.T) {
	weekdays := &datepicker.Options{DisabledWeekdays: []datepicker.Weekday{datepicker.Sunday}, MaxDays: 3}
	tests := []struct {
		name    string
		field   Field
		typed   string
		value   string
		problem string
	}{
		{"a range", Field{Kind: DateRange}, "2026-12-03..2026-12-09", "2026-12-03..2026-12-09", ""},
		{"a range put in order", Field{Kind: DateRange}, " 2026-12-09 .. 2026-12-03 ", "2026-12-03..2026-12-09", ""},
		{"one day is a range of one", Field{Kind: DateRange}, "2026-12-03", "2026-12-03..2026-12-03", ""},
		{"an open range", Field{Kind: DateRange}, "2026-12-03..", "2026-12-03..", "A range as 2026-12-03..2026-12-09"},
		{"a range over a day the calendar can't pick", Field{Kind: DateRange, Calendar: weekdays}, "2026-12-19..2026-12-21", "2026-12-19..2026-12-21", "Sundays can't be picked"},
		{"a range too long", Field{Kind: DateRange, Calendar: &datepicker.Options{MaxDays: 3}}, "2026-12-01..2026-12-09", "2026-12-01..2026-12-09", "At most 3 days"},
		{"days", Field{Kind: Dates}, "2026-12-09, 2026-12-03,2026-12-09", "2026-12-03, 2026-12-09", ""},
		{"not days", Field{Kind: Dates}, "2026-12-09, soon", "2026-12-09, soon", "Days as 2026-12-03, 2026-12-05"},
		{"too many days", Field{Kind: Dates, Calendar: weekdays}, "2026-12-01, 2026-12-02, 2026-12-03, 2026-12-04", "2026-12-01, 2026-12-02, 2026-12-03, 2026-12-04", "At most 3 days"},
		{"a day the calendar can't pick", Field{Kind: Date, Calendar: &datepicker.Options{Min: datepicker.On(2026, time.December, 5)}}, "2026-12-04", "2026-12-04", "The first day that can be picked is 5 Dec 2026"},
		{"text with a calendar checks nothing of it", Field{Kind: Text, Calendar: weekdays}, "2026-12-20..", "2026-12-20..", ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value, problem := Check(test.field, test.typed)
			assert.Equal(t, test.value, value)
			assert.Equal(t, test.problem, problem)
		})
	}
}

func TestDateRangeAndDatesValues(t *testing.T) {
	values := Values{"stay": "2026-12-03..2026-12-09", "days": "2026-12-03, 2026-12-05", "empty": ""}
	first, last, ok := values.DateRange("stay")
	assert.True(t, ok)
	assert.Equal(t, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), first)
	assert.Equal(t, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), last)
	_, _, ok = values.DateRange("empty")
	assert.False(t, ok)
	assert.Equal(t, []time.Time{time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 5, 0, 0, 0, 0, time.UTC)}, values.Dates("days"))
	assert.Empty(t, values.Dates("empty"))
}

// dateForm has a date, a range, days, and a text field.
var dateForm = Form{Fields: []Field{
	{Name: "day", Label: "Day", Kind: Date, Value: "2026-12-10"},
	{Name: "stay", Label: "Stay", Kind: DateRange},
	{Name: "days", Label: "Days", Kind: Dates, Value: "2026-12-03"},
	{Name: "note", Label: "Note"},
}}

// alt+↓ opens a date field's calendar beneath it, on its day; a day
// picked is written in it.
func TestADateFieldsCalendar(t *testing.T) {
	modal := testModal(t)
	modal.Open(dateForm, func(Values) {})
	assert.Contains(t, modal.hint(), "alt+↓: calendar")
	picker := modal.DatePicker()

	modal.Key(ebiten.KeyArrowDown, alt)
	require.True(t, picker.IsOpen())
	assert.True(t, picker.Beneath())
	assert.Equal(t, modal.layOut().fields[0].Max.Y, picker.Options().Under().Max.Y, "beneath the field")
	assert.Equal(t, datepicker.Single, picker.Options().Mode)
	assert.Equal(t, datepicker.On(2026, time.December, 10), picker.Cursor(), "on the field's day")
	picker.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	picker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.False(t, picker.IsOpen())
	assert.Equal(t, "2026-12-11", modal.Text(0))
	assert.True(t, modal.IsOpen(), "the form stays")

	// A text field has no calendar: alt+↓ does nothing.
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyArrowDown, alt)
	assert.False(t, picker.IsOpen())
	assert.NotContains(t, modal.hint(), "calendar")
	modal.draw(ebiten.NewImage(1000, 800))
}

// A range field's calendar picks a range, a dates field's days; a click
// on the button at the end opens it, and ctrl+o too.
func TestRangeAndDatesFieldsCalendars(t *testing.T) {
	modal := testModal(t)
	var got Values
	modal.Open(dateForm, func(values Values) { got = values })
	picker := modal.DatePicker()

	button := modal.browseBox(1, modal.layOut().fields[1])
	require.False(t, button.Empty())
	assert.Equal(t, button.Dx(), button.Dy(), "a square for the icon")
	assert.Equal(t, pixframe.CursorPointer, modal.CursorAt(button.Min.Add(stdimage.Pt(2, 2))))
	clickAt(modal, button.Min.Add(stdimage.Pt(2, 2)))
	require.True(t, picker.IsOpen())
	assert.Equal(t, 1, modal.Focused())
	assert.Equal(t, datepicker.Range, picker.Options().Mode)
	picker.Pick(datepicker.On(2026, time.December, 9))
	picker.Pick(datepicker.On(2026, time.December, 3))
	picker.Confirm()
	assert.Equal(t, "2026-12-03..2026-12-09", modal.Text(1))

	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyO, pixframe.Modifiers{Control: true})
	require.True(t, picker.IsOpen())
	assert.Equal(t, datepicker.Multiple, picker.Options().Mode)
	assert.Equal(t, []datepicker.Date{datepicker.On(2026, time.December, 3)}, picker.Dates(), "the days the field holds")
	picker.Pick(datepicker.On(2026, time.December, 1))
	picker.Confirm()
	assert.Equal(t, "2026-12-01, 2026-12-03", modal.Text(2))

	modal.Submit()
	first, last, ok := got.DateRange("stay")
	require.True(t, ok)
	assert.Equal(t, 3, first.Day())
	assert.Equal(t, 9, last.Day())
	assert.Len(t, got.Dates("days"), 2)
}

// A cancelled calendar leaves the field as it was; a day picked after the
// form closed goes nowhere.
func TestACalendarCancelled(t *testing.T) {
	modal := testModal(t)
	modal.Open(dateForm, func(Values) {})
	picker := modal.DatePicker()
	modal.OpenCalendar(0)
	picker.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	picker.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.Equal(t, "2026-12-10", modal.Text(0))

	modal.OpenCalendar(0)
	modal.Close()
	assert.True(t, picker.Options().Under().Empty(), "the form closed, nothing to hang from")
	picker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.False(t, modal.IsOpen())
}

// A field's Calendar options reach its calendar; the app's own Browse goes
// before a calendar.
func TestCalendarOptionsAndBrowse(t *testing.T) {
	modal := testModal(t)
	browsed := 0
	modal.Open(Form{Fields: []Field{
		{Name: "day", Label: "Day", Kind: Date, Calendar: &datepicker.Options{WeekNumbers: true, Min: datepicker.On(2026, time.December, 1)}},
		{Name: "other", Label: "Other", Kind: Date, Browse: func(string, func(string)) { browsed++ }},
		{Name: "since", Label: "Since", Kind: Text, Calendar: &datepicker.Options{Mode: datepicker.Range}},
	}}, func(Values) {})
	picker := modal.DatePicker()
	modal.OpenCalendar(0)
	require.True(t, picker.IsOpen())
	assert.True(t, picker.Options().WeekNumbers)
	assert.Equal(t, datepicker.On(2026, time.December, 1), picker.Options().Min)
	picker.Close()

	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyO, pixframe.Modifiers{Control: true})
	assert.Equal(t, 1, browsed)
	assert.False(t, picker.IsOpen())

	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyArrowDown, alt)
	require.True(t, picker.IsOpen(), "a text field with a calendar opens it")
	assert.Equal(t, datepicker.Range, picker.Options().Mode)
}
