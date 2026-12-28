package code

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/recipe"
)

// Kind is the view's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/code"

// Options say which file a recipe's view shows.
type Options struct {
	// File is the file shown; a leading ~ is the home folder.
	File string `json:"file"`
	// TabWidth is the columns between tab stops; 4 by default.
	TabWidth int `json:"tabWidth,omitempty"`
}

// Recipe is the view's kind: its options are Options, as JSON; the file is
// needed.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			if options.File == "" {
				return nil, errors.New("file: missing")
			}
			shown := &part{View: New(app.Kit), path: recipe.Path(options.File)}
			shown.TabWidth = options.TabWidth
			if err := shown.read(); err != nil {
				return nil, err
			}
			return shown, nil
		})
}

// part is the view as a recipe's part, with the file it reads.
type part struct {
	*View
	path string
}

func (shown *part) Widget() widget.PreferredSizeLocateableWidget { return shown.View }

func (shown *part) read() error {
	data, err := os.ReadFile(shown.path)
	if err != nil {
		return fmt.Errorf("reading the code: %w", err)
	}
	shown.SetText(filepath.Base(shown.path), string(data))
	return nil
}

// Actions are what can be done with the file.
func (shown *part) Actions() []pixframe.Action {
	return []pixframe.Action{{Name: "Read again", Run: func() {
		if err := shown.read(); err != nil && shown.window != nil {
			shown.window.Notices.Notify(err.Error())
		}
	}}}
}

// Summary says what is shown, for the status bar.
func (shown *part) Summary() string {
	if first, last, ok := shown.Picked(); ok {
		return fmt.Sprintf("%s — lines %d to %d of %d", shown.Name(), first+1, last+1, shown.Lines())
	}
	return fmt.Sprintf("%s — %d lines", shown.Name(), shown.Lines())
}

// Of is the view a recipe's part is, false for a part of another kind.
func Of(made recipe.Part) (*View, bool) {
	shown, ok := made.(*part)
	if !ok {
		return nil, false
	}
	return shown.View, true
}
