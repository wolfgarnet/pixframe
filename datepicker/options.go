package datepicker

import (
	"fmt"
	stdimage "image"
	"slices"
	"strings"
	"time"
)

// Mode is what a picker picks: one day, a range of days, or any number
// of days. In JSON, and as text, it is its name: "range".
type Mode int

const (
	// Single picks one day with a click, and closes.
	Single Mode = iota
	// Range picks a first and a last day, and is confirmed.
	Range
	// Multiple picks any number of days, and is confirmed.
	Multiple
)

var modeNames = []string{"single", "range", "multiple"}

// String is the mode's name.
func (mode Mode) String() string {
	if mode < Single || mode > Multiple {
		return fmt.Sprintf("Mode(%d)", int(mode))
	}
	return modeNames[mode]
}

// MarshalText writes the mode's name.
func (mode Mode) MarshalText() ([]byte, error) {
	if mode < Single || mode > Multiple {
		return nil, fmt.Errorf("no mode is numbered %d", int(mode))
	}
	return []byte(modeNames[mode]), nil
}

// UnmarshalText reads a mode's name, in any case; "" is Single.
func (mode *Mode) UnmarshalText(value []byte) error {
	name := strings.ToLower(strings.TrimSpace(string(value)))
	if name == "" {
		*mode = Single
		return nil
	}
	index := slices.Index(modeNames, name)
	if index < 0 {
		return fmt.Errorf("no mode is called %q", string(value))
	}
	*mode = Mode(index)
	return nil
}

// Show is where a picker shows: over the window as a modal, or beneath
// something, as a dropdown's list. In JSON, and as text, it is its name:
// "beneath".
type Show int

const (
	// Modal shows the picker in the middle of the window, dimmed round
	// it.
	Modal Show = iota
	// Beneath shows it under Options.Under, or over it when there is more
	// room there; a click outside it cancels.
	Beneath
)

var showNames = []string{"modal", "beneath"}

// String is the name of where the picker shows.
func (show Show) String() string {
	if show < Modal || show > Beneath {
		return fmt.Sprintf("Show(%d)", int(show))
	}
	return showNames[show]
}

// MarshalText writes the name of where the picker shows.
func (show Show) MarshalText() ([]byte, error) {
	if show < Modal || show > Beneath {
		return nil, fmt.Errorf("no place to show is numbered %d", int(show))
	}
	return []byte(showNames[show]), nil
}

// UnmarshalText reads the name of where the picker shows, in any case; ""
// is Modal.
func (show *Show) UnmarshalText(value []byte) error {
	name := strings.ToLower(strings.TrimSpace(string(value)))
	if name == "" {
		*show = Modal
		return nil
	}
	index := slices.Index(showNames, name)
	if index < 0 {
		return fmt.Errorf("no place to show is called %q", string(value))
	}
	*show = Show(index)
	return nil
}

// Options are what a picker shows and what it lets be picked. They are
// plain data with JSON names, so a recipe can set them; Under, Disabled
// and Cancelled are the app's code and stay out of JSON. Every option left
// out takes its default.
type Options struct {
	// Mode is what is picked: one day, a range or many; one when left
	// out.
	Mode Mode `json:"mode,omitzero"`
	// Title heads the picker; when empty, "Pick a date", "Pick a range of
	// dates" or "Pick dates", by the mode.
	Title string `json:"title,omitempty"`
	// Value is the day picked already, marked and shown first: Single's.
	Value Date `json:"value,omitzero"`
	// First and Last are the range picked already: Range's.
	First Date `json:"first,omitzero"`
	Last  Date `json:"last,omitzero"`
	// Dates are the days picked already: Multiple's.
	Dates []Date `json:"dates,omitempty"`
	// MaxDays is the most days a range or a set can have; 0 for any.
	MaxDays int `json:"maxDays,omitempty"`
	// Month is a day in the month shown first, when it isn't the value's;
	// left out, the value's month, or today's.
	Month Date `json:"month,omitzero"`
	// WeekStart is the first day of each week; Monday when left out.
	WeekStart Weekday `json:"weekStart,omitzero"`
	// Min and Max are the first and last days that can be picked; left
	// out, there is no limit.
	Min Date `json:"min,omitzero"`
	Max Date `json:"max,omitzero"`
	// DisabledWeekdays can't be picked, as weekends.
	DisabledWeekdays []Weekday `json:"disabledWeekdays,omitempty"`
	// DisabledDays can't be picked, as holidays.
	DisabledDays []Date `json:"disabledDays,omitempty"`
	// WeekNumbers shows each week's ISO number down the side.
	WeekNumbers bool `json:"weekNumbers,omitempty"`

	// Show is where the picker shows: a modal, or beneath Under.
	Show Show `json:"show,omitzero"`
	// Under is where a picker shown Beneath hangs from, as a field or a
	// button, asked each frame so the picker follows it. Being the
	// window's layout, not data, it stays out of JSON; left out, the
	// picker is a modal.
	Under func() stdimage.Rectangle `json:"-"`

	// Disabled is the app's own rule for days that can't be picked: true
	// for one that can't. It is code, so JSON can't hold it; the lists
	// above are the forms of the rule that can.
	Disabled func(date Date) bool `json:"-"`
	// Cancelled, when set, is told the picker closed without a pick.
	Cancelled func() `json:"-"`
}

// title is the picker's heading.
func (options Options) title() string {
	switch {
	case options.Title != "":
		return options.Title
	case options.Mode == Range:
		return "Pick a range of dates"
	case options.Mode == Multiple:
		return "Pick dates"
	}
	return "Pick a date"
}

// confirmed says whether a pick waits for Confirm: a range's and a set's
// do, a single day's doesn't.
func (options Options) confirmed() bool { return options.Mode == Range || options.Mode == Multiple }

// tooMany says a range or a set can't have more days.
func (options Options) tooMany() string {
	return fmt.Sprintf("At most %d %s", options.MaxDays, plural(options.MaxDays, "day"))
}

// plural is a noun for a count of it: "1 day", "2 days".
func plural(count int, noun string) string {
	if count == 1 {
		return noun
	}
	return noun + "s"
}

// weekStart is the first day of a week.
func (options Options) weekStart() Weekday {
	if options.WeekStart < Monday || options.WeekStart > Sunday {
		return Monday
	}
	return options.WeekStart
}

// Why says why a date can't be picked, or "" when it can.
func (options Options) Why(date Date) string {
	switch {
	case !options.Min.IsZero() && date.Before(options.Min):
		return "The first day that can be picked is " + options.Min.Short()
	case !options.Max.IsZero() && date.After(options.Max):
		return "The last day that can be picked is " + options.Max.Short()
	case slices.Contains(options.DisabledWeekdays, date.Weekday()):
		return date.Weekday().Plural() + " can't be picked"
	case slices.Contains(options.DisabledDays, date), options.Disabled != nil && options.Disabled(date):
		return date.Short() + " can't be picked"
	}
	return ""
}

// Allowed says whether a date can be picked.
func (options Options) Allowed(date Date) bool { return options.Why(date) == "" }

// inBounds says whether a date is within Min and Max, whatever else rules
// it out: the keys and the month and year grids go as far as the bounds.
func (options Options) inBounds(date Date) bool {
	return (options.Min.IsZero() || !date.Before(options.Min)) && (options.Max.IsZero() || !date.After(options.Max))
}

// clamp is a date moved within Min and Max.
func (options Options) clamp(date Date) Date {
	if !options.Min.IsZero() && date.Before(options.Min) {
		return options.Min
	}
	if !options.Max.IsZero() && date.After(options.Max) {
		return options.Max
	}
	return date
}

// monthInBounds says whether any day of a month is within Min and Max.
func (options Options) monthInBounds(month Date) bool {
	return (options.Max.IsZero() || !month.FirstOfMonth().After(options.Max)) &&
		(options.Min.IsZero() || !month.LastOfMonth().Before(options.Min))
}

// yearInBounds says whether any day of a year is within Min and Max.
func (options Options) yearInBounds(year int) bool {
	return (options.Max.IsZero() || year <= options.Max.Year) && (options.Min.IsZero() || year >= options.Min.Year)
}

// Selection is what was picked, by the mode: Date, the day; First and
// Last, the range, both the same for a range of one day; Dates, the days
// in order.
type Selection struct {
	Mode  Mode
	Date  Date
	First Date
	Last  Date
	Dates []Date
}

// RangeSeparator goes between a range's first and last day written as
// text, as the column filters write a range.
const RangeSeparator = ".."

// DatesSeparator goes between days written as text.
const DatesSeparator = ", "

// Text writes the selection as a form's value is written, each day as
// time.DateOnly: "2026-12-20", "2026-12-03..2026-12-09", or
// "2026-12-03, 2026-12-05".
func (selection Selection) Text() string {
	switch selection.Mode {
	case Range:
		return selection.First.String() + RangeSeparator + selection.Last.String()
	case Multiple:
		written := make([]string, len(selection.Dates))
		for index, date := range selection.Dates {
			written[index] = date.String()
		}
		return strings.Join(written, DatesSeparator)
	}
	return selection.Date.String()
}

// CountDays is how many days a range has, both ends counted.
func CountDays(first Date, last Date) int {
	return int(last.Time(time.UTC).Sub(first.Time(time.UTC)).Hours()/24) + 1
}

// RangeWords writes a range for reading: "3 – 9 Dec 2026 · 7 days",
// "28 Dec 2026 – 3 Jan 2027 · 7 days", "3 Dec 2026 · 1 day".
func RangeWords(first Date, last Date) string {
	if last.Before(first) {
		first, last = last, first
	}
	count := CountDays(first, last)
	days := fmt.Sprintf(" · %d %s", count, plural(count, "day"))
	switch {
	case first == last:
		return first.Short() + days
	case first.SameMonth(last):
		return fmt.Sprintf("%d – %s", first.Day, last.Short()) + days
	case first.Year == last.Year:
		return fmt.Sprintf("%d %s – %s", first.Day, first.Month.String()[:3], last.Short()) + days
	}
	return first.Short() + " – " + last.Short() + days
}
