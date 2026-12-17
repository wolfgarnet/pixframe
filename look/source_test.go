package look

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSourceOfGivesTheThemeBack(t *testing.T) {
	tinted := Dark
	tinted.Effect = Effect{Name: "glow", Strength: 0.5, Tint: color.NRGBA{R: 0xff, A: 0xff}}
	tinted.Palette = map[string]color.Color{"ember": color.NRGBA{R: 0xc0, G: 0x40, A: 0xff}}
	tests := map[string]struct {
		theme Theme
		base  Theme
	}{
		"dark over light":  {theme: Dark, base: Light},
		"light over dark":  {theme: Light, base: Dark},
		"with an effect":   {theme: tinted, base: Light},
		"no effect at all": {theme: Light, base: tinted},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			made, _, err := Make(test.base, SourceOf(test.theme))
			require.NoError(t, err)
			for _, colour := range ColourNames[Theme]() {
				want, _ := ColourOf(test.theme, colour)
				got, _ := ColourOf(made, colour)
				if want == nil {
					continue
				}
				assert.Equal(t, Format(want), Format(got), colour)
			}
			assert.Equal(t, test.theme.Effect.Name, made.Effect.Name)
			assert.InDelta(t, test.theme.Effect.Strength, made.Effect.Strength, 0.001)
			// Make keeps the base's palette, and adds the theme's.
			for entry, colour := range test.theme.Palette {
				assert.Equal(t, Format(colour), Format(made.Palette[entry]), entry)
			}
		})
	}
}
