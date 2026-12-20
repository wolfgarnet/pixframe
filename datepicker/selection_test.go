package datepicker

import (
	"encoding/json"
	stdimage "image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
)

var control = pixframe.Modifiers{Control: true}

func december(day int) Date { return On(2026, time.December, day) }

// hoverOn moves the mouse onto a day without pressing.
func hoverOn(t *testing.T, picker *Picker, date Date) {
	t.Helper()
	picker.Pointer(dayPoint(t, picker, date), false, false)
}

// A range: the first click sets the start, the marks follow the mouse in
// either direction, the second click the end, and Confirm keeps it.
func TestARangeByTheMouse(t *testing.T) {
	picker := testPicker(t)
	var got []Selection
	picker.Open(Options{Mode: Range}, func(selection Selection) { got = append(got, selection) })
	line, _ := picker.Line()
	assert.Equal(t, "Pick the first day", line)
	assert.False(t, picker.CanConfirm())

	click(picker, dayPoint(t, picker, december(9)))
	assert.True(t, picker.IsOpen(), "a range waits for its other end")
	assert.Equal(t, december(9), picker.Anchor())

	hoverOn(t, picker, december(12))
	first, last, why := picker.Preview()
	assert.Equal(t, december(9), first)
	assert.Equal(t, december(12), last)
	assert.Empty(t, why)
	line, _ = picker.Line()
	assert.Equal(t, "9 – 12 Dec 2026 · 4 days", line)

	hoverOn(t, picker, december(3))
	first, last, _ = picker.Preview()
	assert.Equal(t, december(3), first, "backwards too")
	assert.Equal(t, december(9), last)
	end, inside := picker.mark(december(5), first, last)
	assert.False(t, end)
	assert.True(t, inside)

	click(picker, dayPoint(t, picker, december(3)))
	assert.True(t, picker.Anchor().IsZero())
	first, last = picker.Range()
	assert.Equal(t, december(3), first)
	assert.Equal(t, december(9), last)
	assert.True(t, picker.CanConfirm())
	assert.True(t, picker.IsOpen())

	click(picker, centre(picker.layOut().confirm))
	assert.False(t, picker.IsOpen())
	require.Len(t, got, 1)
	assert.Equal(t, Selection{Mode: Range, First: december(3), Last: december(9)}, got[0])
	assert.Equal(t, "2026-12-03..2026-12-09", got[0].Text())
}

// A range goes on across the months stepped to while it waits.
func TestARangeAcrossMonths(t *testing.T) {
	picker := testPicker(t)
	var got Selection
	picker.Open(Options{Mode: Range}, func(selection Selection) { got = selection })
	picker.Key(ebiten.KeyEnter, none)
	click(picker, centre(picker.layOut().next))
	click(picker, dayPoint(t, picker, On(2027, time.January, 6)))
	picker.Key(ebiten.KeyEnter, control)
	assert.Equal(t, today, got.First)
	assert.Equal(t, On(2027, time.January, 6), got.Last)
}

// The keys pick a range as the mouse does; Ctrl+Enter confirms, and
// Enter alone starts a new range instead.
func TestARangeByTheKeys(t *testing.T) {
	picker := testPicker(t)
	var got Selection
	picker.Open(Options{Mode: Range}, func(selection Selection) { got = selection })
	picker.Key(ebiten.KeySpace, none)
	picker.Key(ebiten.KeyArrowDown, none)
	_, last, _ := picker.Preview()
	assert.Equal(t, december(27), last, "the marks follow the keys")
	picker.Key(ebiten.KeyEnter, none)
	first, last := picker.Range()
	assert.Equal(t, today, first)
	assert.Equal(t, december(27), last)

	picker.Key(ebiten.KeyEnter, none)
	assert.True(t, picker.IsOpen(), "Enter doesn't confirm")
	assert.Equal(t, december(27), picker.Anchor(), "it starts a new range")
	first, _ = picker.Range()
	assert.True(t, first.IsZero())

	picker.Key(ebiten.KeyEnter, none)
	picker.Key(ebiten.KeyEnter, control)
	assert.False(t, picker.IsOpen())
	assert.Equal(t, december(27), got.First, "a range of one day")
	assert.Equal(t, december(27), got.Last)
}

// A range stops short of a day that can't be picked, or of MaxDays, and
// says why; picking past it is refused.
func TestARangeStopsShort(t *testing.T) {
	tests := []struct {
		name    string
		options Options
		end     Date
		last    Date
		why     string
	}{
		{"a day that can't be picked", Options{Mode: Range, DisabledDays: []Date{december(24)}}, december(28), december(23), "A range can't take in 24 Dec 2026"},
		{"a weekday that can't be picked", Options{Mode: Range, DisabledWeekdays: []Weekday{Saturday}}, december(25), december(25), ""},
		{"the cursor's own day", Options{Mode: Range, DisabledWeekdays: []Weekday{Saturday}}, december(26), december(25), "Saturdays can't be picked"},
		{"MaxDays", Options{Mode: Range, MaxDays: 3}, december(28), december(23), "At most 3 days"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			picker := testPicker(t)
			picker.Open(test.options, nil)
			picker.Pick(december(21))
			hoverOn(t, picker, test.end)
			_, last, why := picker.Preview()
			assert.Equal(t, test.last, last)
			assert.Equal(t, test.why, why)
			line, problem := picker.Line()
			if test.why == "" {
				assert.False(t, problem)
				return
			}
			assert.True(t, problem)
			assert.Equal(t, test.why, line)
			picker.Pick(test.end)
			assert.Equal(t, december(21), picker.Anchor(), "refused: the range still waits")
			assert.False(t, picker.CanConfirm())
		})
	}
}

// Escape lets go of a range's first day, then cancels.
func TestEscapeInARange(t *testing.T) {
	picker := testPicker(t)
	cancelled := false
	picker.Open(Options{Mode: Range, Cancelled: func() { cancelled = true }}, nil)
	picker.Key(ebiten.KeyEnter, none)
	require.False(t, picker.Anchor().IsZero())
	picker.Key(ebiten.KeyEscape, none)
	assert.True(t, picker.Anchor().IsZero())
	assert.True(t, picker.IsOpen())
	picker.Key(ebiten.KeyEscape, none)
	assert.False(t, picker.IsOpen())
	assert.True(t, cancelled)
}

// A range picked already shows, and opens on its first day.
func TestARangeGiven(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{Mode: Range, First: On(2027, time.March, 9), Last: On(2027, time.March, 2)}, nil)
	first, last := picker.Range()
	assert.Equal(t, On(2027, time.March, 2), first, "put in order")
	assert.Equal(t, On(2027, time.March, 9), last)
	assert.Equal(t, On(2027, time.March, 2), picker.Cursor())
	assert.True(t, picker.CanConfirm())
	end, _ := picker.mark(On(2027, time.March, 9), Date{}, Date{})
	assert.True(t, end)
}

// A set: each click adds a day or takes it away, MaxDays stops it, and
// Confirm keeps the days in order.
func TestASet(t *testing.T) {
	picker := testPicker(t)
	var got Selection
	picker.Open(Options{Mode: Multiple, MaxDays: 3, Dates: []Date{december(30)}}, func(selection Selection) { got = selection })
	assert.Equal(t, december(30), picker.Cursor(), "on the first day given")
	click(picker, dayPoint(t, picker, december(9)))
	click(picker, dayPoint(t, picker, december(3)))
	assert.Equal(t, []Date{december(3), december(9), december(30)}, picker.Dates())
	line, _ := picker.Line()
	assert.Equal(t, "3 days picked", line)

	click(picker, dayPoint(t, picker, december(15)))
	assert.Equal(t, "At most 3 days", picker.Problem())
	assert.Len(t, picker.Dates(), 3)

	click(picker, dayPoint(t, picker, december(9)))
	assert.Equal(t, []Date{december(3), december(30)}, picker.Dates(), "taken away")
	picker.Key(ebiten.KeySpace, none)
	assert.Equal(t, []Date{december(3), december(9), december(30)}, picker.Dates(), "Space adds the day marked")

	picker.Key(ebiten.KeyEnter, control)
	assert.False(t, picker.IsOpen())
	assert.Equal(t, Selection{Mode: Multiple, Dates: []Date{december(3), december(9), december(30)}}, got)
	assert.Equal(t, "2026-12-03, 2026-12-09, 2026-12-30", got.Text())
}

// Clear lets go of all; Confirm with nothing picked stays and says why.
func TestClearAndNothingToConfirm(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{Mode: Multiple}, nil)
	picker.Pick(december(4))
	click(picker, centre(picker.layOut().clear))
	assert.Empty(t, picker.Dates())
	picker.Confirm()
	assert.True(t, picker.IsOpen())
	assert.Equal(t, "Pick a day first", picker.Problem())
	assert.Equal(t, pixframe.CursorDefault, picker.CursorAt(centre(picker.layOut().confirm)), "Confirm is muted")

	picker.Open(Options{Mode: Range}, nil)
	picker.Pick(december(4))
	picker.Confirm()
	assert.Equal(t, "Pick the last day first", picker.Problem())
}

// Single has no Clear or Confirm; ranges and sets have both, and the box
// is wide enough for them.
func TestTheButtons(t *testing.T) {
	picker := testPicker(t)
	picker.Open(Options{}, nil)
	layout := picker.layOut()
	assert.True(t, layout.clear.Empty())
	assert.True(t, layout.confirm.Empty())

	for _, mode := range []Mode{Range, Multiple} {
		picker.Open(Options{Mode: mode}, nil)
		layout = picker.layOut()
		buttons := []stdimage.Rectangle{layout.today, layout.clear, layout.cancel, layout.confirm}
		for index, button := range buttons {
			assert.True(t, button.In(layout.box), "%v button %d is in the box", mode, index)
			if index > 0 {
				assert.Less(t, buttons[index-1].Max.X, button.Min.X, "%v buttons in a row", mode)
			}
		}
	}
}

func TestModesInJSON(t *testing.T) {
	written, err := json.Marshal(Options{Mode: Range, First: december(3), Last: december(9), MaxDays: 14})
	require.NoError(t, err)
	assert.JSONEq(t, `{"mode": "range", "first": "2026-12-03", "last": "2026-12-09", "maxDays": 14}`, string(written))

	var read Options
	require.NoError(t, json.Unmarshal([]byte(`{"mode": "Multiple", "dates": ["2026-12-09", "2026-12-03"]}`), &read))
	assert.Equal(t, Multiple, read.Mode)
	assert.Len(t, read.Dates, 2)
	assert.Error(t, json.Unmarshal([]byte(`{"mode": "several"}`), &read))

	written, err = json.Marshal(Options{})
	require.NoError(t, err)
	assert.JSONEq(t, `{}`, string(written), "single is left out")
}

func TestRangeWords(t *testing.T) {
	tests := []struct {
		first, last Date
		want        string
	}{
		{december(3), december(3), "3 Dec 2026 · 1 day"},
		{december(3), december(9), "3 – 9 Dec 2026 · 7 days"},
		{december(28), On(2027, time.January, 3), "28 Dec 2026 – 3 Jan 2027 · 7 days"},
		{On(2026, time.November, 28), december(2), "28 Nov – 2 Dec 2026 · 5 days"},
		{december(9), december(3), "3 – 9 Dec 2026 · 7 days"},
	}
	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			assert.Equal(t, test.want, RangeWords(test.first, test.last))
		})
	}
}
