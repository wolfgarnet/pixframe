// Package graph lays out and shows directed graphs: nodes and the edges
// between them, in layers, as code's calls and imports and a flow's steps
// read best. The app gives nodes and edges; the layout places them.
package graph

// Direction is the way the layers run.
type Direction int

const (
	// LeftToRight puts each layer right of the one before.
	LeftToRight Direction = iota
	// TopToBottom puts each layer below the one before.
	TopToBottom
	// RightToLeft puts each layer left of the one before.
	RightToLeft
	// BottomToTop puts each layer above the one before.
	BottomToTop
)

// vertical says the layers run down or up the screen.
func (direction Direction) vertical() bool {
	return direction == TopToBottom || direction == BottomToTop
}

// mirrored says the layers run against the reading order: right to left,
// or up.
func (direction Direction) mirrored() bool {
	return direction == RightToLeft || direction == BottomToTop
}

// Shape is a node's outline.
type Shape int

const (
	// Rounded is a box with rounded corners, the default.
	Rounded Shape = iota
	// Square is a box with square corners.
	Square
	// Stadium is a box with round ends.
	Stadium
	// Circle is a circle around the label.
	Circle
	// Diamond is a rhombus around the label: a decision in a flow.
	Diamond
)

// Graph is what the app gives: nodes, the edges between them, and how to
// lay them out.
type Graph struct {
	Nodes     []Node
	Edges     []Edge
	Direction Direction
	// Centre is the ID of the node the graph is about, drawn marked; ""
	// for none. The layout starts from it, so its neighbours sit near it.
	Centre string
	// Clusters are boxes drawn around nodes that belong together, their
	// nodes kept beside each other.
	Clusters []Cluster
}

// Cluster is a box around nodes, with a label.
type Cluster struct {
	ID    string
	Label string
	// Nodes are the IDs of the nodes in it. A node in two clusters belongs
	// to the first.
	Nodes []string
	// Parent is the ID of the cluster it is inside, "" for none.
	Parent string
}

// Node is a box in the graph.
type Node struct {
	ID    string
	Label string
	// Detail shows under the label, dimmer: a package, a file and line.
	Detail string
	// Group picks the node's colour: nodes alike, alike.
	Group int
	// Cut counts nodes left out beyond this one, shown as "+12".
	Cut int
	// Shape is its outline. A label of several lines, split by "\n", is
	// drawn centred in any shape but the rounded box.
	Shape Shape
}

// Edge is an arrow from one node to another, by their IDs.
type Edge struct {
	From  string
	To    string
	Label string
	// Dashed is an edge of another sort: an interface's implementation, a
	// call through an interface.
	Dashed bool
	// Thick is an edge that stands out; Bare one with no arrow.
	Thick bool
	Bare  bool
}

// Size is a node's size, as the widget measures its label.
type Size struct {
	Width  float64
	Height float64
}

// Point is a place in the layout, from its top left.
type Point struct {
	X float64
	Y float64
}

// Box is a node's place: its top left and its size.
type Box struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Centre is the middle of a box.
func (box Box) Centre() Point {
	return Point{X: box.X + box.Width/2, Y: box.Y + box.Height/2}
}

// Contains says a point is inside a box.
func (box Box) Contains(point Point) bool {
	return point.X >= box.X && point.X <= box.X+box.Width && point.Y >= box.Y && point.Y <= box.Y+box.Height
}

// Spacing is the room the layout leaves; zero fields take the defaults.
type Spacing struct {
	// Layer is the gap between layers, for the edges to run in.
	Layer float64
	// Node is the gap between nodes in a layer.
	Node float64
	// Cluster is the room inside a cluster's box, around what it holds.
	Cluster float64
}

// DefaultSpacing is the room left when a Spacing field is zero.
var DefaultSpacing = Spacing{Layer: 56, Node: 18, Cluster: 12}

// Layout is a graph laid out.
type Layout struct {
	// Nodes are the graph's nodes placed, in the graph's order.
	Nodes []Placed
	// Edges are the graph's edges routed, in the graph's order.
	Edges []Route
	// Clusters are the graph's clusters placed, in the graph's order; one
	// with no nodes has an empty box.
	Clusters []PlacedCluster
	// Width and Height hold every node, route and cluster, from 0, 0.
	Width  float64
	Height float64
}

// PlacedCluster is a cluster's box: around its nodes and the clusters
// inside it, with room at the top for its label.
type PlacedCluster struct {
	ID  string
	Box Box
}

// Placed is a node's place in the layout.
type Placed struct {
	ID  string
	Box Box
	// Layer is the node's layer from 0; Order its place in the layer.
	Layer int
	Order int
}

// Route is an edge's way from its node to the other: points from the side
// of From to the side of To, bending where it passes a layer. Drawn as a
// smooth curve through them, with the arrow at the last.
type Route struct {
	Points []Point
	// Reversed says the edge goes against the layers, back in a cycle.
	Reversed bool
	// Self is an edge from a node to itself: it has no points, and is
	// drawn as a loop on the node.
	Self bool
	// Label is where the middle of the edge's label goes, when it has
	// one: in the first gap between layers the edge crosses, which is
	// made deep enough to hold it.
	Label Point
}
