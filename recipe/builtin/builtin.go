// Package builtin lists the kinds pixframe offers, so a tool can run a
// recipe of them with no build. A new kind is added here.
package builtin

import (
	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/code"
	codebrowser "github.com/wolfgarnet/pixframe/code/browser"
	"github.com/wolfgarnet/pixframe/graph"
	"github.com/wolfgarnet/pixframe/imagefs/browser"
	"github.com/wolfgarnet/pixframe/live"
	"github.com/wolfgarnet/pixframe/markdown/page"
	"github.com/wolfgarnet/pixframe/recipe"
	sequence "github.com/wolfgarnet/pixframe/sequence/page"
	"github.com/wolfgarnet/pixframe/sheet"
	"github.com/wolfgarnet/pixframe/source"
	"github.com/wolfgarnet/pixframe/table/sourced"
	"github.com/wolfgarnet/pixframe/textedit/textfile"
	"github.com/wolfgarnet/pixframe/tree"
)

// Kinds are pixframe's own kinds.
func Kinds() []recipe.Kind {
	return []recipe.Kind{
		browser.Recipe(),
		chart.Recipe(),
		code.Recipe(),
		codebrowser.Recipe(),
		graph.Recipe(),
		live.Recipe(),
		page.Recipe(),
		sequence.Recipe(),
		sheet.Recipe(),
		source.Recipe(),
		sourced.Recipe(),
		textfile.Recipe(),
		tree.Recipe(),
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
