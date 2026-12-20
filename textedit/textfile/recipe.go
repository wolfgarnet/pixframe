package textfile

import (
	"errors"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/recipe"
)

// Kind is the text file's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/textedit/textfile"

// Recipe is the text file's kind: its options are Options, as JSON; the
// file is needed. It says in the status bar which file it is, and asks
// before quitting while it is changed.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			if options.File == "" {
				return nil, errors.New("file: missing")
			}
			file, err := New(app.Kit, recipe.Path(options.File), options)
			if err != nil {
				return nil, err
			}
			return &part{File: file}, nil
		})
}

// part is the text file as a recipe's part.
type part struct {
	*File
}

func (shown *part) Widget() widget.PreferredSizeLocateableWidget { return shown.page }

// Of is the text file a recipe's part is, false for a part of another
// kind.
func Of(made recipe.Part) (*File, bool) {
	shown, ok := made.(*part)
	if !ok {
		return nil, false
	}
	return shown.File, true
}
