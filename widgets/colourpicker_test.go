package widgets

import (
	stdimage "image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

func TestColourPicker(t *testing.T) {
	kit, face := testKit(t)
	changes := 0
	picker := kit.ColourPicker(*face, func() { changes++ })
	ink := color.NRGBA{0x40, 0x60, 0x80, 0xff}
	red := color.NRGBA{0xff, 0, 0, 0xff}
	green := color.NRGBA{0, 0x80, 0, 0xff}
	_, short := picker.PreferredSize()

	picker.Begin(red, "", []Swatch{{Name: "ink", Colour: ink}}, []color.Color{green, ink, red, color.RGBA{0, 0x80, 0, 0xff}})
	assert.Equal(t, []color.Color{green, red}, picker.InUse(), "each once, none a palette entry has")
	assert.True(t, picker.Focused())
	_, tall := picker.PreferredSize()
	assert.Greater(t, tall, short, "a row for the colours in use")

	picker.SetLocation(stdimage.Rect(0, 0, 600, tall))
	geometry := picker.geometry()
	require.Len(t, geometry.inUse, 2)
	picker.Press(geometry.inUse[0].Min.Add(stdimage.Pt(1, 1)))
	assert.Equal(t, look.Format(green), look.Format(picker.Picked().Colour()), "a swatch in use starts from it")
	assert.Equal(t, "", picker.From())
	picker.Press(geometry.chips[0].Min.Add(stdimage.Pt(1, 1)))
	assert.Equal(t, "ink", picker.From(), "a palette swatch starts from its entry")
	assert.Equal(t, 2, changes)

	picker.Key(ebiten.KeyArrowDown, false)
	assert.Equal(t, 1, picker.Slider())
	picker.Key(ebiten.KeyArrowUp, false)
	picker.Key(ebiten.KeyArrowUp, false)
	assert.Equal(t, 3, picker.Slider(), "wrapping round to alpha")
	picker.Key(ebiten.KeyArrowLeft, true)
	assert.InDelta(t, 0.9, picker.Picked().Alpha, 1e-9, "Shift is a big step")
	assert.Equal(t, "alpha(ink, 90%)", picker.Expression())

	picker.Begin(red, "", nil, nil)
	assert.Empty(t, picker.InUse())
	_, height := picker.PreferredSize()
	assert.Equal(t, short, height)
}
