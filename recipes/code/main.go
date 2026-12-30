// Command code shows the code in a folder to read: an app made from its recipe
// alone, as pixframe build would write it.
package main

import (
	"embed"

	"github.com/wolfgarnet/pixframe/code/browser"
	"github.com/wolfgarnet/pixframe/recipe"
)

// files are the recipe.
//
//go:embed recipe.json
var files embed.FS

// kinds are the kinds the recipe's parts are made by.
func kinds() []recipe.Kind { return []recipe.Kind{browser.Recipe()} }

func main() { recipe.Main(files, kinds()...) }
