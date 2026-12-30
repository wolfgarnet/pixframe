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
	if isLight(theme) {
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

// NoteColours are a note's: its label, bar and box, and what is behind it.
type NoteColours struct {
	Label  color.Color
	Ground color.Color
}

// Palette is the colours of changes, of folds, of names and of notes.
type Palette struct {
	// Added and Removed are behind lines added and removed, AddedWord and
	// RemovedWord behind the words changed in them, and AddedSign and
	// RemovedSign the + and - before them.
	Added       color.Color
	AddedWord   color.Color
	AddedSign   color.Color
	Removed     color.Color
	RemovedWord color.Color
	RemovedSign color.Color
	// WordText is the words changed themselves, to be read on what is behind
	// them; as other code when left out, or seen through.
	WordText color.Color
	// Changed is the tick beside the scrollbar of a change that both adds and
	// removes; one that does either has its sign's colour.
	Changed color.Color
	// Fold is behind the row that stands for lines folded.
	Fold color.Color
	// AddedFaded and RemovedFaded are behind lines the Decoration fades, and
	// Faded gives the colour their code fades to; halfway into the background
	// when left out.
	AddedFaded   color.Color
	RemovedFaded color.Color
	Faded        func(colour color.Color) color.Color
	// Number is the line numbers.
	Number color.Color
	// Row is over the row the mouse is on; nothing when left out.
	Row color.Color
	// Line is over the line pressed where a drag selects letters: it is where
	// the reader is, and nothing selected.
	Line color.Color
	// Name is over the name the mouse is on, and Mark over the piece marked:
	// both see-through, as they lie over other colours. A whole line marked
	// has half of it. Lead is over a name that leads somewhere, and Found over
	// the place found gone to last: nothing when left out, a line being under
	// them.
	Name  color.Color
	Mark  color.Color
	Lead  color.Color
	Found color.Color
	// Notes are the notes' colours, by tone.
	Notes map[Tone]NoteColours
}

// tone is a tone's colours, a plain note's for one not known.
func (palette Palette) tone(tone Tone) NoteColours {
	if colours, ok := palette.Notes[tone]; ok {
		return colours
	}
	return palette.Notes[TonePlain]
}

// PaletteOf is the palette for a theme: green and red mixed into its
// background, so they suit pages of any colour.
func PaletteOf(theme *look.Theme) Palette {
	green, red, line, word := color.Color(hex(0x3fb950)), color.Color(hex(0xf85149)), 0.16, 0.36
	if isLight(theme) {
		green, red, line, word = hex(0x1a7f37), hex(0xcf222e), 0.10, 0.24
	}
	talk := color.Color(hex(0x8ac4ff))
	if isLight(theme) {
		talk = hex(0x0550ae)
	}
	notes := map[Tone]NoteColours{}
	for tone, label := range map[Tone]color.Color{
		TonePlain: theme.Accent, ToneTalk: talk, ToneDone: theme.Dim, ToneWarning: theme.WarningColour(), ToneFailure: red,
	} {
		notes[tone] = NoteColours{Label: label, Ground: mix(theme.Background, label, 0.08)}
	}
	return Palette{
		Notes: notes,
		Added: mix(theme.Background, green, line), AddedWord: mix(theme.Background, green, word), AddedSign: green,
		Removed: mix(theme.Background, red, line), RemovedWord: mix(theme.Background, red, word), RemovedSign: red,
		Fold: mix(theme.Background, theme.Text, 0.05),
		Name: through(theme.Text, 0.10), Mark: through(theme.Accent, 0.28), Line: through(theme.Text, 0.13),
		Changed: theme.WarningColour(), Number: theme.Dim,
	}
}

// faded is what a colour of code fades to.
func (view *View) faded(palette Palette, colour color.Color) color.Color {
	if palette.Faded != nil {
		return palette.Faded(colour)
	}
	return mix(view.kit.Theme.Background, colour, 0.5)
}

// half is a colour half as strong.
func half(colour color.Color) color.Color {
	made := color.NRGBAModel.Convert(colour).(color.NRGBA)
	made.A /= 2
	return made
}

// seen says whether a colour shows at all.
func seen(colour color.Color) bool {
	if colour == nil {
		return false
	}
	_, _, _, alpha := colour.RGBA()
	return alpha > 0
}

func (view *View) palette() Palette {
	palette := PaletteOf(view.kit.Theme)
	if view.Palette == nil {
		return palette
	}
	own := view.Palette()
	for _, each := range []struct{ to, from *color.Color }{
		{&palette.Added, &own.Added}, {&palette.AddedWord, &own.AddedWord}, {&palette.AddedSign, &own.AddedSign},
		{&palette.Removed, &own.Removed}, {&palette.RemovedWord, &own.RemovedWord}, {&palette.RemovedSign, &own.RemovedSign},
		{&palette.Fold, &own.Fold}, {&palette.Name, &own.Name}, {&palette.Mark, &own.Mark}, {&palette.WordText, &own.WordText},
		{&palette.Changed, &own.Changed}, {&palette.AddedFaded, &own.AddedFaded}, {&palette.RemovedFaded, &own.RemovedFaded},
		{&palette.Number, &own.Number}, {&palette.Row, &own.Row}, {&palette.Line, &own.Line}, {&palette.Lead, &own.Lead},
		{&palette.Found, &own.Found},
	} {
		if *each.from != nil {
			*each.to = *each.from
		}
	}
	palette.Faded = own.Faded
	for tone, colours := range own.Notes {
		made := palette.tone(tone)
		if colours.Label != nil {
			made.Label = colours.Label
		}
		if colours.Ground != nil {
			made.Ground = colours.Ground
		}
		palette.Notes[tone] = made
	}
	return palette
}

// mix is a colour with some of another in it.
func mix(from color.Color, to color.Color, amount float64) color.Color {
	one, other := color.NRGBAModel.Convert(from).(color.NRGBA), color.NRGBAModel.Convert(to).(color.NRGBA)
	between := func(first uint8, second uint8) uint8 {
		return uint8(float64(first)*(1-amount) + float64(second)*amount + 0.5)
	}
	return color.NRGBA{R: between(one.R, other.R), G: between(one.G, other.G), B: between(one.B, other.B), A: 0xff}
}

// through is a colour seen through, by how much of it there is.
func through(of color.Color, amount float64) color.Color {
	made := color.NRGBAModel.Convert(of).(color.NRGBA)
	made.A = uint8(amount*255 + 0.5)
	return made
}

func isLight(theme *look.Theme) bool {
	red, green, blue, _ := theme.Background.RGBA()
	return 299*red+587*green+114*blue > 1000*0x7fff
}

func itoa(number int) string { return strconv.Itoa(number) }

func fill(target *ebiten.Image, x float64, y float64, width float64, height float64, colour color.Color) {
	vector.FillRect(target, float32(x), float32(y), float32(width), float32(height), colour, false)
}
