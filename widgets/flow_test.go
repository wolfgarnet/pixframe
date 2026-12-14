package widgets

import (
	stdimage "image"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/stretchr/testify/assert"
)

// sized is a widget of a size.
func sized(width int, height int) *widget.Container {
	return widget.NewContainer(widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(width, height)))
}

func TestFlowLayout(t *testing.T) {
	widgets := []widget.PreferredSizeLocateableWidget{sized(40, 10), sized(30, 14), sized(50, 10), sized(20, 10)}
	relaid := 0
	layout := NewFlowLayout(5, func() { relaid++ })

	width, height := layout.PreferredSize(widgets)
	assert.Equal(t, 50, width, "as wide as the widest, so it never widens what holds it")
	assert.Equal(t, 10+5+14+5+10+5+10, height, "with no width yet, one to a line")

	layout.Layout(widgets, stdimage.Rect(100, 200, 200, 300))
	assert.Equal(t, 1, relaid, "a new width asks to be laid out again")
	for index, want := range []stdimage.Rectangle{
		stdimage.Rect(100, 200, 140, 210),
		stdimage.Rect(145, 200, 175, 214),
		stdimage.Rect(100, 219, 150, 229), // 75 + 50 passes 100: a new line, under the tallest
		stdimage.Rect(155, 219, 175, 229),
	} {
		assert.Equal(t, want, widgets[index].GetWidget().Rect, "widget %d", index)
	}
	_, height = layout.PreferredSize(widgets)
	assert.Equal(t, 14+5+10, height, "two lines at the width it had")

	layout.Layout(widgets, stdimage.Rect(0, 0, 100, 100))
	assert.Equal(t, 1, relaid, "the same width: nothing more to do")

	layout.Layout(widgets, stdimage.Rect(0, 0, 30, 100))
	assert.Equal(t, stdimage.Rect(0, 0, 40, 10), widgets[0].GetWidget().Rect, "a widget wider than the line still has a line of its own")
	assert.Equal(t, stdimage.Rect(0, 15, 30, 29), widgets[1].GetWidget().Rect)
}

func TestFlowLayoutEmpty(t *testing.T) {
	layout := NewFlowLayout(5, nil)
	width, height := layout.PreferredSize(nil)
	assert.Zero(t, width)
	assert.Zero(t, height)
	layout.Layout(nil, stdimage.Rect(0, 0, 100, 100))
}
