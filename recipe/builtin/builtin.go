// Package builtin lists the kinds pixframe offers, so a tool can run a
// recipe of them with no build. A new kind is added here.
package builtin

import (
	"github.com/wolfgarnet/pixframe/imagefs/browser"
	"github.com/wolfgarnet/pixframe/recipe"
)

// Kinds are pixframe's own kinds.
func Kinds() []recipe.Kind {
	return []recipe.Kind{
		browser.Recipe(),
	}
}

// Has says whether every kind a recipe's parts name is one of pixframe's
// own.
func Has(made recipe.Recipe) bool {
	names := map[string]bool{}
	for _, kind := range Kinds() {
		names[kind.Name] = true
	}
	for _, part := range made.Parts {
		if !names[part.Kind] {
			return false
		}
	}
	return true
}
