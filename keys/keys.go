// Package keys reads keys the way the window means them: a shortcut by
// its physical key, a character by what was typed, so other keyboard
// layouts work.
package keys

import (
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// AltPressed is Alt with key, just pressed, as Alt+← for back.
func AltPressed(key ebiten.Key) bool {
	return ebiten.IsKeyPressed(ebiten.KeyAlt) && inpututil.IsKeyJustPressed(key)
}

// ControlPressed is Control (or Command) with key, just pressed. Matched
// by physical key, since Control turns off typed characters.
func ControlPressed(key ebiten.Key) bool {
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	return control && inpututil.IsKeyJustPressed(key)
}

// Typed says whether a character was typed this tick. Characters as ? or
// < sit on different keys in other layouts, so they are matched here.
func Typed(character rune) bool {
	for _, input := range ebiten.AppendInputChars(nil) {
		if input == character {
			return true
		}
	}
	return false
}
