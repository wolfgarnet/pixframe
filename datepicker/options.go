package datepicker

import "slices"

// Options are what a picker shows and what it lets be picked. They are
// plain data with JSON names, so a recipe can set them; Disabled and
// Cancelled are the app's code and stay out of JSON. Every option left
// out takes its default.
type Options struct {
	// Title heads the picker; "Pick a date" when empty.
	Title string `json:"title,omitempty"`
	// Value is the date picked already, marked and shown first.
	Value Date `json:"value,omitzero"`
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

	// Disabled is the app's own rule for days that can't be picked: true
	// for one that can't. It is code, so JSON can't hold it; the lists
	// above are the forms of the rule that can.
	Disabled func(date Date) bool `json:"-"`
	// Cancelled, when set, is told the picker closed without a pick.
	Cancelled func() `json:"-"`
}

// title is the picker's heading.
func (options Options) title() string {
	if options.Title != "" {
		return options.Title
	}
	return "Pick a date"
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

// Selection is what was picked: Date, the day.
type Selection struct {
	Date Date
}

// Text writes the selection as a form's value is written: the day as
// time.DateOnly.
func (selection Selection) Text() string { return selection.Date.String() }
