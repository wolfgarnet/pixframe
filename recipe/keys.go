package recipe

import (
	"fmt"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
)

// shortcut is a key as an action's Key writes it: "ctrl+s",
// "ctrl+shift+e", "f5". Keys are physical: a letter is where it is on a
// US keyboard, as the window's own shortcuts are.
type shortcut struct {
	key     ebiten.Key
	control bool
	shift   bool
	alt     bool
}

// keyNames are names for keys beside ebiten's own.
var keyNames = map[string]ebiten.Key{
	"esc": ebiten.KeyEscape, "del": ebiten.KeyDelete, "ins": ebiten.KeyInsert,
	"left": ebiten.KeyArrowLeft, "right": ebiten.KeyArrowRight,
	"up": ebiten.KeyArrowUp, "down": ebiten.KeyArrowDown,
	"pgup": ebiten.KeyPageUp, "pgdn": ebiten.KeyPageDown, "return": ebiten.KeyEnter,
}

// parseShortcut reads a key as an action writes it.
func parseShortcut(written string) (shortcut, error) {
	words := strings.Split(strings.ToLower(strings.TrimSpace(written)), "+")
	var found shortcut
	for index, word := range words {
		if index < len(words)-1 {
			switch word {
			case "ctrl", "control", "cmd", "meta":
				found.control = true
			case "shift":
				found.shift = true
			case "alt", "option":
				found.alt = true
			default:
				return shortcut{}, fmt.Errorf("key %q: %q is no modifier", written, word)
			}
			continue
		}
		if key, ok := keyNames[word]; ok {
			found.key = key
			continue
		}
		if err := found.key.UnmarshalText([]byte(word)); err != nil || word == "" {
			return shortcut{}, fmt.Errorf("key %q: %q is no key", written, word)
		}
	}
	return found, nil
}

// pressed says whether the shortcut was just pressed, with its modifiers
// and no others.
func (wanted shortcut) pressed() bool {
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	return inpututil.IsKeyJustPressed(wanted.key) &&
		control == wanted.control &&
		ebiten.IsKeyPressed(ebiten.KeyShift) == wanted.shift &&
		ebiten.IsKeyPressed(ebiten.KeyAlt) == wanted.alt
}
