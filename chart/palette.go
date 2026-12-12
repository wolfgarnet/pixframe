package chart

import (
	"image/color"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

// The series' colours, a set for light backgrounds and one for dark: the
// same eight hues, each stepped to stand out on its background. The order
// is what keeps neighbours apart for colour-blind eyes, so it is fixed; a
// test checks it.
var (
	lightSeries = []color.Color{
		hex(0x257de0), // blue
		hex(0xf47230), // orange
		hex(0x00b894), // aqua
		hex(0xf2a600), // yellow
		hex(0xee7fac), // magenta
		hex(0x008a17), // green
		hex(0x6a4ce2), // violet
		hex(0xec4647), // red
	}
	darkSeries = []color.Color{
		hex(0x338ced),
		hex(0xe76624),
		hex(0x00a888),
		hex(0xd28e05),
		hex(0xe24d8b),
		hex(0x0aac23),
		hex(0x9887ef),
		hex(0xeb6263),
	}
)

// Slots is how many series have colours of their own; past them, series
// fold into one called Other.
const Slots = 8

func hex(value uint32) color.NRGBA {
	return color.NRGBA{uint8(value >> 16), uint8(value >> 8), uint8(value), 0xff}
}

// SeriesColoured is an app's theme with series colours of its own, as
// colours its users can set.
type SeriesColoured interface {
	SeriesColours() []color.Color
}

// Palette is the series' colours for a theme: the theme's own when it has
// them, else the set for its background, light or dark.
func Palette(theme any, background color.Color) []color.Color {
	if coloured, ok := theme.(SeriesColoured); ok {
		if own := coloured.SeriesColours(); len(own) > 0 {
			return own
		}
	}
	return DefaultPalette(background)
}

// DefaultPalette is the set of series colours that suits a background.
func DefaultPalette(background color.Color) []color.Color {
	source := darkSeries
	if look.Lightness(background) > 0.6 {
		source = lightSeries
	}
	return append([]color.Color(nil), source...)
}

// Colour is a series' colour: its own, or its slot's. The slot is the
// series' place among all the chart's series, hidden ones included, so
// hiding one doesn't repaint the rest.
func Colour(series Series, slot int, palette []color.Color) color.Color {
	if series.Colour != nil {
		return series.Colour
	}
	if len(palette) == 0 {
		return color.Gray{Y: 0x80}
	}
	return palette[slot%len(palette)]
}
