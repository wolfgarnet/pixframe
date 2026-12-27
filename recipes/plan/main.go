// Command plan shows the steps of a job and what each waits for, as a
// graph: an app made from its recipe alone, as pixframe build would write
// it.
package main

import (
	"embed"

	"github.com/wolfgarnet/pixframe/graph"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
)

// files are the recipe and the steps it shows.
//
//go:embed recipe.json plan.csv
var files embed.FS

// kinds are the kinds the recipe's parts are made by.
func kinds() []recipe.Kind { return []recipe.Kind{source.Recipe(), graph.Recipe()} }

func main() { recipe.Main(files, kinds()...) }
