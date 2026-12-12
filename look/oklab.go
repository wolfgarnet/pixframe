package look

import (
	"image/color"
	"math"
)

// oklab is a colour in OKLab, where equal steps look equal: lightness from
// 0 to 1, then green to red and blue to yellow. Mixing and lightening work
// here, so 50% looks halfway and 10% lighter is the same step for every
// colour.
type oklab struct {
	lightness, greenRed, blueYellow float64
}

func toOklab(colour color.NRGBA) oklab {
	red, green, blue := toLinear(colour.R), toLinear(colour.G), toLinear(colour.B)
	long := math.Cbrt(0.4122214708*red + 0.5363325363*green + 0.0514459929*blue)
	medium := math.Cbrt(0.2119034982*red + 0.6806995451*green + 0.1073969566*blue)
	short := math.Cbrt(0.0883024619*red + 0.2817188376*green + 0.6299787005*blue)
	return oklab{
		lightness:  0.2104542553*long + 0.7936177850*medium - 0.0040720468*short,
		greenRed:   1.9779984951*long - 2.4285922050*medium + 0.4505937099*short,
		blueYellow: 0.0259040371*long + 0.7827717662*medium - 0.8086757660*short,
	}
}

// fromOklab is the sRGB colour nearest a point in OKLab, with alpha. A
// point outside what a screen shows is clipped per channel.
func fromOklab(point oklab, alpha uint8) color.NRGBA {
	red, green, blue := linearOf(point)
	return color.NRGBA{R: fromLinear(red), G: fromLinear(green), B: fromLinear(blue), A: alpha}
}

// linearOf is a point in OKLab as linear red, green and blue, not clipped:
// outside 0 to 1 is outside what a screen shows.
func linearOf(point oklab) (float64, float64, float64) {
	long := point.lightness + 0.3963377774*point.greenRed + 0.2158037573*point.blueYellow
	medium := point.lightness - 0.1055613458*point.greenRed - 0.0638541728*point.blueYellow
	short := point.lightness - 0.0894841775*point.greenRed - 1.2914855480*point.blueYellow
	long, medium, short = long*long*long, medium*medium*medium, short*short*short
	return 4.0767416621*long - 3.3077115913*medium + 0.2309699292*short,
		-1.2684380046*long + 2.6097574011*medium - 0.3413193965*short,
		-0.0041960863*long - 0.7034186147*medium + 1.7076147010*short
}

// toLinear undoes sRGB's gamma: light as a screen adds it up.
func toLinear(channel uint8) float64 {
	value := float64(channel) / 255
	if value <= 0.04045 {
		return value / 12.92
	}
	return math.Pow((value+0.055)/1.055, 2.4)
}

func fromLinear(value float64) uint8 {
	value = max(0, min(1, value))
	if value <= 0.0031308 {
		value *= 12.92
	} else {
		value = 1.055*math.Pow(value, 1/2.4) - 0.055
	}
	return uint8(math.Round(value * 255))
}

// mixColours is from moved amount (0 to 1) of the way to to, in OKLab.
// Alpha mixes straight.
func mixColours(from color.NRGBA, to color.NRGBA, amount float64) color.NRGBA {
	if amount == 0 {
		return from
	}
	if amount == 1 {
		return to
	}
	start, end := toOklab(from), toOklab(to)
	between := func(a float64, b float64) float64 { return a + (b-a)*amount }
	alpha := uint8(math.Round(between(float64(from.A), float64(to.A))))
	return fromOklab(oklab{
		lightness:  between(start.lightness, end.lightness),
		greenRed:   between(start.greenRed, end.greenRed),
		blueYellow: between(start.blueYellow, end.blueYellow),
	}, alpha)
}

// lightenColour moves a colour's OKLab lightness by amount, -1 to 1.
func lightenColour(colour color.NRGBA, amount float64) color.NRGBA {
	if amount == 0 {
		return colour
	}
	point := toOklab(colour)
	point.lightness = max(0, min(1, point.lightness+amount))
	return fromOklab(point, colour.A)
}

// Over is a colour as it shows over a background: a see-through colour's
// swatch shows what it does, not its colour alone.
func Over(colour color.Color, background color.Color) color.Color {
	top, under := nrgba(colour), nrgba(background)
	blend := func(value uint8, base uint8) uint8 {
		return uint8((int(value)*int(top.A) + int(base)*(255-int(top.A)) + 127) / 255)
	}
	return color.NRGBA{blend(top.R, under.R), blend(top.G, under.G), blend(top.B, under.B), 0xff}
}

// Lightness is a colour's OKLab lightness, 0 for black to 1 for white,
// as the eye sees it: whether a background is light or dark.
func Lightness(colour color.Color) float64 {
	return toOklab(nrgba(colour)).lightness
}

// Difference is how far apart two colours look: their distance in OKLab,
// times 100. Under 2 is hard to see; 15 apart reads as two colours.
func Difference(first color.Color, second color.Color) float64 {
	one, other := toOklab(nrgba(first)), toOklab(nrgba(second))
	return 100 * math.Sqrt(math.Pow(one.lightness-other.lightness, 2)+
		math.Pow(one.greenRed-other.greenRed, 2)+
		math.Pow(one.blueYellow-other.blueYellow, 2))
}
