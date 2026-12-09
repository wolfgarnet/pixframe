package look

import (
	"fmt"
	"image/color"
	"math"
)

// Pick is a colour as the picker holds it: OKLCH, the polar form of
// OKLab, and alpha. Lightness and alpha run from 0 to 1, chroma from 0 to
// MaxChroma, hue from 0 to 360 degrees.
type Pick struct {
	Lightness, Chroma, Hue, Alpha float64
}

// MaxChroma is as colourful as the picker goes: about the most any screen
// colour is.
const MaxChroma = 0.37

// PickOf is a colour as the picker holds it. A grey has no hue of its
// own: it gets 0.
func PickOf(colour color.Color) Pick {
	value := nrgba(colour)
	point := toOklab(value)
	chroma := math.Hypot(point.greenRed, point.blueYellow)
	hue := 0.0
	if chroma > 1e-4 {
		hue = math.Mod(math.Atan2(point.blueYellow, point.greenRed)*180/math.Pi+360, 360)
	}
	return Pick{Lightness: point.lightness, Chroma: chroma, Hue: hue, Alpha: float64(value.A) / 255}
}

func (pick Pick) oklab() oklab {
	angle := pick.Hue * math.Pi / 180
	return oklab{lightness: pick.Lightness, greenRed: pick.Chroma * math.Cos(angle), blueYellow: pick.Chroma * math.Sin(angle)}
}

// Colour is the colour picked, clipped to what a screen shows.
func (pick Pick) Colour() color.NRGBA {
	return fromOklab(pick.oklab(), uint8(math.Round(max(0, min(1, pick.Alpha))*255)))
}

// Shows says whether a screen shows the colour as picked, without
// clipping.
func (pick Pick) Shows() bool {
	const slack = 1e-4
	red, green, blue := linearOf(pick.oklab())
	for _, channel := range []float64{red, green, blue} {
		if channel < -slack || channel > 1+slack {
			return false
		}
	}
	return true
}

// Expression writes the colour picked as a theme writes a colour. Started
// from a palette entry, from names it and start is where it began: it
// keeps the link where only lightness and alpha moved, as
// lighten(ink, 8%) or alpha(ink, 40%). Otherwise it is hex.
func (pick Pick) Expression(from string, start Pick) string {
	if from == "" || pick.Chroma != start.Chroma || pick.Hue != start.Hue {
		return Format(pick.Colour())
	}
	expression := from
	if moved := math.Round((pick.Lightness-start.Lightness)*1000) / 10; moved != 0 {
		function := "lighten"
		if moved < 0 {
			function, moved = "darken", -moved
		}
		expression = fmt.Sprintf("%s(%s, %s)", function, expression, FormatPercent(moved/100))
	}
	if alpha := math.Round(pick.Alpha*1000) / 10; alpha != math.Round(start.Alpha*1000)/10 {
		expression = fmt.Sprintf("alpha(%s, %s)", expression, FormatPercent(alpha/100))
	}
	return expression
}
