// Command code shows a source file to read: an app made from its recipe
// alone, as pixframe build would write it.
package main

import (
	"embed"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/recipe"
)

// files are the recipe.
//
//go:embed recipe.json
var files embed.FS

// kinds are the kinds the recipe's parts are made by.
func kinds() []recipe.Kind { return []recipe.Kind{code.Recipe()} }

func main() { recipe.Main(files, kinds()...) }
