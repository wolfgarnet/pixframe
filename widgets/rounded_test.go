package widgets

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
)

// Every mix of a fill and a stripe makes a look for each state, with a
// radius too small or a stripe too wide made to fit.
func TestRoundedButtonImage(t *testing.T) {
	green, light := color.NRGBA{0x1f, 0x82, 0x34, 0xff}, color.NRGBA{0x6f, 0xdc, 0x7f, 0xff}
	tests := []struct {
		name   string
		idle   color.Color
		stripe color.Color
		radius int
		width  int
	}{
		{"filled", green, nil, 6, 0},
		{"filled with a stripe", green, light, 6, 3},
		{"clear at rest", nil, nil, 6, 0},
		{"clear with a stripe", nil, light, 6, 3},
		{"no radius, a wide stripe", green, light, 0, 9},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			look := RoundedButtonImage(test.idle, green, green, test.stripe, test.radius, test.width)
			assert.NotNil(t, look.Idle)
			assert.NotNil(t, look.Hover)
			assert.NotNil(t, look.Pressed)
		})
	}
}
