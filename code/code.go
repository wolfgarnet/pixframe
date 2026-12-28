// Package code shows source code to read: coloured, its lines numbered, lines
// picked, text found in it. It draws only the lines on show, so a long file
// costs what is seen of it. It changes nothing.
package code

import (
	stdimage "image"
	"image/color"
	"math"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/widgets"
)

// DefaultTabWidth is the columns between tab stops unless told otherwise.
const DefaultTabWidth = 4

// Match is a place where what is looked for was found: bytes of a line.
type Match struct {
	Line  int
	Start int
	End   int
}

// View shows a source. Make it with New, place it, and register it.
type View struct {
	// Colour is a kind of code's colour, asked when drawn; Colours of the
	// kit's theme when nil.
	Colour func(kind syntax.Kind, base syntax.Kind) color.Color
	// OnPick is told of the lines picked, 0-based, the last included.
	OnPick func(first int, last int)
	// OnMenu is told of a right press on a line, which is picked first
	// unless it is among those picked already.
	OnMenu func(line int, point stdimage.Point)
	// Keys says whether the keys are the view's now; when nil they are
	// after a press in it, until one elsewhere.
	Keys func() bool
	// TabWidth is the columns between tab stops; DefaultTabWidth for 0.
	TabWidth int

	kit    widgets.Kit
	widget *widget.Widget
	window *pixframe.Window

	name   string
	source string
	lines  []string
	spans  [][]syntax.Span
	// widest is the longest line's columns.
	widest int

	// top is the first line shown, and left how far it is scrolled across,
	// in columns.
	top  int
	left float64
	// anchor is where the lines picked began, and cursor where they end;
	// -1 for none.
	anchor int
	cursor int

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
	return &View{kit: kit, widget: widget.NewWidget(), anchor: -1, cursor: -1, match: -1,
		downBar: kit.Bar(true), acrossBar: kit.Bar(false)}
}

// SetText shows a source, from its top. name is the file's, which says how
// it is coloured; one too large, or of no language known, is plain.
func (view *View) SetText(name string, source string) {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	view.name, view.source = name, source
	view.lines = strings.Split(strings.TrimSuffix(source, "\n"), "\n")
	view.spans = nil
	if len(source) <= syntax.DefaultMaxBytes {
		view.spans = syntax.Highlight(source, syntax.Guess(name, source))
	}
	view.widest = 0
	for _, line := range view.lines {
		view.widest = max(view.widest, view.columns(line))
	}
	view.top, view.left = 0, 0
	view.anchor, view.cursor = -1, -1
	view.dragging = false
	view.Find(view.query)
}

// Name is the file's name, as given.
func (view *View) Name() string { return view.name }

// Text is the source shown.
func (view *View) Text() string { return view.source }

// Lines is how many lines there are.
func (view *View) Lines() int { return len(view.lines) }

// Picked are the lines picked, the last included; false for none.
func (view *View) Picked() (first int, last int, ok bool) {
	if view.cursor < 0 {
		return 0, 0, false
	}
	return min(view.anchor, view.cursor), max(view.anchor, view.cursor), true
}

// PickedText is the lines picked, as written.
func (view *View) PickedText() string {
	first, last, ok := view.Picked()
	if !ok {
		return ""
	}
	return strings.Join(view.lines[first:last+1], "\n")
}

// Pick picks lines and scrolls to the first; out of range they are cut to
// the lines there are.
func (view *View) Pick(first int, last int) {
	if len(view.lines) == 0 {
		return
	}
	view.anchor, view.cursor = view.within(first), view.within(last)
	view.Reveal(view.anchor)
	view.picked()
}

// Unpick picks none.
func (view *View) Unpick() { view.anchor, view.cursor = -1, -1 }

func (view *View) within(line int) int { return min(max(line, 0), max(len(view.lines)-1, 0)) }

func (view *View) picked() {
	if first, last, ok := view.Picked(); ok && view.OnPick != nil {
		view.OnPick(first, last)
	}
}

// Reveal scrolls to a line when it is out of sight, a third down.
func (view *View) Reveal(line int) {
	if shown := view.shownLines(); line < view.top || line >= view.top+shown {
		view.top = line - shown/3
	}
	view.keepInRange()
}

// Find marks every place a text is in, whatever its case, and says how many;
// Next goes to them. Empty marks none.
func (view *View) Find(query string) int {
	view.query, view.matches, view.match = query, nil, -1
	if query == "" {
		return 0
	}
	folded := strings.ToLower(query)
	for number, line := range view.lines {
		lower := strings.ToLower(line)
		if len(lower) != len(line) {
			// A letter's other case is of another length: places would
			// be off, so the case counts on this line.
			lower, folded = line, query
		} else {
			folded = strings.ToLower(query)
		}
		for from := 0; ; {
			at := strings.Index(lower[from:], folded)
			if at < 0 {
				break
			}
			start := from + at
			view.matches = append(view.matches, Match{Line: number, Start: start, End: start + len(folded)})
			from = start + len(folded)
		}
	}
	return len(view.matches)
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
		// The first from what is on show.
		view.match = 0
		for index, each := range view.matches {
			if each.Line >= view.top {
				view.match = index
				break
			}
		}
	} else {
		view.match = (view.match + direction + count) % count
	}
	found := view.matches[view.match]
	view.Reveal(found.Line)
	start, end := view.column(found.Line, found.Start), view.column(found.Line, found.End)
	if room := view.shownColumns(); float64(start) < view.left || float64(end) > view.left+room {
		view.left = float64(start) - room/3
		view.keepInRange()
	}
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

// column is where a byte of a line is shown.
func (view *View) column(line int, offset int) int {
	return view.columns(view.lines[line][:min(offset, len(view.lines[line]))])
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
func (view *View) SetLocation(rect stdimage.Rectangle) { view.widget.Rect = rect }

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

func (view *View) barSize() int { return int(widgets.BarSize * view.kit.Factor()) }

// gutter is the line numbers' width.
func (view *View) gutter() float64 {
	digits := max(3, len(itoa(len(view.lines))))
	return float64(digits+3) * view.letter()
}

// shownLines is how many whole lines fit, shownColumns how many columns.
func (view *View) shownLines() int {
	return max(1, int(float64(view.widget.Rect.Dy()-view.barSize())/view.lineHeight()))
}

func (view *View) shownColumns() float64 {
	return max(1, (float64(view.widget.Rect.Dx()-view.barSize())-view.gutter())/view.letter())
}

func (view *View) keepInRange() {
	view.top = min(max(view.top, 0), max(0, len(view.lines)-view.shownLines()))
	view.left = min(max(view.left, 0), max(0, float64(view.widest)+2-view.shownColumns()))
}

// downSpan and acrossSpan are what the bars show.
func (view *View) downSpan() widgets.Span {
	rect := view.widget.Rect
	return widgets.Span{
		Track: stdimage.Rect(rect.Max.X-view.barSize(), rect.Min.Y, rect.Max.X, rect.Max.Y-view.barSize()),
		Total: float64(len(view.lines)), Shown: float64(view.shownLines()), At: float64(view.top),
	}
}

func (view *View) acrossSpan() widgets.Span {
	rect := view.widget.Rect
	return widgets.Span{
		Track: stdimage.Rect(rect.Min.X+int(view.gutter()), rect.Max.Y-view.barSize(), rect.Max.X-view.barSize(), rect.Max.Y),
		Total: float64(view.widest) + 2, Shown: view.shownColumns(), At: view.left,
	}
}

// LineAt is the line at a point; false past the last, or outside.
func (view *View) LineAt(point stdimage.Point) (int, bool) {
	if !point.In(view.widget.Rect) {
		return 0, false
	}
	line := view.top + int(float64(point.Y-view.widget.Rect.Min.Y)/view.lineHeight())
	return line, line < len(view.lines)
}

// Render draws the lines on show.
func (view *View) Render(screen *ebiten.Image) {
	view.widget.Render(screen)
	rect := view.widget.Rect
	if rect.Empty() {
		return
	}
	view.keepInRange()
	theme := view.kit.Theme
	canvas := screen.SubImage(rect).(*ebiten.Image)
	canvas.Fill(theme.Background)
	height, letter, gutter := view.lineHeight(), view.letter(), view.gutter()
	left := float64(rect.Min.X) + gutter
	inside := canvas.SubImage(stdimage.Rect(int(left), rect.Min.Y, rect.Max.X, rect.Max.Y)).(*ebiten.Image)
	first, last, picked := view.Picked()
	next := 0
	for next < len(view.matches) && view.matches[next].Line < view.top {
		next++
	}
	for line := view.top; line < len(view.lines); line++ {
		y := float64(rect.Min.Y) + float64(line-view.top)*height
		if y >= float64(rect.Max.Y) {
			break
		}
		ink := theme.Dim
		if picked && line >= first && line <= last {
			fill(canvas, float64(rect.Min.X), y, float64(rect.Dx()), height, theme.Selection)
			ink = theme.Text
		}
		for ; next < len(view.matches) && view.matches[next].Line == line; next++ {
			from, to := view.column(line, view.matches[next].Start), view.column(line, view.matches[next].End)
			fill(inside, left+(float64(from)-view.left)*letter, y, float64(to-from)*letter, height, theme.Match)
			if next == view.match {
				fill(inside, left+(float64(from)-view.left)*letter, y+height-2, float64(to-from)*letter, 2, theme.Accent)
			}
		}
		number := itoa(line + 1)
		view.draw(canvas, number, left-(float64(len(number))+1.5)*letter, y, ink)
		view.drawLine(inside, line, left-view.left*letter, y)
	}
	view.downBar.Draw(screen, view.downSpan())
	view.acrossBar.Draw(screen, view.acrossSpan())
}

// drawLine draws a line, each span in its kind's colour.
func (view *View) drawLine(target *ebiten.Image, line int, x float64, y float64) {
	value, letter := view.lines[line], view.letter()
	column, done := 0, 0
	piece := func(end int, colour color.Color) {
		if end <= done {
			return
		}
		shown, width := expand(value[done:end], column, view.tab())
		view.draw(target, shown, x+float64(column)*letter, y, colour)
		column, done = column+width, end
	}
	if line < len(view.spans) {
		for _, span := range view.spans[line] {
			if span.End > len(value) {
				break
			}
			piece(span.Start, view.colour(syntax.Plain, syntax.Plain))
			piece(span.End, view.colour(span.Kind, span.Base))
		}
	}
	piece(len(value), view.colour(syntax.Plain, syntax.Plain))
}

// expand is a text with its tabs as spaces, begun at a column, and its
// width. What can't be drawn is a dot.
func expand(value string, column int, tabWidth int) (string, int) {
	var out strings.Builder
	width := 0
	for _, letter := range value {
		switch {
		case letter == '\t':
			count := tabWidth - (column+width)%tabWidth
			out.WriteString(strings.Repeat(" ", count))
			width += count
		case letter < ' ':
			out.WriteByte('.')
			width++
		default:
			out.WriteRune(letter)
			width++
		}
	}
	return out.String(), width
}

func (view *View) colour(kind syntax.Kind, base syntax.Kind) color.Color {
	if view.Colour != nil {
		if colour := view.Colour(kind, base); colour != nil {
			return colour
		}
	}
	return Colours(view.kit.Theme)(kind, base)
}

func (view *View) draw(target *ebiten.Image, value string, x float64, y float64, colour color.Color) {
	if strings.TrimSpace(value) == "" {
		return
	}
	metrics := view.face().Metrics()
	options := &text.DrawOptions{}
	options.GeoM.Translate(x, y+math.Floor((view.lineHeight()-metrics.HAscent-metrics.HDescent)/2))
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(target, value, view.face(), options)
}
