package pixframe

import (
	"math"
	"time"
)

// sunTurn is how long the sun takes to turn once: slowly, so it is calm
// to look at while work goes on.
const sunTurn = 8 * time.Second

// sunBreath is how long a ray takes to shrink and grow back, and
// sunShrink how far it shrinks, as a part of its length. Long and short
// rays go by turns: one grows as the next shrinks.
const (
	sunBreath = 2 * time.Second
	sunShrink = 0.5
)

// sunRays is how many rays the sun has, long and short by turns.
const sunRays = 12

// Its parts as parts of its size: the disc's radius, the gap between the
// disc and the rays, the long and short rays' reach from the centre, and
// a ray's width.
const (
	sunDisc  = 0.24
	sunGap   = 0.06
	sunLong  = 0.45
	sunShort = 0.38
	sunWidth = 0.06
)

// The face, as parts of the size: the eyes' distance either side of the
// centre and above it, their radius, the smile's radius and how far its
// centre is above the sun's, and the width of its lines.
const (
	sunEyeApart = 0.075
	sunEyeUp    = 0.05
	sunEye      = 0.024
	sunSmile    = 0.1
	sunSmileUp  = 0.02
	sunLine     = 0.028
)

// sunBlinkEvery is how often the sun blinks, and sunBlink how long its
// eyes stay shut: a moment, once in a while.
const (
	sunBlinkEvery = 4700 * time.Millisecond
	sunBlink      = 150 * time.Millisecond
)

// sunSmileFrom and sunSmileTo are where the smile starts and ends, as
// angles about its centre, a quarter turn being straight down: a curve
// that turns up at its ends.
const (
	sunSmileFrom = 0.2 * math.Pi
	sunSmileTo   = 0.8 * math.Pi
)

// sunFace is the sun's face at a moment, from its centre: its eyes'
// centres and whether they are shut, and its smile's centre. The face
// stays upright as the rays turn.
type sunFace struct {
	leftX, rightX, eyesY float64
	shut                 bool
	smileY               float64
}

// faceOf is the face at a moment, in a sun of a size.
func faceOf(elapsed time.Duration, size float64) sunFace {
	return sunFace{
		leftX:  -sunEyeApart * size,
		rightX: sunEyeApart * size,
		eyesY:  -sunEyeUp * size,
		shut:   elapsed%sunBlinkEvery >= sunBlinkEvery-sunBlink,
		smileY: -sunSmileUp * size,
	}
}

// ray is a line from the sun's centre outwards: where it starts and ends,
// from the centre.
type ray struct {
	fromX, fromY, toX, toY float64
}

// sun is the sun's disc and rays at a moment, in a square of a size: its
// disc's radius, and its rays from its centre, turned, shrunk and grown
// by elapsed. Every ray, with its width, stays in the square.
func sun(elapsed time.Duration, size float64) (float64, []ray) {
	turned := 2 * math.Pi * float64(elapsed%sunTurn) / float64(sunTurn)
	breath := 2 * math.Pi * float64(elapsed%sunBreath) / float64(sunBreath)
	start := (sunDisc + sunGap) * size
	rays := make([]ray, sunRays)
	for index := range rays {
		angle := turned + 2*math.Pi*float64(index)/sunRays
		reach, phase := sunLong, 0.0
		if index%2 == 1 {
			reach, phase = sunShort, math.Pi
		}
		// From full length down to sunShrink less, and back: never past
		// full, so the ray stays in the square.
		grown := 1 - sunShrink*(1-math.Cos(breath+phase))/2
		end := start + (reach*size-start)*grown
		cos, sin := math.Cos(angle), math.Sin(angle)
		rays[index] = ray{start * cos, start * sin, end * cos, end * sin}
	}
	return sunDisc * size, rays
}
