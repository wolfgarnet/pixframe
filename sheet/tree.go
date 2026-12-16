package sheet

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/textedit"
	"github.com/wolfgarnet/pixframe/widgets"
)

// build makes an entry of a row, and of its rows under it. known says
// whether it counts as saved.
func build(row Row, parent *entry, known bool) *entry {
	built := &entry{Row: row, parent: parent, known: known, open: row.Open}
	if parent != nil {
		built.depth = parent.depth + 1
		if parent.Kind == List {
			built.Kind = Group
		}
	}
	for _, child := range row.Rows {
		built.children = append(built.children, build(child, built, known))
	}
	built.Rows = nil
	switch built.Kind {
	case Group:
		built.Value = ""
	case List:
		built.Value = strconv.Itoa(len(built.children))
		built.adds = &entry{parent: built, depth: built.depth + 1, adder: true}
	}
	built.baseline = built.Value
	return built
}

// renumber gives entries their paths under a parent: their names, or an
// item's place in its list.
func renumber(entries []*entry, parent *entry) {
	for index, each := range entries {
		name := each.Name
		if parent != nil && parent.Kind == List {
			name = strconv.Itoa(index)
			each.Name = name
		}
		each.path = name
		if parent != nil {
			each.path = parent.path + "." + name
		}
		renumber(each.children, each)
	}
}

// rowsOf are entries as rows again, with their values now.
func rowsOf(entries []*entry) []Row {
	var rows []Row
	for _, each := range entries {
		row := each.Row
		row.Open = each.open
		row.Rows = rowsOf(each.children)
		rows = append(rows, row)
	}
	return rows
}

// walk visits every entry, depth first, in order.
func walk(entries []*entry, visit func(each *entry)) {
	for _, each := range entries {
		visit(each)
		walk(each.children, visit)
	}
}

// lookup is the entry of a path, shown or not, or nil.
func (sheet *Sheet) lookup(path string) *entry {
	var found *entry
	walk(sheet.roots, func(each *entry) {
		if found == nil && each.path == path {
			found = each
		}
	})
	return found
}

// folds says whether an entry has rows under it.
func (each *entry) folds() bool { return each.Kind == Group || each.Kind == List }

// item says whether an entry is a list's item.
func (each *entry) item() bool { return each.parent != nil && each.parent.Kind == List && !each.adder }

// typed says whether the entry's value is typed in a field.
func (each *entry) typed() bool { return !each.adder && each.Row.typed() }

// label is what the entry's heading or name reads: an item's from its
// list's ItemLabel, or its place.
func (each *entry) label() string {
	switch {
	case each.adder:
		return "+ Add"
	case each.item():
		if each.parent.ItemLabel != nil {
			if label := each.parent.ItemLabel(each.values()); label != "" {
				return label
			}
		}
		return fmt.Sprintf("Item %d", slices.Index(each.parent.children, each)+1)
	}
	return each.Row.label()
}

// values are an entry's rows' values by their own names.
func (each *entry) values() form.Values {
	values := form.Values{}
	for _, child := range each.children {
		values[child.Name] = child.Value
	}
	return values
}

// modified says whether a row differs from what was saved: its value, or
// it is new. Groups aren't; what is in them is.
func (each *entry) modified() bool {
	if each.adder || each.Kind == Group {
		return false
	}
	return !each.known || each.Value != each.baseline
}

// holdsModified says whether a row or any row under it is modified.
func (each *entry) holdsModified() bool {
	if each.modified() {
		return true
	}
	return slices.ContainsFunc(each.children, (*entry).holdsModified)
}

// summary says what a group holds, for its heading.
func (each *entry) summary() string {
	count := len(each.children)
	noun := "setting"
	if each.Kind == List {
		noun = "item"
	}
	if count != 1 {
		noun += "s"
	}
	return fmt.Sprintf("%d %s", count, noun)
}

// flatten lists the rows shown: a folded group's rows aren't; a find
// shows the rows whose names have it, with the groups they are in and
// what is in the groups whose names have it. The row marked, the field
// and the list open stay with their rows.
func (sheet *Sheet) flatten() {
	at := func(index int) *entry {
		if index < 0 || index >= len(sheet.entries) {
			return nil
		}
		return sheet.entries[index]
	}
	marked, editing, dropped := at(sheet.marked), at(sheet.editing), at(sheet.dropped)
	picking, sliding := at(sheet.picking), at(sheet.sliding)
	query := strings.ToLower(strings.TrimSpace(sheet.Query()))
	sheet.entries = nil
	var visit func(entries []*entry, inMatch bool)
	visit = func(entries []*entry, inMatch bool) {
		for _, each := range entries {
			matched := inMatch || query == "" || strings.Contains(strings.ToLower(each.label()), query)
			if !matched && !each.below(query) {
				continue
			}
			sheet.entries = append(sheet.entries, each)
			if each.folds() && (each.open || query != "") {
				visit(each.children, matched && query != "")
				if each.Kind == List && query == "" && !each.ReadOnly {
					sheet.entries = append(sheet.entries, each.adds)
				}
			}
		}
	}
	visit(sheet.roots, false)
	sheet.hovered = -1
	sheet.editing = slices.Index(sheet.entries, editing)
	if sheet.editing < 0 {
		sheet.field = nil
	}
	sheet.dropped = slices.Index(sheet.entries, dropped)
	sheet.picking = slices.Index(sheet.entries, picking)
	sheet.sliding = slices.Index(sheet.entries, sliding)
	sheet.marked = sheet.nearest(marked)
	sheet.clampOffset()
}

// below says whether a row under an entry has a query in its name.
func (each *entry) below(query string) bool {
	return slices.ContainsFunc(each.children, func(child *entry) bool {
		return strings.Contains(strings.ToLower(child.label()), query) || child.below(query)
	})
}

// nearest is where an entry is shown, or the nearest group over it that
// is, or the first row; -1 when none is shown.
func (sheet *Sheet) nearest(marked *entry) int {
	for each := marked; each != nil; each = each.parent {
		if index := slices.Index(sheet.entries, each); index >= 0 {
			return index
		}
	}
	if len(sheet.entries) == 0 {
		return -1
	}
	return 0
}

// SetOpen opens or folds a group or a list, by path.
func (sheet *Sheet) SetOpen(path string, open bool) {
	if found := sheet.lookup(path); found != nil && found.folds() {
		found.open = open
		sheet.flatten()
	}
}

// IsOpen says whether a group or a list is open.
func (sheet *Sheet) IsOpen(path string) bool {
	found := sheet.lookup(path)
	return found != nil && found.open
}

// State is the paths of the groups open, to keep between runs.
func (sheet *Sheet) State() []string {
	var open []string
	walk(sheet.roots, func(each *entry) {
		if each.folds() && each.open {
			open = append(open, each.path)
		}
	})
	return open
}

// Restore opens the groups State gave, and folds the rest.
func (sheet *Sheet) Restore(open []string) {
	walk(sheet.roots, func(each *entry) {
		if each.folds() {
			each.open = slices.Contains(open, each.path)
		}
	})
	sheet.flatten()
}

// Query is what the find field holds.
func (sheet *Sheet) Query() string {
	if sheet.query == nil {
		return ""
	}
	return sheet.query.String()
}

// Find narrows the rows to those whose names have a text, case ignored,
// with the groups they are in, opened; "" shows them all again.
func (sheet *Sheet) Find(query string) {
	sheet.commitOpen()
	sheet.query = textedit.New(query)
	sheet.query.Move(textedit.TextEnd, false)
	sheet.flatten()
}

// Finding says whether the find field has the keys.
func (sheet *Sheet) Finding() bool { return sheet.finding }

// StartFind gives the find field the keys, its text selected.
func (sheet *Sheet) StartFind() {
	if !sheet.commitOpen() {
		return
	}
	sheet.focused = true
	sheet.finding = true
	sheet.query.SelectAll()
}

// found changes the find field and narrows the rows again, marking the
// first.
func (sheet *Sheet) found(change func(query *textedit.Text)) {
	before := sheet.query.String()
	change(sheet.query)
	if sheet.query.String() != before {
		sheet.flatten()
		sheet.markRow(0)
	}
}

// Add adds an item to a list, by path, made from its Template, open and
// counted as modified; OnChange is told the list's new count.
func (sheet *Sheet) Add(path string) {
	list := sheet.lookup(path)
	if list == nil || list.Kind != List || list.ReadOnly || !sheet.commitOpen() {
		return
	}
	item := build(Row{Kind: Group, Rows: list.Template, Open: true}, list, false)
	item.known = false
	list.children = append(list.children, item)
	list.open = true
	sheet.counted(list, -1)
	sheet.Find("")
	first := item
	if len(item.children) > 0 {
		first = item.children[0]
	}
	sheet.markRow(slices.Index(sheet.entries, first))
}

// Remove removes an item from its list, by path. One with values is asked
// about first, when the sheet is registered. OnChange is told the list's
// new count.
func (sheet *Sheet) Remove(path string) {
	item := sheet.lookup(path)
	if item == nil || !item.item() || item.parent.ReadOnly {
		return
	}
	empty := !slices.ContainsFunc(item.children, func(child *entry) bool { return child.Value != "" })
	if empty || sheet.window == nil {
		sheet.removeItem(item)
		return
	}
	sheet.window.Ask(widgets.Question{Title: "Remove " + item.label() + "?",
		Text: "Its settings go with it.", Yes: "Remove", No: "Keep", Risky: true},
		func() { sheet.removeItem(item) })
}

// removeItem takes an item out of its list.
func (sheet *Sheet) removeItem(item *entry) {
	list := item.parent
	index := slices.Index(list.children, item)
	if index < 0 {
		return
	}
	sheet.commitOpen()
	sheet.cancelField()
	list.children = slices.Delete(list.children, index, index+1)
	sheet.counted(list, index)
	sheet.flatten()
	if next := min(index, len(list.children)-1); next >= 0 {
		sheet.markRow(slices.Index(sheet.entries, list.children[next]))
	} else {
		sheet.markRow(slices.Index(sheet.entries, list))
	}
}

// counted renumbers a list's items and makes its value their count,
// writing them back and telling OnChange; removed is the item's place
// that went, or -1 when one was added.
func (sheet *Sheet) counted(list *entry, removed int) {
	renumber(list.children, list)
	sheet.writeItems(list, removed)
	list.Value = strconv.Itoa(len(list.children))
	if sheet.OnChange != nil {
		sheet.OnChange(list.path, list.Value)
	}
}
