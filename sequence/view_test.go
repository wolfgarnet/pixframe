package sequence

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

func newView(t *testing.T) *View {
	t.Helper()
	plain, err := fonts.Face(0, 14)
	require.NoError(t, err)
	face := text.Face(plain)
	view := New(widgets.Kit{Theme: &look.Dark, Scale: 1, Text: &face})
	view.SetLocation(stdimage.Rect(0, 0, 800, 500))
	return view
}

// login is a small diagram with a step of each kind.
func login() Diagram {
	return Diagram{
		Participants: []Participant{{ID: "U", Label: "User", Actor: true}, {ID: "App", Label: "App"}, {ID: "DB", Label: "Data\nbase"}},
		Numbered:     true,
		Steps: []Step{
			{Kind: Message, From: "U", To: "App", Label: "log in", Head: Arrow, Activates: true},
			{Kind: BlockStart, Block: Alt, Label: "known"},
			{Kind: Message, From: "App", To: "DB", Label: "look up", Head: Open},
			{Kind: Note, Side: Over, From: "App", To: "DB", Label: "may be slow"},
			{Kind: BlockSection, Block: Alt, Label: "unknown"},
			{Kind: Message, From: "App", To: "App", Label: "refuse", Head: Cross},
			{Kind: BlockEnd, Block: Alt},
			{Kind: BlockStart, Block: Rect},
			{Kind: Note, Side: RightOf, From: "DB", Label: "aside"},
			{Kind: BlockEnd, Block: Rect},
			{Kind: Message, From: "App", To: "U", Label: "done", Line: Dotted, Head: Arrow, Both: true, Deactivates: true},
		},
	}
}

// screenPoint is a point of the layout on the screen.
func screenPoint(view *View, point Point) stdimage.Point {
	at := view.toScreen(point)
	return stdimage.Pt(int(at.X), int(at.Y))
}

func TestFitsAndShowsTheWhole(t *testing.T) {
	view := newView(t)
	view.SetDiagram(login())
	require.Empty(t, view.Problem())
	assert.Less(t, view.Zoom(), 1.0, "a little taller than the view: shrunk to fit")
	assert.GreaterOrEqual(t, view.Zoom(), fitLeast)
	layout := view.Layout()
	whole := stdimage.Rect(0, 0, 800, 500)
	assert.True(t, screenPoint(view, Point{}).In(whole))
	assert.True(t, screenPoint(view, Point{X: layout.Width, Y: layout.Height}).In(whole), "all of it on show")
}

func TestLongDiagramShowsItsTop(t *testing.T) {
	view := newView(t)
	diagram := Diagram{Participants: people("A", "B")}
	for range 80 {
		diagram.Steps = append(diagram.Steps, Step{Kind: Message, From: "A", To: "B", Label: "again"})
	}
	view.SetDiagram(diagram)
	assert.Equal(t, 1.0, view.Zoom(), "narrow: at its own size, not shrunk to its height")
	top := screenPoint(view, Point{X: 0, Y: 0})
	assert.Less(t, top.Y, 40, "its top on show")

	wide := Diagram{}
	for index := range 30 {
		wide.Participants = append(wide.Participants, Participant{ID: string(rune('A' + index)), Label: "a participant"})
	}
	view.SetDiagram(wide)
	assert.Equal(t, fitLeast, view.Zoom(), "too wide to read whole: the least zoom that reads")
	assert.Less(t, screenPoint(view, Point{}).X, 40, "its left on show")
}

func TestHoverAndClick(t *testing.T) {
	view := newView(t)
	view.SetDiagram(login())
	var clicked []string
	view.OnClick = func(participant string) { clicked = append(clicked, participant) }
	app := view.Layout().Participants[1]
	box := screenPoint(view, Point{X: app.X, Y: app.Top.Y + app.Top.Height/2})
	view.Mouse(box, false, false, false)
	assert.Equal(t, "App", view.Hovered())
	assert.Equal(t, map[string]bool{"App": true}, view.lit())
	view.Mouse(box, true, true, false)
	view.Mouse(box, false, false, true)
	assert.Equal(t, []string{"App"}, clicked)

	line := screenPoint(view, Point{X: app.X, Y: (app.LineTop + app.LineBottom) / 2})
	view.Mouse(line, false, false, false)
	assert.Equal(t, "App", view.Hovered(), "on its lifeline")

	first := view.Layout().Steps[0]
	middle := screenPoint(view, Point{X: (first.From.X + first.To.X) / 2, Y: first.From.Y})
	view.Mouse(middle, false, false, false)
	assert.Empty(t, view.Hovered())
	assert.Equal(t, 0, view.HoveredStep())
	assert.Equal(t, map[string]bool{"U": true, "App": true}, view.lit(), "the message and its ends")
	assert.Equal(t, look.Dark.Accent, view.messageColour(0))

	self := view.Layout().Steps[5]
	loop := screenPoint(view, Point{X: self.From.X + 10, Y: (self.From.Y + self.To.Y) / 2})
	view.Mouse(loop, false, false, false)
	assert.Equal(t, 5, view.HoveredStep(), "a message to itself, on its loop")

	view.Mouse(stdimage.Pt(-5, -5), false, false, false)
	assert.Empty(t, view.Hovered())
	assert.Equal(t, -1, view.HoveredStep())
	assert.Nil(t, view.lit())

	before := view.camera.Offset
	view.Mouse(box, true, true, false)
	view.Mouse(box.Add(stdimage.Pt(40, 30)), false, true, false)
	view.Mouse(box.Add(stdimage.Pt(40, 30)), false, false, true)
	assert.Equal(t, before.X+40, view.camera.Offset.X, "a drag pans")
	assert.Len(t, clicked, 1, "and is no click")
}

func TestDrawsEveryKind(t *testing.T) {
	screen := ebiten.NewImage(800, 500)
	long := Diagram{Participants: people("A", "B"), Numbered: true}
	for range mirrorAfter + 2 {
		long.Steps = append(long.Steps, Step{Kind: Message, From: "A", To: "B", Label: "again", Head: Arrow})
	}
	diagrams := map[string]Diagram{
		"login":   login(),
		"long":    long,
		"nothing": {},
		"wrong":   {Participants: people("A"), Steps: []Step{{Kind: Message, From: "A", To: "Z"}}},
	}
	for name, diagram := range diagrams {
		t.Run(name, func(t *testing.T) {
			view := newView(t)
			view.SetDiagram(diagram)
			view.Render(screen)
			view.hovered = 0
			view.camera.ZoomAt(stdimage.Pt(400, 250), 1.7)
			view.Render(screen)
			view.hovered, view.hoveredStep = -1, 0
			view.Render(screen)
		})
	}
	view := newView(t)
	view.SetDiagram(diagrams["wrong"])
	assert.Contains(t, view.Problem(), "no such participant")
}

func TestEmbedded(t *testing.T) {
	view := newView(t)
	view.Embedded = true
	view.SetDiagram(login())
	view.camera.ZoomAt(stdimage.Pt(10, 10), 2)
	view.SetLocation(stdimage.Rect(0, 0, 600, 400))
	fitted := view.Zoom()
	view.Fit()
	assert.Equal(t, fitted, view.Zoom(), "a new size fits it again")
	assert.Less(t, fitted, 2.0)
	assert.Len(t, view.Actions(), 3)
}
