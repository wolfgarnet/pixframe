package chart

import (
	"fmt"
	"strings"
	"time"
)

// Period is how times are grouped on X: each time falls in the period
// that holds it, and periods are spaced evenly, as payroll's months are
// read alike though their days differ.
type Period int

const (
	Month Period = iota
	Day
	Quarter
	Year
	// Week starts on Monday, as ISO 8601's does. Added last, so the
	// values before it keep their numbers.
	Week
)

var periodNames = []string{"month", "day", "quarter", "year", "week"}

// periodOrder is the periods shortest first, as a form offers them.
var periodOrder = []Period{Day, Week, Month, Quarter, Year}

func (period Period) String() string {
	if period < 0 || int(period) >= len(periodNames) {
		return fmt.Sprintf("period %d", int(period))
	}
	return periodNames[period]
}

// ParsePeriod reads a period as String writes it.
func ParsePeriod(name string) (Period, error) {
	wanted := strings.ToLower(strings.TrimSpace(name))
	for index, known := range periodNames {
		if known == wanted {
			return Period(index), nil
		}
	}
	return 0, fmt.Errorf("%q is not a period; use %s", name, strings.Join(periodNames, ", "))
}

// Start is the start of the period that holds a moment, in the moment's
// own location.
func (period Period) Start(moment time.Time) time.Time {
	year, month, day := moment.Date()
	switch period {
	case Day:
	case Week:
		// Go's weeks start on Sunday: Monday is 0 days back, Sunday 6.
		day -= (int(moment.Weekday()) + 6) % 7
	case Quarter:
		month, day = month-(month-1)%3, 1
	case Year:
		month, day = time.January, 1
	default:
		day = 1
	}
	return time.Date(year, month, day, 0, 0, 0, 0, moment.Location())
}

// Next is the start of the period after the one that holds a moment.
func (period Period) Next(moment time.Time) time.Time {
	start := period.Start(moment)
	switch period {
	case Day:
		return start.AddDate(0, 0, 1)
	case Week:
		return start.AddDate(0, 0, 7)
	case Quarter:
		return start.AddDate(0, 3, 0)
	case Year:
		return start.AddDate(1, 0, 0)
	}
	return start.AddDate(0, 1, 0)
}

// Label names the period that holds a moment: 2026-12-31, 2026 W53,
// 2026-12, 2026 Q4 or 2026. A week is numbered as ISO 8601 numbers it,
// in the year that holds its Thursday, so 2027-01-01 is in 2026 W53.
func (period Period) Label(moment time.Time) string {
	switch period {
	case Day:
		return moment.Format(time.DateOnly)
	case Week:
		year, week := moment.ISOWeek()
		return fmt.Sprintf("%d W%02d", year, week)
	case Quarter:
		return fmt.Sprintf("%d Q%d", moment.Year(), (int(moment.Month())+2)/3)
	case Year:
		return moment.Format("2006")
	}
	return moment.Format("2006-01")
}

// Periods are the starts of every period from the one holding first to
// the one holding last, both included, so a period with no data still
// has its place. At most limit, so a stray date can't make millions.
func (period Period) Periods(first time.Time, last time.Time, limit int) []time.Time {
	if last.Before(first) {
		first, last = last, first
	}
	var starts []time.Time
	for start := period.Start(first); !start.After(last) && len(starts) < limit; start = period.Next(start) {
		starts = append(starts, start)
	}
	return starts
}
