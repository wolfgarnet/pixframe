package document

import (
	stdimage "image"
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
` + "```"

func TestBlocksInOrder(t *testing.T) {
	document := New(testKit(t))
	var opened []string
	document.OnLink = func(target string) { opened = append(opened, target) }
	document.SetText(sample)
	ui := placed(t, document)

	require.Len(t, document.shown, 5)
	shown := document.Shown()
	assert.Contains(t, shown, "Flow")
	assert.Contains(t, shown, "[diagram: 3 nodes]")
	assert.Contains(t, shown, "main", "code shows as code")
	assert.Contains(t, shown, "The diagram can't be drawn: line 1: a sequenceDiagram: not a flowchart", "with the reason")
	assert.Contains(t, shown, "A->>B: hi", "and its code under it")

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
