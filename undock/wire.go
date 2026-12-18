package undock

import (
	"bytes"
	"encoding/gob"
	"fmt"
	"maps"
	"slices"

	"github.com/wolfgarnet/pixframe/look"
)

// version is the wire's: a viewer refuses an app that speaks another, as
// when the binary was replaced while the app ran.
const version = 1

// messageKind says what a message is.
type messageKind uint8

const (
	// helloMessage is the app's first: the window to make.
	helloMessage messageKind = iota + 1
	// payloadMessage is the app's second: the kind and its payload.
	payloadMessage
	// askMessage is a viewer asking the app; answerMessage the app's
	// answer, by the ask's ID.
	askMessage
	answerMessage
	// failedMessage says a viewer could not open, and why.
	failedMessage
	// closeMessage closes a viewer: the app closes its windows.
	closeMessage
	// themeMessage is the app's theme, changed.
	themeMessage
)

// message is what crosses the channel. Body is the gob of what the kind
// says; Error, when set, is an answer's or a failure's error, as text,
// since an error's type doesn't cross processes.
type message struct {
	Kind  messageKind
	ID    uint64
	Name  string
	Body  []byte
	Error string
}

// hello is the window the app asks for: what it shows, and in the app's
// look.
type hello struct {
	Version int
	Title   string
	Width   int
	Height  int
	Scale   float64
	Theme   theme
	// Icon is the app's icon as PNG; none when empty.
	Icon  []byte
	Class string
	// X and Y are where the window opens, on the desktop: a wish, as
	// some desktops place windows themselves.
	X, Y int
	// Outlive keeps the window open when the app quits.
	Outlive bool
	// FrameWidth and FrameHeight are the frames' size, when the window
	// has frames: their memory is the viewer's fifth file.
	// Follow says the app's window follows its monitor's density, so the
	// viewer follows its own.
	Follow      bool
	FrameWidth  int
	FrameHeight int
}

// theme is a look.Source as text, which gob carries where it wouldn't
// carry the Source's values of any type.
type theme struct {
	Colours map[string]string
	Palette map[string]string
	Effect  *look.EffectSource
}

// box holds a value of any type at the top of a gob, which carries a nil
// slice or an empty struct there too.
type box[T any] struct {
	Value T
}

func encode(value any) ([]byte, error) {
	var buffer bytes.Buffer
	if err := gob.NewEncoder(&buffer).Encode(value); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func decode(body []byte, into any) error {
	return gob.NewDecoder(bytes.NewReader(body)).Decode(into)
}

// themeOf is a source as the wire writes it. A value that isn't text is
// refused: SourceOf writes only text.
func themeOf(source look.Source) (theme, error) {
	written := theme{Colours: map[string]string{}, Palette: map[string]string{}}
	for _, part := range []struct {
		name string
		from map[string]any
		to   map[string]string
	}{{"colours", source.Colours, written.Colours}, {"palette", source.Palette, written.Palette}} {
		for _, name := range slices.Sorted(maps.Keys(part.from)) {
			value, ok := part.from[name].(string)
			if !ok {
				return theme{}, fmt.Errorf("%s.%s is a %T; a theme is sent as text, as look.SourceOf writes it", part.name, name, part.from[name])
			}
			part.to[name] = value
		}
	}
	if source.Effect != nil {
		effect := *source.Effect
		if effect.Tint != nil {
			if _, ok := effect.Tint.(string); !ok {
				return theme{}, fmt.Errorf("effect.tint is a %T; a theme is sent as text, as look.SourceOf writes it", effect.Tint)
			}
		}
		written.Effect = &effect
	}
	return written, nil
}

// source is the theme as a look.Source again.
func (written theme) source() look.Source {
	source := look.Source{Colours: map[string]any{}, Palette: map[string]any{}, Effect: written.Effect}
	for name, value := range written.Colours {
		source.Colours[name] = value
	}
	for name, value := range written.Palette {
		source.Palette[name] = value
	}
	return source
}

// chrome is the theme's colours a look.Theme has, so Make takes them:
// an app's own colours are its builder's to make its theme with.
func (written theme) chrome() look.Source {
	source := written.source()
	known := look.ColourNames[look.Theme]()
	for name := range source.Colours {
		if !slices.Contains(known, name) {
			delete(source.Colours, name)
		}
	}
	return source
}

func init() {
	// The effect's tint is an any: gob carries it only as a type it knows.
	gob.Register("")
}
