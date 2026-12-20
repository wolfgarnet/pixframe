// Command images shows what is inside a container image: an app made
// from its recipe alone, as pixframe build would write it.
package main

import (
	"embed"

	"github.com/wolfgarnet/pixframe/imagefs/browser"
	"github.com/wolfgarnet/pixframe/recipe"
)

// files are the recipe and its icon.
//
//go:embed recipe.json icon.png
var files embed.FS

// kinds are the kinds the recipe's parts are made by.
func kinds() []recipe.Kind { return []recipe.Kind{browser.Recipe()} }

func main() { recipe.Main(files, kinds()...) }
