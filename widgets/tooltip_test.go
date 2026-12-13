package widgets

import (
	"bytes"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/wolfgarnet/pixframe/fonts"
)

// proportional is Go's regular face, whose letters differ in width.
func proportional(t *testing.T, size float64) text.Face {
	t.Helper()
	source, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	require.NoError(t, err)
	return &text.GoTextFace{Source: source, Size: size}
}

func TestWrapWords(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	mono := text.Face(plain)
	// A column is a character of mono, and a little more, so a line of
	// exactly that many fits.
	columns := func(count int) float64 { return float64(count)*text.Advance("x", mono) + 0.5 }
	tests := []struct {
		name  string
		text  string
		width float64
		face  text.Face
		want  string
	}{
		{"short", "Copy the answer.", columns(20), mono, "Copy the answer."},
		{"broken between words", "Write the value where Save to points", columns(16), mono, "Write the value\nwhere Save to\npoints"},
		{"a long word left whole", "see ~/.config/app/settings.yaml now", columns(10), mono, "see\n~/.config/app/settings.yaml\nnow"},
		{"spaces squeezed", "  a   b  ", columns(10), mono, "a b"},
		{"empty", "", columns(10), mono, ""},
		{"narrow letters fit more", "ill ill ill ill", text.Advance("ill ill ill ill", proportional(t, 12)), proportional(t, 12), "ill ill ill ill"},
		{"wide letters fit fewer", "MMM MMM MMM MMM", text.Advance("ill ill ill ill", proportional(t, 12)), proportional(t, 12), "MMM\nMMM\nMMM\nMMM"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, WrapWords(test.text, test.width, test.face))
		})
	}
}

func TestKitFaces(t *testing.T) {
	theme := testKit(t).Theme
	bare := Kit{Theme: theme, Scale: 2}
	fallback, ok := (*bare.TextFace()).(*text.GoTextFace)
	require.True(t, ok)
	assert.Equal(t, float64(TextSize*2), fallback.Size, "Go Mono at the text size, scaled")
	assert.Same(t, bare.TextFace(), bare.TextFace(), "one face for every part")
	assert.Same(t, bare.TextFace(), bare.MonoFace(), "Go Mono is monospaced already")

	chosen := proportional(t, 20)
	withText := Kit{Theme: theme, Scale: 1, Text: &chosen}
	assert.Same(t, &chosen, withText.TextFace())
	mono, ok := (*withText.MonoFace()).(*text.GoTextFace)
	require.True(t, ok)
	assert.Equal(t, 20.0, mono.Size, "the monospaced face falls back at the text face's size")
	assert.InDelta(t, text.Advance("i", mono), text.Advance("M", mono), 0.01, "and is monospaced")
}
