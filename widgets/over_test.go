package widgets

import (
	stdimage "image"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
)

func TestOverLayout(t *testing.T) {
	canvas := sized(10, 10)
	strips := map[Corner]*widget.Container{}
	widgets := []widget.PreferredSizeLocateableWidget{canvas}
	for _, corner := range []Corner{TopLeft, TopRight, BottomLeft, BottomRight} {
		strip := sized(30, 20)
		strip.GetWidget().LayoutData = Pin{Corner: corner}
		strips[corner] = strip
		widgets = append(widgets, strip)
	}
	layout := OverLayout{Margin: 5}
	width, height := layout.PreferredSize(widgets)
	assert.Equal(t, 10, width, "the canvas's size")
	assert.Equal(t, 10, height)

	layout.Layout(widgets, stdimage.Rect(100, 100, 300, 200))
	assert.Equal(t, stdimage.Rect(100, 100, 300, 200), canvas.GetWidget().Rect, "the canvas fills it")
	assert.Equal(t, stdimage.Rect(105, 105, 135, 125), strips[TopLeft].GetWidget().Rect)
	assert.Equal(t, stdimage.Rect(265, 105, 295, 125), strips[TopRight].GetWidget().Rect)
	assert.Equal(t, stdimage.Rect(105, 175, 135, 195), strips[BottomLeft].GetWidget().Rect)
	assert.Equal(t, stdimage.Rect(265, 175, 295, 195), strips[BottomRight].GetWidget().Rect)
}

func TestStrip(t *testing.T) {
	kit := testKit(t)
	button := kit.FlatButton("Bars", "", nil)
	strip := kit.Strip(TopRight, button)
	empty := kit.Strip(BottomLeft)
	over := kit.Over(sized(10, 10), strip, empty)
	over.SetLocation(stdimage.Rect(0, 0, 400, 300))
	over.Render(ebiten.NewImage(10, 10)) // a container lays out as it draws

	at := strip.GetWidget().Rect
	assert.Equal(t, 400-stripMargin, at.Max.X, "pinned to the right, a margin in")
	assert.Equal(t, stripMargin, at.Min.Y)
	assert.True(t, OnStrip(over, at.Min.Add(stdimage.Pt(1, 1))))
	assert.False(t, OnStrip(over, stdimage.Pt(200, 150)), "the canvas is not a strip")
	assert.False(t, OnStrip(over, empty.GetWidget().Rect.Min), "an empty strip shows nothing, so takes nothing")

	strip.GetWidget().SetVisibility(widget.Visibility_Hide)
	assert.False(t, OnStrip(over, at.Min.Add(stdimage.Pt(1, 1))), "nor does a hidden one")
}
