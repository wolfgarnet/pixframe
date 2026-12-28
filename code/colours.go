package code

import (
	"image/color"
	"strconv"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/syntax"
)

func hex(value uint32) color.Color {
	return color.NRGBA{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 0xff}
}

// onDark and onLight are code's colours on a dark and on a light page.
var (
	onDark = map[syntax.Kind]color.Color{
		syntax.Keyword: hex(0xff8b81), syntax.String: hex(0xa5d6ff), syntax.Number: hex(0x8ac4ff),
		syntax.Comment: hex(0x9aa4b0), syntax.Builtin: hex(0xffb27a), syntax.Function: hex(0xd9b8ff),
	}
	onLight = map[syntax.Kind]color.Color{
		syntax.Keyword: hex(0xb4232c), syntax.String: hex(0x0a4a8f), syntax.Number: hex(0x0550ae),
		syntax.Comment: hex(0x5c6470), syntax.Builtin: hex(0x8a3d00), syntax.Function: hex(0x6f3fc4),
	}
)

// Colours are code's colours for a theme: a set for dark pages or for light,
// told by the background, plain code in the text's colour. A kind the set
// has no colour for is its base's.
func Colours(theme *look.Theme) func(kind syntax.Kind, base syntax.Kind) color.Color {
	set := onDark
	red, green, blue, _ := theme.Background.RGBA()
	if 299*red+587*green+114*blue > 1000*0x7fff {
		set = onLight
	}
	return func(kind syntax.Kind, base syntax.Kind) color.Color {
		if colour, ok := set[kind]; ok {
			return colour
		}
		if colour, ok := set[base]; ok {
			return colour
		}
		return theme.Text
	}
}

func itoa(number int) string { return strconv.Itoa(number) }

func fill(target *ebiten.Image, x float64, y float64, width float64, height float64, colour color.Color) {
	vector.FillRect(target, float32(x), float32(y), float32(width), float32(height), colour, false)
}
