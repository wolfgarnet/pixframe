// Package fonts holds Go Mono, the window's one family, in its four
// styles: plain, bold, italic and bold italic.
package fonts

import (
	"bytes"
	"fmt"
	"slices"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"
	"golang.org/x/image/font/sfnt"

	"github.com/wolfgarnet/pixframe/look"
)

// data are the fonts as built in, by style.
var data = map[look.Style][]byte{
	0:                       gomono.TTF,
	look.Bold:               gomonobold.TTF,
	look.Italic:             gomonoitalic.TTF,
	look.Bold | look.Italic: gomonobolditalic.TTF,
}

// read is each style read, once, the first time any is asked for.
var read = sync.OnceValues(func() (map[look.Style]*text.GoTextFaceSource, error) {
	sources := map[look.Style]*text.GoTextFaceSource{}
	for style, font := range data {
		source, err := text.NewGoTextFaceSource(bytes.NewReader(font))
		if err != nil {
			return nil, fmt.Errorf("reading Go Mono, %s: %w", look.FormatStyle(style), err)
		}
		sources[style] = source
	}
	return sources, nil
})

// Source is Go Mono in a style. The fonts are built in, so an error means
// a broken build.
func Source(style look.Style) (*text.GoTextFaceSource, error) {
	sources, err := read()
	if err != nil {
		return nil, err
	}
	return sources[style], nil
}

// Face is Go Mono in a style at a size in pixels.
func Face(style look.Style, size float64) (*text.GoTextFace, error) {
	source, err := Source(style)
	if err != nil {
		return nil, err
	}
	return &text.GoTextFace{Source: source, Size: size}, nil
}

// parsed are the fonts parsed for their glyphs, once, the first time
// Missing is asked.
var parsed = sync.OnceValues(func() ([]*sfnt.Font, error) {
	var fonts []*sfnt.Font
	for style, font := range data {
		parsedFont, err := sfnt.Parse(font)
		if err != nil {
			return nil, fmt.Errorf("parsing Go Mono, %s: %w", look.FormatStyle(style), err)
		}
		fonts = append(fonts, parsedFont)
	}
	return fonts, nil
})

// Missing are the characters of text that a style of Go Mono has no glyph
// for, each once, in the order they come: the window draws a box for
// each. Line breaks and tabs are never missing. An app's tests can run
// its labels through it.
func Missing(text string) ([]rune, error) {
	fonts, err := parsed()
	if err != nil {
		return nil, err
	}
	return missing(fonts, text, "Go Mono")
}

// MissingFrom is Missing for a font of the app's own, given as the TrueType
// or OpenType data its face's source was made from: for a text face an app
// chooses.
func MissingFrom(font []byte, text string) ([]rune, error) {
	parsedFont, err := sfnt.Parse(font)
	if err != nil {
		return nil, fmt.Errorf("parsing the font: %w", err)
	}
	return missing([]*sfnt.Font{parsedFont}, text, "the font")
}

// missing are the characters of text one of fonts has no glyph for.
func missing(fonts []*sfnt.Font, text string, name string) ([]rune, error) {
	var buffer sfnt.Buffer
	var absent []rune
	for _, character := range text {
		if character == '\n' || character == '\t' || slices.Contains(absent, character) {
			continue
		}
		for _, font := range fonts {
			index, err := font.GlyphIndex(&buffer, character)
			if err != nil {
				return nil, fmt.Errorf("finding %q in %s: %w", character, name, err)
			}
			if index == 0 {
				absent = append(absent, character)
				break
			}
		}
	}
	return absent, nil
}
