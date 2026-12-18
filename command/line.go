// Package command is the command line: a box over the window that finds
// an action, or what the app lists, by what is typed, and runs it.
package command

import (
	"fmt"
	stdimage "image"
	"math"
	"slices"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/keys"
	"github.com/wolfgarnet/pixframe/palette"
	"github.com/wolfgarnet/pixframe/textedit/editor"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Sizes of the command line.
const (
	// sectionCap is how many entries a section shows while others show
	// too; "… N more" opens the rest.
	sectionCap = 8
	// shownRows is how many rows the list shows before it scrolls.
	shownRows = 14
)

// Sections of the command line, in the order they show.
const (
	SectionRecent  = "Recent"
	SectionActions = "Actions"
)

// Entry is a row of the command line that runs something.
type Entry struct {
	Label string
	// Hint shows at the right, dim: an action's key.
	Hint string
	// Positions are the label's runes the query matched, drawn bright.
	Positions []int
	Run       func()
	// Recent is the key it is remembered by once run, "" for not
	// remembered.
	Recent string
	// Fit is how the label is cut when too wide; Prefix is the runes
	// FitMatch keeps.
	Fit    Fit
	Prefix int
	// Detail shows under the list while the entry is selected, dim.
	Detail string
	// Stay keeps the box open after the entry runs, the list built again:
	// for an entry that opens a pick, or changes what is listed.
	Stay bool
	// ShowAll makes the entry a way into its section: it runs nothing,
	// and opens the section in full, the query emptied.
	ShowAll bool
}

// Source is a section of what the app lists, beside the actions: files,
// records, fields.
type Source struct {
	// Name is the section's heading.
	Name string
	// Entries are the entries for what is typed, best first; nil hides
	// the section. A slow source starts its search here when the query
	// is new, gives what it has so far, and calls Refresh when more came.
	Entries func(query string) []Entry
	// Recall is the entry a key remembered stands for, for the Recent
	// section; false when it is gone or not possible now. Nil for a
	// source whose entries are not remembered.
	Recall func(key string) (Entry, bool)
	// Lead puts the section before Recent, as a "go to line" that shows
	// only for a query of its own.
	Lead bool
	// Closed is told when the box closes, so a slow search can stop.
	Closed func()
}

// Pick asks in the box for one of a list, as "Move to group…" asks for a
// group: the heading says what for, and Entries gives the rows for what
// is typed.
type Pick struct {
	Heading string
	Entries func(typed string) []Entry
	// Back has Escape go back to where the pick began, the query as it
	// was, rather than close the box.
	Back bool
	// from is the query before the pick, and expanded the section then
	// in full; under is the pick it was made from, nil for the list.
	from     string
	expanded string
	under    *Pick
}

// Options are what the app gives the command line.
type Options struct {
	// Actions are the actions that make sense now, asked each time the
	// list is built.
	Actions func() []pixframe.Action
	// Placeholder shows in the box while nothing is typed.
	Placeholder string
	// RecentPath is the file the entries run are remembered in, across
	// runs; "" keeps them while the app runs.
	RecentPath string
	// Sources are the sections after the actions, in order; those with
	// Lead come first.
	Sources []Source
}

// Line is the command line: a box over the window, the query on top and
// under it everything that matches, in sections. Enter runs the entry
// selected.
type Line struct {
	kit     widgets.Kit
	window  *pixframe.Window
	options Options
	open    bool
	input   *editor.Editor
	// query is what rows were built for; built says they were.
	query string
	built bool
	rows  []*row
	// selected is the index in rows of the entry Enter runs; top is the
	// first row shown.
	selected int
	top      int
	// expanded is the section shown in full, "" for all in short.
	expanded string
	recent   []string
	tap      doubleShift
	tick     int
	// pressed is the row a left press began on, run if released there;
	// -1 for none.
	pressed int
	// lastQuery is what was typed for the last entry run: the box opens
	// with it, selected, so Enter runs it again and typing replaces it.
	lastQuery string
	// picking asks for one of a list instead of anything, nil for none.
	picking *Pick
}

// row is an entry, a section's heading, or "… N more".
type row struct {
	Entry
	heading bool
	section string
	// more is how many entries a "… more" row stands for.
	more int
}

func (row *row) selectable() bool { return !row.heading }

// New makes the command line of a window. Register it to open it by its
// keys.
func New(kit widgets.Kit, window *pixframe.Window, options Options) *Line {
	line := &Line{kit: kit, window: window, options: options, pressed: -1}
	if options.RecentPath != "" {
		recent, err := readRecent(options.RecentPath)
		if err != nil {
			window.Notices.SetProblem(err.Error())
		}
		line.recent = recent
	}
	theme := kit.Theme
	line.input = editor.New(editor.Options{
		Face: *kit.MonoFace(),
		Colours: editor.Colours{
			Background: theme.Background, Text: theme.Text, Placeholder: theme.Dim,
			Caret: theme.Text, Selection: theme.Selection,
		},
		Padding:     int(6 * kit.Factor()),
		Placeholder: options.Placeholder,
		MaxLines:    1,
		TabWidth:    4,
		Submit:      func(string) { line.run() },
		Copy:        func(value string) { kit.Copy(value, nil) },
		Paste:       kit.Paste,
		Intercept:   line.key,
	})
	widgets.Keep(kit, line.input, func(target *editor.Editor, scale float64) {
		target.Rescale(*kit.MonoFace(), int(6*scale))
	})
	return line
}

// Register adds the line to the window as an overlay, over those added
// before it, opened by Shift Shift or Ctrl+P while no text box has the
// keys.
func (line *Line) Register() {
	line.window.AddOverlay(line.Overlay())
	line.window.AddOpener(line.watchKeys)
}

// Overlay is the line as the window's overlay.
func (line *Line) Overlay() pixframe.Overlay {
	return pixframe.Overlay{
		Open:    line.IsOpen,
		Update:  line.Update,
		Draw:    line.Draw,
		TextBox: func(point stdimage.Point) bool { return point.In(line.geometry().input) },
		Cursor: func(point stdimage.Point) pixframe.Cursor {
			if at := line.geometry().rowAt(point, line.top); at >= 0 && at < len(line.rows) && line.rows[at].selectable() {
				return pixframe.CursorPointer
			}
			return pixframe.CursorDefault
		},
	}
}

// IsOpen says whether the box is open.
func (line *Line) IsOpen() bool { return line.open }

// Open opens the box with what was typed last, selected, so typing
// replaces it; recent entries first.
func (line *Line) Open() {
	line.open, line.expanded, line.pressed, line.picking = true, "", -1, nil
	line.input.SetText(line.lastQuery)
	line.input.Text().SelectAll()
	line.input.Focus(true)
	line.built = false
	line.build()
}

// Close closes the box.
func (line *Line) Close() {
	if !line.open {
		return
	}
	line.open, line.picking = false, nil
	line.input.Focus(false)
	for _, source := range line.options.Sources {
		if source.Closed != nil {
			source.Closed()
		}
	}
}

// Pick asks for one of a list in the box, opening it, the query empty.
// Picked from an entry with Stay, the pick lies over the list, or the
// pick, it was made from.
func (line *Line) Pick(pick *Pick) {
	if !line.open {
		line.Open()
		pick.from, pick.under = line.lastQuery, nil
	} else {
		pick.from, pick.under = line.input.GetText(), line.picking
	}
	pick.expanded = line.expanded
	line.picking = pick
	line.expanded = ""
	line.input.SetText("")
	line.build()
}

// back leaves a pick for what it was made from, the query as it was.
func (line *Line) back() {
	pick := line.picking
	line.picking = pick.under
	line.expanded = pick.expanded
	line.input.SetText(pick.from)
	line.build()
}

// Picking is the pick being asked, nil for none.
func (line *Line) Picking() *Pick { return line.picking }

// Refresh builds the list again while the box is open, as when a slow
// source has more; the selection stays on its entry. Call it on the
// window's goroutine, from a poll.
func (line *Line) Refresh() {
	if line.open {
		line.build()
	}
}

// Expanded is the section shown in full, "" for none: a source that lists
// nothing for an empty query lists all of it then.
func (line *Line) Expanded() string { return line.expanded }

// Query is what is typed.
func (line *Line) Query() string { return line.input.GetText() }

// SetQuery types query, as if by hand, and builds the list for it.
func (line *Line) SetQuery(query string) {
	line.input.SetText(query)
	line.build()
}

// Selected is the label of the entry Enter runs, "" for none.
func (line *Line) Selected() string {
	if line.selected < 0 || line.selected >= len(line.rows) {
		return ""
	}
	return line.rows[line.selected].Label
}

// RunSelected runs the entry selected, as Enter does.
func (line *Line) RunSelected() { line.run() }

// watchKeys opens the box on Shift Shift or Ctrl+P, unless typing goes
// elsewhere.
func (line *Line) watchKeys(typing bool) {
	line.tick++
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	tapped := line.tap.update(line.tick, shift, !typing && !otherInput())
	if typing {
		return
	}
	if tapped || keys.ControlPressed(ebiten.KeyP) {
		line.Open()
	}
}

// otherInput says whether a key other than Shift, or a mouse button, is
// held: Shift then means a capital or a selection, not a tap.
func otherInput() bool {
	for _, key := range inpututil.AppendPressedKeys(nil) {
		if key != ebiten.KeyShift && key != ebiten.KeyShiftLeft && key != ebiten.KeyShiftRight {
			return true
		}
	}
	for _, button := range []ebiten.MouseButton{ebiten.MouseButtonLeft, ebiten.MouseButtonRight, ebiten.MouseButtonMiddle} {
		if ebiten.IsMouseButtonPressed(button) {
			return true
		}
	}
	return false
}

// actionKey is the key an action is remembered by.
func actionKey(action pixframe.Action) string {
	return "action:" + action.Name
}

// build fills the list for the query: recent entries that match, then
// actions. With entries in more than one section each shows sectionCap
// and a "… more" row. The selection stays on the same entry when it is
// still listed.
func (line *Line) build() {
	query := line.input.GetText()
	var kept *row
	if line.built && line.query == query && line.selected >= 0 && line.selected < len(line.rows) {
		kept = line.rows[line.selected]
	}
	line.query, line.built = query, true
	if line.picking != nil {
		line.rows = []*row{{heading: true, Entry: Entry{Label: line.picking.Heading}}}
		for _, entry := range line.picking.Entries(query) {
			line.rows = append(line.rows, &row{Entry: entry})
		}
		line.selected, line.top = -1, 0
		line.reselect(kept)
		return
	}

	var actions []pixframe.Action
	if line.options.Actions != nil {
		actions = line.options.Actions()
	}
	byKey := map[string]pixframe.Action{}
	for _, action := range actions {
		byKey[actionKey(action)] = action
	}
	actionEntry := func(action pixframe.Action) (Entry, int, bool) {
		score, positions, ok := palette.Match(query, action.Name)
		return Entry{Label: action.Name, Hint: action.Key, Positions: positions, Run: action.Run, Recent: actionKey(action)}, score, ok
	}

	var recent []Entry
	inRecent := map[string]bool{}
	for _, key := range line.recent {
		if action, ok := byKey[key]; ok {
			if entry, _, matches := actionEntry(action); matches {
				recent = append(recent, entry)
				inRecent[key] = true
			}
			continue
		}
		entry, ok := line.recall(key)
		if !ok {
			continue // not possible now, or gone: left out, not forgotten
		}
		_, positions, matches := palette.Match(query, entry.Label)
		if !matches {
			continue
		}
		if query != "" {
			entry.Positions = positions
		}
		entry.Recent = key
		recent = append(recent, entry)
		inRecent[key] = true
	}

	type scored struct {
		entry Entry
		score int
	}
	var found []scored
	for _, action := range actions {
		if inRecent[actionKey(action)] {
			continue
		}
		if entry, score, ok := actionEntry(action); ok {
			found = append(found, scored{entry, score})
		}
	}
	if query != "" {
		slices.SortStableFunc(found, func(first scored, second scored) int { return second.score - first.score })
	}
	var listed []Entry
	for _, one := range found {
		listed = append(listed, one.entry)
	}

	var leading, trailing []section
	for _, source := range line.options.Sources {
		var entries []Entry
		for _, entry := range source.Entries(query) {
			if entry.Recent == "" || !inRecent[entry.Recent] {
				entries = append(entries, entry)
			}
		}
		if source.Lead {
			leading = append(leading, section{source.Name, entries})
		} else {
			trailing = append(trailing, section{source.Name, entries})
		}
	}
	sections := append(leading, section{SectionRecent, recent}, section{SectionActions, listed})
	line.fill(append(sections, trailing...))
	line.selected, line.top = -1, 0
	line.reselect(kept)
}

// recall is the entry a key remembered stands for, from the first source
// that knows it.
func (line *Line) recall(key string) (Entry, bool) {
	for _, source := range line.options.Sources {
		if source.Recall == nil {
			continue
		}
		if entry, ok := source.Recall(key); ok {
			return entry, true
		}
	}
	return Entry{}, false
}

// reselect selects the row kept from before when it is still listed, or
// else the first.
func (line *Line) reselect(kept *row) {
	if kept != nil {
		for index, row := range line.rows {
			if row.section == kept.section && row.Label == kept.Label && !row.heading {
				line.selected = index
				line.keepSelectedShown()
				return
			}
		}
	}
	line.move(1)
}

// section is a heading and its entries.
type section struct {
	name    string
	entries []Entry
}

// fill makes the rows of the sections that have entries: each under its
// heading, cut to sectionCap and "… N more" while others show too.
func (line *Line) fill(sections []section) {
	shown := 0
	for _, section := range sections {
		if len(section.entries) > 0 {
			shown++
		}
	}
	line.rows = nil
	for _, section := range sections {
		entries := section.entries
		if len(entries) == 0 || line.expanded != "" && line.expanded != section.name {
			continue
		}
		line.rows = append(line.rows, &row{heading: true, section: section.name, Entry: Entry{Label: section.name}})
		cut := shown > 1 && line.expanded == "" && len(entries) > sectionCap
		if cut {
			entries = entries[:sectionCap]
		}
		for _, entry := range entries {
			line.rows = append(line.rows, &row{section: section.name, Entry: entry})
		}
		if cut {
			rest := len(section.entries) - sectionCap
			line.rows = append(line.rows, &row{section: section.name, more: rest, Entry: Entry{Label: fmt.Sprintf("… %d more", rest)}})
		}
	}
}

// move steps the selection by count entries, skipping headings and
// wrapping round; from no selection, 1 picks the first.
func (line *Line) move(count int) {
	total := len(line.rows)
	if total == 0 {
		line.selected = -1
		return
	}
	step := 1
	if count < 0 {
		step, count = -1, -count
	}
	at := line.selected
	if at < 0 && step < 0 {
		at = 0
	}
	for range count {
		for tries := 0; tries < total; tries++ {
			at = (at + step + total) % total
			if line.rows[at].selectable() {
				break
			}
		}
	}
	line.selected = at
	line.keepSelectedShown()
}

// keepSelectedShown scrolls the list so the selection is in sight, its
// heading too when it is a section's first entry.
func (line *Line) keepSelectedShown() {
	if line.selected < 0 {
		return
	}
	first := line.selected
	if first > 0 && line.rows[first-1].heading {
		first--
	}
	if first < line.top {
		line.top = first
	}
	if line.selected >= line.top+shownRows {
		line.top = line.selected - shownRows + 1
	}
	line.top = max(0, min(line.top, len(line.rows)-shownRows))
}

// key takes the keys that work the list from the query's editor.
func (line *Line) key(key ebiten.Key, shift bool, control bool) bool {
	switch key {
	case ebiten.KeyUp:
		line.move(-1)
	case ebiten.KeyDown:
		line.move(1)
	case ebiten.KeyPageUp:
		line.move(-(shownRows - 1))
	case ebiten.KeyPageDown:
		line.move(shownRows - 1)
	case ebiten.KeyBackspace:
		// Past the text, Backspace goes back from one section in full.
		if line.input.GetText() != "" || line.expanded == "" {
			return false
		}
		line.expanded = ""
		line.build()
	default:
		return false
	}
	return true
}

// run runs the entry selected, closes the box and remembers it; "… more"
// opens its section in full instead.
func (line *Line) run() {
	if line.selected < 0 || line.selected >= len(line.rows) {
		return
	}
	row := line.rows[line.selected]
	if row.more > 0 || row.ShowAll {
		line.expanded = row.section
		if row.ShowAll {
			line.input.SetText("")
		}
		line.build()
		return
	}
	if row.Run == nil {
		return
	}
	if row.Stay {
		row.Run()
		if line.open {
			line.Refresh()
		}
		return
	}
	if line.picking != nil {
		// A pick is no search to come back to: what was typed before it is.
		line.lastQuery = line.picking.from
		for under := line.picking.under; under != nil; under = under.under {
			line.lastQuery = under.from
		}
	} else {
		line.lastQuery = line.query
	}
	line.Close()
	if row.Recent != "" {
		line.remember(row.Recent)
	}
	row.Run()
}

// remember puts an entry's key first in the recent list and saves it.
func (line *Line) remember(key string) {
	line.recent = remember(line.recent, key)
	if line.options.RecentPath == "" {
		return
	}
	if err := writeRecent(line.options.RecentPath, line.recent); err != nil {
		line.window.Notices.SetProblem(err.Error())
	}
}

// Update runs instead of the window's while the box is open: it has every
// key and click.
func (line *Line) Update() {
	line.tick++
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if line.picking != nil && line.picking.Back {
			line.back()
		} else {
			line.Close()
		}
		return
	}
	geometry := line.geometry()
	line.input.SetLocation(geometry.input)
	line.input.Update(&widget.UpdateObject{})
	if !line.open {
		return // Enter ran an entry
	}
	if line.input.GetText() != line.query {
		line.build()
	}
	line.mouse(geometry)
}

// mouse runs an entry clicked (pressed and released on it), scrolls on
// the wheel, and closes the box on a press outside it.
func (line *Line) mouse(geometry geometry) {
	if _, wheel := ebiten.Wheel(); wheel != 0 && len(line.rows) > shownRows {
		line.top = max(0, min(line.top-int(math.Copysign(math.Ceil(math.Abs(wheel)), wheel)), len(line.rows)-shownRows))
	}
	cursor := stdimage.Pt(ebiten.CursorPosition())
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		line.press(geometry, cursor)
	}
	if inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) {
		line.release(geometry, cursor)
	}
}

// press begins a click at a point: outside the box it closes it.
func (line *Line) press(geometry geometry, point stdimage.Point) {
	line.pressed = -1
	if !point.In(geometry.box) {
		line.Close()
		return
	}
	line.pressed = geometry.rowAt(point, line.top)
}

// release ends a click: on the row it began on, that row runs.
func (line *Line) release(geometry geometry, point stdimage.Point) {
	if line.pressed < 0 {
		return
	}
	at := geometry.rowAt(point, line.top)
	if at == line.pressed && at < len(line.rows) && line.rows[at].selectable() {
		line.selected = at
		line.run()
	}
	line.pressed = -1
}
