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
	// clusters are the clusters it is in, the outermost first: a node's,
	// or for a dummy those both ends of its edge are in.
	clusters []int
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
	if spacing.Cluster == 0 {
		spacing.Cluster = DefaultSpacing.Cluster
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
	paths, err := clusterPaths(graph, index)
	if err != nil {
		return Layout{}, err
	}
	if count == 0 {
		return Layout{Edges: make([]Route, len(graph.Edges)), Clusters: make([]PlacedCluster, len(graph.Clusters))}, nil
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
		if graph.Direction.vertical() {
			across, deep = size.Width, size.Height
		}
		vertices[node] = vertex{node: node, layer: layer[node], across: across, deep: deep, clusters: paths[node]}
	}
	chains := make([][]int, len(arcs))
	for position, arc := range arcs {
		if arc.tail == arc.head {
			continue
		}
		chain := []int{arc.tail}
		shared := commonPrefix(paths[arc.tail], paths[arc.head])
		for crossed := layer[arc.tail] + 1; crossed < layer[arc.head]; crossed++ {
			vertices = append(vertices, vertex{node: -1, layer: crossed, clusters: shared})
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
	walked := make([]float64, len(vertices))
	for vertexIndex := range vertices {
		walked[vertexIndex] = float64(walkOrder(vertices, discovered, vertexIndex))
	}
	// Clusters keep one order in every layer, as the walk first found
	// their nodes, so their boxes don't cross.
	rank := make([]float64, len(graph.Clusters))
	for cluster := range rank {
		rank[cluster] = math.Inf(1)
	}
	for node, path := range paths {
		for _, cluster := range path {
			rank[cluster] = min(rank[cluster], float64(discovered[node]))
		}
	}
	for _, row := range rows {
		slices.SortStableFunc(row, func(one int, other int) int { return compare(walked[one], walked[other]) })
		group(vertices, row, walked, rank)
	}
	rows = order(vertices, rows, rank)

	// Laid out left to right, a cluster's label takes room along the
	// layer, above its first node.
	labels := make([]float64, len(graph.Clusters))
	if !graph.Direction.vertical() {
		for position, cluster := range graph.Clusters {
			labels[position] = labelRoom(cluster, measure)
		}
	}
	place(vertices, rows, spacing, labels)
	separate(graph.Clusters, vertices, rows, spacing, labels, rank)

	// An edge's label sits in the first gap it crosses, with room for
	// the edge to show either side: a long label makes its gap deeper,
	// so it isn't hidden by the nodes.
	gaps := make([]float64, len(rows))
	for depth := range gaps {
		gaps[depth] = spacing.Layer
	}
	for position, edge := range graph.Edges {
		chain := chains[position]
		if edge.Label == "" || chain == nil {
			continue
		}
		size := measure(Node{Label: edge.Label})
		deep := size.Width
		if graph.Direction.vertical() {
			deep = size.Height
		}
		first := vertices[chain[0]].layer
		gaps[first] = max(gaps[first], deep+2*labelMargin)
	}

	// Across the layers: each layer as deep as its deepest node.
	middles := make([]float64, len(rows))
	// gapMiddles are the middles of the gaps after each layer.
	gapMiddles := make([]float64, len(rows))
	start := 0.0
	for depth, row := range rows {
		deep := 0.0
		for _, vertexIndex := range row {
			deep = max(deep, vertices[vertexIndex].deep)
		}
		middles[depth] = start + deep/2
		start += deep + gaps[depth]
		gapMiddles[depth] = start - gaps[depth]/2
	}
	at := func(alongLayer float64, acrossLayers float64) Point {
		if graph.Direction.mirrored() {
			acrossLayers = -acrossLayers
		}
		if graph.Direction.vertical() {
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
			centre := at(vertex.along, middles[depth])
			size := measure(graph.Nodes[vertex.node])
			layout.Nodes[vertex.node] = Placed{
				ID:    graph.Nodes[vertex.node].ID,
				Box:   Box{X: centre.X - size.Width/2, Y: centre.Y - size.Height/2, Width: size.Width, Height: size.Height},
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
		// The first stretch's ends, along and across the layers, for the
		// label.
		var alongs, acrosses []float64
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
			alongs, acrosses = append(alongs, vertex.along), append(acrosses, across)
		}
		// The label in the middle of the first gap, on the stretch there.
		middle := gapMiddles[vertices[chain[0]].layer]
		share := 0.5
		if acrosses[1] != acrosses[0] {
			share = (middle - acrosses[0]) / (acrosses[1] - acrosses[0])
		}
		label := at(alongs[0]+share*(alongs[1]-alongs[0]), middle)
		if reversed[position] {
			slices.Reverse(points)
		}
		layout.Edges[position] = Route{Points: points, Reversed: reversed[position], Label: label}
	}
	layout.Clusters = clusterBoxes(graph, paths, layout.Nodes, spacing.Cluster, measure)
	layout.fit()
	return layout, nil
}

var errUnknownNode = errors.New("no such node")

// labelMargin is the edge left showing either side of its label.
const labelMargin = 10.0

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
func order(vertices []vertex, rows [][]int, rank []float64) [][]int {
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
			group(vertices, row, key, rank)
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
func place(vertices []vertex, rows [][]int, spacing Spacing, labels []float64) {
	gap := func(one int, other int) float64 {
		room := spacing.Node
		if vertices[one].node < 0 || vertices[other].node < 0 {
			room /= 2
		}
		// Each side of a cluster's box between them takes its room.
		first, second := vertices[one].clusters, vertices[other].clusters
		shared := len(commonPrefix(first, second))
		room += float64(len(first)-shared+len(second)-shared) * spacing.Cluster
		for _, entered := range second[shared:] {
			room += labels[entered]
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
	for _, cluster := range layout.Clusters {
		if cluster.Box.Width > 0 {
			take(Point{X: cluster.Box.X, Y: cluster.Box.Y})
			take(Point{X: cluster.Box.X + cluster.Box.Width, Y: cluster.Box.Y + cluster.Box.Height})
		}
	}
	for position := range layout.Clusters {
		if layout.Clusters[position].Box.Width > 0 {
			layout.Clusters[position].Box.X -= left
			layout.Clusters[position].Box.Y -= top
		}
	}
	for position := range layout.Nodes {
		layout.Nodes[position].Box.X -= left
		layout.Nodes[position].Box.Y -= top
	}
	for place := range layout.Edges {
		route := &layout.Edges[place]
		for position := range route.Points {
			route.Points[position].X -= left
			route.Points[position].Y -= top
		}
		route.Label.X -= left
		route.Label.Y -= top
	}
	layout.Width, layout.Height = right-left, bottom-top
}

// clusterPaths are, for each node, the clusters it is in, the outermost
// first. A cluster naming a node or a parent that isn't there, two with
// one ID, and parents that come round again are errors.
func clusterPaths(graph Graph, index map[string]int) ([][]int, error) {
	clusterIndex := map[string]int{}
	for position, cluster := range graph.Clusters {
		if _, ok := clusterIndex[cluster.ID]; ok {
			return nil, fmt.Errorf("laying out the graph: two clusters are %q", cluster.ID)
		}
		clusterIndex[cluster.ID] = position
	}
	lineage := make([][]int, len(graph.Clusters))
	for position, cluster := range graph.Clusters {
		path := []int{position}
		for parent := cluster.Parent; parent != ""; parent = graph.Clusters[path[0]].Parent {
			above, ok := clusterIndex[parent]
			if !ok {
				return nil, fmt.Errorf("laying out the graph: cluster %q is in %q: %w", cluster.ID, parent, errUnknownCluster)
			}
			if slices.Contains(path, above) {
				return nil, fmt.Errorf("laying out the graph: cluster %q is inside itself", cluster.ID)
			}
			path = append([]int{above}, path...)
		}
		lineage[position] = path
	}
	paths := make([][]int, len(graph.Nodes))
	for position, cluster := range graph.Clusters {
		for _, id := range cluster.Nodes {
			node, ok := index[id]
			if !ok {
				return nil, fmt.Errorf("laying out the graph: cluster %q holds %q: %w", cluster.ID, id, errUnknownNode)
			}
			if paths[node] == nil {
				paths[node] = lineage[position]
			}
		}
	}
	return paths, nil
}

var errUnknownCluster = errors.New("no such cluster")

// commonPrefix is the clusters two paths share, from the outermost.
func commonPrefix(one []int, other []int) []int {
	shared := 0
	for shared < len(one) && shared < len(other) && one[shared] == other[shared] {
		shared++
	}
	return one[:shared:shared]
}

// group sorts a layer, sorted by key, again so each cluster's vertices
// sit together: a cluster goes where its vertices' keys are on average,
// among the vertices and clusters beside it, and the same inside it.
// Clusters side by side keep the order of their ranks: they swap their
// places, not cross.
func group(vertices []vertex, row []int, key []float64, rank []float64) {
	clustered := false
	for _, vertexIndex := range row {
		if len(vertices[vertexIndex].clusters) > 0 {
			clustered = true
			break
		}
	}
	if !clustered {
		return
	}
	// The average key of the vertices in each cluster at each depth, by
	// the path to it.
	type average struct {
		sum   float64
		count int
	}
	averages := map[string]*average{}
	name := func(path []int) string { return fmt.Sprint(path) }
	for _, vertexIndex := range row {
		path := vertices[vertexIndex].clusters
		for depth := 1; depth <= len(path); depth++ {
			found := averages[name(path[:depth])]
			if found == nil {
				found = &average{}
				averages[name(path[:depth])] = found
			}
			found.sum += key[vertexIndex]
			found.count++
		}
	}
	// Siblings, clusters in one place, take the averages among them in the
	// order of their ranks.
	siblings := map[string][][]int{}
	for _, vertexIndex := range row {
		path := vertices[vertexIndex].clusters
		for depth := 1; depth <= len(path); depth++ {
			prefix := name(path[:depth-1])
			if !slices.ContainsFunc(siblings[prefix], func(other []int) bool { return slices.Equal(other, path[:depth]) }) {
				siblings[prefix] = append(siblings[prefix], path[:depth])
			}
		}
	}
	for _, paths := range siblings {
		if len(paths) < 2 {
			continue
		}
		var values []float64
		for _, path := range paths {
			found := averages[name(path)]
			values = append(values, found.sum/float64(found.count))
		}
		slices.Sort(values)
		slices.SortStableFunc(paths, func(one []int, other []int) int {
			return compare(rank[one[len(one)-1]], rank[other[len(other)-1]])
		})
		for place, path := range paths {
			*averages[name(path)] = average{sum: values[place], count: 1}
		}
	}
	// What a vertex is at a depth: a cluster it is in, or itself.
	at := func(vertexIndex int, depth int) (float64, int) {
		path := vertices[vertexIndex].clusters
		if depth < len(path) {
			found := averages[name(path[:depth+1])]
			return found.sum / float64(found.count), path[depth]
		}
		return key[vertexIndex], -1 - vertexIndex
	}
	slices.SortStableFunc(row, func(one int, other int) int {
		for depth := 0; ; depth++ {
			oneKey, oneIs := at(one, depth)
			otherKey, otherIs := at(other, depth)
			if oneIs == otherIs {
				continue // the same cluster: look inside it
			}
			if compared := compare(oneKey, otherKey); compared != 0 {
				return compared
			}
			return oneIs - otherIs
		}
	})
}

// clusterBoxes are the boxes around each cluster's nodes and the clusters
// inside it, with room around them and for the label on top; the inner
// ones first, so the outer hold them.
func clusterBoxes(graph Graph, paths [][]int, nodes []Placed, room float64, measure func(node Node) Size) []PlacedCluster {
	boxes := make([]PlacedCluster, len(graph.Clusters))
	depth := make([]int, len(graph.Clusters))
	for position := range graph.Clusters {
		boxes[position].ID = graph.Clusters[position].ID
		for parent := graph.Clusters[position].Parent; parent != ""; depth[position]++ {
			parent = graph.Clusters[slices.IndexFunc(graph.Clusters, func(cluster Cluster) bool { return cluster.ID == parent })].Parent
		}
	}
	inner := make([]int, len(graph.Clusters))
	for position := range inner {
		inner[position] = position
	}
	slices.SortStableFunc(inner, func(one int, other int) int { return depth[other] - depth[one] })
	for _, position := range inner {
		var bound *Box
		take := func(box Box) {
			if bound == nil {
				bound = &box
				return
			}
			right, bottom := max(bound.X+bound.Width, box.X+box.Width), max(bound.Y+bound.Height, box.Y+box.Height)
			bound.X, bound.Y = min(bound.X, box.X), min(bound.Y, box.Y)
			bound.Width, bound.Height = right-bound.X, bottom-bound.Y
		}
		for node, path := range paths {
			if slices.Contains(path, position) {
				take(nodes[node].Box)
			}
		}
		for child, cluster := range graph.Clusters {
			if cluster.Parent == graph.Clusters[position].ID && boxes[child].Box.Width > 0 {
				take(boxes[child].Box)
			}
		}
		if bound == nil {
			continue
		}
		label := labelRoom(graph.Clusters[position], measure)
		boxes[position].Box = Box{
			X: bound.X - room, Y: bound.Y - room - label,
			Width: bound.Width + 2*room, Height: bound.Height + 2*room + label,
		}
	}
	return boxes
}

// labelRoom is the room a cluster's label takes at the top of its box.
func labelRoom(cluster Cluster, measure func(node Node) Size) float64 {
	if cluster.Label == "" {
		return 0
	}
	return measure(Node{Label: cluster.Label}).Height
}

// separate moves clusters side by side apart: a cluster's box spans its
// layers, so each cluster is pushed clear of the whole of the one before
// it, in every layer, with what follows it in each layer. Inner clusters
// first, so the outer ones hold them as moved.
func separate(clusters []Cluster, vertices []vertex, rows [][]int, spacing Spacing, labels []float64, rank []float64) {
	if len(clusters) == 0 {
		return
	}
	depth := make([]int, len(clusters))
	byID := map[string]int{}
	for position, cluster := range clusters {
		byID[cluster.ID] = position
	}
	for position := range clusters {
		for parent := clusters[position].Parent; parent != ""; parent = clusters[byID[parent]].Parent {
			depth[position]++
		}
	}
	// Sibling lists by parent, the deepest first.
	siblings := map[string][]int{}
	var parents []string
	for position, cluster := range clusters {
		if _, ok := siblings[cluster.Parent]; !ok {
			parents = append(parents, cluster.Parent)
		}
		siblings[cluster.Parent] = append(siblings[cluster.Parent], position)
	}
	parentDepth := func(parent string) int {
		if parent == "" {
			return -1
		}
		return depth[byID[parent]]
	}
	slices.SortStableFunc(parents, func(one string, other string) int { return parentDepth(other) - parentDepth(one) })
	// A member's reach past its node, to its cluster's side at a depth:
	// the room of each box between, and on the near side the labels.
	reach := func(vertexIndex int, level int) float64 {
		return float64(len(vertices[vertexIndex].clusters)-level) * spacing.Cluster
	}
	for _, parent := range parents {
		list := slices.Clone(siblings[parent])
		slices.SortStableFunc(list, func(one int, other int) int { return compare(rank[one], rank[other]) })
		for step := 1; step < len(list); step++ {
			before, after := list[step-1], list[step]
			level := depth[after]
			right := math.Inf(-1)
			for vertexIndex, vertex := range vertices {
				if level < len(vertex.clusters) && vertex.clusters[level] == before {
					right = max(right, vertex.along+vertex.across/2+reach(vertexIndex, level))
				}
			}
			if math.IsInf(right, -1) {
				continue
			}
			for _, row := range rows {
				first := slices.IndexFunc(row, func(vertexIndex int) bool {
					path := vertices[vertexIndex].clusters
					return level < len(path) && path[level] == after
				})
				if first < 0 {
					continue
				}
				vertex := vertices[row[first]]
				left := vertex.along - vertex.across/2 - reach(row[first], level)
				for _, entered := range vertex.clusters[level:] {
					left -= labels[entered]
				}
				if shift := right + spacing.Node - left; shift > 0 {
					for _, vertexIndex := range row[first:] {
						vertices[vertexIndex].along += shift
					}
				}
			}
		}
	}
}
