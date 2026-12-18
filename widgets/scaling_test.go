package widgets

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
)

// goMonoAt is a face maker: Go Mono at 14 points, and at 12 for the
// monospaced face.
func goMonoAt(t *testing.T) func(scale float64) (text.Face, text.Face) {
	return func(scale float64) (text.Face, text.Face) {
		plain, err := fonts.Face(0, 14*scale)
		require.NoError(t, err)
		mono, err := fonts.Face(0, 12*scale)
		require.NoError(t, err)
		return plain, mono
	}
}

// sizeOf is a Go Mono face's size.
func sizeOf(t *testing.T, face *text.Face) float64 {
	goFace, ok := (*face).(*text.GoTextFace)
	require.True(t, ok)
	return goFace.Size
}

func TestAScalingChangesEveryCopyOfTheKit(t *testing.T) {
	scaling := NewScaling(1, goMonoAt(t))
	kit := Kit{Scale: 1, Scaling: scaling}
	copied := kit
	held := kit.TextFace()
	var told []string
	scaling.OnRescale(func() { told = append(told, "first") })
	stop := scaling.OnRescale(func() { told = append(told, "second") })
	scaling.OnRescale(func() {
		assert.InDelta(t, 14*scaling.Scale(), sizeOf(t, held), 0.001, "told after the faces are made again")
		told = append(told, "third")
	})

	scaling.Set(2)
	assert.Equal(t, 2.0, copied.Factor(), "a copy made before follows")
	assert.Same(t, held, copied.TextFace(), "the same face, made again in place")
	assert.InDelta(t, 28.0, sizeOf(t, held), 0.001)
	assert.InDelta(t, 24.0, sizeOf(t, copied.MonoFace()), 0.001)
	assert.Equal(t, []string{"first", "second", "third"}, told, "in the order asked")

	told = nil
	scaling.Set(2)
	scaling.Set(0)
	assert.Empty(t, told, "the same scale, or none, changes nothing")

	stop()
	scaling.Set(1.5)
	assert.Equal(t, []string{"first", "third"}, told, "a part gone isn't told")
}

func TestFactor(t *testing.T) {
	tests := []struct {
		name   string
		kit    Kit
		factor float64
	}{
		{name: "a fixed scale", kit: Kit{Scale: 2}, factor: 2},
		{name: "a scaling's, over the fixed", kit: Kit{Scale: 2, Scaling: NewScaling(1.5, nil)}, factor: 1.5},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.factor, test.kit.Factor())
		})
	}
	kit := Kit{Scaling: NewScaling(1, nil)}
	assert.InDelta(t, TextSize, sizeOf(t, kit.TextFace()), 0.001, "without faces, Go Mono at the scale")
	kit.Scaling.Set(2)
	assert.InDelta(t, 2*TextSize, sizeOf(t, kit.TextFace()), 0.001)
	assert.NotPanics(t, func() { Kit{Scale: 1}.OnRescale(func() {})() }, "no scaling: nothing to tell")
}
