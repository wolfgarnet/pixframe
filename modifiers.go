package coreframe

import "github.com/hajimehoshi/ebiten/v2"

// Modifiers are the keys held with a key or a click. Every part takes
// them with its Key and Pointer, so a test says what was held.
type Modifiers struct {
	Shift   bool
	Control bool
	Alt     bool
}

// HeldModifiers are the modifiers held now. Command counts as Control.
func HeldModifiers() Modifiers {
	return Modifiers{
		Shift:   ebiten.IsKeyPressed(ebiten.KeyShift),
		Control: ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta),
		Alt:     ebiten.IsKeyPressed(ebiten.KeyAlt),
	}
}
