package graph

import (
	stdimage "image"
	"math"
	"testing"
	"testing/fstest"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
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

// calls is a function's callers and callees, about main.
func calls() Graph {
	graph := build("main>run", "run>load", "run>save", "test>run", "load>parse")
	graph.Centre = "run"
	graph.Edges[2].Label = "on exit"
	return graph
}

// pointOf is a node's middle on the screen.
func pointOf(view *View, node string) stdimage.Point {
	centre, ok := view.screenOf(node)
	if !ok {
		panic("no node " + node)
	}
	return stdimage.Pt(int(centre.X), int(centre.Y))
}

func TestFitsAndHitsNodes(t *testing.T) {
	view := newView(t)
	view.SetGraph(calls())
	require.Empty(t, view.Problem())
	assert.Equal(t, 1.0, view.Zoom(), "small enough at its own size")
	for _, node := range []string{"main", "run", "load", "save", "test", "parse"} {
		point := pointOf(view, node)
		assert.True(t, point.In(stdimage.Rect(0, 0, 800, 500)), "%s on show", node)
		assert.Equal(t, node, view.NodeAt(point))
	}
	assert.Empty(t, view.NodeAt(stdimage.Pt(2, 2)))

	run, save := view.laid.Edges[2].Points[0], view.laid.Edges[2].Points[len(view.laid.Edges[2].Points)-1]
	middle := view.toScreen(Point{X: (run.X + save.X) / 2, Y: (run.Y + save.Y) / 2})
	assert.Equal(t, 2, view.EdgeAt(stdimage.Pt(int(middle.X), int(middle.Y))), "run to save")
}

func TestLargeGraphShowsItsCentre(t *testing.T) {
	view := newView(t)
	graph := sample(120)
	graph.Centre = "60"
	view.SetGraph(graph)
	assert.Equal(t, fitLeast, view.Zoom(), "too small to read whole: shown at the least that reads")
	centre, _ := view.screenOf("60")
	assert.InDelta(t, 400, centre.X, 1)
	assert.InDelta(t, 250, centre.Y, 1)
}

func TestNewGraphKeepsItsCentreInPlace(t *testing.T) {
	view := newView(t)
	view.SetGraph(calls())
	view.Pan(30, -20)
	before, _ := view.screenOf("run")
	more := calls()
	more.Edges = append(more.Edges, Edge{From: "save", To: "write"})
	more.Nodes = append(more.Nodes, Node{ID: "write"})
	view.SetGraph(more)
	after, _ := view.screenOf("run")
	assert.Equal(t, before, after, "a step deeper keeps run where it was")

	other := build("a>b")
	view.SetGraph(other)
	assert.Equal(t, 1.0, view.Zoom())
	middle := (view.laid.Width) / 2
	assert.InDelta(t, 400, view.toScreen(Point{X: middle}).X, 1, "another graph is fitted")
}

func TestZoomKeepsThePointUnderTheMouse(t *testing.T) {
	view := newView(t)
	view.SetGraph(calls())
	point := pointOf(view, "load")
	view.ZoomAt(point, 2)
	assert.Equal(t, 2.0, view.Zoom())
	assert.Equal(t, "load", view.NodeAt(point))
	view.ZoomAt(point, 100)
	assert.Equal(t, float64(zoomMost), view.Zoom())
	view.Fit()
	assert.Equal(t, 1.0, view.Zoom())
}

func TestClickDoubleClickAndDrag(t *testing.T) {
	view := newView(t)
	view.SetGraph(calls())
	now := time.Date(2026, 12, 27, 12, 0, 0, 0, time.UTC)
	view.now = func() time.Time { return now }
	var clicked, doubled, hovered []string
	view.OnClick = func(node string) { clicked = append(clicked, node) }
	view.OnDoubleClick = func(node string) { doubled = append(doubled, node) }
	view.OnHover = func(node string) { hovered = append(hovered, node) }

	point := pointOf(view, "save")
	view.Mouse(point, true, true, false)
	view.Mouse(point, false, false, true)
	assert.Equal(t, []string{"save"}, clicked)
	assert.Equal(t, []string{"save"}, hovered)
	assert.Equal(t, "save", view.Picked())
	now = now.Add(200 * time.Millisecond)
	view.Mouse(point, true, true, false)
	view.Mouse(point, false, false, true)
	assert.Equal(t, []string{"save"}, doubled)

	before, _ := view.screenOf("save")
	view.Mouse(point, true, true, false)
	view.Mouse(point.Add(stdimage.Pt(40, 25)), false, true, false)
	view.Mouse(point.Add(stdimage.Pt(40, 25)), false, false, true)
	after, _ := view.screenOf("save")
	assert.Equal(t, Point{X: before.X + 40, Y: before.Y + 25}, after, "a drag pans")
	assert.Len(t, clicked, 2, "and doesn't click")
	view.Mouse(stdimage.Pt(1, 1), false, false, false)
	assert.Equal(t, []string{"save", ""}, hovered, "left the node")
}

func TestKeysMoveAlongTheEdges(t *testing.T) {
	tests := []struct {
		name      string
		direction Direction
		forward   ebiten.Key
		back      ebiten.Key
		across    ebiten.Key
	}{
		{"left to right", LeftToRight, ebiten.KeyArrowRight, ebiten.KeyArrowLeft, ebiten.KeyArrowDown},
		{"top to bottom", TopToBottom, ebiten.KeyArrowDown, ebiten.KeyArrowUp, ebiten.KeyArrowRight},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			view := newView(t)
			graph := calls()
			graph.Direction = test.direction
			view.SetGraph(graph)
			var clicked []string
			view.OnClick = func(node string) { clicked = append(clicked, node) }

			view.Key(test.forward)
			assert.Equal(t, "run", view.Picked(), "the centre first")
			view.Key(test.forward)
			callee := view.Picked()
			assert.Contains(t, []string{"load", "save"}, callee)
			view.Key(test.across)
			view.Key(test.across)
			if callee == "load" {
				assert.Equal(t, "save", view.Picked(), "the next in the layer")
			}
			view.Key(test.back)
			assert.Equal(t, "run", view.Picked())
			view.Key(test.back)
			assert.Contains(t, []string{"main", "test"}, view.Picked())
			view.Key(ebiten.KeyEnter)
			assert.Equal(t, []string{view.Picked()}, clicked)
			assert.True(t, view.Escape(), "Escape lets go of a pick by keys")
			assert.Empty(t, view.Picked())
		})
	}
}

func TestDrawsEveryKindOfGraph(t *testing.T) {
	screen := ebiten.NewImage(800, 500)
	graphs := map[string]Graph{
		"calls":   calls(),
		"cycle":   build("a>b", "b>c", "c>a", "c>c"),
		"dashed":  {Nodes: []Node{{ID: "Shape", Group: 1}, {ID: "Circle", Detail: "shape.go:12", Cut: 4}}, Edges: []Edge{{From: "Circle", To: "Shape", Dashed: true, Label: "implements"}}},
		"down":    {Direction: TopToBottom, Nodes: []Node{{ID: "a"}, {ID: "b"}}, Edges: []Edge{{From: "a", To: "b"}}},
		"nothing": {},
		"wrong":   {Edges: []Edge{{From: "a", To: "b"}}},
		"large":   sample(120),
		"flowchart": {
			Direction: BottomToTop,
			Nodes: []Node{
				{ID: "start", Label: "Start", Shape: Stadium}, {ID: "ask", Label: "Is it\nready?", Shape: Diamond},
				{ID: "wait", Label: "Wait", Shape: Circle}, {ID: "go", Label: "Go", Shape: Square}, {ID: "done", Label: "Done"},
			},
			Edges: []Edge{
				{From: "start", To: "ask"}, {From: "ask", To: "go", Label: "yes", Thick: true},
				{From: "ask", To: "wait", Label: "no"}, {From: "wait", To: "ask", Dashed: true}, {From: "go", To: "done", Bare: true},
			},
			Clusters: []Cluster{{ID: "loop", Label: "Waiting", Nodes: []string{"ask", "wait"}}, {ID: "in", Label: "Inner", Nodes: []string{"wait"}, Parent: "loop"}},
		},
		"right to left": {Direction: RightToLeft, Nodes: []Node{{ID: "a"}, {ID: "b"}}, Edges: []Edge{{From: "a", To: "b"}}},
	}
	for name, graph := range graphs {
		t.Run(name, func(t *testing.T) {
			view := newView(t)
			view.SetGraph(graph)
			view.hovered = graph.Centre
			view.Render(screen)
			view.ZoomAt(stdimage.Pt(400, 250), 1.7)
			view.Render(screen)
		})
	}
	view := newView(t)
	view.SetGraph(graphs["wrong"])
	assert.Contains(t, view.Problem(), "no such node")
}

func TestActions(t *testing.T) {
	view := newView(t)
	view.SetGraph(calls())
	var names []string
	for _, action := range view.Actions() {
		names = append(names, action.Name)
	}
	assert.Equal(t, []string{"Fit the graph in", "Zoom in", "Zoom out"}, names)
	view.Actions()[1].Run()
	assert.Equal(t, 1.25, view.Zoom())
	view.Actions()[0].Run()
	assert.Equal(t, 1.0, view.Zoom())
}

const edges = "from,to,label,team\nplan,build,,people\nbuild,test,ready,machines\ntest,ship,,machines\nbuild,docs,,people\n,alone,,people\n"

func buildGraph(t *testing.T, options string) (*recipe.App, error) {
	t.Helper()
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Steps", "parts": [
		{"id": "steps", "kind": "`+source.Kind+`", "options": {"file": "steps.csv"}},
		{"id": "graph", "kind": "`+RecipeKind+`", "options": `+options+`}
	]}`), fstest.MapFS{"steps.csv": {Data: []byte(edges)}})
	require.NoError(t, err)
	return recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{source.Recipe(), Recipe()}, Folder: t.TempDir()})
}

func TestAGraphOfASource(t *testing.T) {
	app, err := buildGraph(t, `{"source": "steps", "label": "label", "group": "team", "direction": "top-to-bottom", "centre": "build"}`)
	require.NoError(t, err)
	shown, ok := SourcedOf(app.Part("graph"))
	require.True(t, ok)
	graph := shown.View.Graph()
	assert.Equal(t, TopToBottom, graph.Direction)
	assert.Equal(t, "build", graph.Centre)
	var ids []string
	for _, node := range graph.Nodes {
		ids = append(ids, node.ID)
	}
	assert.Equal(t, []string{"plan", "build", "test", "ship", "docs", "alone"}, ids, "as they first come; a record with one end, a node alone")
	assert.Equal(t, []int{0, 0, 1, 1, 0}, []int{graph.Nodes[0].Group, graph.Nodes[1].Group, graph.Nodes[2].Group, graph.Nodes[3].Group, graph.Nodes[4].Group},
		"each by the first record leading to it; plan by none")
	require.Len(t, graph.Edges, 4)
	assert.Equal(t, "ready", graph.Edges[1].Label)
	assert.Contains(t, shown.Summary(), "6 nodes, 4 edges")
	assert.Len(t, shown.Actions(), 3)

	_, err = buildGraph(t, `{"source": "steps", "direction": "sideways"}`)
	assert.ErrorContains(t, err, "sideways")
	_, err = buildGraph(t, `{"source": "nowhere"}`)
	assert.Error(t, err)
}

func TestShapesHoldTheirText(t *testing.T) {
	view := newView(t)
	label := "A longer label"
	plain := view.measure(Node{Label: label})
	for _, shape := range []Shape{Square, Stadium, Circle, Diamond} {
		size := view.measure(Node{Label: label, Shape: shape})
		width, height := textSize(Node{Label: label}, *view.face)
		assert.Greater(t, size.Width, width, "shape %d", shape)
		assert.Greater(t, size.Height, height, "shape %d", shape)
		if shape == Diamond {
			// The text's corners inside the rhombus.
			assert.LessOrEqual(t, (width/2)/(size.Width/2)+(height/2)/(size.Height/2), 1.0)
		}
		if shape == Circle {
			assert.Equal(t, size.Width, size.Height)
			assert.GreaterOrEqual(t, size.Width, math.Hypot(width, height))
		}
	}
	twoLines := view.measure(Node{Label: label + "\nand more"})
	assert.Greater(t, twoLines.Height, plain.Height, "a line more is taller")
}

func TestMirroredKeys(t *testing.T) {
	view := newView(t)
	graph := build("a>b")
	graph.Direction = RightToLeft
	view.SetGraph(graph)
	view.Key(ebiten.KeyArrowLeft)
	view.Key(ebiten.KeyArrowLeft)
	assert.Equal(t, "b", view.Picked(), "left goes along the edges, right to left")
	view.Key(ebiten.KeyArrowRight)
	assert.Equal(t, "a", view.Picked())
}

// Embedded, a new height alone keeps the zoom; a new width fits again.
func TestEmbeddedKeepsItsZoomWhenTaller(t *testing.T) {
	view := newView(t)
	view.Embedded = true
	view.SetGraph(calls())
	view.ZoomAt(stdimage.Pt(400, 250), 2)
	zoom := view.Zoom()
	view.SetLocation(stdimage.Rect(0, 0, 800, 700))
	assert.Equal(t, zoom, view.Zoom(), "taller: the zoom kept")
	assert.Greater(t, view.Zoom(), view.Fitted())
	view.SetLocation(stdimage.Rect(0, 0, 600, 700))
	assert.Equal(t, view.Fitted(), view.Zoom(), "narrower: fitted again")
}
