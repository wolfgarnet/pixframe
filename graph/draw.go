package graph

import (
	"fmt"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/chart"
)

// The room inside a node, around its text, and its corners' radius, at
// scale 1; the band is its group's colour along its left side.
const (
	padAcross = 10
	padDown   = 6
	band      = 4
	radius    = 6
)

// measure is a node's size: its label's lines and detail, one under the
// other, with room around them, in its shape.
func (view *View) measure(node Node) Size {
	scale := view.kit.Factor()
	face := *view.face
	width, height := textSize(node, face)
	switch node.Shape {
	case Square:
		width, height = width+2*padAcross*scale, height+2*padDown*scale
	case Stadium:
		height += 2 * padDown * scale
		width += height
	case Circle:
		width = math.Hypot(width, height) + 2*padDown*scale
		height = width
	case Diamond:
		// A rhombus 1.5 times as wide and 3 times as tall as the text holds
		// it at its corners.
		width, height = 1.5*(width+padDown*scale), 3*(height+padDown*scale/2)
	default:
		width, height = width+(2*padAcross+band)*scale, height+2*padDown*scale
	}
	return Size{Width: math.Ceil(width), Height: math.Ceil(height)}
}

// textSize is the room a node's text takes: its label's lines, then its
// detail.
func textSize(node Node, face text.Face) (float64, float64) {
	lines := textLines(node)
	width := 0.0
	for _, line := range lines {
		width = max(width, text.Advance(line, face))
	}
	return width, float64(len(lines)) * lineHeight(face)
}

// textLines are a node's label's lines, then its detail, if any.
func textLines(node Node) []string {
	lines := strings.Split(node.Label, "\n")
	if node.Detail != "" {
		lines = append(lines, node.Detail)
	}
	return lines
}

func lineHeight(face text.Face) float64 {
	metrics := face.Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent + metrics.HLineGap)
}

// colours are the groups' colours.
func (view *View) colours() []color.Color {
	if view.Colours != nil {
		if own := view.Colours(); len(own) > 0 {
			return own
		}
	}
	return chart.Palette(view.kit.Theme, view.kit.Theme.Background)
}

// faceAt is the text face at the zoom: the face's own size scaled, so
// text stays sharp, where it is a face whose size can be changed.
func (view *View) faceAt(zoom float64) text.Face {
	if zoom == 1 {
		return *view.face
	}
	if face, ok := view.scaled[zoom]; ok {
		return *face
	}
	var scaled text.Face = *view.face
	if goFace, ok := scaled.(*text.GoTextFace); ok {
		copied := *goFace
		copied.Size *= zoom
		scaled = &copied
	}
	if len(view.scaled) > 32 {
		clear(view.scaled) // zoomed through many sizes: start again
	}
	view.scaled[zoom] = &scaled
	return scaled
}

// Render is part of ebitenui's widget interface: the edges, then the
// nodes over them, inside the widget.
func (view *View) Render(screen *ebiten.Image) {
	view.widget.Render(screen)
	rect := view.widget.Rect
	if rect.Empty() {
		return
	}
	canvas := screen.SubImage(rect).(*ebiten.Image)
	theme := view.kit.Theme
	if view.problem != "" || len(view.laid.Nodes) == 0 {
		message := view.problem
		if message == "" {
			message = "Nothing to show"
		}
		view.options.GeoM.Reset()
		view.options.GeoM.Translate(float64(rect.Min.X)+16*view.kit.Factor(), float64(rect.Min.Y)+16*view.kit.Factor())
		view.options.ColorScale.Reset()
		view.options.ColorScale.ScaleWithColor(theme.Dim)
		text.Draw(canvas, message, *view.face, &view.options)
		return
	}
	near := view.near()
	view.drawClusters(canvas)
	for place := range view.laid.Edges {
		view.drawEdge(canvas, place, near)
	}
	palette := view.colours()
	for place := range view.laid.Nodes {
		view.drawNode(canvas, place, near, palette)
	}
	// Labels last: one that reaches a node stays readable.
	for place := range view.laid.Edges {
		view.drawEdgeLabel(canvas, place, near)
	}
	view.tip.Draw(view.kit, view.clock())
}

// near is what stands out while a node is hovered or picked: it, its
// edges and the nodes at their other ends; nil when none is.
func (view *View) near() map[string]bool {
	about := view.hovered
	if about == "" && view.keyed {
		about = view.picked
	}
	if about == "" {
		return nil
	}
	near := map[string]bool{about: true}
	for _, edge := range view.graph.Edges {
		if edge.From == about {
			near[edge.To] = true
		}
		if edge.To == about {
			near[edge.From] = true
		}
	}
	return near
}

// faded is a colour less strong, for what doesn't stand out.
func faded(colour color.Color, share float64) color.Color {
	red, green, blue, alpha := colour.RGBA()
	return color.RGBA64{
		R: uint16(float64(red) * share), G: uint16(float64(green) * share),
		B: uint16(float64(blue) * share), A: uint16(float64(alpha) * share),
	}
}

// edgeColour is an edge's colour: the accent for the hovered node's or
// the edge hovered, dimmed for the rest while something is.
func (view *View) edgeColour(place int, near map[string]bool) (color.Color, bool) {
	theme := view.kit.Theme
	edge := view.graph.Edges[place]
	about := view.hovered
	if about == "" && view.keyed {
		about = view.picked
	}
	switch {
	case place == view.hoveredEdge, about != "" && (edge.From == about || edge.To == about):
		return theme.Accent, true
	case near != nil || view.hoveredEdge >= 0:
		return faded(theme.Dim, 0.35), false
	}
	return theme.Dim, false
}

// drawEdge draws an edge: a smooth curve through its route's points and
// an arrow at its end.
func (view *View) drawEdge(canvas *ebiten.Image, place int, near map[string]bool) {
	route := view.laid.Edges[place]
	edge := view.graph.Edges[place]
	colour, strong := view.edgeColour(place, near)
	scale := view.kit.Factor()
	width := 1.5 * scale * min(1, max(0.6, view.zoom))
	if strong {
		width *= 1.6
	}
	if edge.Thick {
		width *= 2
	}
	if route.Self {
		view.drawLoop(canvas, edge.From, colour, width)
		return
	}
	if len(route.Points) < 2 {
		return
	}
	points := make([]Point, len(route.Points))
	for index, point := range route.Points {
		points[index] = view.toScreen(point)
	}
	if edge.Dashed {
		dashes(&view.path, points, 6*scale, 4*scale)
	} else {
		view.path.Reset()
		smooth(&view.path, points)
	}
	view.stroke(canvas, colour, width)
	// The arrow: along the last stretch, its tip on the node's side.
	if !edge.Bare {
		end, from := points[len(points)-1], points[len(points)-2]
		angle := math.Atan2(end.Y-from.Y, end.X-from.X)
		size := 7 * scale * min(1, max(0.6, view.zoom))
		if edge.Thick {
			size *= 1.3
		}
		view.path.Reset()
		view.path.MoveTo(float32(end.X), float32(end.Y))
		for _, turn := range []float64{math.Pi * 5 / 6, -math.Pi * 5 / 6} {
			view.path.LineTo(float32(end.X+size*math.Cos(angle+turn)), float32(end.Y+size*math.Sin(angle+turn)))
		}
		view.path.Close()
		view.fill(canvas, colour)
	}
}

// drawEdgeLabel draws an edge's label where the layout put it, on the
// background so the edge under it doesn't cross the words.
func (view *View) drawEdgeLabel(canvas *ebiten.Image, place int, near map[string]bool) {
	route := view.laid.Edges[place]
	edge := view.graph.Edges[place]
	if edge.Label == "" || route.Self || len(route.Points) < 2 || view.zoom < fitLeast {
		return
	}
	colour, _ := view.edgeColour(place, near)
	scale := view.kit.Factor()
	middle := view.toScreen(route.Label)
	face := view.faceAt(view.zoom)
	width := text.Advance(edge.Label, face)
	height := lineHeight(face)
	view.path.Reset()
	rounded(&view.path, Box{X: middle.X - width/2 - 3*scale, Y: middle.Y - height/2, Width: width + 6*scale, Height: height}, 3*scale)
	view.fill(canvas, view.kit.Theme.Background)
	view.drawText(canvas, edge.Label, face, middle.X-width/2, middle.Y-height/2, colour)
}

// smooth adds a curve through points: straight from the first, then
// bending at each point between, by a quadratic curve to the middle of
// the next stretch, and straight to the last.
func smooth(path *vector.Path, points []Point) {
	path.MoveTo(float32(points[0].X), float32(points[0].Y))
	for index := 1; index < len(points)-1; index++ {
		next := points[index+1]
		middle := Point{X: (points[index].X + next.X) / 2, Y: (points[index].Y + next.Y) / 2}
		if index == len(points)-2 {
			middle = next
		}
		path.QuadTo(float32(points[index].X), float32(points[index].Y), float32(middle.X), float32(middle.Y))
	}
	last := points[len(points)-1]
	path.LineTo(float32(last.X), float32(last.Y))
}

// dashes adds dashes along the straight stretches between points.
func dashes(path *vector.Path, points []Point, dash float64, gap float64) {
	path.Reset()
	drawing, left := true, dash
	for index := 1; index < len(points); index++ {
		from, to := points[index-1], points[index]
		length := math.Hypot(to.X-from.X, to.Y-from.Y)
		done := 0.0
		for done < length {
			step := min(left, length-done)
			if drawing {
				startX := from.X + (to.X-from.X)*done/length
				startY := from.Y + (to.Y-from.Y)*done/length
				path.MoveTo(float32(startX), float32(startY))
				path.LineTo(float32(from.X+(to.X-from.X)*(done+step)/length), float32(from.Y+(to.Y-from.Y)*(done+step)/length))
			}
			done += step
			left -= step
			if left <= 0 {
				drawing = !drawing
				left = dash
				if !drawing {
					left = gap
				}
			}
		}
	}
}

// drawLoop draws an edge from a node to itself: a loop over its top.
func (view *View) drawLoop(canvas *ebiten.Image, node string, colour color.Color, width float64) {
	place, ok := view.placeOf[node]
	if !ok {
		return
	}
	box := view.laid.Nodes[place].Box
	corner := view.toScreen(Point{X: box.X + box.Width*0.75, Y: box.Y})
	size := 8 * view.kit.Factor() * view.zoom
	view.path.Reset()
	view.path.Arc(float32(corner.X), float32(corner.Y-size*0.6), float32(size), math.Pi*0.85, math.Pi*0.15, vector.Clockwise)
	view.stroke(canvas, colour, width)
}

// drawNode draws a node: a rounded box with its group's band, its label
// and detail, a chip with the count cut, and its mark when it is the
// centre, hovered or picked.
func (view *View) drawNode(canvas *ebiten.Image, place int, near map[string]bool, palette []color.Color) {
	theme := view.kit.Theme
	node := view.graph.Nodes[place]
	laid := view.laid.Nodes[place]
	scale := view.kit.Factor() * view.zoom
	topLeft := view.toScreen(Point{X: laid.Box.X, Y: laid.Box.Y})
	box := Box{X: topLeft.X, Y: topLeft.Y, Width: laid.Box.Width * view.zoom, Height: laid.Box.Height * view.zoom}
	group := palette[((node.Group%len(palette))+len(palette))%len(palette)]
	share := 1.0
	if near != nil && !near[node.ID] {
		share = 0.4
	}
	view.path.Reset()
	outline(&view.path, box, node.Shape, radius*scale)
	view.fill(canvas, theme.HeaderBackground)
	if node.Shape == Rounded {
		view.fill(canvas, faded(group, 0.14*share))
		// The band: the box's left side, in the group's colour.
		view.path.Reset()
		rounded(&view.path, Box{X: box.X, Y: box.Y, Width: band*scale + radius*scale, Height: box.Height}, radius*scale)
		view.fill(canvas, faded(group, share))
		view.path.Reset()
		view.path.MoveTo(float32(box.X+band*scale), float32(box.Y))
		view.path.LineTo(float32(box.X+band*scale+radius*scale+1), float32(box.Y))
		view.path.LineTo(float32(box.X+band*scale+radius*scale+1), float32(box.Y+box.Height))
		view.path.LineTo(float32(box.X+band*scale), float32(box.Y+box.Height))
		view.path.Close()
		view.fill(canvas, theme.HeaderBackground)
		view.fill(canvas, faded(group, 0.14*share))
	} else {
		// No band in other shapes: the group's colour tints the whole.
		view.fill(canvas, faded(group, 0.22*share))
	}

	border, width := faded(theme.Dim, 0.5*share), 1.0*view.kit.Factor()
	if node.Shape != Rounded {
		border = faded(group, 0.8*share)
	}
	switch {
	case node.ID == view.hovered, node.ID == view.picked:
		border, width = theme.Accent, 2*view.kit.Factor()
	case node.ID == view.graph.Centre:
		border, width = faded(theme.Accent, share), 2*view.kit.Factor()
	}
	view.path.Reset()
	outline(&view.path, box, node.Shape, radius*scale)
	view.stroke(canvas, border, width)

	face := view.faceAt(view.zoom)
	lines := textLines(node)
	labelLines := len(lines)
	if node.Detail != "" {
		labelLines--
	}
	height := lineHeight(face)
	left := box.X + (band+padAcross)*scale
	top := box.Y + padDown*scale
	if node.Shape != Rounded {
		top = box.Y + (box.Height-float64(len(lines))*height)/2
	}
	for index, line := range lines {
		colour := faded(theme.Text, max(share, 0.55))
		if index >= labelLines {
			colour = faded(theme.Dim, share)
		}
		if node.Shape != Rounded {
			left = box.X + (box.Width-text.Advance(line, face))/2
		}
		view.drawText(canvas, line, face, left, top+float64(index)*height, colour)
	}
	if node.Cut > 0 {
		label := fmt.Sprintf("+%d", node.Cut)
		width := text.Advance(label, face) + 8*scale
		height := lineHeight(face)
		chip := Box{X: box.X + box.Width - width/2, Y: box.Y - height/2, Width: width, Height: height}
		view.path.Reset()
		rounded(&view.path, chip, height/2)
		view.fill(canvas, faded(theme.Dim, share))
		view.drawText(canvas, label, face, chip.X+4*scale, chip.Y, theme.Background)
	}
}

// outline adds a node's shape in a box to a path.
func outline(path *vector.Path, box Box, shape Shape, corner float64) {
	switch shape {
	case Square:
		rounded(path, box, 0)
	case Stadium:
		rounded(path, box, box.Height/2)
	case Circle:
		centre := box.Centre()
		path.Arc(float32(centre.X), float32(centre.Y), float32(min(box.Width, box.Height)/2), 0, 2*math.Pi, vector.Clockwise)
		path.Close()
	case Diamond:
		centre := box.Centre()
		path.MoveTo(float32(centre.X), float32(box.Y))
		path.LineTo(float32(box.X+box.Width), float32(centre.Y))
		path.LineTo(float32(centre.X), float32(box.Y+box.Height))
		path.LineTo(float32(box.X), float32(centre.Y))
		path.Close()
	default:
		rounded(path, box, corner)
	}
}

// drawClusters draws the clusters' boxes, the outer ones first, with
// their labels at their top.
func (view *View) drawClusters(canvas *ebiten.Image) {
	theme := view.kit.Theme
	scale := view.kit.Factor() * view.zoom
	face := view.faceAt(view.zoom)
	for _, place := range view.clusterOrder {
		laid := view.laid.Clusters[place]
		if laid.Box.Width == 0 {
			continue
		}
		topLeft := view.toScreen(Point{X: laid.Box.X, Y: laid.Box.Y})
		box := Box{X: topLeft.X, Y: topLeft.Y, Width: laid.Box.Width * view.zoom, Height: laid.Box.Height * view.zoom}
		view.path.Reset()
		rounded(&view.path, box, radius*scale)
		view.fill(canvas, faded(theme.Dim, 0.08))
		view.stroke(canvas, faded(theme.Dim, 0.45), view.kit.Factor())
		view.drawText(canvas, view.graph.Clusters[place].Label, face, box.X+padAcross*scale, box.Y+padDown*scale*0.6, theme.Dim)
	}
}

// rounded adds a box with rounded corners to a path.
func rounded(path *vector.Path, box Box, corner float64) {
	corner = min(corner, box.Width/2, box.Height/2)
	left, top := float32(box.X), float32(box.Y)
	right, bottom := float32(box.X+box.Width), float32(box.Y+box.Height)
	size := float32(corner)
	path.MoveTo(left+size, top)
	path.LineTo(right-size, top)
	path.ArcTo(right, top, right, top+size, size)
	path.LineTo(right, bottom-size)
	path.ArcTo(right, bottom, right-size, bottom, size)
	path.LineTo(left+size, bottom)
	path.ArcTo(left, bottom, left, bottom-size, size)
	path.LineTo(left, top+size)
	path.ArcTo(left, top, left+size, top, size)
	path.Close()
}

func (view *View) fill(canvas *ebiten.Image, colour color.Color) {
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(colour)
	vector.FillPath(canvas, &view.path, nil, options)
}

func (view *View) stroke(canvas *ebiten.Image, colour color.Color, width float64) {
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(colour)
	vector.StrokePath(canvas, &view.path, &vector.StrokeOptions{
		Width: float32(width), LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound,
	}, options)
}

func (view *View) drawText(canvas *ebiten.Image, value string, face text.Face, left float64, top float64, colour color.Color) {
	if strings.TrimSpace(value) == "" {
		return
	}
	view.options.GeoM.Reset()
	view.options.GeoM.Translate(math.Round(left), math.Round(top))
	view.options.ColorScale.Reset()
	view.options.ColorScale.ScaleWithColor(colour)
	text.Draw(canvas, value, face, &view.options)
}
