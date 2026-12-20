package source

import (
	"fmt"
	"slices"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/recipe"
)

// Kind is the source's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/source"

// Recipe is the source's kind: its options are Options, as JSON. It has
// no place of its own; the parts that show its data name it by its id,
// as "source": "sales", and come after it in the recipe.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			source, err := New(options, app.Recipe.Folder)
			if err != nil {
				return nil, err
			}
			return &part{Source: source}, nil
		})
}

// part is the source as a recipe's part.
type part struct {
	*Source
}

func (shown *part) Widget() widget.PreferredSizeLocateableWidget { return nil }

// Of is the source a recipe's part is, false for a part of another kind.
func Of(made recipe.Part) (*Source, bool) {
	shown, ok := made.(*part)
	if !ok {
		return nil, false
	}
	return shown.Source, true
}

// Find is the source a part names by id, for a kind that shows one's
// data: it must be a source, and come before the part in the recipe.
func Find(app *recipe.App, id string) (*Source, error) {
	if id == "" {
		return nil, fmt.Errorf("source: missing")
	}
	made := app.Part(id)
	if made == nil {
		if slices.ContainsFunc(app.Recipe.Parts, func(entry recipe.PartEntry) bool { return entry.ID == id }) {
			return nil, fmt.Errorf("source: %q comes after this part; list it before", id)
		}
		return nil, fmt.Errorf("source: no part %q", id)
	}
	found, ok := Of(made)
	if !ok {
		return nil, fmt.Errorf("source: %q is no source", id)
	}
	return found, nil
}
