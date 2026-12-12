package look

import (
	"image/color"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// made is Make without the evaluator, for tests of the theme made.
func made(base Theme, source Source) (Theme, error) {
	theme, _, err := Make(base, source)
	return theme, err
}

func TestExpressions(t *testing.T) {
	tests := []struct {
		name       string
		expression string
		want       color.NRGBA
	}{
		{"hex", "#102030", color.NRGBA{0x10, 0x20, 0x30, 0xff}},
		{"hex with alpha", "#10203040", color.NRGBA{0x10, 0x20, 0x30, 0x40}},
		{"a colour of the base", "background", nrgba(Dark.Background)},
		{"a palette entry", "ink", color.NRGBA{0x20, 0x20, 0x20, 0xff}},
		{"alpha", "alpha(ink, 40%)", color.NRGBA{0x20, 0x20, 0x20, 0x66}},
		{"mix none of the way", "mix(ink, #ffffff, 0%)", color.NRGBA{0x20, 0x20, 0x20, 0xff}},
		{"mix all the way", `mix(ink, "#ffffff", 100%)`, color.NRGBA{0xff, 0xff, 0xff, 0xff}},
		{"mix black and white halfway, in OKLab", "mix(#000000, #ffffff, 50%)", color.NRGBA{0x63, 0x63, 0x63, 0xff}},
		{"mix alpha straight", "mix(#00000000, #000000ff, 50%)", color.NRGBA{0, 0, 0, 0x80}},
		{"lighten nothing", "lighten(ink, 0%)", color.NRGBA{0x20, 0x20, 0x20, 0xff}},
		{"lighten to the top", "lighten(ink, 100%)", color.NRGBA{0xff, 0xff, 0xff, 0xff}},
		{"darken to the bottom", "darken(ink, 100%)", color.NRGBA{0, 0, 0, 0xff}},
		{"lighten keeps alpha", "lighten(#20202080, 100%)", color.NRGBA{0xff, 0xff, 0xff, 0x80}},
		{"nested, with spaces", " alpha( mix( ink , ink , 30% ) , 50% ) ", color.NRGBA{0x20, 0x20, 0x20, 0x80}},
		{"a fraction", "alpha(ink, 50.5%)", color.NRGBA{0x20, 0x20, 0x20, 0x81}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			made, err := made(Dark, Source{
				Palette: map[string]any{"ink": "#202020", "probe": test.expression},
			})
			require.NoError(t, err)
			assert.Equal(t, test.want, made.Palette["probe"])
		})
	}
}

func TestOklabRoundTrip(t *testing.T) {
	for _, colour := range []color.NRGBA{{0, 0, 0, 0xff}, {0xff, 0xff, 0xff, 0xff}, {0x0d, 0x11, 0x17, 0xff}, {0xff, 0x2a, 0x9d, 0x55}, {0x3f, 0xb9, 0x50, 0xff}} {
		assert.Equal(t, colour, fromOklab(toOklab(colour), colour.A))
	}
}

func TestReferencesAndRename(t *testing.T) {
	tests := []struct {
		expression string
		references []string
		renamed    string
	}{
		{"ink", []string{"ink"}, "paper"},
		{`mix(ink, "#ink000", 20%)`, []string{"ink"}, `mix(paper, "#ink000", 20%)`},
		{"mix(inky, ink , 2%)", []string{"inky", "ink"}, "mix(inky, paper , 2%)"},
		{"alpha (ink, 5%)", []string{"ink"}, "alpha (paper, 5%)"},
		{"lighten(syntax.keyword, 5%)", []string{"syntax.keyword"}, "lighten(syntax.keyword, 5%)"},
		{"#abcdef", nil, "#abcdef"},
		{"mix(ink, ", []string{"ink"}, "mix(paper, "},
	}
	for _, test := range tests {
		t.Run(test.expression, func(t *testing.T) {
			assert.Equal(t, test.references, References(test.expression))
			assert.Equal(t, test.renamed, Rename(test.expression, "ink", "paper"))
		})
	}
}

func TestOver(t *testing.T) {
	assert.Equal(t, color.NRGBA{0x80, 0x80, 0x80, 0xff}, Over(color.NRGBA{0xff, 0xff, 0xff, 0x80}, color.NRGBA{0, 0, 0, 0xff}))
	assert.Equal(t, color.NRGBA{0x12, 0x34, 0x56, 0xff}, Over(color.NRGBA{0x12, 0x34, 0x56, 0xff}, color.NRGBA{0, 0, 0, 0xff}))
}

func TestPick(t *testing.T) {
	for _, colour := range []color.NRGBA{{0, 0, 0, 0xff}, {0xff, 0xff, 0xff, 0x80}, {0xff, 0x2a, 0x9d, 0xff}, {0x3f, 0xb9, 0x50, 0x55}, {0x0d, 0x11, 0x17, 0xff}} {
		pick := PickOf(colour)
		assert.Equal(t, colour, pick.Colour(), "round trip %v", colour)
		assert.True(t, pick.Shows())
	}
	grey := PickOf(color.NRGBA{0x80, 0x80, 0x80, 0xff})
	assert.InDelta(t, 0, grey.Chroma, 1e-4)
	assert.Zero(t, grey.Hue, "a grey has no hue")
	assert.False(t, Pick{Lightness: 0.5, Chroma: MaxChroma, Hue: 200, Alpha: 1}.Shows(), "too colourful to show")
	assert.InDelta(t, 120, PickOf(color.NRGBA{0, 0xff, 0, 0xff}).Hue, 30, "green's hue")
}

func TestPickExpression(t *testing.T) {
	ink := PickOf(color.NRGBA{0x40, 0x60, 0x80, 0xff})
	lighter, darker, faint := ink, ink, ink
	lighter.Lightness += 0.08
	darker.Lightness -= 0.125
	faint.Alpha = 0.4
	both := lighter
	both.Alpha = 0.4
	hued := ink
	hued.Hue += 10
	tests := []struct {
		name string
		pick Pick
		from string
		want string
	}{
		{"untouched", ink, "ink", "ink"},
		{"lighter", lighter, "ink", "lighten(ink, 8%)"},
		{"darker", darker, "ink", "darken(ink, 12.5%)"},
		{"fainter", faint, "ink", "alpha(ink, 40%)"},
		{"both", both, "ink", "alpha(lighten(ink, 8%), 40%)"},
		{"hue moved", hued, "ink", Format(hued.Colour())},
		{"from no entry", lighter, "", Format(lighter.Colour())},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, test.pick.Expression(test.from, ink))
		})
	}
	made, err := made(Dark, Source{Palette: map[string]any{"ink": Format(ink.Colour()), "probe": lighter.Expression("ink", ink)}})
	require.NoError(t, err)
	assert.Equal(t, lighter.Colour(), made.Palette["probe"], "the expression gives the colour picked")
}

func TestEffect(t *testing.T) {
	palette := map[string]any{"flame": "#ff8a3d"}
	scanlines := Dark
	scanlines.Effect = Effect{Name: "scanlines", Strength: 0.2}
	testCases := []struct {
		name   string
		base   Theme
		effect EffectSource
		want   Effect
	}{
		{"named, at its own strength", Dark, EffectSource{Name: "glow"}, Effect{Name: "glow", Strength: 0.35}},
		{"a strength and a tint from the palette", Dark, EffectSource{Name: "vignette", Strength: "60%", Tint: "darken(flame, 20%)"},
			Effect{Name: "vignette", Strength: 0.6, Tint: color.NRGBA{}}},
		{"the base's, stronger", scanlines, EffectSource{Strength: "50%"}, Effect{Name: "scanlines", Strength: 0.5}},
		{"another effect starts afresh", scanlines, EffectSource{Name: "grain"}, Effect{Name: "grain", Strength: 0.2}},
		{"none drops the base's", scanlines, EffectSource{Name: NoEffect}, Effect{}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			theme, err := made(testCase.base, Source{Palette: palette, Effect: &testCase.effect})
			require.NoError(t, err)
			if testCase.want.Tint != nil {
				// The tint is the colour its expression gives anywhere.
				same, err := made(Dark, Source{Palette: palette, Colours: map[string]any{"accent": testCase.effect.Tint}})
				require.NoError(t, err)
				assert.Equal(t, same.Accent, theme.Effect.Tint)
				testCase.want.Tint, theme.Effect.Tint = nil, nil
			}
			assert.Equal(t, testCase.want, theme.Effect)
		})
	}
	kept, err := made(scanlines, Source{})
	require.NoError(t, err)
	assert.Equal(t, scanlines.Effect, kept.Effect, "a theme made from one with scanlines keeps them")

	for _, test := range []struct {
		effect  EffectSource
		problem string
	}{
		{EffectSource{Name: "warp"}, "effect.name: warp is not an effect"},
		{EffectSource{Strength: "30%"}, "effect.name: name an effect"},
		{EffectSource{Name: "glow", Strength: "lots"}, "effect.strength:"},
		{EffectSource{Name: "glow", Tint: "smoke"}, "effect.tint:"},
	} {
		_, err := made(Dark, Source{Effect: &test.effect})
		assert.ErrorContains(t, err, test.problem)
	}
	assert.Equal(t, color.Black, Effect{Name: "vignette"}.Colour())
	assert.Equal(t, color.White, Effect{Name: "glow"}.Colour(), "glow keeps each colour's own light")
}
func TestParseColour(t *testing.T) {
	tests := []struct {
		text  string
		want  color.NRGBA
		fails bool
	}{
		{"#101418", color.NRGBA{0x10, 0x14, 0x18, 0xff}, false},
		{"#FF8080", color.NRGBA{0xff, 0x80, 0x80, 0xff}, false},
		{"#2f81f766", color.NRGBA{0x2f, 0x81, 0xf7, 0x66}, false},
		{" #000000 ", color.NRGBA{0, 0, 0, 0xff}, false},
		{"101418", color.NRGBA{}, true},
		{"#1014", color.NRGBA{}, true},
		{"#10141g", color.NRGBA{}, true},
		{"red", color.NRGBA{}, true},
	}
	for _, test := range tests {
		t.Run(test.text, func(t *testing.T) {
			colour, err := ParseColour(test.text)
			if test.fails {
				assert.ErrorContains(t, err, "write it as")
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.want, colour)
			assert.Equal(t, colour, mustParse(t, Format(colour)), "written back the same")
		})
	}
	assert.Equal(t, "#101418", Format(color.NRGBA{0x10, 0x14, 0x18, 0xff}))
	assert.Equal(t, "#2f81f766", Format(color.NRGBA{0x2f, 0x81, 0xf7, 0x66}))
}

func mustParse(t *testing.T, text string) color.NRGBA {
	t.Helper()
	colour, err := ParseColour(text)
	require.NoError(t, err)
	return colour
}

func TestLightnessAndDifference(t *testing.T) {
	assert.InDelta(t, 0, Lightness(color.Black), 0.001)
	assert.InDelta(t, 1, Lightness(color.White), 0.001)
	assert.Greater(t, Lightness(Light.Background), 0.5)
	assert.Less(t, Lightness(Dark.Background), 0.5)

	tests := []struct {
		name          string
		first, second color.Color
		low, high     float64
	}{
		{"the same", hex(0x257de0), hex(0x257de0), 0, 0.001},
		{"black and white", color.Black, color.White, 99.9, 100.1},
		{"blue and orange", hex(0x257de0), hex(0xf47230), 15, 100},
		{"a step apart", hex(0x808080), hex(0x818181), 0, 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			difference := Difference(test.first, test.second)
			assert.GreaterOrEqual(t, difference, test.low)
			assert.LessOrEqual(t, difference, test.high)
			assert.InDelta(t, difference, Difference(test.second, test.first), 0.0001)
		})
	}
}
