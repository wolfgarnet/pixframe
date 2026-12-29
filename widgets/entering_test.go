package widgets

import (
	stdimage "image"
	"testing"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe/look"
)

func TestEnteringComesIn(t *testing.T) {
	theme := look.Dark
	kit := Kit{Theme: &theme, Scale: 1}
	began := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	tests := map[string]struct {
		passed time.Duration
		length time.Duration
		least  float64
		most   float64
	}{
		"at first":           {0, time.Second, 0, 0},
		"before it began":    {-time.Minute, time.Second, 0, 0},
		"halfway, mostly in": {time.Second / 2, time.Second, 0.8, 0.95},
		"there":              {time.Second, time.Second, 1, 1},
		"long after":         {time.Hour, time.Second, 1, 1},
		"no movement wanted": {0, 0, 1, 1},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			child := sized(40, 20)
			child.GetWidget().LayoutData = widget.RowLayoutData{Stretch: true}
			entering := kit.Entering(child, began, test.length)
			entering.now = func() time.Time { return began.Add(test.passed) }
			assert.GreaterOrEqual(t, entering.share(), test.least)
			assert.LessOrEqual(t, entering.share(), test.most)
			assert.Equal(t, test.least == 1, entering.Done())

			width, height := entering.PreferredSize()
			assert.Equal(t, []int{40, 20}, []int{width, height}, "its room from the start")
			assert.Equal(t, widget.RowLayoutData{Stretch: true}, entering.GetWidget().LayoutData, "in the child's place")
			place := stdimage.Rect(10, 90, 110, 130)
			entering.SetLocation(place)
			screen := ebiten.NewImage(120, 100)
			entering.Render(screen)
			assert.Equal(t, place, child.GetWidget().Rect, "to be pressed where it will be")
			assert.Equal(t, !entering.Done(), entering.buffer != nil)

			entering.now = func() time.Time { return began.Add(2 * time.Hour) }
			entering.Render(screen)
			assert.Nil(t, entering.buffer, "nothing is kept once it is in")
		})
	}
}
