package datepicker

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDateArithmetic(t *testing.T) {
	tests := []struct {
		name string
		got  Date
		want Date
	}{
		{"a day on", On(2026, time.December, 31).AddDays(1), On(2027, time.January, 1)},
		{"a week back", On(2026, time.March, 3).AddDays(-7), On(2026, time.February, 24)},
		{"a month on, kept in its month", On(2026, time.January, 31).AddMonths(1), On(2026, time.February, 28)},
		{"a leap February", On(2028, time.January, 31).AddMonths(1), On(2028, time.February, 29)},
		{"a year back", On(2026, time.May, 15).AddMonths(-12), On(2025, time.May, 15)},
		{"the last of the month", On(2026, time.February, 10).LastOfMonth(), On(2026, time.February, 28)},
		{"put right", On(2026, time.December, 32), On(2027, time.January, 1)},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, test.got)
		})
	}
}

func TestDateCompareAndWords(t *testing.T) {
	first, second := On(2026, time.December, 20), On(2027, time.January, 2)
	assert.True(t, first.Before(second))
	assert.True(t, second.After(first))
	assert.Equal(t, 0, first.Compare(On(2026, time.December, 20)))
	assert.Equal(t, Sunday, first.Weekday())
	assert.Equal(t, Saturday, second.Weekday())
	assert.Equal(t, "Sunday 20 December 2026", first.Words())
	assert.Equal(t, "20 Dec 2026", first.Short())
	assert.Equal(t, 53, On(2026, time.December, 31).Week(), "2026 has 53 ISO weeks")
	assert.Equal(t, 1, On(2027, time.January, 4).Week())
}

func TestDateText(t *testing.T) {
	date, err := Parse(" 2026-02-03 ")
	require.NoError(t, err)
	assert.Equal(t, On(2026, time.February, 3), date)
	assert.Equal(t, "2026-02-03", date.String())
	assert.Equal(t, "", Date{}.String())

	_, err = Parse("3/2/2026")
	assert.Error(t, err)
}

func TestWeekdays(t *testing.T) {
	assert.Equal(t, "Monday", Monday.String())
	assert.Equal(t, "Su", Sunday.Short())
	assert.Equal(t, "", Weekday(0).String())
	assert.Equal(t, Monday, Sunday.next(1))
	assert.Equal(t, Sunday, Monday.next(6))
	assert.Equal(t, Saturday, Sunday.next(6))
}

// Options are plain data: they go to JSON and back, dates as 2026-12-20
// and weekdays by name, and what is left out is left out.
func TestOptionsInJSON(t *testing.T) {
	options := Options{
		Title:            "Delivery",
		Value:            On(2026, time.December, 20),
		WeekStart:        Sunday,
		Min:              On(2026, time.December, 1),
		DisabledWeekdays: []Weekday{Saturday, Sunday},
		DisabledDays:     []Date{On(2026, time.December, 24)},
		WeekNumbers:      true,
	}
	written, err := json.Marshal(options)
	require.NoError(t, err)
	assert.JSONEq(t, `{
		"title": "Delivery",
		"value": "2026-12-20",
		"weekStart": "sunday",
		"min": "2026-12-01",
		"disabledWeekdays": ["saturday", "sunday"],
		"disabledDays": ["2026-12-24"],
		"weekNumbers": true
	}`, string(written))

	var read Options
	require.NoError(t, json.Unmarshal(written, &read))
	assert.Equal(t, options, read)

	require.NoError(t, json.Unmarshal([]byte(`{"weekStart": "Sat", "max": "2027-01-31"}`), &read))
	assert.Equal(t, Saturday, read.WeekStart, "three letters, any case")

	assert.Error(t, json.Unmarshal([]byte(`{"weekStart": "someday"}`), &read))
	assert.Error(t, json.Unmarshal([]byte(`{"min": "tomorrow"}`), &read))
}

func TestWhyADayCantBePicked(t *testing.T) {
	options := Options{
		Min:              On(2026, time.December, 2),
		Max:              On(2026, time.December, 30),
		DisabledWeekdays: []Weekday{Sunday},
		DisabledDays:     []Date{On(2026, time.December, 24)},
		Disabled:         func(date Date) bool { return date.Day == 25 },
	}
	tests := []struct {
		date Date
		why  string
	}{
		{On(2026, time.December, 1), "The first day that can be picked is 2 Dec 2026"},
		{On(2026, time.December, 31), "The last day that can be picked is 30 Dec 2026"},
		{On(2026, time.December, 20), "Sundays can't be picked"},
		{On(2026, time.December, 24), "24 Dec 2026 can't be picked"},
		{On(2026, time.December, 25), "25 Dec 2026 can't be picked"},
		{On(2026, time.December, 21), ""},
	}
	for _, test := range tests {
		t.Run(test.date.String(), func(t *testing.T) {
			assert.Equal(t, test.why, options.Why(test.date))
		})
	}
}
