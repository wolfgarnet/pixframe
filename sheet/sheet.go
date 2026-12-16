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
	// Group is a heading over rows of its own, folding. It has no value.
	Group
	// List is a heading over items made from its Template, added and
	// removed; its value is how many there are.
	List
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
//
// A Group's Rows are its own, under it; it starts folded unless Open. A
// List's Rows are its items, each a group of rows (its Kind needn't be
// set); Template are the rows an item added gets, and ItemLabel names an
// item's heading from its values, by name. A row's path is its name
// under its group's path, with a dot: "contact.phone", and an item's
// is its place in the list: "markets.0.city".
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
	Rows        []Row
	Open        bool
	Template    []Row
	ItemLabel   func(item form.Values) string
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
	case Choice, Checklist, Toggle, Group, List:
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
// against for the modified mark, and what is wrong with what was typed;
// where it is in the tree, and whether it is open.
type entry struct {
	Row
	path     string
	baseline string
	// known says the row was there when given or last saved: a row added
	// since is modified.
	known    bool
	problem  string
	parent   *entry
	children []*entry
	depth    int
	open     bool
	// adder is the "+ Add" at an open list's end, which adds an item;
	// adds is a list's own.
	adder bool
	adds  *entry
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

	// roots are the rows given, as a tree; entries the rows shown, in
	// order, by folds and what is found.
	roots   []*entry
	entries []*entry
	// query is what the find field holds; finding says it has the keys.
	query   *textedit.Text
	finding bool
	// marked is the row the keys act on, -1 for none; hovered the row
	// under the mouse, -1 for none.
	marked  int
	hovered int
	// hoveredRemove says the mouse is on the hovered item's "×".
	hoveredRemove bool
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
		marked: -1, hovered: -1, editing: -1, dropped: -1, query: textedit.New("")}
	sheet.SetRows(rows)
	return sheet
}

// SetRows gives the sheet new rows, their values the baseline. A field
// or list open is closed; folds are as the rows say.
func (sheet *Sheet) SetRows(rows []Row) {
	sheet.roots = nil
	for _, row := range rows {
		sheet.roots = append(sheet.roots, build(row, nil, true))
	}
	renumber(sheet.roots, nil)
	sheet.editing, sheet.dropped, sheet.field = -1, -1, nil
	sheet.marked, sheet.offset = -1, 0
	sheet.flatten()
	if len(sheet.entries) > 0 {
		sheet.marked = 0
	}
}

// Rows are the rows with their values now, groups and items with theirs.
func (sheet *Sheet) Rows() []Row { return rowsOf(sheet.roots) }

// Value is a row's value by path, and whether there is such a row.
func (sheet *Sheet) Value(path string) (string, bool) {
	if found := sheet.lookup(path); found != nil {
		return found.Value, true
	}
	return "", false
}

// Values are every row's value, by path, with the form's typed getters:
// a list's is how many items it has; a group has none.
func (sheet *Sheet) Values() form.Values {
	values := form.Values{}
	walk(sheet.roots, func(each *entry) {
		if each.Kind != Group {
			values[each.path] = each.Value
		}
	})
	return values
}

// Set changes a row's value from outside, as when the app changed what it
// shows: OnChange isn't told, and the baseline stays, so the row is marked
// when it differs from what was saved. A field open on it is closed.
func (sheet *Sheet) Set(path string, value string) {
	found := sheet.lookup(path)
	if found == nil || found.Kind == Group || found.Kind == List {
		return
	}
	if sheet.editing >= 0 && sheet.entries[sheet.editing] == found {
		sheet.closeField()
	}
	found.Value = value
	found.problem = ""
}

// Modified are the paths of the rows whose value differs from what it was
// given or last saved at, or that were added since, in order; a list is
// one when items were added or removed.
func (sheet *Sheet) Modified() []string {
	var modified []string
	walk(sheet.roots, func(each *entry) {
		if each.modified() {
			modified = append(modified, each.path)
		}
	})
	return modified
}

// MarkSaved makes every value the one rows are judged against: the app
// has saved them.
func (sheet *Sheet) MarkSaved() {
	walk(sheet.roots, func(each *entry) {
		each.baseline = each.Value
		each.known = true
	})
}

// Problem is what is wrong with what was typed in a row, by path, or "".
func (sheet *Sheet) Problem(path string) string {
	if found := sheet.lookup(path); found != nil {
		return found.problem
	}
	return ""
}

// Marked is the path of the row the keys act on, or "".
func (sheet *Sheet) Marked() string {
	if sheet.marked < 0 {
		return ""
	}
	return sheet.Shown()[sheet.marked]
}

// Mark marks a row by path, opening the groups it is in, and scrolls to
// it. While a find hides it, the find is cleared.
func (sheet *Sheet) Mark(path string) {
	found := sheet.lookup(path)
	if found == nil {
		return
	}
	for above := found.parent; above != nil; above = above.parent {
		above.open = true
	}
	sheet.flatten()
	if !slices.Contains(sheet.entries, found) {
		sheet.Find("")
	}
	sheet.markRow(slices.Index(sheet.entries, found))
}

// Shown are the paths of the rows shown, in order: folds and a find
// leave rows out; "+ Add" is shown as its list's path and "+".
func (sheet *Sheet) Shown() []string {
	var shown []string
	for _, each := range sheet.entries {
		if each.adder {
			shown = append(shown, each.parent.path+"+")
		} else {
			shown = append(shown, each.path)
		}
	}
	return shown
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
