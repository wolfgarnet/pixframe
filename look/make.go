package look

import (
	"errors"
	"fmt"
	"image/color"
	"maps"
	"slices"
	"strings"
)

// Source is a theme as a settings file writes it over its base: palette
// entries, colours by their names in ColourNames, and an effect. Every
// colour is an expression (see expression.go). An app reads what else its
// themes have, as lists of colours, and works them out with the Evaluate
// Make returns.
type Source struct {
	Palette map[string]any
	Colours map[string]any
	// Effect changes the base's effect; nil keeps it.
	Effect *EffectSource
}

// ErrNoSuchColour is a colour named that the theme hasn't.
var ErrNoSuchColour = errors.New("no such colour")

// Evaluate works out one more expression of the source Make was given,
// with the names it knows.
type Evaluate func(value any) (color.NRGBA, error)

// Make is base with source laid over it. Expressions are worked out in
// the order they need each other, a loop refused. A name the source
// doesn't set is the base's colour, or its palette's; a role the source
// doesn't set follows its colour, as RoleDefaults says, unless the base
// gave it one of its own. base itself is left as it is, but for maps of
// the app's own, which the app clones first. Errors start with the
// section and name, as colours.accent.
func Make[T any, P Themed[T]](base T, source Source) (T, Evaluate, error) {
	made := base
	chrome := P(&made).Chrome()
	chrome.Palette = maps.Clone(P(&base).Chrome().Palette)
	if chrome.Palette == nil {
		chrome.Palette = map[string]color.Color{}
	}
	known := ColourNames[T]()
	work := &resolver[T, P]{base: base, known: known, sources: map[string]any{}, done: map[string]color.NRGBA{}}

	for _, name := range slices.Sorted(maps.Keys(source.Palette)) {
		if err := checkPaletteName(name, known); err != nil {
			return base, nil, fmt.Errorf("palette.%s: %w", name, err)
		}
		work.sources[name] = source.Palette[name]
	}
	for name, value := range source.Colours {
		work.sources[name] = value
	}
	for role, follows := range roleDefaults[T]() {
		if _, set := source.Colours[role]; !set && FollowsDefault(base, role) {
			work.sources[role] = follows
		}
	}
	for _, name := range slices.Sorted(maps.Keys(work.sources)) {
		_, isPalette := source.Palette[name]
		if !isPalette && !slices.Contains(known, name) {
			return base, nil, fmt.Errorf("colours.%s: %w", name, ErrNoSuchColour)
		}
		colour, err := work.colour(name)
		if err != nil {
			return base, nil, err
		}
		if isPalette {
			chrome.Palette[name] = colour
		} else {
			setColour(&made, name, colour)
		}
	}
	if source.Effect != nil {
		effect, err := makeEffect(P(&base).Chrome().Effect, *source.Effect, work.evaluate)
		if err != nil {
			return base, nil, err
		}
		chrome.Effect = effect
	}
	return made, work.evaluate, nil
}

// checkPaletteName refuses a palette name an expression couldn't tell
// from a colour's, or couldn't read. A colour's name with a dot, as an
// app's, has a section before it, which a palette name can't have either.
func checkPaletteName(name string, known []string) error {
	section := func(colour string) bool {
		before, _, found := strings.Cut(colour, ".")
		return found && before == name
	}
	if slices.Contains(known, name) || slices.ContainsFunc(known, section) {
		return errors.New("a colour of the theme has that name; pick another")
	}
	if name == "" || !isLetter(name[0]) || strings.Contains(name, ".") {
		return errors.New("a palette name starts with a letter and has no dots")
	}
	for index := range len(name) {
		if !isNameCharacter(name[index]) {
			return errors.New("a palette name has letters, digits, - and _ only")
		}
	}
	return nil
}

func isLetter(character byte) bool {
	return (character >= 'a' && character <= 'z') || (character >= 'A' && character <= 'Z')
}

// resolver works out a source's colours, each once, following the names
// they use.
type resolver[T any, P Themed[T]] struct {
	base  T
	known []string
	// sources are the expressions by name, palette entries and colours
	// together: their names can't clash.
	sources map[string]any
	done    map[string]color.NRGBA
	// working are the names being worked out, outermost first, to find a
	// loop.
	working []string
}

// colour is the colour a source's name gives. Its error names the name.
func (work *resolver[T, P]) colour(name string) (color.NRGBA, error) {
	if colour, ok := work.done[name]; ok {
		return colour, nil
	}
	if at := slices.Index(work.working, name); at >= 0 {
		loop := append(slices.Clone(work.working[at:]), name)
		return color.NRGBA{}, &resolveError{fmt.Errorf("%s: a loop: %s", work.key(work.working[at]), strings.Join(loop, " → "))}
	}
	work.working = append(work.working, name)
	defer func() { work.working = work.working[:len(work.working)-1] }()
	colour, err := work.evaluate(work.sources[name])
	if err != nil {
		var named *resolveError
		if errors.As(err, &named) {
			return color.NRGBA{}, err
		}
		return color.NRGBA{}, &resolveError{fmt.Errorf("%s: %w", work.key(name), err)}
	}
	work.done[name] = colour
	return colour, nil
}

// key is where a source's name sits in the file.
func (work *resolver[T, P]) key(name string) string {
	if slices.Contains(work.known, name) {
		return "colours." + name
	}
	return "palette." + name
}

// evaluate works out one expression as a file holds it.
func (work *resolver[T, P]) evaluate(value any) (color.NRGBA, error) {
	text, ok := value.(string)
	if !ok {
		return color.NRGBA{}, fmt.Errorf("%v is not a colour; write it as \"#rrggbb\", quoted, or %s", value, expressionHelp)
	}
	return evaluate(text, work.find)
}

// find is the colour a name in an expression stands for: the source's own,
// then the base's palette, then the base's colour. A colour naming itself
// means the base's, so text: lighten(text, 5%) lightens the base's text.
func (work *resolver[T, P]) find(name string) (color.NRGBA, error) {
	itself := len(work.working) > 0 && work.working[len(work.working)-1] == name
	if _, ok := work.sources[name]; ok && !itself {
		return work.colour(name)
	}
	if colour, ok := P(&work.base).Chrome().Palette[name]; ok {
		return nrgba(colour), nil
	}
	if colour, ok := ColourOf(work.base, name); ok && colour != nil {
		return nrgba(colour), nil
	}
	return color.NRGBA{}, fmt.Errorf("%q is not a colour, nor the name of one; %s", name, expressionHelp)
}

// resolveError is an error that already says which name it is about.
type resolveError struct{ err error }

func (named *resolveError) Error() string { return named.err.Error() }
func (named *resolveError) Unwrap() error { return named.err }
