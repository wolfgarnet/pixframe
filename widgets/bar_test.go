package widgets

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe/look"
)

func TestBar(t *testing.T) {
	theme := look.Dark
	tests := []struct {
		name      string
		vertical  bool
		track     stdimage.Rectangle
		thumb     stdimage.Rectangle
		pressedAt stdimage.Point
		jumpedTo  float64
	}{
		{"up and down", true, stdimage.Rect(95, 0, 100, 100), stdimage.Rect(95, 25, 100, 50), stdimage.Pt(97, 99), 300},
		{"across", false, stdimage.Rect(0, 95, 100, 100), stdimage.Rect(25, 95, 50, 100), stdimage.Pt(0, 97), 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			bar := Kit{Theme: &theme, Scale: 1}.Bar(test.vertical)
			span := Span{Track: test.track, Total: 400, Shown: 100, At: 100}
			assert.Equal(t, test.thumb, bar.Thumb(span), "a quarter long, a third of the way")
			at, ok := bar.Press(test.pressedAt, span)
			assert.True(t, ok)
			assert.InDelta(t, test.jumpedTo, at, 1, "a press off the thumb jumps there, by its middle")
			assert.True(t, bar.Dragging())
			bar.Draw(ebiten.NewImage(100, 100), span)
			bar.Release()
			assert.False(t, bar.Dragging())
			_, ok = bar.Press(stdimage.Pt(-5, -5), span)
			assert.False(t, ok, "a press off the bar isn't its")
		})
	}
	bar := Kit{Theme: &theme, Scale: 1}.Bar(true)
	span := Span{Track: stdimage.Rect(95, 0, 100, 100), Total: 400, Shown: 100}
	bar.Press(stdimage.Pt(97, 2), span)
	assert.InDelta(t, 300, bar.Drag(stdimage.Pt(97, 200), span), 0.5, "dragged past the end, at the end")
	assert.False(t, Span{Total: 50, Shown: 100, Track: span.Track}.Needed(), "all shows")
}
