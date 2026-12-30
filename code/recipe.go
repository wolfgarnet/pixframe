package code

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/syntax"
)

// Kind is the view's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/code"

// Options say which file a recipe's view shows, or which change: give file,
// file and before, or diff.
type Options struct {
	// File is the file shown; a leading ~ is the home folder.
	File string `json:"file,omitempty"`
	// Before is the file as it was: what changed since is shown.
	Before string `json:"before,omitempty"`
	// Diff is a file holding a unified diff of whole files, as git diff
	// -U1000000 writes it.
	Diff string `json:"diff,omitempty"`
	// Show is the path of the file shown among those the diff changes; the
	// first by default.
	Show string `json:"show,omitempty"`
	// TabWidth is the columns between tab stops; 4 by default.
	TabWidth int `json:"tabWidth,omitempty"`
	// Select is what a drag selects: "lines", the default, or "text", by
	// letter.
	Select Selecting `json:"select,omitempty"`
	// Split shows a change side by side to begin with, where there is room.
	Split bool `json:"split,omitempty"`
	// Notes are put under lines, as to explain them; the actions go through
	// them in this order.
	Notes []Note `json:"notes,omitempty"`
	// Styles are kinds of code to show "bold", "italic" or "bold italic", by
	// name: keyword, string, number, comment, builtin, function, type,
	// constant, operator, punctuation, tag, attribute, decorator.
	Styles map[string]string `json:"styles,omitempty"`
}

// Recipe is the view's kind: its options are Options, as JSON. It keeps its
// State.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			switch {
			case options.File == "" && options.Diff == "":
				return nil, errors.New("file or diff: missing")
			case options.Diff != "" && (options.File != "" || options.Before != ""):
				return nil, errors.New("diff: not with file or before")
			case options.Show != "" && options.Diff == "":
				return nil, errors.New("show: it is of a diff, which is missing")
			}
			shown := &part{View: New(app.Kit), options: options}
			shown.TabWidth, shown.split = options.TabWidth, options.Split
			switch options.Select {
			case "", ByLine, ByText:
				shown.Selecting = options.Select
			default:
				return nil, fmt.Errorf("select: %q is neither lines nor text", options.Select)
			}
			if err := shown.setStyles(options.Styles); err != nil {
				return nil, err
			}
			if err := shown.read(); err != nil {
				return nil, err
			}
			return shown, nil
		})
}

// part is the view as a recipe's part, with what it reads.
type part struct {
	*View
	options Options
}

// kindNames are the kinds of code as options name them.
var kindNames = map[string]syntax.Kind{
	"keyword": syntax.Keyword, "string": syntax.String, "number": syntax.Number, "comment": syntax.Comment,
	"builtin": syntax.Builtin, "function": syntax.Function, "type": syntax.Type, "constant": syntax.Constant,
	"operator": syntax.Operator, "punctuation": syntax.Punctuation, "tag": syntax.Tag,
	"attribute": syntax.Attribute, "decorator": syntax.Decorator,
}

func (shown *part) setStyles(written map[string]string) error {
	if len(written) == 0 {
		return nil
	}
	styles := map[syntax.Kind]look.Style{}
	for name, value := range written {
		kind, ok := kindNames[name]
		if !ok {
			return fmt.Errorf("styles: %q is no kind of code", name)
		}
		style, err := look.ParseStyle(value)
		if err != nil {
			return fmt.Errorf("styles: %s: %w", name, err)
		}
		styles[kind] = style
	}
	shown.Style = func(kind syntax.Kind, base syntax.Kind) look.Style {
		if style, ok := styles[kind]; ok {
			return style
		}
		return styles[base]
	}
	return nil
}

func (shown *part) Widget() widget.PreferredSizeLocateableWidget { return shown.View }

func (shown *part) read() error {
	if err := shown.readText(); err != nil {
		return err
	}
	shown.SetNotes(shown.options.Notes)
	return nil
}

func (shown *part) readText() error {
	if shown.options.Diff != "" {
		return shown.readDiff()
	}
	text := func(path string) (string, error) {
		data, err := os.ReadFile(recipe.Path(path))
		if err != nil {
			return "", fmt.Errorf("reading the code: %w", err)
		}
		return string(data), nil
	}
	now, err := text(shown.options.File)
	if err != nil {
		return err
	}
	name := filepath.Base(shown.options.File)
	if shown.options.Before == "" {
		shown.SetText(name, now)
		return nil
	}
	before, err := text(shown.options.Before)
	if err != nil {
		return err
	}
	shown.SetDiff(diff.Between(name, before, now), DiffOptions{})
	return nil
}

func (shown *part) readDiff() error {
	written, err := os.Open(recipe.Path(shown.options.Diff))
	if err != nil {
		return fmt.Errorf("reading the diff: %w", err)
	}
	defer written.Close()
	files, err := diff.Parse(written)
	if err != nil {
		return err
	}
	for _, file := range files {
		if shown.options.Show == "" || file.Path() == shown.options.Show {
			shown.SetDiff(file, DiffOptions{})
			return nil
		}
	}
	if shown.options.Show != "" {
		return fmt.Errorf("show: the diff doesn't change %q", shown.options.Show)
	}
	return errors.New("diff: it changes no file")
}

// State is where the reader is, and the folds they opened.
func (shown *part) State() any { return shown.View.State() }

// SetState takes what State gave, as JSON.
func (shown *part) SetState(data json.RawMessage) error {
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("the code's state: %w", err)
	}
	shown.View.SetState(state)
	return nil
}

// Actions are what can be done with the file, and with its changes.
func (shown *part) Actions() []pixframe.Action {
	return append([]pixframe.Action{{Name: "Read again", Run: func() {
		state := shown.View.State()
		if err := shown.read(); err != nil {
			if shown.window != nil {
				shown.window.Notices.Notify(err.Error())
			}
			return
		}
		shown.View.SetState(state)
	}}}, shown.View.Actions()...)
}

// Summary says what is shown, for the status bar.
func (shown *part) Summary() string {
	if side, first, last, ok := shown.PickedOn(); ok {
		if side == diff.Old {
			return fmt.Sprintf("%s — lines %d to %d as it was", shown.Name(), first+1, last+1)
		}
		return fmt.Sprintf("%s — lines %d to %d of %d", shown.Name(), first+1, last+1, shown.Lines())
	}
	switch count := shown.Changes(); {
	case count == 1:
		return shown.Name() + " — 1 change"
	case count > 1:
		return fmt.Sprintf("%s — %d changes", shown.Name(), count)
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
