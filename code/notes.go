package code

import (
	"math"
	"slices"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe/diff"
)

// Tone is what a note is like: it colours it.
type Tone string

const (
	// TonePlain is a remark or an explanation; the default.
	TonePlain Tone = ""
	// ToneTalk is a discussion, and ToneDone one that is over, or of little
	// weight.
	ToneTalk    Tone = "talk"
	ToneDone    Tone = "done"
	ToneWarning Tone = "warning"
	ToneFailure Tone = "failure"
)

// Note is text put under a line: a remark, a discussion, a check's message.
// With a summary it shows as that until opened, and its body then follows.
// Without one its body always shows.
type Note struct {
	// Key tells the note from others, and keeps it opened or closed when
	// notes are set again.
	Key string `json:"key,omitempty"`
	// Line is the line it goes under, from 0; -1, or one there isn't, is the
	// top of the file. Old says it is a line of the old side.
	Line int  `json:"line,omitempty"`
	Old  bool `json:"old,omitempty"`
	// Scope says it is about the lines from First to Line: a bar is beside
	// them, and a box around them while it is open.
	Scope bool `json:"scope,omitempty"`
	First int  `json:"first,omitempty"`
	// Label is a word left of it, and Tone its colour: "talk", "done",
	// "warning" or "failure"; a plain note's when left out.
	Label string `json:"label,omitempty"`
	Tone  Tone   `json:"tone,omitempty"`
	// Summary is its one row while closed. OpenSummary, when set, is there
	// instead while open, so the body needn't repeat the summary.
	Summary     string `json:"summary,omitempty"`
	OpenSummary string `json:"openSummary,omitempty"`
	Body        string `json:"body,omitempty"`
	// Open says it begins open.
	Open bool `json:"open,omitempty"`
}

// opens says whether there is something to open.
func (note Note) opens() bool { return note.Summary != "" && note.Body != "" }

func (note Note) side() diff.Side {
	if note.Old {
		return diff.Old
	}
	return diff.New
}

// placed is a note with where it is among the lines.
type placed struct {
	Note
	// at is the place of its line, -1 for the top of the file, and from that
	// of the first line it is about, -1 when it is about none.
	at   int
	from int
	// slot is which of the bars beside each other is its own.
	slot int
}

// mostSlots is how many bars stand beside each other; more share the last.
const mostSlots = 3

// leastWrap is the fewest columns a note is wrapped to.
const leastWrap = 20

// SetNotes puts notes under lines of the text shown, in place of those it
// had, until another text is shown. Their lines aren't folded. Notes of one
// line are in the order given. A text with no lines, as a file that isn't text,
// shows none.
func (view *View) SetNotes(notes []Note) {
	current := ""
	if view.noteOn >= 0 {
		current = view.noteKey(view.noteOn)
	}
	view.notes, view.noteOn = nil, -1
	view.noted = make([]bool, len(view.lines))
	for index, note := range notes {
		made := placed{Note: note, at: -1, from: -1}
		all := view.sides[note.side()]
		if note.Line >= 0 && note.Line < len(all) {
			made.at = all[note.Line]
			view.noted[made.at] = true
			if note.Scope {
				made.from = all[min(max(note.First, 0), note.Line)]
				for line := made.from; line <= made.at; line++ {
					view.noted[line] = true
				}
			}
		}
		view.notes = append(view.notes, made)
		if view.noteKey(index) == current {
			view.noteOn = index
		}
	}
	giveSlots(view.notes)
	view.keepingTop(view.layRows)
}

// Notes are the notes as given.
func (view *View) Notes() []Note {
	notes := make([]Note, len(view.notes))
	for index, each := range view.notes {
		notes[index] = each.Note
	}
	return notes
}

// giveSlots gives each note about some lines the first bar not taken by
// another whose lines overlap, so a bar stays in its place all the way down.
func giveSlots(notes []placed) {
	var order []int
	for index, each := range notes {
		if each.from >= 0 {
			order = append(order, index)
		}
	}
	slices.SortStableFunc(order, func(one int, other int) int { return notes[one].from - notes[other].from })
	var ends []int // the last line of each slot
	for _, index := range order {
		slot := 0
		for slot < len(ends) && ends[slot] >= notes[index].from {
			slot++
		}
		if slot == len(ends) {
			ends = append(ends, 0)
		}
		ends[slot] = notes[index].at
		notes[index].slot = min(slot, mostSlots-1)
	}
}

// noteKey is a note's key, or its place for one without.
func (view *View) noteKey(index int) string {
	if key := view.notes[index].Key; key != "" {
		return key
	}
	return "#" + strconv.Itoa(index)
}

// noteOpen says whether a note's body shows: as the reader left it, else as
// it begins.
func (view *View) noteOpen(index int) bool {
	if !view.notes[index].opens() {
		return true
	}
	if open, ok := view.openNotes[view.noteKey(index)]; ok {
		return open
	}
	return view.notes[index].Open
}

func (view *View) setNoteOpen(index int, open bool) {
	if view.openNotes == nil {
		view.openNotes = map[string]bool{}
	}
	view.openNotes[view.noteKey(index)] = open
}

// anyNote says whether a note that can be opened is so, or is closed.
func (view *View) anyNote(open bool) bool {
	for index, each := range view.notes {
		if each.opens() && view.noteOpen(index) == open {
			return true
		}
	}
	return false
}

// OpenNotes opens every note, or closes them.
func (view *View) OpenNotes(open bool) {
	for index, each := range view.notes {
		if each.opens() {
			view.setNoteOpen(index, open)
		}
	}
	view.keepingTop(view.layRows)
}

// HighlightNote boxes the lines a note is about though it is closed, as when
// it is picked elsewhere; "" boxes those of open ones only.
func (view *View) HighlightNote(key string) { view.highlight = key }

// ShowNote opens a note, boxes its lines and scrolls to them, and says
// whether there is such a one.
func (view *View) ShowNote(key string) bool {
	for index := range view.notes {
		if view.noteKey(index) == key {
			view.showNote(index)
			return true
		}
	}
	return false
}

// NextNote shows the note after the last one shown or pressed, or before it
// with direction -1, in the order they were given, round at the ends; so an
// app can lead a reader through an explanation. It says which, from 1, or 0
// when there is none.
func (view *View) NextNote(direction int) int {
	count := len(view.notes)
	if count == 0 {
		return 0
	}
	next := 0
	switch {
	case view.noteOn >= 0:
		next = (view.noteOn + direction + count) % count
	case direction < 0:
		next = count - 1
	}
	view.showNote(next)
	return next + 1
}

func (view *View) showNote(index int) {
	view.noteOn, view.highlight = index, view.noteKey(index)
	if !view.noteOpen(index) {
		view.setNoteOpen(index, true)
		view.keepingTop(view.layRows)
	}
	head, last := -1, -1
	for at, each := range view.rows {
		if each.noted && each.note == index {
			if head < 0 {
				head = at
			}
			last = at
		}
	}
	if head < 0 {
		return
	}
	first := head
	if view.notes[index].from >= 0 {
		first = view.rowOf(view.notes[index].from)
	} else if view.notes[index].at >= 0 {
		first = view.rowOf(view.notes[index].at)
	}
	shown := view.shownRows()
	if float64(first) >= view.goal && float64(last) <= view.goal+float64(shown-1) {
		return
	}
	top := max(first-shown/4, last-shown+1) // all of it, or else its beginning
	view.scrollTo(float64(min(top, head)), false)
}

// noteAt is the note at a row, -1 for none.
func (view *View) noteAt(row int) int {
	if row < 0 || row >= len(view.rows) || !view.rows[row].noted {
		return -1
	}
	return view.rows[row].note
}

// pressNote opens or closes a note, and tells of the press.
func (view *View) pressNote(index int) {
	view.noteOn, view.highlight = index, ""
	note := view.notes[index].Note
	if note.opens() {
		view.setNoteOpen(index, !view.noteOpen(index))
		view.keepingTop(view.layRows)
	}
	if view.OnNote != nil {
		view.OnNote(note)
	}
}

// noteColumns is how wide notes are wrapped.
func (view *View) noteColumns() int {
	first := view.panes()[0]
	return max(leastWrap, int((float64(view.widget.Rect.Max.X-view.barSize())-first.left)/view.letter())-2)
}

// layNotes puts the notes' rows after those of their lines, and at the top
// those with none.
func (view *View) layNotes() {
	if len(view.notes) == 0 || len(view.lines) == 0 {
		return
	}
	view.wrapped = view.noteColumns()
	under := map[int][]int{}
	var rows []row
	add := func(index int) {
		note := view.notes[index]
		made := row{noted: true, note: index, under: max(note.at, 0), old: -1, new: -1}
		heading := note.Summary
		if view.noteOpen(index) && note.opens() && note.OpenSummary != "" {
			heading = note.OpenSummary
		}
		var texts []string
		if note.Summary != "" {
			if !view.noteOpen(index) {
				heading += " …"
			}
			texts = append(texts, heading)
		}
		if view.noteOpen(index) && (note.Body != "" || note.Summary == "") {
			texts = append(texts, wrap(note.Body, view.wrapped, view.tab())...)
		}
		for at, text := range texts {
			made.head, made.text = at == 0, text
			rows = append(rows, made)
		}
	}
	for index, note := range view.notes {
		if note.at < 0 {
			add(index)
		} else {
			under[note.at] = append(under[note.at], index)
		}
	}
	for _, each := range view.rows {
		rows = append(rows, each)
		if each.fold {
			continue
		}
		lines := []int{each.old, each.new}
		if each.old == each.new {
			lines = lines[:1]
		}
		for _, line := range lines {
			for _, index := range under[line] {
				add(index)
			}
		}
	}
	view.rows = rows
}

// drawNote draws a row of a note, across all panes.
func (view *View) drawNote(drawing *drawing, row row, y float64) {
	rect, theme, note := view.widget.Rect, view.kit.Theme, view.notes[row.note]
	colours := drawing.palette.tone(note.Tone)
	fill(drawing.canvas, float64(rect.Min.X), y, float64(rect.Dx()), drawing.height, colours.Ground)
	ink := theme.Text
	if row.head {
		label := []rune(note.Label)
		room := (drawing.left-float64(rect.Min.X))/drawing.letter - 1.5
		label = label[:min(len(label), max(int(room), 0))]
		view.draw(drawing.canvas, string(label), drawing.left-float64(len(label)+1)*drawing.letter, y, colours.Label)
		if !view.noteOpen(row.note) {
			ink = theme.Dim
		}
	}
	view.draw(drawing.canvas, row.text, drawing.left, y, ink)
}

// drawBars draws the bars of the notes about a line, given its place, left
// of its code.
func (view *View) drawBars(drawing *drawing, index int, y float64) {
	width := math.Max(2, math.Round(2*view.kit.Factor()))
	for _, note := range view.notes {
		if note.from < 0 || index < note.from || index > note.at || view.paired && note.side() != drawing.side {
			continue
		}
		x := drawing.left - 0.6*drawing.letter - float64(note.slot)*(width+math.Max(1, view.kit.Factor()))
		fill(drawing.canvas, x, y, width, drawing.height, drawing.palette.tone(note.Tone).Label)
	}
}

// drawBoxes boxes the lines of the open notes that say what they are about,
// and of the one highlighted.
func (view *View) drawBoxes(canvas *ebiten.Image, palette Palette) {
	border, height := math.Max(1, math.Round(view.kit.Factor())), view.lineHeight()
	for index, note := range view.notes {
		if note.from < 0 || !(note.opens() && view.noteOpen(index)) && view.noteKey(index) != view.highlight {
			continue
		}
		pane, colour := view.paneOf(note.side()), palette.tone(note.Tone).Label
		left, right := pane.left-0.3*view.letter(), view.end(pane)
		y := func(row int) float64 {
			return math.Round(float64(view.widget.Rect.Min.Y) + (float64(row)-view.top)*height)
		}
		top, bottom := y(view.rowOf(note.from)), y(view.rowOf(note.at)+1)
		fill(canvas, left, top, right-left, border, colour)
		fill(canvas, left, bottom-border, right-left, border, colour)
		fill(canvas, left, top, border, bottom-top, colour)
		fill(canvas, right-border, top, border, bottom-top, colour)
	}
}
