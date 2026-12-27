package graph

import (
	"fmt"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// box measures every node as a box of 80 by 24.
func box(Node) Size { return Size{Width: 80, Height: 24} }

// build makes a graph of nodes named by edges "a>b".
func build(edges ...string) Graph {
	var graph Graph
	seen := map[string]bool{}
	add := func(id string) {
		if !seen[id] {
			seen[id] = true
			graph.Nodes = append(graph.Nodes, Node{ID: id, Label: id})
		}
	}
	for _, edge := range edges {
		var from, to string
		for position := range edge {
			if edge[position] == '>' {
				from, to = edge[:position], edge[position+1:]
			}
		}
		add(from)
		add(to)
		graph.Edges = append(graph.Edges, Edge{From: from, To: to})
	}
	return graph
}

// lay lays a graph out with the boxes, and finds its nodes by ID.
func lay(t *testing.T, graph Graph) (Layout, func(id string) Placed) {
	t.Helper()
	layout, err := Lay(graph, box, Spacing{})
	require.NoError(t, err)
	return layout, func(id string) Placed {
		for _, placed := range layout.Nodes {
			if placed.ID == id {
				return placed
			}
		}
		require.Failf(t, "no node", "%q", id)
		return Placed{}
	}
}

// noOverlaps checks no two nodes share room, and the layout holds them.
func noOverlaps(t *testing.T, layout Layout) {
	t.Helper()
	for one, first := range layout.Nodes {
		assert.GreaterOrEqual(t, first.Box.X, 0.0)
		assert.GreaterOrEqual(t, first.Box.Y, 0.0)
		assert.LessOrEqual(t, first.Box.X+first.Box.Width, layout.Width+0.001)
		assert.LessOrEqual(t, first.Box.Y+first.Box.Height, layout.Height+0.001)
		for _, second := range layout.Nodes[one+1:] {
			apart := first.Box.X+first.Box.Width <= second.Box.X || second.Box.X+second.Box.Width <= first.Box.X ||
				first.Box.Y+first.Box.Height <= second.Box.Y || second.Box.Y+second.Box.Height <= first.Box.Y
			assert.True(t, apart, "%s and %s overlap", first.ID, second.ID)
		}
	}
}

func TestChain(t *testing.T) {
	layout, node := lay(t, build("a>b", "b>c"))
	assert.Equal(t, []int{0, 1, 2}, []int{node("a").Layer, node("b").Layer, node("c").Layer})
	assert.Less(t, node("a").Box.X, node("b").Box.X, "left to right")
	assert.Less(t, node("b").Box.X, node("c").Box.X)
	assert.Equal(t, node("a").Box.Y, node("c").Box.Y, "in a line")
	route := layout.Edges[0].Points
	require.Len(t, route, 2)
	assert.Equal(t, node("a").Box.X+80, route[0].X, "from a's right side")
	assert.Equal(t, node("b").Box.X, route[1].X, "to b's left side")
	assert.Equal(t, node("a").Box.Centre().Y, route[0].Y)
	assert.Equal(t, 80*3+2*DefaultSpacing.Layer, layout.Width)
	assert.Equal(t, 24.0, layout.Height)
}

func TestDiamond(t *testing.T) {
	layout, node := lay(t, build("a>b", "a>c", "b>d", "c>d"))
	noOverlaps(t, layout)
	assert.Equal(t, node("b").Layer, node("c").Layer)
	assert.NotEqual(t, node("b").Box.Y, node("c").Box.Y)
	middle := (node("b").Box.Centre().Y + node("c").Box.Centre().Y) / 2
	assert.InDelta(t, middle, node("a").Box.Centre().Y, 0.001, "between what it points to")
	assert.InDelta(t, middle, node("d").Box.Centre().Y, 0.001)
	assert.Equal(t, 2, node("d").Layer)
}

func TestCycle(t *testing.T) {
	graph := build("a>b", "b>c", "c>a")
	graph.Centre = "a"
	layout, node := lay(t, graph)
	noOverlaps(t, layout)
	assert.Equal(t, []int{0, 1, 2}, []int{node("a").Layer, node("b").Layer, node("c").Layer}, "laid out as if c>a were a<c")
	back := layout.Edges[2]
	assert.True(t, back.Reversed)
	assert.False(t, layout.Edges[0].Reversed)
	require.Len(t, back.Points, 3, "back across the layer between")
	assert.Equal(t, node("c").Box.X, back.Points[0].X, "drawn from c")
	assert.Equal(t, node("a").Box.X+80, back.Points[2].X, "to a")
}

func TestLongEdgeBendsAroundNodes(t *testing.T) {
	layout, node := lay(t, build("a>b", "b>c", "c>d", "a>d", "a>e", "e>f", "f>d"))
	noOverlaps(t, layout)
	long := layout.Edges[3]
	require.Len(t, long.Points, 4, "through the two layers it crosses")
	for _, point := range long.Points[1 : len(long.Points)-1] {
		for _, placed := range layout.Nodes {
			assert.False(t, placed.Box.Contains(point), "through %s", placed.ID)
		}
	}
	assert.Equal(t, node("d").Box.X, long.Points[3].X)
}

func TestFewCrossings(t *testing.T) {
	// Given in an order that crosses: a's and b's targets swapped.
	graph := Graph{
		Nodes: []Node{{ID: "a"}, {ID: "b"}, {ID: "x"}, {ID: "y"}, {ID: "z"}},
		Edges: []Edge{{From: "a", To: "y"}, {From: "b", To: "x"}, {From: "a", To: "z"}, {From: "b", To: "y"}},
	}
	layout, node := lay(t, graph)
	noOverlaps(t, layout)
	crossed := 0
	for one, first := range graph.Edges {
		for _, second := range graph.Edges[one+1:] {
			if (node(first.From).Box.Y-node(second.From).Box.Y)*(node(first.To).Box.Y-node(second.To).Box.Y) < 0 {
				crossed++
			}
		}
	}
	assert.Zero(t, crossed)
}

func TestCentreBetweenCallersAndCallees(t *testing.T) {
	graph := build("first>centre", "second>centre", "centre>helper", "helper>leaf", "other>leaf")
	graph.Centre = "centre"
	_, node := lay(t, graph)
	assert.Less(t, node("first").Layer, node("centre").Layer)
	assert.Less(t, node("second").Layer, node("centre").Layer)
	assert.Less(t, node("centre").Layer, node("helper").Layer)
	assert.Equal(t, node("leaf").Layer-1, node("other").Layer, "a caller sits by what it calls")
}

func TestTopToBottom(t *testing.T) {
	graph := build("a>b", "a>c")
	graph.Direction = TopToBottom
	layout, node := lay(t, graph)
	noOverlaps(t, layout)
	assert.Less(t, node("a").Box.Y, node("b").Box.Y, "layers run down")
	assert.Equal(t, node("b").Box.Y, node("c").Box.Y)
	assert.Less(t, node("b").Box.X+80, node("c").Box.X+0.001, "a layer runs across")
	assert.Equal(t, node("a").Box.Y+24, layout.Edges[0].Points[0].Y, "from a's bottom")
}

func TestSizesAreTheNodes(t *testing.T) {
	graph := build("wide>small")
	measure := func(node Node) Size {
		if node.ID == "wide" {
			return Size{Width: 200, Height: 40}
		}
		return Size{Width: 50, Height: 20}
	}
	layout, err := Lay(graph, measure, Spacing{Layer: 10, Node: 5})
	require.NoError(t, err)
	assert.Equal(t, Box{X: 0, Y: 0, Width: 200, Height: 40}, layout.Nodes[0].Box)
	assert.Equal(t, Box{X: 210, Y: 10, Width: 50, Height: 20}, layout.Nodes[1].Box, "centred on the wide one")
}

func TestSelfAndApart(t *testing.T) {
	graph := build("a>a", "b>c")
	graph.Nodes = append(graph.Nodes, Node{ID: "alone"})
	layout, node := lay(t, graph)
	noOverlaps(t, layout)
	assert.True(t, layout.Edges[0].Self)
	assert.Empty(t, layout.Edges[0].Points)
	assert.Equal(t, 0, node("a").Layer)
	assert.Equal(t, 0, node("alone").Layer)
}

func TestErrors(t *testing.T) {
	_, err := Lay(Graph{Nodes: []Node{{ID: "a"}, {ID: "a"}}}, box, Spacing{})
	assert.ErrorContains(t, err, `two nodes are "a"`)
	_, err = Lay(Graph{Nodes: []Node{{ID: "a"}}, Edges: []Edge{{From: "a", To: "b"}}}, box, Spacing{})
	assert.ErrorIs(t, err, errUnknownNode)
	layout, err := Lay(Graph{}, box, Spacing{})
	require.NoError(t, err)
	assert.Empty(t, layout.Nodes)
}

// sample is a graph of count nodes, each pointing at a few after it, and
// a few back, the same every time.
func sample(count int) Graph {
	random := rand.New(rand.NewPCG(1, 2))
	var graph Graph
	for node := range count {
		graph.Nodes = append(graph.Nodes, Node{ID: fmt.Sprint(node)})
	}
	for node := range count - 1 {
		for range 1 + random.IntN(2) {
			target := node + 1 + random.IntN(min(6, count-node-1))
			graph.Edges = append(graph.Edges, Edge{From: fmt.Sprint(node), To: fmt.Sprint(target)})
		}
		if random.IntN(20) == 0 {
			graph.Edges = append(graph.Edges, Edge{From: fmt.Sprint(node + 1), To: fmt.Sprint(random.IntN(node + 1))})
		}
	}
	return graph
}

func TestLargeGraph(t *testing.T) {
	graph := sample(300)
	started := time.Now()
	layout, err := Lay(graph, box, Spacing{})
	took := time.Since(started)
	require.NoError(t, err)
	noOverlaps(t, layout)
	assert.Less(t, took, 200*time.Millisecond, "laid out once per graph, not per frame")
	again, err := Lay(graph, box, Spacing{})
	require.NoError(t, err)
	assert.Equal(t, layout, again, "the same every time")
}
