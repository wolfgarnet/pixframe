package datepicker

import (
	"slices"
)

// order is two days, the earlier first.
func order(first Date, second Date) (Date, Date) {
	if second.Before(first) {
		return second, first
	}
	return first, second
}

// sortedDays are days in order, each once, no day left out.
func sortedDays(days []Date) []Date {
	result := slices.DeleteFunc(slices.Clone(days), Date.IsZero)
	slices.SortFunc(result, Date.Compare)
	return slices.Compact(result)
}

// Anchor is a range's first day clicked while its other end waits, or no
// day.
func (picker *Picker) Anchor() Date { return picker.anchor }

// Range is the range picked with both ends, or two zero days.
func (picker *Picker) Range() (Date, Date) { return picker.first, picker.last }

// Dates are a set's days picked, in order.
func (picker *Picker) Dates() []Date { return slices.Clone(picker.dates) }

// Preview is the range marked while its other end waits: from the anchor
// to the cursor, stopped at the last day it can take in. why says why it
// stops short of the cursor, or is "". With no anchor, it is two zero
// days.
func (picker *Picker) Preview() (first Date, last Date, why string) {
	if picker.anchor.IsZero() {
		return Date{}, Date{}, ""
	}
	options := picker.request
	step := 1
	if picker.cursor.Before(picker.anchor) {
		step = -1
	}
	end, count := picker.anchor, 1
	for end != picker.cursor {
		next := end.AddDays(step)
		if !options.Allowed(next) {
			why = "A range can't take in " + next.Short()
			if next == picker.cursor {
				why = options.Why(next)
			}
			break
		}
		if options.MaxDays > 0 && count >= options.MaxDays {
			why = options.tooMany()
			break
		}
		end, count = next, count+1
	}
	first, last = order(picker.anchor, end)
	return first, last, why
}

// pickRangeEnd sets a range's first day, or, with one waiting, its last.
// A range that can't reach the day is refused, and Problem says why. A
// day picked once a range has both ends starts a new one.
func (picker *Picker) pickRangeEnd(date Date) {
	picker.problem = ""
	picker.cursor = date
	if picker.anchor.IsZero() {
		picker.anchor, picker.first, picker.last = date, Date{}, Date{}
		return
	}
	first, last, why := picker.Preview()
	if why != "" {
		picker.problem = why
		return
	}
	picker.first, picker.last, picker.anchor = first, last, Date{}
}

// toggle adds a day to a set, or takes it away. A set of MaxDays takes no
// more, and Problem says so.
func (picker *Picker) toggle(date Date) {
	picker.problem = ""
	picker.cursor = date
	index, found := slices.BinarySearchFunc(picker.dates, date, Date.Compare)
	if found {
		picker.dates = slices.Delete(picker.dates, index, index+1)
		return
	}
	if most := picker.request.MaxDays; most > 0 && len(picker.dates) >= most {
		picker.problem = picker.request.tooMany()
		return
	}
	picker.dates = slices.Insert(picker.dates, index, date)
}

// CanConfirm says whether Confirm would keep what is picked: a range with
// both ends, or a set of a day or more.
func (picker *Picker) CanConfirm() bool {
	switch picker.request.Mode {
	case Range:
		return !picker.first.IsZero()
	case Multiple:
		return len(picker.dates) > 0
	}
	return false
}

// Confirm closes the picker and gives the range or the days picked. With
// nothing to give yet, it stays, and Problem says so.
func (picker *Picker) Confirm() {
	if !picker.open || !picker.request.confirmed() {
		return
	}
	if !picker.CanConfirm() {
		picker.problem = "Pick the last day first"
		if picker.anchor.IsZero() {
			picker.problem = "Pick a day first"
		}
		return
	}
	selection := Selection{Mode: picker.request.Mode, First: picker.first, Last: picker.last, Dates: picker.Dates()}
	picked := picker.picked
	picker.Close()
	if picked != nil {
		picked(selection)
	}
}

// Clear lets go of all that is picked: a range, its first day, or a set.
func (picker *Picker) Clear() {
	picker.anchor, picker.first, picker.last, picker.dates = Date{}, Date{}, Date{}, nil
	picker.problem = ""
}

// Escape closes one thing: the grid of months or years, a range's first
// day waiting for its last, or the picker.
func (picker *Picker) Escape() {
	switch {
	case picker.view != Days:
		picker.ShowDays()
	case !picker.anchor.IsZero():
		picker.anchor, picker.problem = Date{}, ""
	default:
		picker.Cancel()
	}
}

// mark is how a day is marked as picked: end for a range's end, a set's
// day or the day picked; inside for a day within a range. preview is the
// range waiting for its last day, from Preview.
func (picker *Picker) mark(date Date, previewFirst Date, previewLast Date) (end bool, inside bool) {
	options := picker.request
	switch options.Mode {
	case Range:
		first, last := picker.first, picker.last
		if !picker.anchor.IsZero() {
			first, last = previewFirst, previewLast
		}
		if first.IsZero() {
			return false, false
		}
		if date == first || date == last {
			return true, false
		}
		return false, date.After(first) && date.Before(last)
	case Multiple:
		_, found := slices.BinarySearchFunc(picker.dates, date, Date.Compare)
		return found, false
	}
	return !options.Value.IsZero() && date == options.Value, false
}
