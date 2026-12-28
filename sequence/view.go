package sequence

import (
	stdimage "image"
	"math"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/camera"
	"github.com/wolfgarnet/pixframe/widgets"
)

// View shows a sequence diagram, laid out, to pan and zoom: a drag pans,
// Ctrl+wheel zooms, the wheel scrolls. Hovering a participant or a
// message lights it and what it touches.
type View struct {
	// OnClick is a click on a participant, by its ID.
	OnClick func(participant string)
	// IgnoreKeys leaves the keys to others: without it, the arrows pan.
	IgnoreKeys bool
	// Embedded is a view inside a page that scrolls: the wheel alone is
	// left to the page, Ctrl+wheel still zooms, and a new size fits the
	// diagram in again.
	Embedded bool

	window *pixframe.Window
	widget *widget.Widget
	kit    widgets.Kit
	face   *text.Face
	faces  camera.Faces

	diagram Diagram
	laid    Layout
	problem string

	camera     camera.Camera
	fitPending bool
	// fitted is the zoom the last fit chose.
	fitted float64

	// hovered is the participant the mouse is on, by its place, -1 for
	// none; hoveredStep the message, -1 for none.
	hovered     int
	hoveredStep int

	path    vector.Path
	options text.DrawOptions
}

// Zoom's bounds, and the least a diagram is shrunk to fit its width:
// below it, its left shows at that zoom instead.
const (
	zoomLeast = 0.2
	zoomMost  = 3
	fitLeast  = 0.6
)

// New makes a sequence diagram's view, with nothing to show yet.
func New(kit widgets.Kit) *View {
	face := kit.TextFace()
	return &View{
		widget:      widget.NewWidget(),
		kit:         kit,
		face:        face,
		faces:       camera.NewFaces(face),
		camera:      camera.New(zoomLeast, zoomMost),
		hovered:     -1,
		hoveredStep: -1,
	}
}

// SetDiagram shows a diagram, laid out, fitted to the view.
func (view *View) SetDiagram(diagram Diagram) {
	view.diagram = diagram
	view.problem = ""
	factor := view.kit.Factor()
	laid, err := Lay(diagram, view.measure, Spacing{
		Column: DefaultSpacing.Column * factor, Row: DefaultSpacing.Row * factor, Pad: DefaultSpacing.Pad * factor, Scale: factor,
	})
	if err != nil {
		view.problem, laid = err.Error(), Layout{}
	}
	view.laid = laid
	view.hovered, view.hoveredStep = -1, -1
	view.fitPending = true
	view.Fit()
}

// measure is a label's size in the view's face: its widest line, and
// its lines' height.
func (view *View) measure(label string) Size {
	face := *view.face
	lines := strings.Split(label, "\n")
	widest := 0.0
	for _, line := range lines {
		widest = max(widest, text.Advance(line, face))
	}
	return Size{Width: widest, Height: float64(len(lines)) * camera.LineHeight(face)}
}

// Diagram is the diagram shown; Layout how it is laid out.
func (view *View) Diagram() Diagram { return view.diagram }
func (view *View) Layout() Layout   { return view.laid }

// Problem says why the diagram can't be shown, "" when it can.
func (view *View) Problem() string { return view.problem }

// Register has the window show the hand over a participant.
func (view *View) Register(window *pixframe.Window) {
	view.window = window
	window.AddCursor(view.CursorAt)
}

// CursorAt is the hand over a participant, when a click does something.
func (view *View) CursorAt(point stdimage.Point) pixframe.Cursor {
	if view.OnClick != nil && point.In(view.widget.Rect) && view.participantAt(point, false) >= 0 {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

// Actions are the view's own: fit the diagram in, zoom in and out.
// Their keys are the app's to give.
func (view *View) Actions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "Fit the diagram in", Run: view.Fit},
		{Name: "Zoom in", Run: func() { view.camera.ZoomAt(view.camera.Middle(), 1.25) }},
		{Name: "Zoom out", Run: func() { view.camera.ZoomAt(view.camera.Middle(), 0.8) }},
	}
}

// GetWidget is part of ebitenui's widget interface.
func (view *View) GetWidget() *widget.Widget { return view.widget }

// SetLocation is part of ebitenui's widget interface: a fit asked for
// before the view had a size happens once it has one.
//
// Embedded, a new width fits the drawing in again; a new height alone, as
// when the page gives a zoomed drawing more room, keeps the zoom and
// brings the drawing into the room.
func (view *View) SetLocation(rect stdimage.Rectangle) {
	before := view.widget.Rect
	view.widget.Rect = rect
	view.camera.Rect = rect
	switch {
	case view.fitPending || (view.Embedded && rect.Dx() != before.Dx()):
		view.Fit()
	case view.Embedded && rect.Dy() != before.Dy():
		view.camera.Keep(view.laid.Height, 16*view.kit.Factor())
	}
}

// PreferredSize is part of ebitenui's widget interface: as large as the
// layout makes it.
func (view *View) PreferredSize() (int, int) { return 0, 0 }

// Validate is part of ebitenui's widget interface.
func (view *View) Validate() {}

// Fitted is the zoom the last fit chose: zoomed past it, the drawing is
// larger than its fit.
func (view *View) Fitted() float64 { return view.fitted }

// Zoom is how much the layout is scaled.
func (view *View) Zoom() float64 { return view.camera.Zoom }

// Fit shows the diagram's whole width, at its size or smaller, and its
// top: a diagram is read down. All of it fitting, it is in the middle.
// Too wide to read whole, it shows its top left at the least zoom that
// reads.
func (view *View) Fit() {
	rect := view.widget.Rect
	if rect.Empty() {
		view.fitPending = true
		return
	}
	view.fitPending = false
	if view.laid.Width == 0 && view.laid.Height == 0 {
		view.camera.Zoom, view.camera.Offset, view.fitted = 1, camera.Point{}, 1
		return
	}
	defer func() { view.fitted = view.camera.Zoom }()
	margin := 16 * view.kit.Factor()
	roomX, roomY := float64(rect.Dx())-2*margin, float64(rect.Dy())-2*margin
	zoom := min(1, roomX/view.laid.Width)
	if whole := min(zoom, roomY/view.laid.Height); whole >= fitLeast {
		view.camera.Look(camera.Point{X: view.laid.Width / 2, Y: view.laid.Height / 2}, whole)
		return
	}
	zoom = max(zoom, fitLeast)
	view.camera.Zoom = zoom
	view.camera.Offset = camera.Point{X: max(margin, (float64(rect.Dx())-view.laid.Width*zoom)/2), Y: margin}
}

// toScreen is where a point of the layout is on the screen.
func (view *View) toScreen(point Point) Point {
	return Point(view.camera.ToScreen(camera.Point(point)))
}

// toLayout is where a point on the screen is in the layout.
func (view *View) toLayout(point stdimage.Point) Point {
	return Point(view.camera.ToDrawing(point))
}

// participantAt is the participant at a point on the screen, by its
// place, -1 for none: on its box, or, with lifelines, near its lifeline.
func (view *View) participantAt(point stdimage.Point, lifelines bool) int {
	at := view.toLayout(point)
	reach := 5 * view.kit.Factor() / view.camera.Zoom
	for place, placed := range view.laid.Participants {
		if placed.Top.Contains(at) || placed.Bottom.Width > 0 && placed.Bottom.Contains(at) {
			return place
		}
		if lifelines && math.Abs(at.X-placed.X) <= reach && at.Y >= placed.LineTop && at.Y <= placed.LineBottom {
			return place
		}
	}
	return -1
}

// MessageAt is the message near a point on the screen, by its step's
// place, -1 for none: near its line, or on its label.
func (view *View) MessageAt(point stdimage.Point) int {
	at := view.toLayout(point)
	reach := 5 * view.kit.Factor() / view.camera.Zoom
	for place, step := range view.diagram.Steps {
		if step.Kind != Message {
			continue
		}
		placed := view.laid.Steps[place]
		if placed.Label.Contains(at) {
			return place
		}
		if placed.Self {
			right := placed.From.X + loopWidth*view.kit.Factor()
			if at.X >= placed.From.X-reach && at.X <= right+reach && at.Y >= placed.From.Y-reach && at.Y <= placed.To.Y+reach {
				return place
			}
			continue
		}
		low, high := min(placed.From.X, placed.To.X), max(placed.From.X, placed.To.X)
		if at.X >= low && at.X <= high && math.Abs(at.Y-placed.From.Y) <= reach {
			return place
		}
	}
	return -1
}

// Hovered is the participant the mouse is on, "" for none; HoveredStep
// the message, -1 for none.
func (view *View) Hovered() string {
	if view.hovered < 0 {
		return ""
	}
	return view.diagram.Participants[view.hovered].ID
}
func (view *View) HoveredStep() int { return view.hoveredStep }

// Update is part of ebitenui's widget interface. While an overlay has the
// keys, nothing is hovered.
func (view *View) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	outside := stdimage.Pt(view.widget.Rect.Min.X-1, view.widget.Rect.Min.Y-1)
	if view.window != nil && view.window.TakesKeys() {
		view.Mouse(outside, false, false, false)
		return
	}
	point := stdimage.Pt(ebiten.CursorPosition())
	if view.window != nil && view.window.Covered(point) {
		point = outside
	}
	wheelX, wheelY := ebiten.Wheel()
	held := pixframe.HeldModifiers()
	view.camera.Wheel(point, wheelX, wheelY, held.Control, held.Shift, view.Embedded, 40*view.kit.Factor())
	view.Mouse(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft))
	if !view.IgnoreKeys && point.In(view.widget.Rect) {
		view.watchKeys()
	}
}

// Mouse acts on the mouse at a point: pressed this tick, held, or let go.
// A drag pans; a click on a participant tells the app.
func (view *View) Mouse(point stdimage.Point, pressed bool, held bool, released bool) {
	clicked := view.camera.Drag(point, pressed, held, released, int(3*view.kit.Factor()))
	view.hovered, view.hoveredStep = -1, -1
	if point.In(view.widget.Rect) && !view.camera.Dragging() {
		view.hovered = view.participantAt(point, true)
		if view.hovered < 0 {
			view.hoveredStep = view.MessageAt(point)
		}
	}
	if clicked && view.OnClick != nil {
		if place := view.participantAt(point, false); place >= 0 {
			view.OnClick(view.diagram.Participants[place].ID)
		}
	}
}

// watchKeys pans by the arrows, with the mouse over the view.
func (view *View) watchKeys() {
	step := 40 * view.kit.Factor()
	moves := map[ebiten.Key][2]float64{
		ebiten.KeyArrowLeft: {step, 0}, ebiten.KeyArrowRight: {-step, 0},
		ebiten.KeyArrowUp: {0, step}, ebiten.KeyArrowDown: {0, -step},
	}
	for key, move := range moves {
		if held := inpututil.KeyPressDuration(key); held == 1 || held > 12 && held%3 == 0 {
			view.camera.Pan(move[0], move[1])
		}
	}
}
