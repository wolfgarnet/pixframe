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
}

// Edge is an arrow from one node to another, by their IDs.
type Edge struct {
	From  string
	To    string
	Label string
	// Dashed is an edge of another sort: an interface's implementation, a
	// call through an interface.
	Dashed bool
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
}

// DefaultSpacing is the room left when a Spacing field is zero.
var DefaultSpacing = Spacing{Layer: 56, Node: 18}

// Layout is a graph laid out.
type Layout struct {
	// Nodes are the graph's nodes placed, in the graph's order.
	Nodes []Placed
	// Edges are the graph's edges routed, in the graph's order.
	Edges []Route
	// Width and Height hold every node and route, from 0, 0.
	Width  float64
	Height float64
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
}
