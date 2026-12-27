package graph

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// sweeps is how many times the order in each layer is improved, down and
// up in turn; rounds how many times nodes are pulled toward their
// neighbours.
const (
	sweeps = 8
	rounds = 8
)

// vertex is a node in the layers, or a point a long edge passes through
// in a layer it crosses (a dummy).
type vertex struct {
	// node indexes the graph's nodes, -1 for a dummy.
	node  int
	layer int
	// before and after are the vertices linked to it in the layers either
	// side.
	before []int
	after  []int
	// across is its size along the layer, deep its size across it.
	across float64
	deep   float64
	// along is its centre along the layer.
	along float64
}

// Lay lays a graph out: layers by the edges, the order in each layer
// with few crossings, and places with the nodes near their neighbours.
// measure gives a node's size. Edges naming no node, and two nodes with
// one ID, are errors.
func Lay(graph Graph, measure func(node Node) Size, spacing Spacing) (Layout, error) {
	if spacing.Layer == 0 {
		spacing.Layer = DefaultSpacing.Layer
	}
	if spacing.Node == 0 {
		spacing.Node = DefaultSpacing.Node
	}
	index := map[string]int{}
	for position, node := range graph.Nodes {
		if _, ok := index[node.ID]; ok {
			return Layout{}, fmt.Errorf("laying out the graph: two nodes are %q", node.ID)
		}
		index[node.ID] = position
	}
	type link struct{ from, to int }
	links := make([]link, len(graph.Edges))
	for position, edge := range graph.Edges {
		from, fromOK := index[edge.From]
		to, toOK := index[edge.To]
		if !fromOK || !toOK {
			return Layout{}, fmt.Errorf("laying out the graph: edge %q to %q: %w", edge.From, edge.To, errUnknownNode)
		}
		links[position] = link{from, to}
	}
	count := len(graph.Nodes)
	if count == 0 {
		return Layout{Edges: make([]Route, len(graph.Edges))}, nil
	}

	// Cycles: edges back to a node still being walked are reversed.
	outgoing := make([][]int, count)
	for position, link := range links {
		if link.from != link.to {
			outgoing[link.from] = append(outgoing[link.from], position)
		}
	}
	reversed := make([]bool, len(links))
	discovered := make([]int, count)
	state := make([]int, count) // 0 unseen, 1 on the walk, 2 done
	seen := 0
	var walk func(node int)
	walk = func(node int) {
		state[node] = 1
		discovered[node] = seen
		seen++
		for _, edge := range outgoing[node] {
			switch target := links[edge].to; state[target] {
			case 0:
				walk(target)
			case 1:
				reversed[edge] = true
			}
		}
		state[node] = 2
	}
	if centre, ok := index[graph.Centre]; ok {
		walk(centre)
	}
	for node := range count {
		if state[node] == 0 {
			walk(node)
		}
	}

	// The edges as laid out: tail before head.
	type arc struct{ tail, head int }
	arcs := make([]arc, len(links))
	for position, link := range links {
		arcs[position] = arc{link.from, link.to}
		if reversed[position] {
			arcs[position] = arc{link.to, link.from}
		}
	}
	layer := layers(count, func(yield func(tail int, head int)) {
		for _, arc := range arcs {
			if arc.tail != arc.head {
				yield(arc.tail, arc.head)
			}
		}
	})

	// Vertices: the nodes, then a dummy in each layer a long edge crosses.
	vertices := make([]vertex, count)
	for node := range count {
		size := measure(graph.Nodes[node])
		across, deep := size.Height, size.Width
		if graph.Direction == TopToBottom {
			across, deep = size.Width, size.Height
		}
		vertices[node] = vertex{node: node, layer: layer[node], across: across, deep: deep}
	}
	chains := make([][]int, len(arcs))
	for position, arc := range arcs {
		if arc.tail == arc.head {
			continue
		}
		chain := []int{arc.tail}
		for crossed := layer[arc.tail] + 1; crossed < layer[arc.head]; crossed++ {
			vertices = append(vertices, vertex{node: -1, layer: crossed})
			chain = append(chain, len(vertices)-1)
		}
		chain = append(chain, arc.head)
		for step := 1; step < len(chain); step++ {
			vertices[chain[step-1]].after = append(vertices[chain[step-1]].after, chain[step])
			vertices[chain[step]].before = append(vertices[chain[step]].before, chain[step-1])
		}
		chains[position] = chain
	}

	// The first order in each layer: nodes as the walk found them, so a
	// node's neighbours start near it, then the dummies.
	deepest := slices.Max(layer)
	rows := make([][]int, deepest+1)
	for vertexIndex, vertex := range vertices {
		rows[vertex.layer] = append(rows[vertex.layer], vertexIndex)
	}
	for _, row := range rows {
		slices.SortStableFunc(row, func(one int, other int) int {
			return walkOrder(vertices, discovered, one) - walkOrder(vertices, discovered, other)
		})
	}
	rows = order(vertices, rows)

	place(vertices, rows, spacing)

	// Across the layers: each layer as deep as its deepest node.
	middles := make([]float64, len(rows))
	start := 0.0
	for depth, row := range rows {
		deep := 0.0
		for _, vertexIndex := range row {
			deep = max(deep, vertices[vertexIndex].deep)
		}
		middles[depth] = start + deep/2
		start += deep + spacing.Layer
	}
	at := func(alongLayer float64, acrossLayers float64) Point {
		if graph.Direction == TopToBottom {
			return Point{X: alongLayer, Y: acrossLayers}
		}
		return Point{X: acrossLayers, Y: alongLayer}
	}

	layout := Layout{Nodes: make([]Placed, count), Edges: make([]Route, len(graph.Edges))}
	for depth, row := range rows {
		for position, vertexIndex := range row {
			vertex := vertices[vertexIndex]
			if vertex.node < 0 {
				continue
			}
			corner := at(vertex.along-vertex.across/2, middles[depth]-vertex.deep/2)
			size := measure(graph.Nodes[vertex.node])
			layout.Nodes[vertex.node] = Placed{
				ID:    graph.Nodes[vertex.node].ID,
				Box:   Box{X: corner.X, Y: corner.Y, Width: size.Width, Height: size.Height},
				Layer: depth,
				Order: position,
			}
		}
	}
	for position, chain := range chains {
		if chain == nil {
			layout.Edges[position] = Route{Self: true}
			continue
		}
		var points []Point
		for step, vertexIndex := range chain {
			vertex := vertices[vertexIndex]
			across := middles[vertex.layer]
			switch step {
			case 0:
				across += vertex.deep / 2 // leaves the side facing the next layer
			case len(chain) - 1:
				across -= vertex.deep / 2
			}
			points = append(points, at(vertex.along, across))
		}
		if reversed[position] {
			slices.Reverse(points)
		}
		layout.Edges[position] = Route{Points: points, Reversed: reversed[position]}
	}
	layout.fit()
	return layout, nil
}

var errUnknownNode = errors.New("no such node")

// walkOrder is where a vertex comes first in a layer: a node by when the
// walk found it, a dummy after every node.
func walkOrder(vertices []vertex, discovered []int, vertexIndex int) int {
	if node := vertices[vertexIndex].node; node >= 0 {
		return discovered[node]
	}
	return len(discovered) + vertexIndex
}

// layers gives each node its layer: the longest path to it from a node
// nothing points to. Such a node then moves to just before the nearest
// node it points to, so a caller sits by what it calls.
func layers(count int, arcs func(yield func(tail int, head int))) []int {
	before := make([]int, count)
	after := make([][]int, count)
	arcs(func(tail int, head int) {
		before[head]++
		after[tail] = append(after[tail], head)
	})
	pending := slices.Clone(before)
	var sorted []int
	for node := range count {
		if pending[node] == 0 {
			sorted = append(sorted, node)
		}
	}
	layer := make([]int, count)
	for next := 0; next < len(sorted); next++ {
		node := sorted[next]
		for _, head := range after[node] {
			layer[head] = max(layer[head], layer[node]+1)
			if pending[head]--; pending[head] == 0 {
				sorted = append(sorted, head)
			}
		}
	}
	for _, node := range slices.Backward(sorted) {
		if before[node] == 0 && len(after[node]) > 0 {
			nearest := math.MaxInt
			for _, head := range after[node] {
				nearest = min(nearest, layer[head])
			}
			layer[node] = nearest - 1
		}
	}
	return layer
}

// order sweeps the layers down and up, sorting each by where its
// neighbours are in the layer before, and keeps the order with the
// fewest crossings.
func order(vertices []vertex, rows [][]int) [][]int {
	position := make([]float64, len(vertices))
	number := func(rows [][]int) {
		for _, row := range rows {
			for place, vertexIndex := range row {
				position[vertexIndex] = float64(place)
			}
		}
	}
	number(rows)
	best, fewest := clone(rows), crossings(vertices, rows, position)
	key := make([]float64, len(vertices))
	for sweep := 0; sweep < sweeps && fewest > 0; sweep++ {
		down := sweep%2 == 0
		for step := 1; step < len(rows); step++ {
			depth := step
			if !down {
				depth = len(rows) - 1 - step
			}
			row := rows[depth]
			for _, vertexIndex := range row {
				neighbours := vertices[vertexIndex].before
				if !down {
					neighbours = vertices[vertexIndex].after
				}
				key[vertexIndex] = position[vertexIndex]
				if len(neighbours) > 0 {
					sum := 0.0
					for _, neighbour := range neighbours {
						sum += position[neighbour]
					}
					key[vertexIndex] = sum / float64(len(neighbours))
				}
			}
			slices.SortStableFunc(row, func(one int, other int) int {
				return compare(key[one], key[other])
			})
			for place, vertexIndex := range row {
				position[vertexIndex] = float64(place)
			}
		}
		if count := crossings(vertices, rows, position); count < fewest {
			best, fewest = clone(rows), count
		}
	}
	return best
}

func compare(one float64, other float64) int {
	switch {
	case one < other:
		return -1
	case one > other:
		return 1
	}
	return 0
}

func clone(rows [][]int) [][]int {
	copied := make([][]int, len(rows))
	for depth, row := range rows {
		copied[depth] = slices.Clone(row)
	}
	return copied
}

// crossings counts the edges that cross between each layer and the next,
// at the positions given.
func crossings(vertices []vertex, rows [][]int, position []float64) int {
	total := 0
	for _, row := range rows {
		type segment struct{ from, to float64 }
		var segments []segment
		for _, vertexIndex := range row {
			for _, next := range vertices[vertexIndex].after {
				segments = append(segments, segment{position[vertexIndex], position[next]})
			}
		}
		for one := range segments {
			for other := one + 1; other < len(segments); other++ {
				first, second := segments[one], segments[other]
				if (first.from-second.from)*(first.to-second.to) < 0 {
					total++
				}
			}
		}
	}
	return total
}

// place sets where each vertex is along its layer: stacked in order, then
// pulled toward its neighbours where there is room, down and up in turn.
func place(vertices []vertex, rows [][]int, spacing Spacing) {
	gap := func(one int, other int) float64 {
		room := spacing.Node
		if vertices[one].node < 0 || vertices[other].node < 0 {
			room /= 2
		}
		return (vertices[one].across+vertices[other].across)/2 + room
	}
	for _, row := range rows {
		along := 0.0
		for place, vertexIndex := range row {
			if place > 0 {
				along += gap(row[place-1], vertexIndex)
			}
			vertices[vertexIndex].along = along
		}
		for _, vertexIndex := range row {
			vertices[vertexIndex].along -= along / 2
		}
	}
	for round := range rounds {
		down := round%2 == 0
		for step := range rows {
			depth := step
			if !down {
				depth = len(rows) - 1 - step
			}
			row := rows[depth]
			wanted := make([]float64, len(row))
			for place, vertexIndex := range row {
				neighbours := vertices[vertexIndex].before
				if !down {
					neighbours = vertices[vertexIndex].after
				}
				wanted[place] = vertices[vertexIndex].along
				if len(neighbours) > 0 {
					sum := 0.0
					for _, neighbour := range neighbours {
						sum += vertices[neighbour].along
					}
					wanted[place] = sum / float64(len(neighbours))
				}
			}
			// The nearest places to those wanted, from either end: each is
			// apart enough, and so is their average.
			forward := make([]float64, len(row))
			backward := make([]float64, len(row))
			for place := range row {
				forward[place] = wanted[place]
				if place > 0 {
					forward[place] = max(wanted[place], forward[place-1]+gap(row[place-1], row[place]))
				}
			}
			for place := len(row) - 1; place >= 0; place-- {
				backward[place] = wanted[place]
				if place < len(row)-1 {
					backward[place] = min(wanted[place], backward[place+1]-gap(row[place], row[place+1]))
				}
			}
			for place, vertexIndex := range row {
				vertices[vertexIndex].along = (forward[place] + backward[place]) / 2
			}
		}
	}
}

// fit moves everything so the layout starts at 0, 0, and sizes it.
func (layout *Layout) fit() {
	left, top := math.Inf(1), math.Inf(1)
	right, bottom := math.Inf(-1), math.Inf(-1)
	take := func(point Point) {
		left, top = min(left, point.X), min(top, point.Y)
		right, bottom = max(right, point.X), max(bottom, point.Y)
	}
	for _, placed := range layout.Nodes {
		take(Point{X: placed.Box.X, Y: placed.Box.Y})
		take(Point{X: placed.Box.X + placed.Box.Width, Y: placed.Box.Y + placed.Box.Height})
	}
	for _, route := range layout.Edges {
		for _, point := range route.Points {
			take(point)
		}
	}
	for position := range layout.Nodes {
		layout.Nodes[position].Box.X -= left
		layout.Nodes[position].Box.Y -= top
	}
	for _, route := range layout.Edges {
		for position := range route.Points {
			route.Points[position].X -= left
			route.Points[position].Y -= top
		}
	}
	layout.Width, layout.Height = right-left, bottom-top
}
