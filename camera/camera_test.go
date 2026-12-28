package camera

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
)

func placed() Camera {
	camera := New(0.2, 3)
	camera.Rect = image.Rect(100, 50, 500, 350)
	return camera
}

func TestThereAndBack(t *testing.T) {
	camera := placed()
	camera.Look(Point{X: 10, Y: 20}, 2)
	middle := camera.ToScreen(Point{X: 10, Y: 20})
	assert.Equal(t, Point{X: 300, Y: 200}, middle, "the focus in the middle")
	assert.Equal(t, Point{X: 10, Y: 20}, camera.ToDrawing(image.Pt(300, 200)))
	assert.Equal(t, image.Pt(300, 200), camera.Middle())
}

func TestZoomKeepsThePointUnderTheMouse(t *testing.T) {
	camera := placed()
	under := camera.ToDrawing(image.Pt(200, 100))
	camera.ZoomAt(image.Pt(200, 100), 2)
	assert.InDelta(t, 2, camera.Zoom, 1e-9)
	assert.Equal(t, under, camera.ToDrawing(image.Pt(200, 100)))
	camera.ZoomAt(image.Pt(200, 100), 100)
	assert.InDelta(t, 3, camera.Zoom, 1e-9, "bounded")
	camera.ZoomAt(image.Pt(200, 100), 0.0001)
	assert.InDelta(t, 0.2, camera.Zoom, 1e-9)
}

func TestWheel(t *testing.T) {
	tests := []struct {
		name     string
		point    image.Point
		sideways float64
		control  bool
		shift    bool
		embedded bool
		zoom     float64
		offset   Point
	}{
		{name: "pans", point: image.Pt(200, 100), offset: Point{Y: 40}, zoom: 1},
		{name: "embedded: left to the page", point: image.Pt(200, 100), embedded: true, zoom: 1},
		{name: "control zooms, embedded too", point: image.Pt(100, 50), control: true, embedded: true, zoom: 1.15},
		{name: "shift pans sideways", point: image.Pt(200, 100), shift: true, offset: Point{X: 40}, zoom: 1},
		{name: "shift pans sideways, embedded too", point: image.Pt(200, 100), shift: true, embedded: true, offset: Point{X: 40}, zoom: 1},
		{name: "turned sideways, embedded: pans sideways only", point: image.Pt(200, 100), sideways: -1, embedded: true, offset: Point{X: -40}, zoom: 1},
		{name: "outside: nothing", point: image.Pt(10, 10), control: true, zoom: 1},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			camera := placed()
			camera.Wheel(test.point, test.sideways, 1, test.control, test.shift, test.embedded, 40)
			assert.InDelta(t, test.zoom, camera.Zoom, 1e-9)
			assert.Equal(t, test.offset, camera.Offset)
		})
	}
}

func TestDragPansAndAClickIsNot(t *testing.T) {
	camera := placed()
	assert.False(t, camera.Drag(image.Pt(200, 100), true, true, false, 3))
	assert.False(t, camera.Drag(image.Pt(202, 101), false, true, false, 3), "within reach: no drag yet")
	assert.False(t, camera.Dragging())
	assert.False(t, camera.Drag(image.Pt(230, 120), false, true, false, 3))
	assert.True(t, camera.Dragging())
	assert.Equal(t, Point{X: 30, Y: 20}, camera.Offset, "panned by the whole move")
	assert.False(t, camera.Drag(image.Pt(230, 120), false, false, true, 3), "a drag let go is no click")

	assert.False(t, camera.Drag(image.Pt(200, 100), true, true, false, 3))
	assert.True(t, camera.Drag(image.Pt(201, 100), false, false, true, 3), "let go where it went down: a click")
	assert.False(t, camera.Drag(image.Pt(10, 10), true, true, false, 3), "pressed outside")
	assert.False(t, camera.Drag(image.Pt(10, 10), false, false, true, 3))
}

func TestKeepBringsTheDrawingIntoTheRoom(t *testing.T) {
	tests := []struct {
		name   string
		offset float64
		height float64
		want   float64
	}{
		{name: "fits: in the middle", offset: -80, height: 100, want: 100},
		{name: "too tall, its top hidden: down to the margin", offset: -20, height: 1000, want: -20},
		{name: "too tall, a gap above: up to the margin", offset: 90, height: 1000, want: 16},
		{name: "too tall, a gap below: down to the margin", offset: -900, height: 1000, want: 300 - 1000 - 16},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			camera := placed() // 300 high
			camera.Offset = Point{X: 7, Y: test.offset}
			camera.Keep(test.height, 16)
			assert.InDelta(t, test.want, camera.Offset.Y, 1e-9)
			assert.Equal(t, 7.0, camera.Offset.X, "across untouched")
			assert.Equal(t, 1.0, camera.Zoom)
		})
	}
}
