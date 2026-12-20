package sheet

import (
	stdimage "image"
	"slices"

	"github.com/wolfgarnet/pixframe/datepicker"
)

// dated says whether a row picks its day from a calendar: an editable
// date.
func (sheet *Sheet) dated(index int) bool {
	return sheet.editable(index) && sheet.entries[index].Kind == Date
}

// calendarBox is the calendar's button at the right of a date row's
// value, left of its Override or Reset; empty for other rows.
func (sheet *Sheet) calendarBox(index int) stdimage.Rectangle {
	if !sheet.dated(index) {
		return stdimage.Rectangle{}
	}
	cell := sheet.valueBox(index)
	right := cell.Max.X
	if button := sheet.buttonBox(index); !button.Empty() {
		right = button.Min.X
	}
	side := cell.Dy()
	return stdimage.Rect(right-side, cell.Min.Y, right, cell.Max.Y)
}

// Calendar is the date picker the date rows open.
func (sheet *Sheet) Calendar() *datepicker.Picker { return sheet.dates }

// OpenCalendar opens the calendar of the date row at a path, beneath its
// value, as alt+↓ or a click on its button does.
func (sheet *Sheet) OpenCalendar(path string) {
	for index, each := range sheet.entries {
		if each.path == path {
			sheet.openCalendar(index)
			return
		}
	}
}

// openCalendar opens a date row's calendar beneath its value, on the day
// it holds, or the day typed in its open field. A field open on another
// row is committed first, and if it can't be, the calendar stays shut. A
// day picked becomes the row's value, closing its field; a cancel leaves
// the field as it was.
func (sheet *Sheet) openCalendar(index int) {
	if !sheet.dated(index) {
		return
	}
	if sheet.editing != index && !sheet.commitOpen() {
		return
	}
	sheet.closeList()
	sheet.markRow(index)
	each := sheet.entries[index]
	current := each.effective()
	if sheet.editing == index {
		current = sheet.field.String()
	}
	var options datepicker.Options
	if each.Calendar != nil {
		options = *each.Calendar
	}
	options.Mode = datepicker.Single
	if day, err := datepicker.Parse(current); err == nil {
		options.Value = day
	}
	options.Show = datepicker.Beneath
	// By the row, not its place: the rows shown may change under it.
	options.Under = func() stdimage.Rectangle {
		if at := slices.Index(sheet.entries, each); at >= 0 {
			return sheet.valueBox(at)
		}
		return stdimage.Rectangle{}
	}
	sheet.dates.Open(options, func(selection datepicker.Selection) {
		at := slices.Index(sheet.entries, each)
		if at < 0 {
			return
		}
		if sheet.editing == at {
			sheet.closeField()
		}
		sheet.setValue(at, selection.Text())
	})
}
