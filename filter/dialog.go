// Package filter asks how to filter a table's rows, a field per column,
// built from the columns' kinds and the rows' values: a checklist of the
// values for a text column that has few, a range for a number, date or
// time column, and text to look for in the rest.
package filter

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/datepicker"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/table"
)

// MostChoices is the most values a text column may have to be filtered by
// a checklist of them; a column with more is filtered by text it contains.
const MostChoices = 12

// emptyChoice stands for an empty cell in a checklist, which can't show
// an empty choice.
const emptyChoice = "(empty)"

// rangeSeparator splits a range's two ends, as in 2026-01-01..2026-03-31.
const rangeSeparator = ".."

// Dialog asks how to filter a table by its columns, starting from the
// filters it has.
type Dialog struct {
	// Title names the form; "Filter rows" when empty.
	Title string
	// Extras are fields of the app's own, after the columns': for what
	// the app filters by that no column holds, as a table.RowFilter.
	Extras []Extra

	modal  *form.Modal
	source *table.Table
}

// Extra is a field of the app's own in the form.
type Extra struct {
	// Field is the field, made as the form opens, from the filter as it
	// is. Its Name is the dialog's.
	Field func() form.Field
	// Apply is given what was typed in it, when the form is submitted,
	// after the columns' filters are set.
	Apply func(value string)
}

// NewDialog makes a filter dialog for a table, shown in a form modal.
func NewDialog(modal *form.Modal, source *table.Table) *Dialog {
	return &Dialog{modal: modal, source: source}
}

// Open opens the form, a field per column, each starting from the
// column's filter.
func (dialog *Dialog) Open() {
	title := dialog.Title
	if title == "" {
		title = "Filter rows"
	}
	var fields []form.Field
	for index := range dialog.source.Columns() {
		fields = append(fields, dialog.field(index))
	}
	for index, extra := range dialog.Extras {
		field := extra.Field()
		field.Name = extraName(index)
		fields = append(fields, field)
	}
	dialog.modal.Open(form.Form{
		Title:  title,
		Text:   "A row shows when it passes every field. An empty field, or every value picked, keeps every row.",
		Fields: fields,
		Submit: "Filter",
	}, dialog.apply)
}

// fieldName keys a column's field.
func fieldName(column int) string { return "column" + strconv.Itoa(column) }

// extraName keys an extra field.
func extraName(index int) string { return "extra" + strconv.Itoa(index) }

// choices are a column's values when it is a text column with at least two
// and at most MostChoices, sorted, an empty cell as emptyChoice; else nil.
func (dialog *Dialog) choices(column int) []string {
	if dialog.source.Columns()[column].Kind != table.Text {
		return nil
	}
	seen := map[string]bool{}
	for _, row := range dialog.source.Rows() {
		value := ""
		if column < len(row.Cells) {
			value = row.Cells[column].Text
		}
		if value == "" {
			value = emptyChoice
		}
		seen[value] = true
		if len(seen) > MostChoices {
			return nil
		}
	}
	if len(seen) < 2 {
		return nil
	}
	values := slices.Collect(maps.Keys(seen))
	// As the table sorts text: ignoring case.
	slices.SortFunc(values, func(left string, right string) int {
		return cmp.Or(cmp.Compare(strings.ToLower(left), strings.ToLower(right)), cmp.Compare(left, right))
	})
	return values
}

// field is a column's field, starting from its filter.
func (dialog *Dialog) field(column int) form.Field {
	current := dialog.source.ColumnFilter(column)
	kind := dialog.source.Columns()[column].Kind
	field := form.Field{Name: fieldName(column), Label: dialog.source.Columns()[column].Name, Kind: form.Text}
	switch {
	case dialog.choices(column) != nil:
		field.Kind = form.Checklist
		field.Choices = dialog.choices(column)
		var kept []string
		for _, choice := range field.Choices {
			if !slices.Contains(current.Exclude, cellText(choice)) {
				kept = append(kept, choice)
			}
		}
		field.Value = form.JoinPicked(kept...)
		field.Description = "The values to keep. Space or a click opens the list; there, space or a click keeps a value or leaves it out."
	case kind == table.Date || kind == table.Time:
		field.Value = joinRange(dayText(current.FirstDay), dayText(current.LastDay))
		field.Hint = "2026-01-01..2026-03-31, 2026-01-01.., or a day"
		field.Description = "The days to keep, both ends included; leave an end out for no end."
		field.Check = func(value string) string { _, _, problem := parseDays(value); return problem }
		// A calendar picks a range with both ends; an open end is typed.
		field.Calendar = &datepicker.Options{Mode: datepicker.Range}
	case kind == table.Integer || kind == table.Decimal || kind == table.Float:
		field.Value = joinRange(numberText(current.Least), numberText(current.Most))
		field.Hint = "100..500, 100.., ..0, or a number"
		field.Description = "The values to keep, both ends included; leave an end out for no end."
		field.Check = func(value string) string { _, _, problem := parseNumbers(value); return problem }
	default:
		field.Value = current.Contains
		field.Hint = "text the value contains, * for any text"
		field.Description = "The text to look for, ignoring case; * matches any text, so leave*accrual finds both words in that order."
	}
	return field
}

// apply sets each column's filter from the form's values. Values left out
// that the rows no longer have stay left out.
func (dialog *Dialog) apply(values form.Values) {
	for column := range dialog.source.Columns() {
		current := dialog.source.ColumnFilter(column)
		value := values[fieldName(column)]
		var next table.ColumnFilter
		kind := dialog.source.Columns()[column].Kind
		switch choices := dialog.choices(column); {
		case choices != nil:
			picked := values.Picked(fieldName(column))
			for _, text := range current.Exclude {
				if !slices.Contains(choices, choiceText(text)) {
					next.Exclude = append(next.Exclude, text)
				}
			}
			for _, choice := range choices {
				if !slices.Contains(picked, choice) {
					next.Exclude = append(next.Exclude, cellText(choice))
				}
			}
		case kind == table.Date || kind == table.Time:
			next.FirstDay, next.LastDay, _ = parseDays(value)
		case kind == table.Integer || kind == table.Decimal || kind == table.Float:
			next.Least, next.Most, _ = parseNumbers(value)
		default:
			next.Contains = value
		}
		dialog.source.SetColumnFilter(column, next)
	}
	for index, extra := range dialog.Extras {
		extra.Apply(values[extraName(index)])
	}
}

// cellText is a cell's text for a checklist's choice.
func cellText(choice string) string {
	if choice == emptyChoice {
		return ""
	}
	return choice
}

// choiceText is a checklist's choice for a cell's text.
func choiceText(text string) string {
	if text == "" {
		return emptyChoice
	}
	return text
}

// splitRange is a range's two ends, trimmed; a single value is both.
func splitRange(value string) (string, string) {
	value = strings.TrimSpace(value)
	if first, last, ok := strings.Cut(value, rangeSeparator); ok {
		return strings.TrimSpace(first), strings.TrimSpace(last)
	}
	return value, value
}

// joinRange writes a range's ends, "" when it has none, and one value when
// they are the same.
func joinRange(first string, last string) string {
	switch {
	case first == "" && last == "":
		return ""
	case first == last:
		return first
	}
	return first + rangeSeparator + last
}

// parseDays reads a range of days, and what is wrong with it.
func parseDays(value string) (time.Time, time.Time, string) {
	firstText, lastText := splitRange(value)
	var first, last time.Time
	for _, end := range []struct {
		text string
		day  *time.Time
	}{{firstText, &first}, {lastText, &last}} {
		if end.text == "" {
			continue
		}
		day, err := time.Parse(time.DateOnly, end.text)
		if err != nil {
			return time.Time{}, time.Time{}, "Days as 2026-01-01..2026-03-31"
		}
		*end.day = day
	}
	if !first.IsZero() && !last.IsZero() && last.Before(first) {
		return time.Time{}, time.Time{}, "The last day is before the first"
	}
	return first, last, ""
}

// parseNumbers reads a range of numbers, a decimal comma taken as a point,
// and what is wrong with it.
func parseNumbers(value string) (*float64, *float64, string) {
	leastText, mostText := splitRange(value)
	var least, most *float64
	for _, end := range []struct {
		text   string
		number **float64
	}{{leastText, &least}, {mostText, &most}} {
		if end.text == "" {
			continue
		}
		number, err := strconv.ParseFloat(strings.Replace(end.text, ",", ".", 1), 64)
		if err != nil {
			return nil, nil, "Numbers as 100..500"
		}
		*end.number = &number
	}
	if least != nil && most != nil && *most < *least {
		return nil, nil, "The most is less than the least"
	}
	return least, most, ""
}

// dayText writes a day, "" for the zero time.
func dayText(day time.Time) string {
	if day.IsZero() {
		return ""
	}
	return day.Format(time.DateOnly)
}

// numberText writes a number, "" for nil.
func numberText(number *float64) string {
	if number == nil {
		return ""
	}
	return fmt.Sprint(*number)
}
