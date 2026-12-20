// Command notes keeps notes in a Markdown file, written beside a preview
// of them: an app made from its recipe alone, as pixframe build would
// write it.
package main

import (
	"embed"

	"github.com/wolfgarnet/pixframe/markdown/page"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/textedit/textfile"
)

// files are the recipe and its icon.
//
//go:embed recipe.json icon.png
var files embed.FS

// kinds are the kinds the recipe's parts are made by.
func kinds() []recipe.Kind { return []recipe.Kind{page.Recipe(), textfile.Recipe()} }

func main() { recipe.Main(files, kinds()...) }
