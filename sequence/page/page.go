// Package page shows a Mermaid sequence diagram as a part of a window: a
// text given, or a file read again when it changes.
package page

import (
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/sequence"
	"github.com/wolfgarnet/pixframe/sequence/mermaid"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Kind is the diagram's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/sequence/page"

// Options say what the diagram is: its text, or a file that holds it.
type Options struct {
	// Text is the diagram, in Mermaid, from sequenceDiagram on.
	Text string `json:"text,omitempty"`
	// File holds the diagram: read again when it changes, and by F5.
	File string `json:"file,omitempty"`
}

// watchEvery is how many ticks pass between looks at the file.
const watchEvery = 60

// Page is a sequence diagram shown, read from its text or its file.
type Page struct {
	View *sequence.View

	window   *pixframe.Window
	path     string
	source   string
	modified time.Time
	ticks    int
	problem  string
}

// New shows a diagram's text, or with a path, the file there.
func New(kit widgets.Kit, text string, path string) *Page {
	page := &Page{View: sequence.New(kit), path: path, source: text}
	if path != "" {
		page.read()
	}
	page.show()
	return page
}

// read reads the file; one that isn't there, or can't be read, is the
// problem shown.
func (page *Page) read() {
	info, err := os.Stat(page.path)
	if err == nil {
		var data []byte
		if data, err = os.ReadFile(page.path); err == nil {
			page.source, page.modified, page.problem = string(data), info.ModTime(), ""
			return
		}
	}
	page.source, page.modified = "", time.Time{}
	page.problem = fmt.Errorf("reading %s: %w", filepath.Base(page.path), err).Error()
}

// show parses the source and lays it out; a mistake is the problem shown.
func (page *Page) show() {
	if page.problem != "" && page.source == "" {
		page.View.SetDiagram(sequence.Diagram{})
		return
	}
	diagram, err := mermaid.Parse(page.source)
	if err != nil {
		page.problem = err.Error()
		page.View.SetDiagram(sequence.Diagram{})
		return
	}
	page.View.SetDiagram(diagram)
	page.problem = page.View.Problem()
}

// Problem says why there is no diagram, "" when there is one.
func (page *Page) Problem() string { return page.problem }

// SetText shows another diagram's text.
func (page *Page) SetText(text string) {
	page.source, page.problem = text, ""
	page.show()
}

// Register gives the view the window and watches the file.
func (page *Page) Register(window *pixframe.Window) {
	page.window = window
	page.View.Register(window)
	window.AddPoll(page.watch)
}

// watch reads the file again, now and then, when it changed.
func (page *Page) watch() {
	page.ticks++
	if page.path == "" || page.ticks%watchEvery != 0 {
		return
	}
	if info, err := os.Stat(page.path); err == nil && !info.ModTime().Equal(page.modified) {
		page.Reload()
	}
}

// Reload reads the file again and shows it.
func (page *Page) Reload() {
	if page.path == "" {
		return
	}
	page.read()
	page.show()
	if page.problem != "" && page.window != nil {
		page.window.Notices.Notify(page.problem)
	}
}

// Actions are the view's, with keys, and reading the file again.
func (page *Page) Actions() []pixframe.Action {
	actions := page.View.Actions()
	for index, key := range []string{"ctrl+digit0", "ctrl+equal", "ctrl+minus"} {
		actions[index].Key = key
	}
	if page.path != "" {
		actions = append(actions, pixframe.Action{Name: "Read " + filepath.Base(page.path) + " again", Key: "F5", Run: page.Reload})
	}
	return actions
}

// Summary says how many participants and messages, or what is wrong.
func (page *Page) Summary() string {
	if page.problem != "" {
		return page.problem
	}
	diagram := page.View.Diagram()
	messages := 0
	for _, step := range diagram.Steps {
		if step.Kind == sequence.Message {
			messages++
		}
	}
	return fmt.Sprintf("%d participants, %d messages", len(diagram.Participants), messages)
}

func (page *Page) Widget() widget.PreferredSizeLocateableWidget { return page.View }

// Recipe is the diagram's kind: its options are Options, as JSON.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			if (options.Text == "") == (options.File == "") {
				return nil, fmt.Errorf("a sequence diagram: give its text or its file")
			}
			path := ""
			if options.File != "" {
				path = recipe.Path(options.File)
			}
			return New(app.Kit, options.Text, path), nil
		})
}

// Of is the diagram a recipe's part is, false for a part of another kind.
func Of(made recipe.Part) (*Page, bool) {
	shown, ok := made.(*Page)
	return shown, ok
}
