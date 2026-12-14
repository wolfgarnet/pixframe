package pixframe

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSun(t *testing.T) {
	const size = 60.0
	angleOf := func(each ray) float64 { return math.Atan2(each.toY, each.toX) }
	for _, elapsed := range []time.Duration{0, 700 * time.Millisecond, 3 * time.Second, 9500 * time.Millisecond} {
		disc, rays := sun(elapsed, size)
		assert.InDelta(t, sunDisc*size, disc, 1e-9, "the disc stays the same")
		require.Len(t, rays, sunRays)
		for index, each := range rays {
			from := math.Hypot(each.fromX, each.fromY)
			to := math.Hypot(each.toX, each.toY)
			assert.Greater(t, from-sunWidth*size/2, disc, "ray %d clear of the disc", index)
			assert.LessOrEqual(t, to+sunWidth*size/2, size/2, "ray %d, with its width, inside the square", index)
			assert.InDelta(t, angleOf(each), math.Atan2(each.fromY, each.fromX), 1e-9, "ray %d points outwards", index)
		}
	}

	_, first := sun(0, size)
	_, turned := sun(sunTurn, size)
	assert.InDelta(t, angleOf(first[0]), angleOf(turned[0]), 1e-9, "round once in a turn")
	_, next := sun(16*time.Millisecond, size)
	moved := angleOf(next[0]) - angleOf(first[0])
	assert.Positive(t, moved, "it turns")
	assert.Less(t, moved, 0.02, "slowly: a little a frame")

	length := func(each ray) float64 { return math.Hypot(each.toX-each.fromX, each.toY-each.fromY) }
	_, half := sun(sunBreath/2, size)
	assert.InDelta(t, length(first[0])*(1-sunShrink), length(half[0]), 1e-9, "a long ray shrinks to half and back")
	assert.InDelta(t, length(half[1])*(1-sunShrink), length(first[1]), 1e-9, "a short ray grows as the long ones shrink")
	assert.Greater(t, math.Hypot(first[0].toX, first[0].toY), math.Hypot(half[1].toX, half[1].toY), "at full length, long and short by turns")
	_, back := sun(sunBreath, size)
	assert.InDelta(t, length(first[0]), length(back[0]), 1e-9, "full again after a breath")
}

// The face stays upright and on the disc, and blinks for a moment once
// in a while.
func TestSunFace(t *testing.T) {
	const size = 80.0
	disc, _ := sun(0, size)
	open := faceOf(0, size)
	assert.False(t, open.shut)
	assert.Equal(t, open, faceOf(3*time.Second, size), "upright as the rays turn")
	assert.Less(t, open.leftX, 0.0)
	assert.Greater(t, open.rightX, 0.0)
	assert.Less(t, open.eyesY, 0.0, "eyes above the middle")
	for _, eyeX := range []float64{open.leftX, open.rightX} {
		assert.Less(t, math.Hypot(eyeX, open.eyesY)+sunEye*size, disc, "an eye inside the disc")
	}
	// The smile's lowest point, and its ends, inside the disc too.
	assert.Less(t, open.smileY+sunSmile*size+sunLine*size/2, disc)
	assert.Greater(t, open.smileY+sunSmile*size*math.Sin(sunSmileFrom), open.eyesY+sunEye*size, "the smile's ends under the eyes")

	shut := 0
	step := 10 * time.Millisecond
	for elapsed := time.Duration(0); elapsed < 3*sunBlinkEvery; elapsed += step {
		if faceOf(elapsed, size).shut {
			shut++
		}
	}
	assert.Equal(t, 3*int(sunBlink/step), shut, "three blinks, each a moment")
	assert.True(t, faceOf(sunBlinkEvery-sunBlink/2, size).shut)
	assert.False(t, faceOf(sunBlinkEvery, size).shut, "open again")
}
