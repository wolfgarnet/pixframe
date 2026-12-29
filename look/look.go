// Package look holds a window's colours: the theme every app's window
// shares, its colours' names in settings files, expressions that work
// colours out from others, a picker in OKLCH, and effects over the
// window. An app's theme embeds Theme and adds colours of its own; the
// functions here work on the app's type, so its colours have names,
// expressions and live copies too.
package look

import (
	"fmt"
	"image/color"
	"strings"
)

// Theme is the colours every window has: its chrome, the parts that
// aren't the app's own content.
type Theme struct {
	Background       color.Color
	HeaderBackground color.Color
	Text             color.Color
	Dim              color.Color
	Accent           color.Color
	// Strong is bold text in Markdown.
	Strong color.Color
	// Selection is behind selected text.
	Selection color.Color
	// Match is behind a search match.
	Match color.Color

	// Buttons: Button at rest, then under the mouse and pressed. On is a
	// button of a set that is chosen; Picked a value chosen in a modal,
	// which has to stand out more.
	Button, ButtonHover, ButtonPressed       color.Color
	ButtonOn, ButtonOnHover, ButtonOnPressed color.Color
	Picked, PickedHover, PickedPressed       color.Color
	// Overlay dims the window behind a modal.
	Overlay color.Color
	// Creature draws the sun that turns while work goes on. The name is
	// from the ghost it was before, kept so themes still build.
	Creature color.Color
	// Shade dims the window, more lightly than Overlay, behind a box that
	// leaves the window readable, as a search box.
	Shade color.Color
	// Raised is behind a block set off inside a panel.
	Raised color.Color
	// ListSelected is behind the chosen entry of a list, ListFocused behind
	// the one the mouse or keys are on.
	ListSelected, ListFocused color.Color
	// ListMark picks out the marks at the start of a list entry.
	ListMark color.Color
	// ScrollTrack and ScrollThumb are a scrollbar drawn by hand.
	ScrollTrack, ScrollThumb color.Color
	// ScrollHandle is a scrollbar's handle in a panel, at rest, under the
	// mouse and dragged.
	ScrollHandle, ScrollHandleHover, ScrollHandlePressed color.Color
	// CheckMark is the tick in a checked box, on Accent.
	CheckMark color.Color

	// Roles: what the window draws with them. An app can have them follow
	// colours of its own (see RoleDefaults).
	//
	// Notice is a passing message; Problem one that stays until fixed.
	Notice, Problem color.Color
	// Link is a link in Markdown.
	Link color.Color
	// Tag is the names of the tags in front of a table cell's text or a
	// detail field's value; their brackets and commas are in the text's own
	// colour. Unset, it is Accent.
	Tag color.Color
	// Warning is the text of a table cell that wants a look, as a value in a
	// bad state. Unset, it is Problem.
	Warning color.Color
	// Highlight picks out words in text, as keys on a help page.
	Highlight color.Color
	// MatchText is the letters a query matched.
	MatchText color.Color
	// Border is round tooltips, boxes and side columns.
	Border color.Color
	// TooltipBackground is behind a tooltip.
	TooltipBackground color.Color

	// Palette are a theme's own colours by name, for its expressions and
	// those of a theme made from it. Built-in themes have none.
	Palette map[string]color.Color
	// Effect is a finish over the window.
	Effect Effect
}

// TagColour is the colour tags' names are drawn in: Tag, or Accent when the
// theme has none.
func (theme *Theme) TagColour() color.Color {
	if theme.Tag != nil {
		return theme.Tag
	}
	return theme.Accent
}

// WarningColour is the colour a warned cell's text is drawn in: Warning, or
// Problem when the theme has none, or Accent when it has neither.
func (theme *Theme) WarningColour() color.Color {
	if theme.Warning != nil {
		return theme.Warning
	}
	if theme.Problem != nil {
		return theme.Problem
	}
	return theme.Accent
}

// Chrome is the window's colours of a theme; through embedding, an app's
// theme has it too, which is how the functions here know one.
func (theme *Theme) Chrome() *Theme { return theme }

// Themed is a pointer to an app's theme: a type that embeds Theme.
type Themed[T any] interface {
	*T
	Chrome() *Theme
}

// Extended is an app's theme with colours that aren't fields of their
// own, as colours kept in a map. Its names join the fields' in
// ColourNames.
type Extended interface {
	ExtraColourNames() []string
	ExtraColour(name string) (color.Color, bool)
}

// ExtendedSetter sets an extra colour, on a pointer to an app's theme.
type ExtendedSetter interface {
	SetExtraColour(name string, colour color.Color) bool
}

// Roled is an app's theme whose roles follow colours of its own when a
// theme leaves them out: each role's name, and the name of the colour it
// follows.
type Roled interface {
	RoleDefaults() map[string]string
}

// Style is how text is drawn: bold, italic, both or neither.
type Style uint8

const (
	Bold Style = 1 << iota
	Italic
)

// ParseStyle reads a style as a settings file writes it.
func ParseStyle(value any) (Style, error) {
	text, _ := value.(string)
	switch strings.Join(strings.Fields(text), " ") {
	case "plain":
		return 0, nil
	case "bold":
		return Bold, nil
	case "italic":
		return Italic, nil
	case "bold italic", "italic bold":
		return Bold | Italic, nil
	}
	return 0, fmt.Errorf("%v is not a style; use bold, italic, bold italic or plain", value)
}

// FormatStyle writes a style as ParseStyle reads it.
func FormatStyle(style Style) string {
	switch style {
	case Bold:
		return "bold"
	case Italic:
		return "italic"
	case Bold | Italic:
		return "bold italic"
	}
	return "plain"
}
