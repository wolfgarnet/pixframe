// Package camera pans and zooms a drawing in a widget: where a point of
// the drawing is on the screen and back, the wheel, and a drag. The views
// that draw a layout of their own keep one.
package camera

import (
	"image"
	"math"
)

// Point is a place in the drawing, or on the screen in pixels.
type Point struct {
	X float64
	Y float64
}

// Camera is how a drawing is shown in a widget's rectangle: scaled by
// Zoom, its 0, 0 at Offset from the rectangle's top left.
type Camera struct {
	Zoom   float64
	Offset Point
	// Rect is the widget's, on the screen.
	Rect image.Rectangle
	// Least and Most bound the zoom.
	Least float64
	Most  float64

	// pressing says the button went down in the rectangle, at pressedAt;
	// dragging that it moved since, panning, last at dragFrom.
	pressing, dragging  bool
	pressedAt, dragFrom image.Point
}

// New is a camera at zoom 1, bounded.
func New(least float64, most float64) Camera {
	return Camera{Zoom: 1, Least: least, Most: most}
}

// ToDrawing is where a point on the screen is in the drawing.
func (camera *Camera) ToDrawing(point image.Point) Point {
	return Point{
		X: (float64(point.X-camera.Rect.Min.X) - camera.Offset.X) / camera.Zoom,
		Y: (float64(point.Y-camera.Rect.Min.Y) - camera.Offset.Y) / camera.Zoom,
	}
}

// ToScreen is where a point of the drawing is on the screen.
func (camera *Camera) ToScreen(point Point) Point {
	return Point{
		X: float64(camera.Rect.Min.X) + camera.Offset.X + point.X*camera.Zoom,
		Y: float64(camera.Rect.Min.Y) + camera.Offset.Y + point.Y*camera.Zoom,
	}
}

// ZoomAt scales the drawing by factor about a point on the screen, which
// stays where it is.
func (camera *Camera) ZoomAt(point image.Point, factor float64) {
	zoom := min(camera.Most, max(camera.Least, camera.Zoom*factor))
	at := camera.ToDrawing(point)
	camera.Zoom = zoom
	camera.Offset.X = float64(point.X-camera.Rect.Min.X) - at.X*zoom
	camera.Offset.Y = float64(point.Y-camera.Rect.Min.Y) - at.Y*zoom
}

// Pan moves the drawing by pixels on the screen.
func (camera *Camera) Pan(byX float64, byY float64) {
	camera.Offset.X += byX
	camera.Offset.Y += byY
}

// Look shows the drawing at a zoom, a point of it in the rectangle's
// middle.
func (camera *Camera) Look(focus Point, zoom float64) {
	camera.Zoom = zoom
	camera.Offset = Point{X: float64(camera.Rect.Dx())/2 - focus.X*zoom, Y: float64(camera.Rect.Dy())/2 - focus.Y*zoom}
}

// Keep puts a drawing of a height back in a rectangle whose height
// changed, its zoom kept: in the middle when all of it fits, else with no
// gap above it or below it past the margin.
func (camera *Camera) Keep(height float64, margin float64) {
	drawn := height * camera.Zoom
	room := float64(camera.Rect.Dy())
	if drawn+2*margin <= room {
		camera.Offset.Y = (room - drawn) / 2
		return
	}
	camera.Offset.Y = min(margin, max(room-drawn-margin, camera.Offset.Y))
}

// Middle is the middle of the rectangle, on the screen.
func (camera *Camera) Middle() image.Point {
	rect := camera.Rect
	return image.Pt((rect.Min.X+rect.Max.X)/2, (rect.Min.Y+rect.Max.Y)/2)
}

// Wheel acts on the wheel turned with the mouse at a point, panning by
// step pixels a notch: with Control it zooms about the mouse; with Shift,
// or turned sideways, it pans sideways, as a drawing zoomed past its ends
// wants; turned down, it pans down, unless the view is embedded in a page
// that scrolls, which has that.
func (camera *Camera) Wheel(point image.Point, wheelX float64, wheelY float64, control bool, shift bool, embedded bool, step float64) {
	if !point.In(camera.Rect) || (wheelX == 0 && wheelY == 0) {
		return
	}
	switch {
	case control:
		camera.ZoomAt(point, math.Pow(1.15, wheelY))
	case shift:
		camera.Pan((wheelX+wheelY)*step, 0)
	case embedded:
		camera.Pan(wheelX*step, 0)
	default:
		camera.Pan(wheelX*step, wheelY*step)
	}
}

// Drag acts on the left button with the mouse at a point: pressed this
// tick, held, or let go. Moved further than reach pixels while held, it
// pans. Let go without that, in the rectangle, it is a click.
func (camera *Camera) Drag(point image.Point, pressed bool, held bool, released bool, reach int) (clicked bool) {
	if pressed && point.In(camera.Rect) {
		camera.pressing, camera.dragging, camera.pressedAt, camera.dragFrom = true, false, point, point
	}
	if camera.pressing && held {
		if !camera.dragging && (abs(point.X-camera.pressedAt.X) > reach || abs(point.Y-camera.pressedAt.Y) > reach) {
			camera.dragging = true
		}
		if camera.dragging {
			camera.Pan(float64(point.X-camera.dragFrom.X), float64(point.Y-camera.dragFrom.Y))
			camera.dragFrom = point
		}
	}
	if released && camera.pressing {
		clicked = !camera.dragging && point.In(camera.Rect)
		camera.pressing, camera.dragging = false, false
	}
	return clicked
}

// Dragging says a drag is panning the drawing.
func (camera *Camera) Dragging() bool { return camera.dragging }

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}
