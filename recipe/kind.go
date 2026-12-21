package recipe

import (
	"encoding/json"
	"fmt"
	stdimage "image"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/help"
)

// Kind makes a part of an app from its options. A package offers its
// kind by a function Recipe() recipe.Kind, in its recipe.go; KindOf
// makes one with typed options.
type Kind struct {
	// Name is the package's path, with "#name" for one of several kinds
	// of a package.
	Name string
	// Options gives a pointer to the kind's options, holding their
	// defaults, for a recipe's JSON to be read into.
	Options func() any
	// Make makes the part, from what Options gave, read.
	Make func(app *App, options any) (Part, error)
}

// KindOf makes a kind whose options are of type O: defaults gives them
// as they are when a recipe leaves them out, and make makes the part.
func KindOf[O any](name string, defaults func() O, make func(app *App, options O) (Part, error)) Kind {
	return Kind{
		Name: name,
		Options: func() any {
			options := defaults()
			return &options
		},
		Make: func(app *App, options any) (Part, error) {
			typed, ok := options.(*O)
			if !ok {
				return nil, fmt.Errorf("%s: options of type %T, not %T", name, options, typed)
			}
			return make(app, *typed)
		},
	}
}

// Part is a part of an app, made by its kind.
type Part interface {
	// Widget is what the layout places; nil for a part that only offers
	// actions, or lies over the window.
	Widget() widget.PreferredSizeLocateableWidget
	// Register gives the part its keys, overlays and polls. Parts are
	// registered in the recipe's order, before the app's dialogs, so
	// those open over them.
	Register(window *pixframe.Window)
	// Actions are what the part does, as it can now. An action's Key is
	// run by the app; the part doesn't read that key itself.
	Actions() []pixframe.Action
}

// Contextual is a part with rows a right click opens a context menu on:
// it calls open with where, once the cursor is on the row, so its
// actions act on it. The recipe's context says what the menu holds.
type Contextual interface {
	OnContext(open func(point stdimage.Point))
}

// Summarizer is a part with a line for the status bar.
type Summarizer interface {
	Summary() string
}

// Stateful is a part with state the user changes that lasts between
// runs: plain data with JSON names. SetState is given what State gave,
// as JSON, after the part is made.
type Stateful interface {
	State() any
	SetState(state json.RawMessage) error
}

// Helper is a part with keys of its own for the help page, beside its
// actions' keys.
type Helper interface {
	Help() []help.Key
}

// Keeper is a part that holds work the user hasn't saved: Unsaved names
// it, as the user calls it ("notes.md"), so quitting asks first.
type Keeper interface {
	Unsaved() []string
}

// Closer is a part with something to let go of when the app ends.
type Closer interface {
	Close()
}

// Basic is a part made of what it is given: a widget, its actions, and
// how it registers. For a kind with no type of its own.
type Basic struct {
	Placed     widget.PreferredSizeLocateableWidget
	Offers     func() []pixframe.Action
	Registered func(window *pixframe.Window)
}

func (part *Basic) Widget() widget.PreferredSizeLocateableWidget { return part.Placed }

func (part *Basic) Register(window *pixframe.Window) {
	if part.Registered != nil {
		part.Registered(window)
	}
}

func (part *Basic) Actions() []pixframe.Action {
	if part.Offers == nil {
		return nil
	}
	return part.Offers()
}
