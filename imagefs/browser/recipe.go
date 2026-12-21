package browser

import (
	"encoding/json"
	"fmt"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/help"
	"github.com/wolfgarnet/pixframe/recipe"
)

// Kind is the browser's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/imagefs/browser"

// Recipe is the browser's kind: its options are Options, as JSON. It
// opens with the app's files dialog and asks in its command line, shows
// its summary in the status bar when the recipe says so, and keeps its
// State.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			options.KeepSaved, options.TempDir = expandPath(options.KeepSaved), expandPath(options.TempDir)
			browser := New(app.Kit, options)
			browser.Files = app.Files
			browser.Commands = app.Commands
			return &part{Browser: browser}, nil
		})
}

// part is the browser as a recipe's part.
type part struct {
	*Browser
}

func (shown *part) Widget() widget.PreferredSizeLocateableWidget { return shown.Container }

func (shown *part) State() any { return shown.Browser.State() }

func (shown *part) SetState(data json.RawMessage) error {
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("the browser's state: %w", err)
	}
	shown.Browser.SetState(state)
	return nil
}

func (shown *part) Help() []help.Key { return shown.HelpKeys() }

// Of is the browser a recipe's part is, false for a part of another
// kind: for an app, or a test, that works with it.
func Of(made recipe.Part) (*Browser, bool) {
	shown, ok := made.(*part)
	if !ok {
		return nil, false
	}
	return shown.Browser, true
}

// expandPath makes a recipe's path the system's; "" stays "".
func expandPath(written string) string {
	if written == "" {
		return ""
	}
	return recipe.Path(written)
}
