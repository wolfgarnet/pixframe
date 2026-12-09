package widgets

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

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
