package graph

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"slices"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/widgets"
)

// View is the widget that shows a graph. Make it with New, give it a
// graph with SetGraph, and register it on the window. It lays the graph
// out, fits it in, and follows the mouse and the keys: a drag pans, Ctrl
// and the wheel zoom, a node clicked or picked by the arrows is told to
// the app.
type View struct {
	// OnClick is a click on a node, or Enter on the one picked; OnDoubleClick
	// a double click, after the click; OnHover the node the mouse comes
	// onto, "" as it leaves them.
	OnClick       func(node string)
	OnDoubleClick func(node string)
	OnHover       func(node string)
	// Colours gives the groups' colours; nil takes the chart's palette for
	// the theme.
	Colours func() []color.Color
	// IgnoreKeys leaves the keys to others.
	IgnoreKeys bool
	// Embedded is a view inside a page that scrolls: the wheel alone is
	// left to the page, Ctrl+wheel still zooms, and a new size fits the
	// graph in again.
	Embedded bool

	window *pixframe.Window
	widget *widget.Widget
	kit    widgets.Kit
	face   *text.Face

	graph   Graph
	laid    Layout
	problem string
	// groupOf is each node's place in the graph, by its ID.
	placeOf map[string]int
	// clusterOrder are the clusters' places, outer first, to draw.
	clusterOrder []int

	// zoom scales the layout, and offset is where its 0, 0 is from the
	// widget's top left. fitPending fits it once the widget has a size.
	zoom       float64
	offset     Point
	fitPending bool

	hovered     string
	hoveredEdge int
	// picked is the node the keys are on, or last clicked.
	picked string
	// mouse is where the mouse was last; keyed says the pick was made by
	// keys, so the mouse leaves it until it moves.
	mouse stdimage.Point
	keyed bool
	// pressing says the button went down on the graph, at pressedAt;
	// dragging that it moved since, panning, last at dragFrom.
	pressing, dragging  bool
	pressedAt, dragFrom stdimage.Point
	lastClick           time.Time
	lastClickAt         stdimage.Point
	now                 func() time.Time

	tip     widgets.Tip
	path    vector.Path
	scaled  map[float64]*text.Face
	options text.DrawOptions
}

// Zoom's bounds, and the least a new graph is shrunk to fit: below it, the
// graph is shown about its centre at that zoom instead.
const (
	zoomLeast = 0.2
	zoomMost  = 3
	fitLeast  = 0.6
)

// New makes a graph's view, with nothing to show yet.
func New(kit widgets.Kit) *View {
	return &View{
		widget:      widget.NewWidget(),
		kit:         kit,
		face:        kit.TextFace(),
		zoom:        1,
		hoveredEdge: -1,
		scaled:      map[float64]*text.Face{},
	}
}

// SetGraph shows a graph, laid out again. A graph with the centre of the
// one before keeps that centre where it was on the screen, as when the
// app shows more or less around it; another fits the view.
func (view *View) SetGraph(graph Graph) {
	before, hadCentre := view.screenOf(view.graph.Centre)
	same := hadCentre && graph.Centre == view.graph.Centre
	view.graph = graph
	view.placeOf = make(map[string]int, len(graph.Nodes))
	for place, node := range graph.Nodes {
		view.placeOf[node.ID] = place
	}
	view.problem = ""
	view.clusterOrder = outerFirst(graph.Clusters)
	factor := view.kit.Factor()
	laid, err := Lay(graph, view.measure, Spacing{Layer: DefaultSpacing.Layer * factor, Node: DefaultSpacing.Node * factor, Cluster: DefaultSpacing.Cluster * factor})
	if err != nil {
		view.problem, laid = err.Error(), Layout{}
	}
	view.laid = laid
	view.hovered, view.hoveredEdge = "", -1
	if _, ok := view.placeOf[view.picked]; !ok {
		view.picked = ""
	}
	if after, ok := view.screenOf(graph.Centre); same && ok {
		view.offset.X += before.X - after.X
		view.offset.Y += before.Y - after.Y
		return
	}
	view.fitPending = true
	view.Fit()
}

// outerFirst are the clusters' places, each after the one it is in, so
// the outer boxes are drawn under the inner.
func outerFirst(clusters []Cluster) []int {
	depth := make([]int, len(clusters))
	order := make([]int, len(clusters))
	for place, cluster := range clusters {
		order[place] = place
		seen := map[string]bool{cluster.ID: true}
		for parent := cluster.Parent; parent != "" && !seen[parent]; depth[place]++ {
			seen[parent] = true
			found := slices.IndexFunc(clusters, func(other Cluster) bool { return other.ID == parent })
			if found < 0 {
				break
			}
			parent = clusters[found].Parent
		}
	}
	slices.SortStableFunc(order, func(one int, other int) int { return depth[one] - depth[other] })
	return order
}

// Graph is the graph shown; Layout how it is laid out.
func (view *View) Graph() Graph   { return view.graph }
func (view *View) Layout() Layout { return view.laid }

// Problem says why the graph can't be shown, "" when it can.
func (view *View) Problem() string { return view.problem }

// Register has the window show the hand over a node, and gives the view
// Escape for a pick made by keys.
func (view *View) Register(window *pixframe.Window) {
	view.window = window
	window.AddCursor(view.CursorAt)
	window.AddEscape(view.Escape)
}

// Escape lets go of a node picked by keys.
func (view *View) Escape() bool {
	if !view.keyed || view.picked == "" {
		return false
	}
	view.picked, view.keyed = "", false
	return true
}

// CursorAt is the hand over a node.
func (view *View) CursorAt(point stdimage.Point) pixframe.Cursor {
	if point.In(view.widget.Rect) && view.NodeAt(point) != "" {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

// Actions are the view's own: fit the graph in, zoom in and out. Their
// keys are the app's to give.
func (view *View) Actions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "Fit the graph in", Run: view.Fit},
		{Name: "Zoom in", Run: func() { view.ZoomAt(view.middle(), 1.25) }},
		{Name: "Zoom out", Run: func() { view.ZoomAt(view.middle(), 0.8) }},
	}
}

// GetWidget is part of ebitenui's widget interface.
func (view *View) GetWidget() *widget.Widget { return view.widget }

// SetLocation is part of ebitenui's widget interface: a fit asked for
// before the view had a size happens once it has one.
func (view *View) SetLocation(rect stdimage.Rectangle) {
	resized := rect.Size() != view.widget.Rect.Size()
	view.widget.Rect = rect
	if view.fitPending || (view.Embedded && resized) {
		view.Fit()
	}
}

// PreferredSize is part of ebitenui's widget interface: as large as the
// layout makes it.
func (view *View) PreferredSize() (int, int) { return 0, 0 }

// Validate is part of ebitenui's widget interface.
func (view *View) Validate() {}

// Zoom is how much the layout is scaled.
func (view *View) Zoom() float64 { return view.zoom }

// Fit shows the whole graph, at its size or smaller. When that would make
// it too small to read, it shows the centre (or the middle) at the least
// zoom that reads, instead.
func (view *View) Fit() {
	rect := view.widget.Rect
	if rect.Empty() {
		view.fitPending = true
		return
	}
	view.fitPending = false
	if view.laid.Width == 0 && view.laid.Height == 0 {
		view.zoom, view.offset = 1, Point{}
		return
	}
	margin := 16 * view.kit.Factor()
	room := Point{X: float64(rect.Dx()) - 2*margin, Y: float64(rect.Dy()) - 2*margin}
	view.zoom = min(1, room.X/view.laid.Width, room.Y/view.laid.Height)
	focus := Point{X: view.laid.Width / 2, Y: view.laid.Height / 2}
	if view.zoom < fitLeast {
		view.zoom = fitLeast
		if place, ok := view.placeOf[view.graph.Centre]; ok {
			focus = view.laid.Nodes[place].Box.Centre()
		}
	}
	view.offset = Point{X: float64(rect.Dx())/2 - focus.X*view.zoom, Y: float64(rect.Dy())/2 - focus.Y*view.zoom}
}

// ZoomAt scales the graph by factor about a point on the screen, which
// stays where it is.
func (view *View) ZoomAt(point stdimage.Point, factor float64) {
	zoom := min(zoomMost, max(zoomLeast, view.zoom*factor))
	at := view.toLayout(point)
	view.zoom = zoom
	view.offset.X = float64(point.X-view.widget.Rect.Min.X) - at.X*zoom
	view.offset.Y = float64(point.Y-view.widget.Rect.Min.Y) - at.Y*zoom
}

// Pan moves the graph by pixels on the screen.
func (view *View) Pan(byX float64, byY float64) {
	view.offset.X += byX
	view.offset.Y += byY
}

// middle is the middle of the widget, on the screen.
func (view *View) middle() stdimage.Point {
	rect := view.widget.Rect
	return stdimage.Pt((rect.Min.X+rect.Max.X)/2, (rect.Min.Y+rect.Max.Y)/2)
}

// toLayout is where a point on the screen is in the layout.
func (view *View) toLayout(point stdimage.Point) Point {
	return Point{
		X: (float64(point.X-view.widget.Rect.Min.X) - view.offset.X) / view.zoom,
		Y: (float64(point.Y-view.widget.Rect.Min.Y) - view.offset.Y) / view.zoom,
	}
}

// toScreen is where a point of the layout is on the screen.
func (view *View) toScreen(point Point) Point {
	return Point{
		X: float64(view.widget.Rect.Min.X) + view.offset.X + point.X*view.zoom,
		Y: float64(view.widget.Rect.Min.Y) + view.offset.Y + point.Y*view.zoom,
	}
}

// screenOf is where a node's centre is on the screen, false for no such
// node.
func (view *View) screenOf(node string) (Point, bool) {
	place, ok := view.placeOf[node]
	if !ok || place >= len(view.laid.Nodes) {
		return Point{}, false
	}
	return view.toScreen(view.laid.Nodes[place].Box.Centre()), true
}

// NodeAt is the node at a point on the screen, "" for none.
func (view *View) NodeAt(point stdimage.Point) string {
	at := view.toLayout(point)
	for _, placed := range view.laid.Nodes {
		if placed.Box.Contains(at) {
			return placed.ID
		}
	}
	return ""
}

// EdgeAt is the edge near a point on the screen, by its place in the
// graph, -1 for none. Near is within a few pixels of its route.
func (view *View) EdgeAt(point stdimage.Point) int {
	at := view.toLayout(point)
	reach := 5 * view.kit.Factor() / view.zoom
	best, nearest := -1, reach
	for place, route := range view.laid.Edges {
		for step := 1; step < len(route.Points); step++ {
			if distance := toSegment(at, route.Points[step-1], route.Points[step]); distance <= nearest {
				best, nearest = place, distance
			}
		}
	}
	return best
}

// toSegment is how far a point is from a line segment.
func toSegment(point Point, from Point, to Point) float64 {
	alongX, alongY := to.X-from.X, to.Y-from.Y
	length := alongX*alongX + alongY*alongY
	share := 0.0
	if length > 0 {
		share = max(0, min(1, ((point.X-from.X)*alongX+(point.Y-from.Y)*alongY)/length))
	}
	return math.Hypot(point.X-(from.X+share*alongX), point.Y-(from.Y+share*alongY))
}

// Hovered is the node the mouse is on, "" for none; Picked the node the
// keys are on or last clicked.
func (view *View) Hovered() string { return view.hovered }
func (view *View) Picked() string  { return view.picked }

// Pick moves the pick to a node, panning to show it.
func (view *View) Pick(node string) {
	if _, ok := view.placeOf[node]; !ok {
		return
	}
	view.picked = node
	view.show(node)
}

// show pans the least that shows a node whole.
func (view *View) show(node string) {
	place := view.placeOf[node]
	box := view.laid.Nodes[place].Box
	rect := view.widget.Rect
	topLeft := view.toScreen(Point{X: box.X, Y: box.Y})
	bottomRight := view.toScreen(Point{X: box.X + box.Width, Y: box.Y + box.Height})
	margin := 8 * view.kit.Factor()
	switch {
	case topLeft.X < float64(rect.Min.X)+margin:
		view.offset.X += float64(rect.Min.X) + margin - topLeft.X
	case bottomRight.X > float64(rect.Max.X)-margin:
		view.offset.X -= bottomRight.X - (float64(rect.Max.X) - margin)
	}
	switch {
	case topLeft.Y < float64(rect.Min.Y)+margin:
		view.offset.Y += float64(rect.Min.Y) + margin - topLeft.Y
	case bottomRight.Y > float64(rect.Max.Y)-margin:
		view.offset.Y -= bottomRight.Y - (float64(rect.Max.Y) - margin)
	}
}

// Update is part of ebitenui's widget interface. While an overlay has the
// keys, nothing is hovered.
func (view *View) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	if view.window != nil && view.window.TakesKeys() {
		view.hover(stdimage.Pt(view.widget.Rect.Min.X-1, view.widget.Rect.Min.Y-1))
		return
	}
	point := stdimage.Pt(ebiten.CursorPosition())
	if view.window != nil && view.window.Covered(point) {
		point = stdimage.Pt(view.widget.Rect.Min.X-1, view.widget.Rect.Min.Y-1)
	}
	inside := point.In(view.widget.Rect)
	wheelX, wheelY := ebiten.Wheel()
	if inside && (wheelX != 0 || wheelY != 0) {
		if pixframe.HeldModifiers().Control {
			view.ZoomAt(point, math.Pow(1.15, wheelY))
		} else if !view.Embedded {
			step := 40 * view.kit.Factor()
			view.Pan(wheelX*step, wheelY*step)
		}
	}
	view.Mouse(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && inside,
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft))
	if !view.IgnoreKeys && !view.widget.Rect.Empty() {
		view.watchKeys()
	}
}

// Mouse acts on the mouse at a point: pressed this tick, held, or let go.
// A drag pans; a press let go where it went down is a click.
func (view *View) Mouse(point stdimage.Point, pressed bool, held bool, released bool) {
	if pressed {
		view.pressing, view.dragging, view.pressedAt, view.dragFrom = true, false, point, point
	}
	if view.pressing && held {
		reach := int(3 * view.kit.Factor())
		if !view.dragging && (abs(point.X-view.pressedAt.X) > reach || abs(point.Y-view.pressedAt.Y) > reach) {
			view.dragging = true
		}
		if view.dragging {
			view.Pan(float64(point.X-view.dragFrom.X), float64(point.Y-view.dragFrom.Y))
			view.dragFrom = point
		}
	}
	if !view.keyed || point != view.mouse {
		view.keyed = false
		view.hover(point)
	}
	view.mouse = point
	if released && view.pressing {
		clicked := !view.dragging
		view.pressing, view.dragging = false, false
		if clicked && point.In(view.widget.Rect) {
			view.click(point)
		}
	}
}

// hover follows the mouse onto a node or an edge.
func (view *View) hover(point stdimage.Point) {
	node, edge := "", -1
	if point.In(view.widget.Rect) {
		node = view.NodeAt(point)
		if node == "" {
			edge = view.EdgeAt(point)
		}
	}
	if node != view.hovered && view.OnHover != nil {
		view.OnHover(node)
	}
	view.hovered, view.hoveredEdge = node, edge
	label := ""
	if edge >= 0 {
		label = view.graph.Edges[edge].Label
	}
	view.tip.Hover(fmt.Sprint("edge ", edge), label, point, view.clock())
}

// doubleClick is the longest between the clicks of a double click, and
// doubleClickReach how far apart they may be, in pixels at scale 1.
const (
	doubleClick      = 500 * time.Millisecond
	doubleClickReach = 4
)

// click picks the node clicked and tells the app; a second click on it
// soon is a double click.
func (view *View) click(point stdimage.Point) {
	node := view.NodeAt(point)
	if node == "" {
		view.lastClick = time.Time{}
		return
	}
	view.picked = node
	if view.OnClick != nil {
		view.OnClick(node)
	}
	now := view.clock()
	reach := int(doubleClickReach*view.kit.Factor()) + 1
	near := abs(point.X-view.lastClickAt.X) <= reach && abs(point.Y-view.lastClickAt.Y) <= reach
	if !view.lastClick.IsZero() && near && now.Sub(view.lastClick) <= doubleClick {
		view.lastClick = time.Time{}
		if view.OnDoubleClick != nil {
			view.OnDoubleClick(node)
		}
		return
	}
	view.lastClick, view.lastClickAt = now, point
}

func (view *View) clock() time.Time {
	if view.now != nil {
		return view.now()
	}
	return time.Now()
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// watchKeys reads this tick's keys: the arrows move the pick along the
// edges and through a layer, Enter clicks it.
func (view *View) watchKeys() {
	for _, key := range []ebiten.Key{ebiten.KeyArrowLeft, ebiten.KeyArrowRight, ebiten.KeyArrowUp, ebiten.KeyArrowDown} {
		if repeated(key) {
			view.Key(key)
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyEnter, ebiten.KeyNumpadEnter} {
		if inpututil.IsKeyJustPressed(key) {
			view.Key(key)
		}
	}
}

// repeated says whether a key was pressed this tick, or is held long
// enough to repeat.
func repeated(key ebiten.Key) bool {
	duration := inpututil.KeyPressDuration(key)
	if duration == 1 {
		return true
	}
	delay, interval := ebiten.TPS()*2/5, max(1, ebiten.TPS()/25)
	return duration > delay && (duration-delay)%interval == 0
}

// Key acts on a key. Along the layers (→ left to right, ↓ top to
// bottom) the pick goes to the nearest node the picked one points to;
// back, to the nearest that points to it; across, to the next node in its
// layer. With none picked, any arrow picks the centre, or the first node.
// Enter clicks the node picked.
func (view *View) Key(key ebiten.Key) {
	if len(view.laid.Nodes) == 0 {
		return
	}
	if key == ebiten.KeyEnter || key == ebiten.KeyNumpadEnter {
		if view.picked != "" && view.OnClick != nil {
			view.OnClick(view.picked)
		}
		return
	}
	view.keyed = true
	if view.picked == "" {
		if _, ok := view.placeOf[view.graph.Centre]; ok {
			view.Pick(view.graph.Centre)
		} else {
			view.Pick(view.graph.Nodes[0].ID)
		}
		return
	}
	forward, back, before, after := ebiten.KeyArrowRight, ebiten.KeyArrowLeft, ebiten.KeyArrowUp, ebiten.KeyArrowDown
	if view.graph.Direction.vertical() {
		forward, back, before, after = ebiten.KeyArrowDown, ebiten.KeyArrowUp, ebiten.KeyArrowLeft, ebiten.KeyArrowRight
	}
	if view.graph.Direction.mirrored() {
		forward, back = back, forward
	}
	current := view.laid.Nodes[view.placeOf[view.picked]]
	next := ""
	switch key {
	case forward, back:
		nearest := math.Inf(1)
		for place, edge := range view.graph.Edges {
			other := ""
			switch {
			case key == forward && edge.From == view.picked && edge.To != view.picked && !view.laid.Edges[place].Reversed:
				other = edge.To
			case key == back && edge.To == view.picked && edge.From != view.picked && !view.laid.Edges[place].Reversed:
				other = edge.From
			}
			if other == "" {
				continue
			}
			centre, here := view.laid.Nodes[view.placeOf[other]].Box.Centre(), current.Box.Centre()
			if distance := math.Hypot(centre.X-here.X, centre.Y-here.Y); distance < nearest {
				next, nearest = other, distance
			}
		}
	case before, after:
		// The nearest node in the layer that way; the layer's order counts
		// the points long edges pass through too.
		nearest := math.MaxInt
		for _, placed := range view.laid.Nodes {
			apart := placed.Order - current.Order
			if key == before {
				apart = -apart
			}
			if placed.Layer == current.Layer && apart > 0 && apart < nearest {
				next, nearest = placed.ID, apart
			}
		}
	}
	if next != "" {
		view.Pick(next)
	}
}
