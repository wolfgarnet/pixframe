// Package sheet edits an object's settings in place: a grid of names and
// values, each value edited where it is shown, typed and checked as a
// form's fields are, and marked while it differs from what was saved.
package sheet

import (
	stdimage "image"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/textedit"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Kind is what a row's value is, and so how it is shown and edited.
type Kind int

const (
	// Text is any text, typed.
	Text Kind = iota
	// Integer is a whole number, typed.
	Integer
	// Decimal is a number, typed; a comma is taken as the point.
	Decimal
	// Date is a day, typed as 2026-12-10.
	Date
	// ID is text without spaces, typed.
	ID
	// Choice is one of Choices, picked from a list under the value.
	Choice
	// Checklist is any of Choices, ticked in a list under the value; its
	// value is the picks joined by form.JoinPicked.
	Checklist
	// Toggle is yes or no, a switch flipped by a click, Enter or space;
	// its value is "true" or "false".
	Toggle
)

// Toggle's values.
const (
	Yes = "true"
	No  = "false"
)

// Row is a setting: Name is how the app knows it, Label what the user
// reads (Name when empty), Value its value as text. Choices are a
// choice's or a checklist's options. Description says what it is for, in
// the help line under the sheet; Hint shows, faint, while it is empty.
// Check is the app's own check, saying what is wrong or "". A Required
// row can't be left empty; a ReadOnly one shows its value and isn't
// edited.
type Row struct {
	Name        string
	Label       string
	Kind        Kind
	Value       string
	Choices     []string
	Description string
	Hint        string
	Check       func(value string) string
	Required    bool
	ReadOnly    bool
}

// label is what the row's name reads.
func (row Row) label() string {
	if row.Label != "" {
		return row.Label
	}
	return row.Name
}

// typed says whether the row's value is typed in a field.
func (row Row) typed() bool {
	switch row.Kind {
	case Choice, Checklist, Toggle:
		return false
	}
	return true
}

// field is the row as a form's field, to check what is typed as a form
// does.
func (row Row) field() form.Field {
	kinds := map[Kind]form.Kind{Text: form.Text, Integer: form.Integer, Decimal: form.Decimal, Date: form.Date,
		ID: form.ID, Choice: form.Choice, Checklist: form.Checklist}
	return form.Field{Name: row.Name, Label: row.label(), Kind: kinds[row.Kind], Choices: row.Choices,
		Required: row.Required, Check: row.Check}
}

// check is the value a text means, and what is wrong with it or "".
func (row Row) check(typed string) (string, string) {
	if row.Kind == Toggle {
		switch strings.TrimSpace(typed) {
		case Yes, No:
			return strings.TrimSpace(typed), ""
		case "":
			if row.Required {
				return "", "Needed"
			}
			return "", ""
		}
		return typed, "Yes or no"
	}
	return form.Check(row.field(), typed)
}

// entry is a row as the sheet holds it: its path, the value it is judged
// against for the modified mark, and what is wrong with what was typed.
type entry struct {
	Row
	path     string
	baseline string
	problem  string
}

// Sheet is a grid of settings, a widget to put in a pane or the work
// area. Make it with New, register it, and give it rows.
type Sheet struct {
	// OnChange is told each value committed, by path, once it differs
	// from what the row held: Enter or a click away from a field, a
	// choice picked, a toggle flipped. Not while typing.
	OnChange func(path string, value string)
	// Covered says whether something floats over a point, as a panel: the
	// sheet leaves the mouse there alone. The window's covers count too.
	Covered func(point stdimage.Point) bool

	kit     widgets.Kit
	face    *text.Face
	mono    *text.Face
	options text.DrawOptions
	widget  *widget.Widget
	window  *pixframe.Window

	entries []*entry
	// marked is the row the keys act on, -1 for none; hovered the row
	// under the mouse, -1 for none.
	marked  int
	hovered int
	// editing is the row whose field is open, -1 for none; field its
	// text. dropped is the row whose list is open, -1 for none, and
	// option the option lit in it.
	editing int
	field   *textedit.Text
	dropped int
	option  int
	// offset is how far down the rows are scrolled, in pixels.
	offset  int
	focused bool
	// quiet ignores characters for a tick after a key opens a field: a
	// character arrives a tick after its key.
	quiet int
}

// New makes a sheet of rows.
func New(kit widgets.Kit, rows []Row) *Sheet {
	sheet := &Sheet{kit: kit, face: kit.TextFace(), mono: kit.MonoFace(), widget: widget.NewWidget(),
		marked: -1, hovered: -1, editing: -1, dropped: -1}
	sheet.SetRows(rows)
	return sheet
}

// SetRows gives the sheet new rows, their values the baseline. A field
// or list open is closed.
func (sheet *Sheet) SetRows(rows []Row) {
	sheet.entries = nil
	for _, row := range rows {
		sheet.entries = append(sheet.entries, &entry{Row: row, path: row.Name, baseline: row.Value})
	}
	sheet.editing, sheet.dropped, sheet.field = -1, -1, nil
	sheet.marked = min(sheet.marked, len(sheet.entries)-1)
	if sheet.marked < 0 && len(sheet.entries) > 0 {
		sheet.marked = 0
	}
	sheet.offset = 0
}

// Rows are the rows with their values now.
func (sheet *Sheet) Rows() []Row {
	var rows []Row
	for _, entry := range sheet.entries {
		rows = append(rows, entry.Row)
	}
	return rows
}

// find is the index of the row of a path, or -1.
func (sheet *Sheet) find(path string) int {
	return slices.IndexFunc(sheet.entries, func(entry *entry) bool { return entry.path == path })
}

// Value is a row's value by path, and whether there is such a row.
func (sheet *Sheet) Value(path string) (string, bool) {
	if index := sheet.find(path); index >= 0 {
		return sheet.entries[index].Value, true
	}
	return "", false
}

// Values are every row's value, by path, with the form's typed getters.
func (sheet *Sheet) Values() form.Values {
	values := form.Values{}
	for _, entry := range sheet.entries {
		values[entry.path] = entry.Value
	}
	return values
}

// Set changes a row's value from outside, as when the app changed what it
// shows: OnChange isn't told, and the baseline stays, so the row is marked
// when it differs from what was saved. A field open on it is closed.
func (sheet *Sheet) Set(path string, value string) {
	index := sheet.find(path)
	if index < 0 {
		return
	}
	if sheet.editing == index {
		sheet.closeField()
	}
	sheet.entries[index].Value = value
	sheet.entries[index].problem = ""
}

// Modified are the paths of the rows whose value differs from what it was
// given or last saved at, in the order shown.
func (sheet *Sheet) Modified() []string {
	var modified []string
	for _, entry := range sheet.entries {
		if entry.Value != entry.baseline {
			modified = append(modified, entry.path)
		}
	}
	return modified
}

// MarkSaved makes every value the one rows are judged against: the app
// has saved them.
func (sheet *Sheet) MarkSaved() {
	for _, entry := range sheet.entries {
		entry.baseline = entry.Value
	}
}

// Problem is what is wrong with what was typed in a row, by path, or "".
func (sheet *Sheet) Problem(path string) string {
	if index := sheet.find(path); index >= 0 {
		return sheet.entries[index].problem
	}
	return ""
}

// Marked is the path of the row the keys act on, or "".
func (sheet *Sheet) Marked() string {
	if sheet.marked < 0 {
		return ""
	}
	return sheet.entries[sheet.marked].path
}

// Mark marks a row by path and scrolls to it.
func (sheet *Sheet) Mark(path string) {
	if index := sheet.find(path); index >= 0 {
		sheet.markRow(index)
	}
}

// Editing is the path of the row whose field or list is open, or "".
func (sheet *Sheet) Editing() string {
	switch {
	case sheet.editing >= 0:
		return sheet.entries[sheet.editing].path
	case sheet.dropped >= 0:
		return sheet.entries[sheet.dropped].path
	}
	return ""
}

// Field is the text in the open field, or "".
func (sheet *Sheet) Field() string {
	if sheet.field == nil {
		return ""
	}
	return sheet.field.String()
}

// Focused says whether the sheet has the keys.
func (sheet *Sheet) Focused() bool { return sheet.focused }

// Focus gives the sheet the keys or takes them, committing what is open
// when it loses them.
func (sheet *Sheet) Focus(focused bool) {
	// What can't be committed is put back: nothing would show it.
	if !focused && !sheet.commitOpen() {
		sheet.cancelField()
	}
	sheet.focused = focused
}
