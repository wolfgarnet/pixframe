package code

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/syntax"
)

// drawing is what one drawing of the view uses for each of its rows, in a
// pane.
type drawing struct {
	pane
	canvas *ebiten.Image
	// inside is where the code is, right of the gutter.
	inside  *ebiten.Image
	palette Palette
	height  float64
	letter  float64
	// matches are the places found, by their line's place.
	matches map[int][]int
}

// Render draws the rows on show.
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
	height, letter := view.lineHeight(), view.letter()
	if len(view.rows) == 0 {
		view.draw(canvas, view.notice, float64(rect.Min.X)+2*letter, float64(rect.Min.Y)+height, theme.Dim)
		return
	}
	first := int(view.top)
	last := min(first+view.shownRows()+3, len(view.rows)-1)
	matches := map[int][]int{}
	for index, each := range view.matches {
		place := view.place(each)
		if row := view.rowOf(place); row >= first && row <= last {
			matches[place] = append(matches[place], index)
		}
	}
	palette := view.palette()
	var drawings []*drawing
	for _, pane := range view.panes() {
		inside := canvas.SubImage(stdimage.Rect(int(pane.left), rect.Min.Y, max(int(pane.to), int(pane.left)), rect.Max.Y)).(*ebiten.Image)
		drawings = append(drawings, &drawing{pane: pane, canvas: canvas, inside: inside, palette: palette, height: height, letter: letter, matches: matches})
	}
	run, focusWidth := "", math.Max(2, math.Round(4*view.kit.Factor()))
	for at := first; at <= last; at++ {
		y := math.Round(float64(rect.Min.Y) + (float64(at)-view.top)*height)
		if y >= float64(rect.Max.Y) {
			break
		}
		row := view.rows[at]
		if row.fold {
			view.drawFold(drawings[0], row, y)
			run = ""
			continue
		}
		inFocus := view.focus >= 0 && view.changeAt(row.line()) == view.focus
		if row.noted {
			view.drawNote(drawings[0], row, y)
			if inFocus && view.notes[row.note].at >= 0 {
				fill(canvas, float64(rect.Min.X), y, focusWidth, height, theme.Accent)
			}
			continue
		}
		for _, drawing := range drawings {
			if index := view.lineIn(row, drawing.pane); index >= 0 {
				view.drawRow(drawing, index, at, y)
			} else {
				fill(canvas, drawing.from, y, drawing.to-drawing.from, height, palette.Fold)
			}
		}
		if inFocus {
			fill(canvas, float64(rect.Min.X), y, focusWidth, height, theme.Accent)
		}
		if view.Decoration != nil && view.Decoration.Beside != nil {
			beside := stdimage.Rect(rect.Min.X, int(y), rect.Min.X+int(view.room()), int(y+height))
			view.Decoration.Beside(canvas, view.drawn(row.line(), at, beside))
		}
		run = view.drawMargin(drawings[0], row.line(), y, run)
	}
	if len(view.lines) == 0 { // under the notes
		view.draw(canvas, view.notice, float64(rect.Min.X)+2*letter, float64(rect.Min.Y)+float64(len(view.rows))*height, theme.Dim)
	}
	if view.paired {
		middle := drawings[1].from
		fill(canvas, middle, float64(rect.Min.Y), math.Max(1, math.Round(view.kit.Factor())), float64(rect.Dy()), mix(theme.Background, theme.Text, 0.25))
	}
	view.drawBoxes(canvas, palette)
	if view.bare {
		return
	}
	view.downBar.Draw(screen, view.downSpan())
	view.drawTicks(canvas, palette)
	view.acrossBar.Draw(screen, view.acrossSpan())
}

// drawTicks draws a tick beside the scrollbar for each change, where it is in
// the file.
func (view *View) drawTicks(canvas *ebiten.Image, palette Palette) {
	track, count := view.downSpan().Track, float64(len(view.rows))
	inset := math.Round(3 * view.kit.Factor())
	for index, change := range view.changes {
		var colour color.Color
		if view.Decoration != nil && view.Decoration.Tick != nil {
			colour = view.Decoration.Tick(index)
		}
		if colour == nil {
			colour = palette.tick(change)
		}
		first, last := view.rowOf(change.First), view.rowOf(change.Last)
		y := float64(track.Min.Y) + float64(first)/count*float64(track.Dy())
		height := max(2*view.kit.Factor(), float64(last-first+1)/count*float64(track.Dy()))
		fill(canvas, float64(track.Min.X)+inset, y, float64(track.Dx())-2*inset, height, colour)
	}
}

func (palette Palette) tick(change diff.Change) color.Color {
	switch {
	case change.Removed == 0:
		return palette.AddedSign
	case change.Added == 0:
		return palette.RemovedSign
	}
	return palette.Changed
}

func (view *View) drawFold(drawing *drawing, row row, y float64) {
	rect := view.widget.Rect
	fill(drawing.canvas, float64(rect.Min.X), y, float64(rect.Dx()), drawing.height, drawing.palette.Fold)
	label := fmt.Sprintf("···  %d unchanged lines  ···", row.last-row.old+1)
	view.draw(drawing.canvas, label, drawing.left, y, view.kit.Theme.Dim)
}

// drawRow draws a line, given its place, in a pane at a row.
func (view *View) drawRow(drawing *drawing, index int, at int, y float64) {
	theme, line := view.kit.Theme, view.lines[index]
	x, width := drawing.from, drawing.to-drawing.from
	// in says whether something of a side's pane is in this one.
	in := func(side diff.Side) bool { return !view.paired || side == drawing.side }
	ground, fadedGround, word, mark, sign := color.Color(nil), color.Color(nil), color.Color(nil), color.Color(nil), ""
	switch line.Kind {
	case diff.Added:
		ground, fadedGround, word, mark, sign = drawing.palette.Added, drawing.palette.AddedFaded, drawing.palette.AddedWord, drawing.palette.AddedSign, "+"
	case diff.Removed:
		ground, fadedGround, word, mark, sign = drawing.palette.Removed, drawing.palette.RemovedFaded, drawing.palette.RemovedWord, drawing.palette.RemovedSign, "-"
	}
	decoration, faded := view.Decoration, false
	drawn := Drawn{}
	if decoration != nil {
		drawn = view.drawn(index, at, stdimage.Rect(int(x), int(y), int(x+width), int(y+drawing.height)))
		faded = decoration.Fades != nil && decoration.Fades(drawn)
	}
	if ground != nil {
		if faded && fadedGround != nil {
			ground = fadedGround
		} else if faded {
			ground = mix(theme.Background, ground, 0.5)
		}
		fill(drawing.canvas, x, y, width, drawing.height, ground)
	}
	if decoration != nil && decoration.Behind != nil {
		decoration.Behind(drawing.canvas, drawn)
	}
	marked := func(start int, end int, height float64, colour color.Color) {
		from, to := view.column(index, start), view.column(index, end)
		fill(drawing.inside, drawing.left+(float64(from)-view.left)*drawing.letter, y+drawing.height-height, float64(to-from)*drawing.letter, height, colour)
	}
	if at == view.hoverRow && drawing.palette.Row != nil {
		fill(drawing.canvas, x, y, width, drawing.height, drawing.palette.Row)
	}
	ink := drawing.palette.Number
	picked := view.pickedAt(index) && in(view.pickSide)
	if picked {
		ink = theme.Text
		switch {
		case view.letters:
		case view.Selecting == ByText && view.anchor == view.cursor:
			fill(drawing.canvas, x, y, width, drawing.height, drawing.palette.Line)
		default:
			fill(drawing.canvas, x, y, width, drawing.height, theme.Selection)
		}
	}
	if index < len(view.words) && !faded {
		for _, each := range view.words[index] {
			marked(each.Start, each.End, drawing.height, word)
		}
	}
	if selection, ok := view.Selection(); ok && picked {
		number := view.places[selection.Side][index]
		start, end := 0, len(line.Text)
		if number == selection.First {
			start = selection.Start
		}
		if number == selection.Last {
			end = selection.End
		} else { // the line's end is selected too
			past := float64(view.columns(line.Text)) - view.left
			fill(drawing.inside, drawing.left+past*drawing.letter, y, drawing.letter, drawing.height, theme.Selection)
		}
		marked(start, end, drawing.height, theme.Selection)
	}
	side, told := view.sideOf(index)
	on := func(piece Piece, some bool) bool { return some && piece.Side == side && piece.Line == told }
	if on(view.mark, view.marked && in(view.markIn)) {
		if view.mark.Start == view.mark.End {
			fill(drawing.inside, drawing.left, y, width, drawing.height, half(drawing.palette.Mark))
		} else {
			marked(view.mark.Start, view.mark.End, drawing.height, drawing.palette.Mark)
		}
	}
	if on(view.under, view.isUnder && in(view.hoverIn)) {
		marked(view.under.Start, view.under.End, drawing.height, drawing.palette.Name)
	}
	if on(view.lead, view.leads && in(view.hoverIn)) {
		if drawing.palette.Lead != nil {
			marked(view.lead.Start, view.lead.End, drawing.height, drawing.palette.Lead)
		}
		marked(view.lead.Start, view.lead.End, math.Max(1, math.Round(view.kit.Factor())), theme.Accent)
	}
	for _, which := range drawing.matches[index] {
		found := view.matches[which]
		switch {
		case which != view.match:
			marked(found.Start, found.End, drawing.height, theme.Match)
		case drawing.palette.Found != nil:
			marked(found.Start, found.End, drawing.height, drawing.palette.Found)
		default:
			marked(found.Start, found.End, drawing.height, theme.Match)
			marked(found.Start, found.End, 2, theme.Accent)
		}
	}
	number := func(value int, end float64) {
		if value > 0 {
			written := itoa(value)
			view.draw(drawing.canvas, written, drawing.numbers+(end-float64(len(written)))*drawing.letter, y, ink)
		}
	}
	digits := float64(view.digits())
	switch {
	case view.paired:
		number(line.Number(drawing.side), digits+1.5)
	case view.changed:
		number(line.Old, digits+1.5)
		number(line.New, 2*digits+2.5)
	default:
		number(line.New, digits+1.5)
	}
	if sign != "" {
		view.draw(drawing.canvas, sign, drawing.left-1.75*drawing.letter, y, mark)
	}
	view.drawBars(drawing, index, y)
	view.drawLine(drawing, index, drawing.left-view.left*drawing.letter, y, faded)
}

// pickedAt says whether a line, given its place, is picked.
func (view *View) pickedAt(index int) bool {
	side, first, last, ok := view.PickedOn()
	line := view.places[side][index]
	return ok && line >= first && line <= last
}

// drawLine draws the text of a line, given its place, each span in its kind's
// colour, or that faded.
func (view *View) drawLine(drawing *drawing, line int, x float64, y float64, faded bool) {
	value, letter := view.lines[line].Text, view.letter()
	column, done := 0, 0
	var words []diff.Range
	if line < len(view.words) && !faded && seen(drawing.palette.WordText) {
		words = view.words[line]
	}
	piece := func(end int, kind syntax.Kind, base syntax.Kind) {
		for done < end {
			cut, inWord := cutAtWord(words, done, end)
			ink := view.colour(kind, base)
			switch {
			case inWord:
				ink = drawing.palette.WordText
			case faded:
				ink = view.faded(drawing.palette, ink)
			}
			shown, width := expand(value[done:cut], column, view.tab())
			view.drawIn(drawing.inside, view.styledFace(view.style(kind, base)), shown, x+float64(column)*letter, y, ink)
			column, done = column+width, cut
		}
	}
	if line < len(view.spans) {
		for _, span := range view.spans[line] {
			if span.End > len(value) {
				break
			}
			piece(span.Start, syntax.Plain, syntax.Plain)
			piece(span.End, span.Kind, span.Base)
		}
	}
	piece(len(value), syntax.Plain, syntax.Plain)
}

// cutAtWord is how far from a byte a piece of a line, up to end, is all within
// one of the words changed or outside them, and which.
func cutAtWord(words []diff.Range, from int, end int) (cut int, inWord bool) {
	for _, word := range words {
		switch {
		case word.End <= from:
		case word.Start <= from:
			return min(end, word.End), true
		default:
			return min(end, word.Start), false
		}
	}
	return end, false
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
	view.drawIn(target, view.face(), value, x, y, colour)
}

func (view *View) drawIn(target *ebiten.Image, face text.Face, value string, x float64, y float64, colour color.Color) {
	if strings.TrimSpace(value) == "" {
		return
	}
	metrics := view.face().Metrics()
	options := &text.DrawOptions{}
	options.GeoM.Translate(x, y+math.Floor((view.lineHeight()-metrics.HAscent-metrics.HDescent)/2))
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(target, value, face, options)
}
