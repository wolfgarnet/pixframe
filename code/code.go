// Package code shows source code to read, and changes to it: coloured, its
// lines numbered, lines picked, text found in it, what is unchanged folded.
// It draws only the lines on show, so a long file costs what is seen of it.
// It changes nothing.
//
// A line is told by its number, from 0, in the text it is on. Where a change
// is shown there are two texts, and what names a line is about the new one
// unless it says otherwise.
package code

import (
	stdimage "image"
	"image/color"
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/widgets"
)

// DefaultTabWidth is the columns between tab stops unless told otherwise.
const DefaultTabWidth = 4

// View shows a source. Make it with New, place it, and register it.
type View struct {
	// Colour is a kind of code's colour, asked when drawn; Colours of the
	// kit's theme when nil.
	Colour func(kind syntax.Kind, base syntax.Kind) color.Color
	// Palette is the colours of changes and folds, asked when drawn; one
	// left out, or all when nil, is PaletteOf the kit's theme.
	Palette func() Palette
	// OnPick is told of the lines picked, 0-based, the last included, and
	// OnPickOld of those picked on the old side of a change.
	OnPick    func(first int, last int)
	OnPickOld func(first int, last int)
	// OnMenu is told of a right press on a line, which is picked first
	// unless it is among those picked already. It isn't told of a line that
	// is no more.
	OnMenu func(line int, point stdimage.Point)
	// OnNavigate is told of a press with Control on a name. OnHover is asked
	// first, while Control is held over one, whether it leads somewhere, and
	// from which byte to before which: it is underlined then. When nil every
	// name does.
	OnNavigate func(name Name)
	OnHover    func(name Name) (start int, end int, leads bool)
	// OnBack and OnForward are told of the mouse's buttons for them.
	OnBack    func()
	OnForward func()
	// OnMarginHover is told of the run of the margin the mouse is on, by its
	// key, and of "" when it leaves; OnMarginClick of a press on one, and
	// the line it was on.
	OnMarginHover func(key string)
	OnMarginClick func(key string, line int)
	// OnNote is told of a press on a note, which is opened or closed first if
	// it can be.
	OnNote func(note Note)
	// OnFolds is told that the reader opened folds, or folded all again: the
	// State has which are open.
	OnFolds func()
	// OnMenuAt is told of a right press anywhere on the text, and what is
	// there. As for OnMenu a line is picked first.
	OnMenuAt func(spot Spot, point stdimage.Point)
	// Decoration is what the app draws with the lines, nil for nothing.
	Decoration *Decoration
	// TakePress and TakeKey are asked before the view acts on a press or on
	// one of its keys: with true the app has taken it.
	TakePress func(spot Spot, point stdimage.Point) bool
	TakeKey   func(key ebiten.Key, shift bool, control bool) bool
	// Style is a kind of code's style, bold or italic, asked when drawn;
	// plain when nil.
	Style func(kind syntax.Kind, base syntax.Kind) look.Style
	// Selecting is what a drag selects: ByLine when empty.
	Selecting Selecting
	// Keys says whether the keys are the view's now; when nil they are
	// after a press in it, until one elsewhere.
	Keys func() bool
	// TabWidth is the columns between tab stops; DefaultTabWidth for 0.
	TabWidth int

	kit    widgets.Kit
	widget *widget.Widget
	window *pixframe.Window

	name string
	// source is the new text as given.
	source string
	// lines are the lines of both sides in the order of a change, and sides
	// where each side's are among them. All of a text without a change is on
	// both. places are the reverse.
	lines  []diff.Line
	sides  [2][]int
	places [2][]int
	spans  [][]syntax.Span
	// changed says a change is shown, so lines have two numbers.
	changed bool
	// bare says it is a snippet's: a few lines, whose numbers begin anywhere,
	// with no scrollbars.
	bare    bool
	changes []diff.Change
	// words are the words changed, by line.
	words [][]diff.Range
	// focus is the change in focus, -1 for none.
	focus int
	// notice stands in place of lines when there are none.
	notice string
	// widest is the longest line's columns.
	widest int

	// kept are the lines never folded, minFold the least worth folding, and
	// opened the folds opened, by their first line.
	kept    []bool
	minFold int
	opened  map[int]bool
	rows    []row
	// inRow is the row each line is in.
	inRow []int
	// split says side by side was chosen, and paired that the rows are so.
	split  bool
	paired bool

	// top is the row at the top, and goal where it glides to, in rows; left
	// is how far it is scrolled across, in columns.
	top  float64
	goal float64
	left float64
	// fresh is until the first tick of a text: it is gone to a place in at
	// once, as there was nothing to glide from.
	fresh bool
	// anchor is where the lines picked began, and cursor where they end, on
	// pickSide; -1 for none.
	pickSide diff.Side
	anchor   int
	cursor   int
	// letters says text is selected by letter, from byte anchorAt of the
	// anchor's line to cursorAt of the cursor's; byLetter that the drag
	// going on selects so.
	letters  bool
	byLetter bool
	anchorAt int
	cursorAt int

	// under is the name the mouse is on, when isUnder. asked is the one last
	// asked about, and lead what of it leads somewhere, when leads.
	under   Piece
	isUnder bool
	// hoverIn is the side whose pane the mouse is in, and markIn the one the
	// mark is in: they matter side by side.
	hoverIn diff.Side
	// hoverRow is the row of code the mouse is on, -1 for none.
	hoverRow int
	markIn   diff.Side
	asked    Name
	lead     Piece
	leads    bool
	// mark is the piece highlighted, when marked.
	mark   Piece
	marked bool

	notes []placed
	// noted are the lines not folded for the notes on them, openNotes the
	// notes the reader opened or closed, by key, and wrapped the columns
	// they are wrapped to.
	noted     []bool
	openNotes map[string]bool
	wrapped   int
	// noteOn is the note last shown or pressed, -1 for none, and highlight
	// the key of the one boxed though closed.
	noteOn    int
	highlight string

	margin        *Margin
	marginLetters int
	// marginRun is the run of the margin the mouse is on.
	marginRun string

	// styled are the faces of the styles, at styledSize.
	styled     map[look.Style]text.Face
	styledSize float64
	// shownBefore is the rows that fitted when last laid out.
	shownBefore int

	query   string
	matches []Match
	// match is the one gone to last, -1 for none.
	match int

	active    bool
	dragging  bool
	downBar   *widgets.Bar
	acrossBar *widgets.Bar
}

// New makes an empty view.
func New(kit widgets.Kit) *View {
	view := &View{kit: kit, widget: widget.NewWidget(), anchor: -1, cursor: -1, match: -1, focus: -1, noteOn: -1, hoverRow: -1,
		downBar: kit.Bar(true), acrossBar: kit.Bar(false)}
	widgets.Keep(kit, view, func(view *View, _ float64) { view.rescaled() })
	return view
}

// SetNotice shows no text of a file but why there is none, in its place, as
// for one that is too large.
func (view *View) SetNotice(name string, notice string) {
	view.name, view.source, view.changed, view.notice = name, "", false, notice
	view.spans = nil
	view.show(nil)
}

// SetText shows a source, from its top. name is the file's, which says how
// it is coloured; one too large, or of no language known, is plain.
func (view *View) SetText(name string, source string) {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	view.name, view.source, view.changed, view.notice = name, source, false, ""
	texts := strings.Split(strings.TrimSuffix(source, "\n"), "\n")
	lines := make([]diff.Line, len(texts))
	for index, text := range texts {
		lines[index] = diff.Line{Old: index + 1, New: index + 1, Text: text}
	}
	view.spans = nil
	if len(source) <= syntax.DefaultMaxBytes {
		view.spans = syntax.Highlight(source, syntax.Guess(name, source))
	}
	view.show(lines)
}

// show takes lines, whose spans are set, and shows them from the top.
func (view *View) show(lines []diff.Line) {
	view.lines = lines
	for _, side := range []diff.Side{diff.New, diff.Old} {
		view.sides[side], view.places[side] = nil, make([]int, len(lines))
		for index, line := range lines {
			view.places[side][index] = -1
			if line.On(side) {
				view.places[side][index] = len(view.sides[side])
				view.sides[side] = append(view.sides[side], index)
			}
		}
	}
	view.changes, view.words, view.focus = nil, nil, -1
	view.kept, view.minFold, view.opened = nil, 0, map[int]bool{}
	view.notes, view.noted, view.noteOn, view.highlight = nil, nil, -1, ""
	view.widest = 0
	for _, line := range lines {
		view.widest = max(view.widest, view.columns(line.Text))
	}
	view.layRows()
	view.top, view.goal, view.left, view.fresh = 0, 0, 0, true
	view.anchor, view.cursor, view.pickSide = -1, -1, diff.New
	view.dragging, view.letters = false, false
	view.hoverRow = -1
	view.isUnder, view.leads, view.asked, view.marked = false, false, Name{}, false
	view.SetMargin(nil)
	view.Find(view.query)
}

// Name is the file's name, as given.
func (view *View) Name() string { return view.name }

// Text is the source shown: of a change, the new one.
func (view *View) Text() string { return view.source }

// TextOn is the text on a side of a change.
func (view *View) TextOn(side diff.Side) string {
	if side == diff.New {
		return view.source
	}
	return (&diff.File{Lines: view.lines}).Text(side).Source
}

// Lines is how many lines there are.
func (view *View) Lines() int { return len(view.sides[diff.New]) }

// Picked are the lines picked, the last included; false for none, or for
// lines of the old side.
func (view *View) Picked() (first int, last int, ok bool) {
	side, first, last, ok := view.PickedOn()
	if !ok || side != diff.New {
		return 0, 0, false
	}
	return first, last, true
}

// PickedOn are the lines picked and the side they are on: the one of the
// line the picking began on, the new for a line on both.
func (view *View) PickedOn() (side diff.Side, first int, last int, ok bool) {
	if view.cursor < 0 {
		return diff.New, 0, 0, false
	}
	return view.pickSide, min(view.anchor, view.cursor), max(view.anchor, view.cursor), true
}

// PickedText is the text selected, or the lines picked, as written.
func (view *View) PickedText() string {
	if selection, ok := view.Selection(); ok {
		return view.textOf(selection)
	}
	side, first, last, ok := view.PickedOn()
	if !ok {
		return ""
	}
	texts := make([]string, 0, last-first+1)
	for _, index := range view.sides[side][first : last+1] {
		texts = append(texts, view.lines[index].Text)
	}
	return strings.Join(texts, "\n")
}

// Pick picks lines and scrolls to the first; out of range they are cut to
// the lines there are.
func (view *View) Pick(first int, last int) { view.PickOn(diff.New, first, last) }

// PickOn is Pick on a side of a change.
func (view *View) PickOn(side diff.Side, first int, last int) {
	if len(view.sides[side]) == 0 {
		return
	}
	view.pickSide = side
	view.anchor, view.cursor, view.letters = view.within(first), view.within(last), false
	view.RevealOn(side, view.anchor)
	view.picked()
}

// Unpick picks none.
func (view *View) Unpick() { view.anchor, view.cursor, view.letters = -1, -1, false }

// within is the line nearest to one asked for, on the side picked.
func (view *View) within(line int) int {
	return min(max(line, 0), max(len(view.sides[view.pickSide])-1, 0))
}

func (view *View) picked() {
	side, first, last, ok := view.PickedOn()
	switch {
	case !ok:
	case side == diff.New && view.OnPick != nil:
		view.OnPick(first, last)
	case side == diff.Old && view.OnPickOld != nil:
		view.OnPickOld(first, last)
	}
}

// Reveal scrolls to a line when it is out of sight, a third down, opening
// the fold it is in.
func (view *View) Reveal(line int) { view.RevealOn(diff.New, line) }

// RevealOn is Reveal on a side of a change.
func (view *View) RevealOn(side diff.Side, line int) {
	if line >= 0 && line < len(view.sides[side]) {
		view.reveal(view.sides[side][line])
	}
}

// Find marks every place a text is in, and says how many; Next goes to them.
// Its case counts when it has a capital. Empty marks none.
func (view *View) Find(query string) int {
	view.query, view.matches, view.match = query, nil, -1
	if query == "" {
		return 0
	}
	exact := strings.ToLower(query) != query
	for index := range view.lines {
		line := view.lines[index].Text
		side, number := view.sideOf(index)
		lower := line
		if !exact {
			lower = lowered(line)
		}
		for from := 0; ; {
			at := strings.Index(lower[from:], query)
			if at < 0 {
				break
			}
			start := from + at
			view.matches = append(view.matches, Match{Side: side, Line: number, Start: start, End: start + len(query)})
			from = start + len(query)
		}
	}
	return len(view.matches)
}

// lowered is a text in small letters, each keeping its length so that places
// stay right: one whose small letter is of another stays as it is.
func lowered(text string) string {
	if lower := strings.ToLower(text); len(lower) == len(text) {
		return lower
	}
	var out strings.Builder
	for _, letter := range text {
		if small := unicode.ToLower(letter); utf8.RuneLen(small) == utf8.RuneLen(letter) {
			letter = small
		}
		out.WriteRune(letter)
	}
	if out.Len() != len(text) { // bytes that are no letters
		return text
	}
	return out.String()
}

// Matches are the places found.
func (view *View) Matches() []Match { return view.matches }

// Next goes to the place found after the last one gone to, or before it
// with direction -1, round at the ends. It says which, from 1, or 0 when
// nothing was found.
func (view *View) Next(direction int) int {
	count := len(view.matches)
	if count == 0 {
		return 0
	}
	if view.match < 0 {
		// The first from what is on show, or the last before it.
		first := slices.IndexFunc(view.matches, func(each Match) bool { return float64(view.rowOf(view.place(each))) >= view.top })
		switch {
		case direction < 0 && first <= 0:
			view.match = count - 1
		case direction < 0:
			view.match = first - 1
		default:
			view.match = max(first, 0)
		}
	} else {
		view.match = (view.match + direction + count) % count
	}
	found := view.matches[view.match]
	at := view.place(found)
	view.reveal(at)
	view.revealAcross(at, found.Start, found.End)
	return view.match + 1
}

// columns is how wide a text is with its tabs.
func (view *View) columns(value string) int {
	width, count := view.tab(), 0
	for _, letter := range value {
		if letter == '\t' {
			count += width - count%width
		} else {
			count++
		}
	}
	return count
}

// column is where a byte of a line, told by its place, is shown.
func (view *View) column(index int, offset int) int {
	value := view.lines[index].Text
	return view.columns(value[:min(offset, len(value))])
}

// place is where a match's line is among the lines.
func (view *View) place(found Match) int { return view.sides[found.Side][found.Line] }

// sideOf is how a line is told from outside, given its place.
func (view *View) sideOf(index int) (diff.Side, int) {
	if number := view.places[diff.New][index]; number >= 0 {
		return diff.New, number
	}
	return diff.Old, view.places[diff.Old][index]
}

func (view *View) tab() int {
	if view.TabWidth > 0 {
		return view.TabWidth
	}
	return DefaultTabWidth
}

// GetWidget is the ebitenui widget.
func (view *View) GetWidget() *widget.Widget { return view.widget }

// Validate is for ebitenui; there is nothing to check.
func (view *View) Validate() {}

// SetLocation places the view.
func (view *View) SetLocation(rect stdimage.Rectangle) {
	first := view.fresh && view.widget.Rect.Empty() && !rect.Empty()
	view.widget.Rect = rect
	view.fit()
	if first && view.focus >= 0 && !view.marked {
		// Gone to before there was a height to place it in.
		view.top, view.goal = 0, 0
		view.GoToChange(view.focus)
	}
}

// PreferredSize is small: the place given says how much shows.
func (view *View) PreferredSize() (int, int) {
	return max(50, view.widget.MinWidth), max(50, view.widget.MinHeight)
}

func (view *View) face() text.Face { return *view.kit.MonoFace() }

func (view *View) lineHeight() float64 {
	metrics := view.face().Metrics()
	return math.Ceil((metrics.HAscent + metrics.HDescent) * 1.15)
}

func (view *View) letter() float64 { return text.Advance("x", view.face()) }

func (view *View) barSize() int {
	if view.bare {
		return 0
	}
	return int(widgets.BarSize * view.kit.Factor())
}

// digits is the room for a line number, in letters.
func (view *View) digits() int {
	if view.bare {
		most := 0
		for _, line := range view.lines {
			most = max(most, line.Old, line.New)
		}
		if most == 0 {
			return 0
		}
		return max(2, len(itoa(most)))
	}
	return max(3, len(itoa(max(len(view.sides[diff.New]), len(view.sides[diff.Old])))))
}

// gutter is the width of what is left of the code in a pane, besides the room
// of a decoration: the margin, the
// line numbers, and of a change both sides' and a sign.
func (view *View) gutter() float64 {
	if view.paired {
		return view.paneGutter() * view.letter()
	}
	if view.changed {
		return view.marginWidth() + float64(2*view.digits()+6)*view.letter()
	}
	return view.marginWidth() + float64(view.digits()+3)*view.letter()
}

// shownRows is how many whole rows fit, shownColumns how many columns.
func (view *View) shownRows() int {
	return max(1, int(float64(view.widget.Rect.Dy()-view.barSize())/view.lineHeight()))
}

func (view *View) shownColumns() float64 {
	width := float64(view.widget.Rect.Dx()-view.barSize()) - view.room()
	if view.paired {
		width = view.paneWidth()
	}
	return max(1, (width-view.gutter())/view.letter())
}

func (view *View) keepInRange() {
	view.fit()
	view.shownBefore = view.shownRows()
	most := float64(max(0, len(view.rows)-view.shownBefore))
	view.goal = min(max(view.goal, 0), most)
	view.top = min(max(view.top, 0), most)
	view.left = min(max(view.left, 0), max(0, float64(view.widest)+2-view.shownColumns()))
}

// scrollTo glides to a row, or is there at once.
func (view *View) scrollTo(top float64, atOnce bool) {
	view.goal = top
	if atOnce || view.fresh {
		view.top = top
	}
	view.keepInRange()
}

// glide takes a tick's step to where the view scrolls to.
func (view *View) glide() {
	view.fresh = false
	view.top += (view.goal - view.top) * 0.35
	if math.Abs(view.goal-view.top) < 0.01 {
		view.top = view.goal
	}
}

// downSpan and acrossSpan are what the bars show.
func (view *View) downSpan() widgets.Span {
	rect := view.widget.Rect
	return widgets.Span{
		Track: stdimage.Rect(rect.Max.X-view.barSize(), rect.Min.Y, rect.Max.X, rect.Max.Y-view.barSize()),
		Total: float64(len(view.rows)), Shown: float64(view.shownRows()), At: view.top,
	}
}

func (view *View) acrossSpan() widgets.Span {
	rect := view.widget.Rect
	return widgets.Span{
		Track: stdimage.Rect(rect.Min.X+int(view.room()+view.gutter()), rect.Max.Y-view.barSize(), rect.Max.X-view.barSize(), rect.Max.Y),
		Total: float64(view.widest) + 2, Shown: view.shownColumns(), At: view.left,
	}
}

// rowAt is the row at a height; it may be past the last.
func (view *View) rowAt(height int) int {
	return int(math.Floor(view.top + float64(height-view.widget.Rect.Min.Y)/view.lineHeight()))
}

// Where is where a line's row is on the screen, in the pane of its side; false
// when it is folded, or out of sight.
func (view *View) Where(side diff.Side, line int) (stdimage.Rectangle, bool) {
	if line < 0 || line >= len(view.sides[side]) {
		return stdimage.Rectangle{}, false
	}
	at := view.rowOf(view.sides[side][line])
	pane, height := view.paneOf(side), view.lineHeight()
	top := float64(view.widget.Rect.Min.Y) + (float64(at)-view.top)*height
	rect := stdimage.Rect(int(pane.from), int(top), int(view.end(pane)), int(top+height))
	return rect, !view.rows[at].fold && rect.Overlaps(view.widget.Rect)
}

// LineAt is the line at a point; false past the last, on a fold, on a line
// that is no more, or outside.
func (view *View) LineAt(point stdimage.Point) (int, bool) {
	index, _, ok := view.placeAt(point)
	if !ok || view.places[diff.New][index] < 0 {
		return 0, false
	}
	return view.places[diff.New][index], true
}

// LineOn is the line at a point and its side: for a line on both the new, but
// side by side the one it is shown on. False past the last, on a fold, on an
// empty half of a row, or outside.
func (view *View) LineOn(point stdimage.Point) (side diff.Side, line int, ok bool) {
	index, pane, ok := view.placeAt(point)
	if !ok {
		return diff.New, 0, false
	}
	side, line = view.told(index, pane)
	return side, line, true
}
