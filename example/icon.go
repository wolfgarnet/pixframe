package main

import (
	"image"
	"image/color"
	"math"
)

// iconSize is the apple's size, in pixels: large enough for every size
// a desktop asks for, which pixframe.SetIcon makes from it.
const iconSize = 256

// iconSamples is how many samples a pixel's side takes, so the apple's
// edges are smooth.
const iconSamples = 4

// appleIcon is the example's icon, drawn here so the example has no image
// to keep. An app would rather embed a PNG and decode it.
func appleIcon() image.Image {
	icon := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	for y := range iconSize {
		for x := range iconSize {
			var red, green, blue, covered float64
			for sampleY := range iconSamples {
				for sampleX := range iconSamples {
					px := float64(x) + (float64(sampleX)+0.5)/iconSamples
					py := float64(y) + (float64(sampleY)+0.5)/iconSamples
					if colour, ok := appleAt(px, py); ok {
						red += float64(colour.R)
						green += float64(colour.G)
						blue += float64(colour.B)
						covered++
					}
				}
			}
			if covered == 0 {
				continue
			}
			icon.SetNRGBA(x, y, color.NRGBA{
				R: uint8(red / covered), G: uint8(green / covered), B: uint8(blue / covered),
				A: uint8(math.Round(255 * covered / (iconSamples * iconSamples))),
			})
		}
	}
	return icon
}

// appleAt is the apple's colour at a point, and whether it is there: a
// leaf, a stem, and a body of two rounds with a shine on it.
func appleAt(x float64, y float64) (color.NRGBA, bool) {
	// The leaf: an ellipse tipped up to the right.
	leafX, leafY := x-172, y-58
	turn := -0.5
	along := leafX*math.Cos(turn) - leafY*math.Sin(turn)
	across := leafX*math.Sin(turn) + leafY*math.Cos(turn)
	if (along*along)/(40*40)+(across*across)/(18*18) <= 1 {
		return color.NRGBA{R: 70, G: 160, B: 60, A: 255}, true
	}
	// The stem: a thick line, from the top of the body up and to the right.
	if segmentDistance(x, y, 128, 84, 140, 30) <= 8 {
		return color.NRGBA{R: 110, G: 70, B: 40, A: 255}, true
	}
	inLeft := math.Hypot(x-98, y-150) <= 82
	inRight := math.Hypot(x-158, y-150) <= 82
	if !inLeft && !inRight {
		return color.NRGBA{}, false
	}
	if math.Hypot(x-92, y-122) <= 18 {
		return color.NRGBA{R: 245, G: 150, B: 150, A: 255}, true
	}
	return color.NRGBA{R: 205, G: 40, B: 45, A: 255}, true
}

// segmentDistance is how far a point is from the segment between two
// others.
func segmentDistance(x float64, y float64, fromX float64, fromY float64, toX float64, toY float64) float64 {
	dx, dy := toX-fromX, toY-fromY
	along := ((x-fromX)*dx + (y-fromY)*dy) / (dx*dx + dy*dy)
	along = min(max(along, 0), 1)
	return math.Hypot(x-(fromX+along*dx), y-(fromY+along*dy))
}
