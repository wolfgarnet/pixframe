// Package hello is a module's own kinds, for the tests of pixframe build:
// a greeting, and the same greeting loud.
package hello

import (
	"strings"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/recipe"
)

// Options are a greeting's.
type Options struct {
	// Greeting is what it says.
	Greeting string `json:"greeting,omitempty"`
}

// Recipe is the greeting's kind.
func Recipe() recipe.Kind { return kind("example.com/parts/hello", false) }

// RecipeLoud is the loud greeting's kind.
func RecipeLoud() recipe.Kind { return kind("example.com/parts/hello#loud", true) }

func kind(name string, loud bool) recipe.Kind {
	return recipe.KindOf(name,
		func() Options { return Options{Greeting: "Hello"} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			greeting := options.Greeting
			if loud {
				greeting = strings.ToUpper(greeting)
			}
			text := widget.NewText(widget.TextOpts.Text(greeting, app.Kit.TextFace(), app.Kit.Theme.Text))
			return &recipe.Basic{Placed: text, Offers: func() []pixframe.Action {
				return []pixframe.Action{{Name: "Greet", Run: func() { app.Window.Notices.Notify(greeting) }}}
			}}, nil
		})
}
