package document

import (
	"fmt"
	stdimage "image"
	"strings"
	"testing"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/widgets"
)

func testKit(t *testing.T) widgets.Kit {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	return widgets.Kit{Theme: &theme, Scale: 1, Text: &face, Mono: &face}
}

// placed is a document in a window's room, laid out as it would be.
func placed(t *testing.T, document *Document) *ebitenui.UI {
	t.Helper()
	root := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
	)))
	root.AddChild(document)
	ui := &ebitenui.UI{Container: root}
	root.SetLocation(stdimage.Rect(0, 0, 700, 500))
	settle(ui)
	return ui
}

// settle draws the window and updates it, a few times: ebitenui lays out
// as it draws, the document sizes its blocks to the room it was given,
// then they are laid out again.
func settle(ui *ebitenui.UI) {
	screen := ebiten.NewImage(700, 500)
	for range 3 {
		ui.Draw(screen)
		ui.Update()
	}
	ui.Draw(screen)
}

const sample = `# Flow

How a change goes, and the [guide](docs/guide.md).

` + "```mermaid" + `
flowchart LR
    write[Write] --> review{Reviewed?}
    review -- yes --> merge([Merge])
    review -- no --> write
` + "```" + `

Then some code:

` + "```go" + `
func main() {}
` + "```" + `

` + "```mermaid" + `
sequenceDiagram
    A->>B: hi
    B-->>A: hello
` + "```" + `

` + "```mermaid" + `
pie title Fruit
    "Apples" : 3
    "Pears" : 2
` + "```" + `

` + "```mermaid" + `
xychart-beta
    x-axis [jan, feb, mar]
    bar [1, 2, 3]
    line [2, 2, 2]
` + "```" + `

` + "```mermaid" + `
gantt
    title Plan
` + "```" + `

` + "```mermaid" + `
pie
    "Apples" : many
` + "```" + `

` + "```mermaid" + `
sequenceDiagram
    A=>B: wrong
` + "```"

func TestBlocksInOrder(t *testing.T) {
	document := New(testKit(t))
	var opened []string
	document.OnLink = func(target string) { opened = append(opened, target) }
	document.SetText(sample)
	ui := placed(t, document)

	require.Len(t, document.shown, 10)
	shown := document.Shown()
	assert.Contains(t, shown, "Flow")
	assert.Contains(t, shown, "[diagram: 3 nodes]")
	assert.Contains(t, shown, "main", "code shows as code")
	assert.Contains(t, shown, "[sequence: 2 participants, 2 messages]")
	assert.Contains(t, shown, "[chart: pie, 2 slices]")
	assert.Contains(t, shown, "[chart: bars, 2 series, 3 categories]")
	assert.Contains(t, shown, "The diagram can't be drawn: line 1: a gantt: not a flowchart, sequence diagram, pie or xychart", "another kind, with the reason")
	assert.Contains(t, shown, "title Plan", "and its code under it")
	assert.Contains(t, shown, `The diagram can't be drawn: line 2: "many" is not a number`, "a chart's mistake, with its line")
	assert.Contains(t, shown, "The diagram can't be drawn: line 2: a message", "a sequence diagram's mistake, with its line")
	assert.Contains(t, shown, "A=>B: wrong")

	// In order, down the column, each below the one before.
	previous := -1
	for _, block := range document.shown {
		widget := block.box
		top := 0
		if widget != nil {
			top = widget.GetWidget().Rect.Min.Y
		} else {
			top = block.text.GetWidget().Rect.Min.Y
		}
		assert.Greater(t, top, previous)
		previous = top
	}
	diagram := document.Diagrams()[0]
	height := diagram.GetWidget().Rect.Dy()
	assert.GreaterOrEqual(t, height, leastDiagram)
	assert.LessOrEqual(t, float64(height), DefaultDiagramShare*500+1)
	assert.True(t, diagram.Embedded)
	require.Len(t, document.Sequences(), 1)
	talk := document.Sequences()[0]
	assert.True(t, talk.Embedded)
	talkHeight := talk.GetWidget().Rect.Dy()
	assert.GreaterOrEqual(t, talkHeight, leastDiagram)
	assert.LessOrEqual(t, float64(talkHeight), DefaultDiagramShare*500+1)
	assert.Greater(t, talk.GetWidget().Rect.Min.Y, diagram.GetWidget().Rect.Max.Y, "below the flowchart and the code")
	charts := document.Charts()
	require.Len(t, charts, 2)
	for _, drawn := range charts {
		chartHeight := drawn.GetWidget().Rect.Dy()
		assert.GreaterOrEqual(t, chartHeight, leastDiagram)
		assert.LessOrEqual(t, chartHeight, mostChart)
		assert.Greater(t, drawn.GetWidget().Rect.Dx(), 600, "across the column")
		assert.True(t, drawn.IgnoreKeys)
		assert.False(t, drawn.Zoom, "the wheel the page's")
	}
	assert.Greater(t, charts[0].GetWidget().Rect.Min.Y, talk.GetWidget().Rect.Max.Y)
	assert.True(t, charts[1].Chart().Series[1].Line, "the line over the bars")
	middle := func(rect stdimage.Rectangle) stdimage.Point { return rect.Min.Add(rect.Size().Div(2)) }
	assert.True(t, document.DiagramAt(middle(diagram.GetWidget().Rect)), "over a flowchart")
	assert.True(t, document.DiagramAt(middle(talk.GetWidget().Rect)), "over a sequence diagram")
	assert.False(t, document.DiagramAt(middle(charts[0].GetWidget().Rect)), "a chart doesn't zoom")
	assert.False(t, document.DiagramAt(middle(document.shown[0].text.GetWidget().Rect)), "nor text")

	assert.Equal(t, []string{"docs/guide.md"}, document.Links())
	document.Click(0)
	assert.Equal(t, []string{"docs/guide.md"}, opened)

	ui.Draw(ebiten.NewImage(700, 500))

	// A long line wraps inside the column.
	words := ""
	for range 80 {
		words += "word "
	}
	document.SetText(words)
	settle(ui)
	text := document.shown[0].text.GetWidget().Rect
	assert.LessOrEqual(t, text.Max.X, 700)
	assert.Greater(t, text.Dy(), 40, "on several lines")
}

// A sequence diagram arriving shows as code until its fence closes, then
// is drawn, and kept while its text stays as it was.
func TestSequenceArriving(t *testing.T) {
	document := New(testKit(t))
	written := "Here:\n\n```mermaid\nsequenceDiagram\n    A->>B: hi"
	document.SetText(written)
	assert.Empty(t, document.Sequences())
	assert.Contains(t, document.Shown(), "A->>B: hi", "code while it arrives")
	document.SetText(written + "\n```")
	require.Len(t, document.Sequences(), 1)
	view := document.Sequences()[0]
	document.SetText(written + "\n```\n\nAnd after.")
	assert.Same(t, view, document.Sequences()[0], "kept as more text arrives")
}

// A chart arriving shows as code until its fence closes, then is drawn,
// and kept, its marks grown in once, as more text arrives.
func TestChartArriving(t *testing.T) {
	document := New(testKit(t))
	written := "Spent:\n\n```mermaid\npie\n    \"Rent\" : 900\n    \"Food\" : 400"
	document.SetText(written)
	assert.Empty(t, document.Charts())
	assert.Contains(t, document.Shown(), `"Rent" : 900`, "code while it arrives")
	document.SetText(written + "\n```")
	require.Len(t, document.Charts(), 1)
	view := document.Charts()[0]
	document.SetText(written + "\n```\n\nAnd after.")
	require.Len(t, document.Charts(), 1)
	assert.Same(t, view, document.Charts()[0], "kept as more text arrives")
	document.SetText("Spent:\n\n```mermaid\npie\n    \"Rent\" : 950\n```")
	assert.NotSame(t, view, document.Charts()[0], "a chart changed is made again")
}

func TestTextArrivingKeepsTheScrollAndTheDiagram(t *testing.T) {
	document := New(testKit(t))
	long := sample
	for range 30 {
		long += "\n\nMore text, to scroll."
	}
	document.SetText(long)
	ui := placed(t, document)
	document.ScrollBy(200)
	before := document.Offset()
	require.Positive(t, before)
	view := document.Diagrams()[0]
	view.ZoomAt(stdimage.Pt(100, 100), 1.5)

	document.SetText(long + " And more arrives.")
	settle(ui)
	assert.Equal(t, before, document.Offset(), "text arriving keeps the place")
	assert.Same(t, view, document.Diagrams()[0], "the diagram unchanged keeps its view")

	document.SetText("Something else.")
	settle(ui)
	assert.Zero(t, document.Offset(), "another text starts at the top")
	assert.Empty(t, document.Diagrams())
}

func TestOwnStyle(t *testing.T) {
	document := New(testKit(t))
	document.Style = func() markdown.Style { return markdown.Style{Strong: "#123456"} }
	document.SetText("Some **strong** words.")
	assert.Contains(t, document.Shown(), "[color=#123456]strong[/color]")
}

func TestRestyle(t *testing.T) {
	kit := testKit(t)
	document := New(kit)
	document.SetText("# Heading")
	before := document.Shown()
	*kit.Theme = look.Light
	document.Restyle()
	assert.NotEqual(t, before, document.Shown())
}

// Zoomed in past its box, a diagram's box grows, up to most of the
// document's height, and the text below moves down rather than hide it;
// zoomed back, it is as it was.
func TestZoomedDiagramMovesTheText(t *testing.T) {
	document := New(testKit(t))
	document.SetText(sample)
	ui := placed(t, document)
	diagram := document.Diagrams()[0]
	box := document.shown[1].box
	below := document.shown[2].text
	height, under := box.GetWidget().Rect.Dy(), below.GetWidget().Rect.Min.Y
	fitted := diagram.Zoom()
	assert.Equal(t, fitted, diagram.Fitted())

	middle := box.GetWidget().Rect.Min.Add(stdimage.Pt(box.GetWidget().Rect.Dx()/2, height/2))
	diagram.ZoomAt(middle, 3)
	settle(ui)
	grown := box.GetWidget().Rect.Dy()
	assert.Greater(t, grown, height, "the box grows with the zoom")
	assert.LessOrEqual(t, float64(grown), wholeShare*500+1, "up to most of the document")
	assert.Greater(t, below.GetWidget().Rect.Min.Y, under, "the text below moved down")
	assert.InDelta(t, fitted*3, diagram.Zoom(), 0.01, "the zoom kept")
	assert.Equal(t, diagram.GetWidget().Rect.Dy(), grown, "the view takes the room")

	diagram.Fit()
	settle(ui)
	assert.Equal(t, height, box.GetWidget().Rect.Dy(), "fitted again: as it was")
	assert.Equal(t, under, below.GetWidget().Rect.Min.Y)
}

// A document built with a zoom's kit follows the zoom: its text wraps
// again at the new size, and the block at the top stays there.
func TestZoomedDocument(t *testing.T) {
	zoom := widgets.NewZoom(testKit(t))
	document := New(zoom.Kit())
	zoom.Part(document)
	var paragraphs []string
	for index := range 30 {
		// A fence between each, so each is a block of its own.
		paragraphs = append(paragraphs, fmt.Sprintf("Paragraph %d with words enough to wrap once the text is larger: one two three four five six seven eight.", index), "```\ncode\n```")
	}
	document.SetText(strings.Join(paragraphs, "\n\n"))
	ui := placed(t, document)

	paragraph := document.shown[20] // the eleventh
	document.ScrollBy(paragraph.text.GetWidget().Rect.Min.Y - document.GetWidget().Rect.Min.Y)
	settle(ui)
	top := document.GetWidget().Rect.Min.Y
	require.InDelta(t, top, paragraph.text.GetWidget().Rect.Min.Y, 2, "paragraph 10 at the top")
	lineHeight := paragraph.text.GetWidget().Rect.Dy()

	zoom.Set(2)
	settle(ui)
	settle(ui)
	grown := paragraph.text.GetWidget().Rect
	assert.Greater(t, grown.Dy(), lineHeight*3/2, "larger, and wrapped onto more lines")
	assert.LessOrEqual(t, grown.Max.X, 700, "within the column")
	assert.InDelta(t, top, grown.Min.Y, 4, "still at the top")
}
