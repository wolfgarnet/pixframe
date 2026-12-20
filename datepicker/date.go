package datepicker

import (
	"fmt"
	"strings"
	"time"
)

// Date is a day in the calendar, without a time or a zone: a day picked
// is the same day wherever it is read. The zero Date is no day. In JSON,
// and as text, it is written as time.DateOnly: "2026-12-20".
type Date struct {
	Year  int
	Month time.Month
	Day   int
}

// On is the date of year, month and day, put right as time.Date does:
// the 32nd of December is the 1st of January.
func On(year int, month time.Month, day int) Date {
	return Of(time.Date(year, month, day, 12, 0, 0, 0, time.UTC))
}

// Of is the date a time falls on, in its own zone.
func Of(moment time.Time) Date {
	year, month, day := moment.Date()
	return Date{Year: year, Month: month, Day: day}
}

// Today is today's date, where the app runs.
func Today() Date { return Of(time.Now()) }

// Parse reads a date written as time.DateOnly.
func Parse(value string) (Date, error) {
	moment, err := time.Parse(time.DateOnly, strings.TrimSpace(value))
	if err != nil {
		return Date{}, fmt.Errorf("a date as 2026-12-20: %w", err)
	}
	return Of(moment), nil
}

// IsZero says whether the date is no day.
func (date Date) IsZero() bool { return date == Date{} }

// Time is the date's midnight in a zone.
func (date Date) Time(zone *time.Location) time.Time {
	return time.Date(date.Year, date.Month, date.Day, 0, 0, 0, 0, zone)
}

// String writes the date as time.DateOnly, and "" for no day.
func (date Date) String() string {
	if date.IsZero() {
		return ""
	}
	return fmt.Sprintf("%04d-%02d-%02d", date.Year, int(date.Month), date.Day)
}

// Words writes the date for reading: "Sunday 20 December 2026".
func (date Date) Words() string {
	return fmt.Sprintf("%s %d %s %d", date.Weekday(), date.Day, date.Month, date.Year)
}

// Short writes the date briefly: "20 Dec 2026".
func (date Date) Short() string {
	return fmt.Sprintf("%d %s %d", date.Day, date.Month.String()[:3], date.Year)
}

// MarshalText writes the date as String does.
func (date Date) MarshalText() ([]byte, error) { return []byte(date.String()), nil }

// UnmarshalText reads a date as Parse does; "" is no day.
func (date *Date) UnmarshalText(value []byte) error {
	if strings.TrimSpace(string(value)) == "" {
		*date = Date{}
		return nil
	}
	parsed, err := Parse(string(value))
	if err != nil {
		return err
	}
	*date = parsed
	return nil
}

// AddDays is the date a number of days later, or earlier when negative.
func (date Date) AddDays(days int) Date { return On(date.Year, date.Month, date.Day+days) }

// AddMonths is the same day a number of months later, or earlier when
// negative, kept in its month: a month after the 31st of January is the
// last of February.
func (date Date) AddMonths(months int) Date {
	first := On(date.Year, date.Month+time.Month(months), 1)
	return Date{Year: first.Year, Month: first.Month, Day: min(date.Day, first.daysInMonth())}
}

// FirstOfMonth is the first day of the date's month.
func (date Date) FirstOfMonth() Date { return Date{Year: date.Year, Month: date.Month, Day: 1} }

// LastOfMonth is the last day of the date's month.
func (date Date) LastOfMonth() Date {
	return Date{Year: date.Year, Month: date.Month, Day: date.daysInMonth()}
}

func (date Date) daysInMonth() int { return On(date.Year, date.Month+1, 0).Day }

// Compare is -1 when the date is before other, 1 after and 0 the same.
func (date Date) Compare(other Date) int {
	switch {
	case date.Year != other.Year:
		return compare(date.Year, other.Year)
	case date.Month != other.Month:
		return compare(int(date.Month), int(other.Month))
	}
	return compare(date.Day, other.Day)
}

func compare(first int, second int) int {
	switch {
	case first < second:
		return -1
	case first > second:
		return 1
	}
	return 0
}

// Before says whether the date is before other.
func (date Date) Before(other Date) bool { return date.Compare(other) < 0 }

// After says whether the date is after other.
func (date Date) After(other Date) bool { return date.Compare(other) > 0 }

// SameMonth says whether two dates are in the same month of the same year.
func (date Date) SameMonth(other Date) bool {
	return date.Year == other.Year && date.Month == other.Month
}

// Weekday is the day of the week the date falls on.
func (date Date) Weekday() Weekday {
	return weekdayOf(date.Time(time.UTC).Weekday())
}

// Week is the date's ISO week number.
func (date Date) Week() int {
	_, week := date.Time(time.UTC).ISOWeek()
	return week
}

// Weekday is a day of the week, numbered as ISO 8601 does: Monday is 1
// and Sunday 7. The zero Weekday is none, so an option left out takes
// its default. In JSON, and as text, it is its name: "monday".
type Weekday int

const (
	Monday Weekday = iota + 1
	Tuesday
	Wednesday
	Thursday
	Friday
	Saturday
	Sunday
)

// weekdayOf is Go's weekday, numbered as ISO does.
func weekdayOf(day time.Weekday) Weekday {
	if day == time.Sunday {
		return Sunday
	}
	return Weekday(day)
}

// String is the weekday's name, "" for none.
func (weekday Weekday) String() string {
	if weekday < Monday || weekday > Sunday {
		return ""
	}
	return time.Weekday(int(weekday) % 7).String()
}

// Short is the weekday's name in two letters, for the calendar's heads:
// "Mo".
func (weekday Weekday) Short() string {
	name := weekday.String()
	if len(name) < 2 {
		return name
	}
	return name[:2]
}

// Plural is the weekday's name for many of it: "Saturdays".
func (weekday Weekday) Plural() string { return weekday.String() + "s" }

// next is the weekday after, Monday after Sunday.
func (weekday Weekday) next(days int) Weekday {
	return Weekday((int(weekday)-1+days)%7+7)%7 + 1
}

// MarshalText writes the weekday's name in lower case.
func (weekday Weekday) MarshalText() ([]byte, error) {
	if weekday == 0 {
		return []byte(""), nil
	}
	if weekday < Monday || weekday > Sunday {
		return nil, fmt.Errorf("no weekday is numbered %d", int(weekday))
	}
	return []byte(strings.ToLower(weekday.String())), nil
}

// UnmarshalText reads a weekday's name, whole or its first three
// letters, in any case; "" is none.
func (weekday *Weekday) UnmarshalText(value []byte) error {
	name := strings.ToLower(strings.TrimSpace(string(value)))
	if name == "" {
		*weekday = 0
		return nil
	}
	for day := Monday; day <= Sunday; day++ {
		full := strings.ToLower(day.String())
		if name == full || name == full[:3] {
			*weekday = day
			return nil
		}
	}
	return fmt.Errorf("no weekday is called %q", string(value))
}
