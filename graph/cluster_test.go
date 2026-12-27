package graph

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestEveryDirection(t *testing.T) {
	tests := []struct {
		direction Direction
		// later says b comes after a that way.
		later func(a Box, b Box) bool
	}{
		{LeftToRight, func(a Box, b Box) bool { return b.X >= a.X+a.Width }},
		{RightToLeft, func(a Box, b Box) bool { return b.X+b.Width <= a.X }},
		{TopToBottom, func(a Box, b Box) bool { return b.Y >= a.Y+a.Height }},
		{BottomToTop, func(a Box, b Box) bool { return b.Y+b.Height <= a.Y }},
	}
	for _, test := range tests {
		graph := build("a>b", "b>c", "a>c")
		graph.Direction = test.direction
		layout, find := lay(t, graph)
		noOverlaps(t, layout)
		assert.True(t, test.later(find("a").Box, find("b").Box), "direction %d: a, then b", test.direction)
		assert.True(t, test.later(find("b").Box, find("c").Box), "direction %d: b, then c", test.direction)
		// The edges leave the side facing the next layer.
		route := layout.Edges[0].Points
		assert.True(t, find("a").Box.Contains(route[0]) || near(find("a").Box, route[0]))
		assert.True(t, near(find("b").Box, route[len(route)-1]))
	}
}

// near says a point is on a box's edge, or inside it.
func near(box Box, point Point) bool {
	return point.X >= box.X-0.01 && point.X <= box.X+box.Width+0.01 && point.Y >= box.Y-0.01 && point.Y <= box.Y+box.Height+0.01
}

// inside says one box holds another.
func inside(outer Box, inner Box) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

// overlaps says two boxes share room.
func overlaps(one Box, other Box) bool {
	return one.X < other.X+other.Width && other.X < one.X+one.Width && one.Y < other.Y+other.Height && other.Y < one.Y+one.Height
}

func TestClustersHoldTheirNodes(t *testing.T) {
	for _, direction := range []Direction{LeftToRight, TopToBottom} {
		// Two flows from one start, their nodes interleaved in the order
		// given, each flow a cluster; the second has one inside it.
		graph := build("start>a1", "start>b1", "a1>a2", "b1>b2", "a2>end", "b2>end", "start>a3", "start>b3", "b3>b4")
		graph.Direction = direction
		graph.Clusters = []Cluster{
			{ID: "A", Label: "first", Nodes: []string{"a1", "a2", "a3"}},
			{ID: "B", Label: "second", Nodes: []string{"b1", "b2", "b3"}},
			{ID: "C", Label: "inner", Nodes: []string{"b4", "a1"}, Parent: "B"},
		}
		layout, find := lay(t, graph)
		noOverlaps(t, layout)
		require.Len(t, layout.Clusters, 3)
		boxes := map[string]Box{}
		for _, cluster := range layout.Clusters {
			boxes[cluster.ID] = cluster.Box
		}
		members := map[string][]string{"A": {"a1", "a2", "a3"}, "B": {"b1", "b2", "b3", "b4"}, "C": {"b4"}}
		for cluster, nodes := range members {
			for _, node := range nodes {
				assert.True(t, inside(boxes[cluster], find(node).Box), "direction %d: %s holds %s", direction, cluster, node)
			}
		}
		assert.True(t, inside(boxes["B"], boxes["C"]), "the inner box inside")
		assert.False(t, overlaps(boxes["A"], boxes["B"]), "direction %d: the flows apart", direction)
		for _, node := range []string{"start", "end"} {
			assert.False(t, overlaps(boxes["A"], find(node).Box), "%s outside", node)
			assert.False(t, overlaps(boxes["B"], find(node).Box), "%s outside", node)
		}
		assert.Greater(t, boxes["A"].Y+boxes["A"].Height, find("a1").Box.Y+find("a1").Box.Height, "room under the nodes")
		for _, box := range boxes {
			assert.GreaterOrEqual(t, box.X, 0.0)
			assert.LessOrEqual(t, box.X+box.Width, layout.Width+0.01)
		}
	}
}

func TestClusterErrors(t *testing.T) {
	tests := []struct {
		name     string
		clusters []Cluster
		problem  string
	}{
		{"a node not there", []Cluster{{ID: "A", Nodes: []string{"z"}}}, "no such node"},
		{"a parent not there", []Cluster{{ID: "A", Parent: "B"}}, "no such cluster"},
		{"twice", []Cluster{{ID: "A"}, {ID: "A"}}, "two clusters"},
		{"inside itself", []Cluster{{ID: "A", Parent: "B"}, {ID: "B", Parent: "A"}}, "inside itself"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			graph := build("a>b")
			graph.Clusters = test.clusters
			_, err := Lay(graph, box, Spacing{})
			assert.ErrorContains(t, err, test.problem)
		})
	}
	graph := build("a>b")
	graph.Clusters = []Cluster{{ID: "empty", Label: "nothing"}}
	layout, err := Lay(graph, box, Spacing{})
	require.NoError(t, err)
	assert.Zero(t, layout.Clusters[0].Box.Width, "a cluster holding nothing has no box")
}

// A long label on an edge clears the nodes, every way the graph runs,
// sitting between the edge's ends.
func TestEdgeLabelsClearTheNodes(t *testing.T) {
	measure := func(node Node) Size { return Size{Width: 16 + 8*float64(len(node.Label)), Height: 24} }
	for _, direction := range []Direction{LeftToRight, RightToLeft, TopToBottom, BottomToTop} {
		graph := build("a>b", "b>c", "a>c")
		graph.Direction = direction
		graph.Edges[0].Label = "a label much longer than the gap between layers"
		graph.Edges[2].Label = "over two layers"
		layout, err := Lay(graph, measure, Spacing{})
		require.NoError(t, err)
		for place, edge := range graph.Edges {
			if edge.Label == "" {
				continue
			}
			size := measure(Node{Label: edge.Label})
			middle := layout.Edges[place].Label
			label := Box{X: middle.X - size.Width/2, Y: middle.Y - size.Height/2, Width: size.Width, Height: size.Height}
			for _, placed := range layout.Nodes {
				assert.False(t, overlaps(label, placed.Box), "direction %d: %q over %s", direction, edge.Label, placed.ID)
			}
		}
	}
}
