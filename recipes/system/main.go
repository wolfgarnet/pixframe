// Command system shows the machine at a glance, its processes, disks
// and load, read from its own commands: an app made from its recipe
// alone, as pixframe build would write it. Its commands are Linux's.
package main

import (
	"embed"

	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/live"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
	"github.com/wolfgarnet/pixframe/table/sourced"
	"github.com/wolfgarnet/pixframe/tree"
)

// files are the recipe and its icon.
//
//go:embed recipe.json icon.png
var files embed.FS

// kinds are the kinds the recipe's parts are made by.
func kinds() []recipe.Kind {
	return []recipe.Kind{source.Recipe(), sourced.Recipe(), chart.Recipe(), tree.Recipe(), live.Recipe()}
}

func main() { recipe.Main(files, kinds()...) }
