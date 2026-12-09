// Package fonts holds Go Mono, the window's one family, in its four
// styles: plain, bold, italic and bold italic.
package fonts

import (
	"bytes"
	"fmt"
	"sync"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/gofont/gomonobold"
	"golang.org/x/image/font/gofont/gomonobolditalic"
	"golang.org/x/image/font/gofont/gomonoitalic"

	"github.com/wolfgarnet/goreview/coreframe/look"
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
