package widgets

import (
	"image"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGapRect(t *testing.T) {
	assert.Equal(t, image.Rect(200, 30, 206, 700), gapRect(image.Rect(0, 30, 200, 700), 6))
}

func TestGripSize(t *testing.T) {
	tests := []struct {
		name      string
		reach     int
		scale     float64
		length    float32
		thickness float32
	}{
		{"at scale 1", 6, 1, 52, 3},
		{"at scale 2", 12, 2, 104, 6},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			length, thickness := gripSize(test.reach, test.scale)
			assert.Equal(t, test.length, length)
			assert.Equal(t, test.thickness, thickness)
		})
	}
}

// TestPanesKeepTheirSizeInPoints: a pane dragged to a size keeps it in
// points when the scale doubles, its limits with it.
func TestPanesKeepTheirSizeInPoints(t *testing.T) {
	bottom := NewResizable(nil, 150, 1, nil)
	bottom.Rescale(2)
	assert.Equal(t, 300, bottom.Height)
	assert.Equal(t, 12, bottom.grab)
	assert.Equal(t, 160, bottom.minimum)
	assert.Equal(t, 320, bottom.keepAbove)

	side := NewSideWidth(nil, 220, 6, 1, nil)
	side.Rescale(2)
	assert.Equal(t, 440, side.width)
	assert.Equal(t, 12, side.gap)
	assert.Equal(t, 320, side.minimum)
	assert.Equal(t, 800, side.keepBeside)
	side.Rescale(1)
	assert.Equal(t, 220, side.width, "and back")
}
