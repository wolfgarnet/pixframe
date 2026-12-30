package code

import (
	stdimage "image"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Excerpt is a few lines of a text, or of a change to one, with the numbers
// and colours they have in the whole of it. What they are all indented by is
// left out. It is plain data, dear to make and cheap to show: keep it for as
// long as the text is the same.
type Excerpt struct {
	name    string
	lines   []diff.Line
	spans   [][]syntax.Span
	changed bool
}

// ExcerptOf is lines of a text, from 0, the last included. They are cut to
// those there are. name is the file's, which says how it is coloured.
func ExcerptOf(name string, source string, first int, last int) Excerpt {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	texts := strings.Split(strings.TrimSuffix(source, "\n"), "\n")
	first, last = max(first, 0), min(last, len(texts)-1)
	made := Excerpt{name: name}
	if first > last {
		return made
	}
	for index := first; index <= last; index++ {
		made.lines = append(made.lines, diff.Line{Old: index + 1, New: index + 1, Text: texts[index]})
	}
	if len(source) <= syntax.DefaultMaxBytes {
		made.spans = spansIn(syntax.Highlight(source, syntax.Guess(name, source)), first, last)
	}
	return made.outdented()
}

// ExcerptOfChange is the lines of a file from its first change to its last,
// with some unchanged ones around them. One that changes nothing has none.
func ExcerptOfChange(file *diff.File, around int) Excerpt {
	made := Excerpt{name: file.Path(), changed: true}
	changes := diff.Changes(file.Lines)
	if len(changes) == 0 {
		return made
	}
	first := max(changes[0].First-around, 0)
	last := min(changes[len(changes)-1].Last+around, len(file.Lines)-1)
	made.lines = slices.Clone(file.Lines[first : last+1])
	language := func(source string) syntax.Language { return syntax.Guess(file.Path(), source) }
	made.spans = spansIn(spansOf(file, file.Text(diff.Old), file.Text(diff.New), language, syntax.DefaultMaxBytes), first, last)
	return made.outdented()
}

// spansIn is the spans of some lines, as far as there are any.
func spansIn(spans [][]syntax.Span, first int, last int) [][]syntax.Span {
	if first >= len(spans) {
		return nil
	}
	return slices.Clone(spans[first:min(last+1, len(spans))])
}

// outdented takes away the blanks that every line with something on it
// begins with.
func (excerpt Excerpt) outdented() Excerpt {
	shared, some := "", false
	for _, line := range excerpt.lines {
		if strings.TrimSpace(line.Text) == "" {
			continue
		}
		blanks := line.Text[:len(line.Text)-len(strings.TrimLeft(line.Text, " \t"))]
		if !some {
			shared, some = blanks, true
		}
		for !strings.HasPrefix(blanks, shared) {
			shared = shared[:len(shared)-1]
		}
	}
	for index := range excerpt.lines {
		text := excerpt.lines[index].Text
		cut := min(len(shared), len(text)) // one of blanks alone can be shorter
		excerpt.lines[index].Text = text[cut:]
		if index >= len(excerpt.spans) {
			continue
		}
		var moved []syntax.Span
		for _, span := range excerpt.spans[index] {
			if span.End > cut {
				span.Start, span.End = max(span.Start-cut, 0), span.End-cut
				moved = append(moved, span)
			}
		}
		excerpt.spans[index] = moved
	}
	return excerpt
}

// Lines is how many there are.
func (excerpt Excerpt) Lines() int { return len(excerpt.lines) }

// Cut is the first of its lines.
func (excerpt Excerpt) Cut(most int) Excerpt {
	excerpt.lines = excerpt.lines[:min(max(most, 0), len(excerpt.lines))]
	excerpt.spans = excerpt.spans[:min(len(excerpt.lines), len(excerpt.spans))]
	return excerpt
}

// Unnumbered is the excerpt without line numbers, as for code that is in no
// file.
func (excerpt Excerpt) Unnumbered() Excerpt {
	excerpt.lines = slices.Clone(excerpt.lines)
	for index := range excerpt.lines {
		excerpt.lines[index].Old, excerpt.lines[index].New = 0, 0
	}
	return excerpt
}

// Text is its lines as shown; of a change those there would be after it.
func (excerpt Excerpt) Text() string {
	var texts []string
	for _, line := range excerpt.lines {
		if line.On(diff.New) {
			texts = append(texts, line.Text)
		}
	}
	return strings.Join(texts, "\n")
}

// Snippet shows an excerpt in a page of other things: as high as its lines,
// and still. Nothing in it is picked or scrolled, so the wheel and the mouse
// stay the page's. A line too long for it ends in "…".
type Snippet struct {
	view    *View
	widget  *widget.Widget
	excerpt Excerpt
}

// NewSnippet makes a snippet of an excerpt.
func NewSnippet(kit widgets.Kit, excerpt Excerpt) *Snippet {
	view := New(kit)
	view.bare, view.name = true, excerpt.name
	view.spans = excerpt.spans
	view.show(excerpt.lines)
	if excerpt.changed {
		view.changed = true
		view.changes = diff.Changes(excerpt.lines)
		view.words = diff.Words(excerpt.lines, view.changes)
	}
	return &Snippet{view: view, widget: widget.NewWidget(), excerpt: excerpt}
}

// Excerpt is what it shows.
func (snippet *Snippet) Excerpt() Excerpt { return snippet.excerpt }

// GetWidget is the ebitenui widget.
func (snippet *Snippet) GetWidget() *widget.Widget { return snippet.widget }

// Validate is for ebitenui; there is nothing to check.
func (snippet *Snippet) Validate() {}

// PreferredSize is as high as the lines are, and asks for little width.
func (snippet *Snippet) PreferredSize() (int, int) {
	height := len(snippet.excerpt.lines) * int(snippet.view.lineHeight())
	return max(50, snippet.widget.MinWidth), max(height, snippet.widget.MinHeight)
}

// SetLocation places the snippet.
func (snippet *Snippet) SetLocation(rect stdimage.Rectangle) {
	snippet.widget.Rect = rect
	snippet.view.SetLocation(rect)
}

// Update is for ebitenui.
func (snippet *Snippet) Update(update *widget.UpdateObject) { snippet.widget.Update(update) }

// Render draws the lines, unless they are scrolled out of sight.
func (snippet *Snippet) Render(screen *ebiten.Image) {
	snippet.widget.Render(screen)
	rect, view := snippet.widget.Rect, snippet.view
	if !rect.Overlaps(screen.Bounds()) {
		return
	}
	view.Render(screen)
	shown, letter, height := int(view.shownColumns()), view.letter(), view.lineHeight()
	palette := view.palette()
	canvas := screen.SubImage(rect).(*ebiten.Image)
	for index, line := range snippet.excerpt.lines {
		if view.columns(line.Text) <= shown {
			continue
		}
		x, y := float64(rect.Max.X)-2*letter, float64(rect.Min.Y)+float64(index)*height
		fill(canvas, x, y, 2*letter, height, view.kit.Theme.Background)
		switch line.Kind {
		case diff.Added:
			fill(canvas, x, y, 2*letter, height, palette.Added)
		case diff.Removed:
			fill(canvas, x, y, 2*letter, height, palette.Removed)
		}
		view.draw(canvas, "…", x+letter/2, y, view.kit.Theme.Dim)
	}
}
