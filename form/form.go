// Package form asks for typed values in a modal: text, a date, an ID, a
// number or a choice. Each field checks what was typed and says what is
// wrong, and the form runs only when every field is right.
//
// The app describes the fields and gets the values back, already checked;
// it runs its query with them.
package form

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/datepicker"
)

// Kind is what a field takes.
type Kind int

const (
	Text Kind = iota
	Date
	ID
	Integer
	Decimal
	Choice
	// Checklist picks any number of its Choices: its value is the ones
	// picked, in the Choices' order, joined by JoinPicked; Values.Picked
	// splits them. Required means at least one.
	Checklist
	// DateRange is a first and a last day, as 2026-12-03..2026-12-09; one
	// day is a range of one. Values.DateRange reads it.
	DateRange
	// Dates are any number of days, as 2026-12-03, 2026-12-05, kept in
	// order and each once. Values.Dates reads them.
	Dates
)

// Field is a field of a form. Name keys its value; Label is shown beside
// it, Hint inside it while it is empty. A Choice field picks from Choices,
// the first picked unless Value says otherwise, in a dropdown unless
// Picker says Stepper. Check, when set, adds the app's own check: it says
// what is wrong, or "". Description says what the field is for, in a
// sentence or two; it shows under the fields while the field has focus. A
// Required field's label is marked with a star before anything is typed.
//
// A Date, DateRange or Dates field has a calendar: a button at its end,
// alt+↓ or ctrl+o opens a date picker beneath it, and what is picked is
// written in the field; typing still works. Calendar, when set, is the
// picker's options: the days that can be picked, the week's start, week
// numbers. The form sets the mode, the value and where it shows. Days
// the calendar can't pick are refused when typed too. Set on another
// field, as text that takes an open range, Calendar gives it a calendar
// of Calendar.Mode, and checks nothing: the field's own Check does.
//
// Browse, on a field that is typed in, picks its value elsewhere, as a
// file from a dialog: the form calls it on ctrl+o, or a click on the "…"
// at the field's end, with the field's text; put sets the text. The form
// waits meanwhile under what Browse opens.
type Field struct {
	Name        string
	Label       string
	Kind        Kind
	Value       string
	Hint        string
	Description string
	Choices     []string
	Picker      Picker
	Required    bool
	Check       func(value string) string
	Browse      func(current string, put func(value string))
	Calendar    *datepicker.Options
}

// dated says whether a field's kind is a date's.
func (field Field) dated() bool {
	return field.Kind == Date || field.Kind == DateRange || field.Kind == Dates
}

// calendar is the date picker's options for a field, and false when it
// has no calendar.
func (field Field) calendar() (datepicker.Options, bool) {
	if !field.dated() && field.Calendar == nil {
		return datepicker.Options{}, false
	}
	var options datepicker.Options
	if field.Calendar != nil {
		options = *field.Calendar
	}
	switch field.Kind {
	case Date:
		options.Mode = datepicker.Single
	case DateRange:
		options.Mode = datepicker.Range
	case Dates:
		options.Mode = datepicker.Multiple
	}
	return options, true
}

// picks says whether a field is picked from its Choices rather than typed.
func (field Field) picks() bool { return field.Kind == Choice || field.Kind == Checklist }

// pickedSeparator joins a checklist's picks in its value. A choice has no
// line break.
const pickedSeparator = "\n"

// JoinPicked is a checklist's value for the choices picked, as a Field's
// Value takes it.
func JoinPicked(picked ...string) string { return strings.Join(picked, pickedSeparator) }

// splitPicked is a checklist's value as the choices picked.
func splitPicked(value string) []string {
	if value == "" {
		return nil
	}
	return strings.Split(value, pickedSeparator)
}

// Picker is how a choice is picked.
type Picker int

const (
	// Dropdown shows a list of every choice, so what can be picked shows.
	Dropdown Picker = iota
	// Stepper shows "‹ value ›" and steps through the choices, for a
	// few that are known by heart, as "on" and "off".
	Stepper
)

// Form is a title, its fields, and the name of what it does, such as
// "Find". Check, when set, checks the values together once each field is
// right, as that a period ends after it starts: it names the field to
// blame and says what is wrong, or gives "". Text, when set, is read
// before the fields, under the title: a question's warnings, say. A blank
// line in it starts a new paragraph. Help, when set, opens help for the
// form, from a Help button or F1, leaving the form open under it.
type Form struct {
	Title  string
	Text   string
	Fields []Field
	Submit string
	Check  func(values Values) (field string, problem string)
	Help   func()
}

// Values are a form's values by field name, as checked: dates as
// 2026-12-10, decimals with a point.
type Values map[string]string

// Text is a value as typed, or "".
func (values Values) Text(name string) string { return values[name] }

// Date is a date's value, and false when it was left empty.
func (values Values) Date(name string) (time.Time, bool) {
	day, err := time.Parse(time.DateOnly, values[name])
	return day, err == nil
}

// Integer is a whole number's value, and false when it was left empty.
func (values Values) Integer(name string) (int64, bool) {
	number, err := strconv.ParseInt(values[name], 10, 64)
	return number, err == nil
}

// Decimal is a decimal's value as text with a point, which the app can
// read into its own decimal type, and false when it was left empty.
func (values Values) Decimal(name string) (string, bool) {
	return values[name], values[name] != ""
}

// DateRange is a range's first and last day, and false when it was left
// empty.
func (values Values) DateRange(name string) (time.Time, time.Time, bool) {
	first, last, err := parseRange(values[name])
	if err != nil {
		return time.Time{}, time.Time{}, false
	}
	return first.Time(time.UTC), last.Time(time.UTC), true
}

// Dates are a field's days, in order; none when it was left empty.
func (values Values) Dates(name string) []time.Time {
	days, err := parseDates(values[name])
	if err != nil {
		return nil
	}
	result := make([]time.Time, len(days))
	for index, day := range days {
		result[index] = day.Time(time.UTC)
	}
	return result
}

// parseRange reads a range as first..last, or one day as a range of one,
// in order.
func parseRange(value string) (datepicker.Date, datepicker.Date, error) {
	firstText, lastText, found := strings.Cut(value, datepicker.RangeSeparator)
	if !found {
		lastText = firstText
	}
	first, err := datepicker.Parse(firstText)
	if err != nil {
		return datepicker.Date{}, datepicker.Date{}, fmt.Errorf("the first day: %w", err)
	}
	last, err := datepicker.Parse(lastText)
	if err != nil {
		return datepicker.Date{}, datepicker.Date{}, fmt.Errorf("the last day: %w", err)
	}
	if last.Before(first) {
		first, last = last, first
	}
	return first, last, nil
}

// parseDates reads days split by commas, in order and each once.
func parseDates(value string) ([]datepicker.Date, error) {
	var days []datepicker.Date
	for _, part := range strings.Split(value, ",") {
		if strings.TrimSpace(part) == "" {
			continue
		}
		day, err := datepicker.Parse(part)
		if err != nil {
			return nil, fmt.Errorf("a day of the list: %w", err)
		}
		days = append(days, day)
	}
	slices.SortFunc(days, datepicker.Date.Compare)
	return slices.Compact(days), nil
}

// writeDates writes days as a Dates field takes them.
func writeDates(days []datepicker.Date) string {
	return datepicker.Selection{Mode: datepicker.Multiple, Dates: days}.Text()
}

// Picked is a checklist's choices picked, in the order of its Choices.
func (values Values) Picked(name string) []string { return splitPicked(values[name]) }

// Float is a decimal's value as a float, and false when it was left empty.
func (values Values) Float(name string) (float64, bool) {
	number, err := strconv.ParseFloat(values[name], 64)
	return number, err == nil
}

// Check checks a value for a field. It gives the value as the app gets it
// (a decimal's comma made a point, spaces trimmed) and what is wrong, or
// "".
func Check(field Field, typed string) (string, string) {
	value := strings.TrimSpace(typed)
	if value == "" {
		if field.Required {
			return "", "Needed"
		}
		return "", ""
	}
	switch field.Kind {
	case Date:
		day, err := time.Parse(time.DateOnly, value)
		if err != nil {
			return value, "A date as 2026-12-10"
		}
		value = day.Format(time.DateOnly)
		if problem := field.refused(datepicker.Of(day)); problem != "" {
			return value, problem
		}
	case DateRange:
		first, last, err := parseRange(value)
		if err != nil {
			return value, "A range as 2026-12-03..2026-12-09"
		}
		value = datepicker.Selection{Mode: datepicker.Range, First: first, Last: last}.Text()
		for day := first; field.Calendar != nil && !day.After(last); day = day.AddDays(1) {
			if problem := field.refused(day); problem != "" {
				return value, problem
			}
		}
		if field.Calendar != nil && field.Calendar.MaxDays > 0 && datepicker.CountDays(first, last) > field.Calendar.MaxDays {
			return value, fmt.Sprintf("At most %d days", field.Calendar.MaxDays)
		}
	case Dates:
		days, err := parseDates(value)
		if err != nil || len(days) == 0 {
			return value, "Days as 2026-12-03, 2026-12-05"
		}
		value = writeDates(days)
		for _, day := range days {
			if problem := field.refused(day); problem != "" {
				return value, problem
			}
		}
		if field.Calendar != nil && field.Calendar.MaxDays > 0 && len(days) > field.Calendar.MaxDays {
			return value, fmt.Sprintf("At most %d days", field.Calendar.MaxDays)
		}
	case ID:
		if strings.ContainsAny(value, " \t") {
			return value, "An ID has no spaces"
		}
	case Integer:
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return value, "A whole number"
		}
	case Decimal:
		value = strings.Replace(value, ",", ".", 1)
		if _, err := strconv.ParseFloat(value, 64); err != nil || strings.ContainsAny(value, "eE") {
			return value, "A number, as 12.50"
		}
	case Choice:
		if !slices.Contains(field.Choices, value) {
			return value, fmt.Sprintf("One of %s", strings.Join(field.Choices, ", "))
		}
	case Checklist:
		picked := splitPicked(value)
		var ordered []string
		for _, choice := range field.Choices {
			if slices.Contains(picked, choice) {
				ordered = append(ordered, choice)
			}
		}
		if len(ordered) != len(picked) {
			return value, fmt.Sprintf("Some of %s", strings.Join(field.Choices, ", "))
		}
		value = JoinPicked(ordered...)
	}
	if field.Check != nil {
		if problem := field.Check(value); problem != "" {
			return value, problem
		}
	}
	return value, ""
}

// refused says why the calendar can't pick a day typed, or "".
func (field Field) refused(day datepicker.Date) string {
	if field.Calendar == nil {
		return ""
	}
	return field.Calendar.Why(day)
}
