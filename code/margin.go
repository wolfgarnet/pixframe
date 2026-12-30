package code

import (
	stdimage "image"
	"unicode/utf8"

	"github.com/wolfgarnet/pixframe/diff"
)

// Margin is text beside the lines, left of their numbers, as who last
// changed them.
type Margin struct {
	// Lines are by the new text's lines, from 0; there may be fewer.
	Lines []MarginLine `json:"lines,omitempty"`
	// Width is the margin's width in letters, longer text being cut; the
	// longest text's when 0.
	Width int `json:"width,omitempty"`
}

// MarginLine is a line's text in the margin.
type MarginLine struct {
	// Text shows on the first line of a run.
	Text string `json:"text,omitempty"`
	// Key tells runs apart: lines after each other with the same key are one
	// run. A line without a key has nothing beside it.
	Key string `json:"key,omitempty"`
	// Dim shows the text dimmed, as for what is old.
	Dim bool `json:"dim,omitempty"`
}

// SetMargin shows a margin beside the text shown, until another is; nil
// hides it. Side by side it doesn't show.
func (view *View) SetMargin(margin *Margin) {
	view.margin, view.marginLetters = margin, 0
	if margin == nil {
		return
	}
	view.marginLetters = margin.Width
	if margin.Width == 0 {
		for _, line := range margin.Lines {
			view.marginLetters = max(view.marginLetters, utf8.RuneCountInString(line.Text))
		}
	}
}

// marginShown says whether the margin shows: not side by side, where there is
// no room to spare.
func (view *View) marginShown() bool { return view.margin != nil && !view.paired }

// marginWidth is the room the margin takes.
func (view *View) marginWidth() float64 {
	if !view.marginShown() {
		return 0
	}
	return float64(view.marginLetters+2) * view.letter()
}

// marginOf is what is beside a line, given its place.
func (view *View) marginOf(index int) (int, MarginLine, bool) {
	number := view.places[diff.New][index]
	if !view.marginShown() || number < 0 || number >= len(view.margin.Lines) || view.margin.Lines[number].Key == "" {
		return 0, MarginLine{}, false
	}
	return number, view.margin.Lines[number], true
}

// marginAt is the line whose margin is at a point.
func (view *View) marginAt(point stdimage.Point) (int, MarginLine, bool) {
	rect := view.widget.Rect
	if !view.marginShown() || point.Y >= rect.Max.Y-view.barSize() || float64(point.X-rect.Min.X) < view.room() ||
		float64(point.X-rect.Min.X) >= view.room()+view.marginWidth() {
		return 0, MarginLine{}, false
	}
	side, line, ok := view.LineOn(point)
	if !ok || side != diff.New {
		return 0, MarginLine{}, false
	}
	return view.marginOf(view.sides[side][line])
}

// drawMargin draws what is beside a row's line, given its place: a run's
// text on its first row on show. It gives the run the row is in.
func (view *View) drawMargin(drawing *drawing, index int, y float64, run string) string {
	_, line, ok := view.marginOf(index)
	if !ok {
		if !view.lines[index].On(diff.New) {
			return run // a line that is no more doesn't end one
		}
		return ""
	}
	if line.Key == run {
		return run
	}
	written := []rune(line.Text)
	written = written[:min(len(written), view.marginLetters)]
	ink := view.kit.Theme.Text
	switch {
	case line.Key == view.marginRun && view.OnMarginClick != nil:
		ink = view.kit.Theme.Accent // what a press opens
	case line.Dim:
		ink = view.kit.Theme.Dim
	}
	view.draw(drawing.canvas, string(written), float64(view.widget.Rect.Min.X)+view.room()+drawing.letter, y, ink)
	return line.Key
}
