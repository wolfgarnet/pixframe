package page

import (
	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/recipe"
)

// Kind is the page's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/markdown/page"

// Recipe is the page's kind: its options are Options, as JSON.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			path := ""
			if options.File != "" {
				path = recipe.Path(options.File)
			}
			shown, err := New(app.Kit, options.Text, path)
			if err != nil {
				return nil, err
			}
			return &part{Page: shown}, nil
		})
}

// part is the page as a recipe's part.
type part struct {
	*Page
}

func (shown *part) Widget() widget.PreferredSizeLocateableWidget { return shown.shown }

// Of is the page a recipe's part is, false for a part of another kind.
func Of(made recipe.Part) (*Page, bool) {
	shown, ok := made.(*part)
	if !ok {
		return nil, false
	}
	return shown.Page, true
}
