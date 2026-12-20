package sheet

import (
	"slices"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/datepicker"
)

// markPath marks the row at a path.
func markPath(t *testing.T, sheet *Sheet, path string) int {
	t.Helper()
	index := slices.IndexFunc(sheet.entries, func(each *entry) bool { return each.path == path })
	require.GreaterOrEqual(t, index, 0)
	sheet.markRow(index)
	return index
}

// A date row has a calendar button; alt+↓ or a click on it opens the
// calendar beneath the value, and a day picked is the row's.
func TestADateRowsCalendar(t *testing.T) {
	sheet, changes := testSheet(t)
	index := markPath(t, sheet, "opened")
	button := sheet.calendarBox(index)
	require.False(t, button.Empty())
	assert.True(t, sheet.calendarBox(markPath(t, sheet, "staff")).Empty(), "only dates have one")
	assert.Equal(t, pixframe.CursorPointer, sheet.CursorAt(button.Min.Add(button.Size().Div(2))))

	sheet.Pointer(button.Min.Add(button.Size().Div(2)), true)
	picker := sheet.Calendar()
	require.True(t, picker.IsOpen())
	assert.Equal(t, sheet.valueBox(index), picker.Options().Under(), "beneath the value")
	assert.Equal(t, datepicker.On(2020, time.March, 1), picker.Cursor())
	picker.Key(ebiten.KeyArrowRight, none)
	picker.Key(ebiten.KeyEnter, none)
	assert.Equal(t, []string{"opened=2020-03-02"}, *changes)
	assert.Contains(t, sheet.Modified(), "opened")

	sheet.Key(ebiten.KeyArrowDown, pixframe.Modifiers{Alt: true})
	require.True(t, picker.IsOpen(), "alt+↓ on the row marked")
	picker.Key(ebiten.KeyEscape, none)
	assert.Len(t, *changes, 1, "cancelled, nothing changes")
}

// With the row's field open, the calendar starts from what is typed; a
// day picked closes the field, and a cancel leaves it open.
func TestACalendarFromTheField(t *testing.T) {
	sheet, changes := testSheet(t)
	markPath(t, sheet, "opened")
	sheet.Activate()
	require.True(t, sheet.editing >= 0)
	sheet.field.SetText("2021-07-15")
	sheet.Key(ebiten.KeyArrowDown, pixframe.Modifiers{Alt: true})
	picker := sheet.Calendar()
	require.True(t, picker.IsOpen())
	assert.Equal(t, datepicker.On(2021, time.July, 15), picker.Cursor())
	picker.Key(ebiten.KeyEscape, none)
	assert.True(t, sheet.editing >= 0, "the field stays open")

	sheet.Key(ebiten.KeyArrowDown, pixframe.Modifiers{Alt: true})
	picker.Pick(datepicker.On(2021, time.July, 16))
	assert.Equal(t, -1, sheet.editing)
	assert.Equal(t, []string{"opened=2021-07-16"}, *changes)
}

// A row's Calendar options reach the calendar, and days it can't pick
// are refused when typed.
func TestADateRowsCalendarOptions(t *testing.T) {
	sheet, _ := testSheet(t)
	rows := slices.Clone(shopRows)
	rows[3].Calendar = &datepicker.Options{DisabledWeekdays: []datepicker.Weekday{datepicker.Sunday}}
	sheet.SetRows(rows)
	markPath(t, sheet, "opened")
	sheet.Activate()
	sheet.field.SetText("2026-12-20")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "Sundays can't be picked", sheet.entries[sheet.editing].problem)
	sheet.Escape()

	sheet.OpenCalendar("opened")
	assert.Equal(t, []datepicker.Weekday{datepicker.Sunday}, sheet.Calendar().Options().DisabledWeekdays)
}
