package look

import (
	"fmt"
	"image/color"
	"slices"
	"strings"
)

// Effect is a finish drawn over the whole window. A theme has one at most.
type Effect struct {
	// Name is one of EffectNames; "" is none.
	Name string
	// Strength is how strong it is, from 0 to 1.
	Strength float64
	// Tint colours it; nil gives the effect's own (see EffectDoes).
	Tint color.Color
}

// Colour is the effect's tint, or its own where it has none: white light
// for the glow, which then keeps each colour, black for the rest.
func (effect Effect) Colour() color.Color {
	switch {
	case effect.Tint != nil:
		return effect.Tint
	case effect.Name == "glow":
		return color.White
	}
	return color.Black
}

// EffectNames are the effects there are.
var EffectNames = []string{"scanlines", "glow", "grain", "vignette"}

// NoEffect names no effect, to drop a base's.
const NoEffect = "none"

// effectStrengths are the strengths an effect starts at when a theme
// names it without one: each a light touch.
var effectStrengths = map[string]float64{"scanlines": 0.25, "glow": 0.35, "grain": 0.2, "vignette": 0.4}

// EffectDoes says what an effect does, and what its tint is for.
func EffectDoes(name string) string {
	switch name {
	case "scanlines":
		return "darkens every other line, as an old screen; tint is the lines' colour, black when left out"
	case "glow":
		return "bright text and marks bleed light; tint colours the light, their own when left out"
	case "grain":
		return "a fine still noise, as film; tint is not used"
	case "vignette":
		return "darkens towards the corners; tint is the colour they go to, black when left out"
	}
	return "none"
}

// EffectSource is an effect as a settings file writes it: strength as a
// percent, tint as an expression. Each left out keeps the base's.
type EffectSource struct {
	Name     string
	Strength string
	Tint     any
}

// makeEffect lays source over a base's effect, a tint worked out by
// evaluate.
func makeEffect(base Effect, source EffectSource, evaluate func(value any) (color.NRGBA, error)) (Effect, error) {
	effect := base
	switch name := strings.TrimSpace(source.Name); {
	case name == NoEffect:
		return Effect{}, nil
	case name == "" || name == base.Name:
	case slices.Contains(EffectNames, name):
		// Another effect starts afresh: the base's strength and tint were
		// for its own.
		effect = Effect{Name: name, Strength: effectStrengths[name]}
	default:
		return Effect{}, fmt.Errorf("effect.name: %s is not an effect; use %s or %s", name, strings.Join(EffectNames, ", "), NoEffect)
	}
	if effect.Name == "" && (source.Strength != "" || source.Tint != nil) {
		return Effect{}, fmt.Errorf("effect.name: name an effect for its strength or tint: %s", strings.Join(EffectNames, ", "))
	}
	if source.Strength != "" {
		strength, err := Percent(source.Strength)
		if err != nil {
			return Effect{}, fmt.Errorf("effect.strength: %w", err)
		}
		effect.Strength = strength
	}
	if source.Tint != nil && source.Tint != "" {
		tint, err := evaluate(source.Tint)
		if err != nil {
			return Effect{}, fmt.Errorf("effect.tint: %w", err)
		}
		effect.Tint = tint
	}
	return effect, nil
}
