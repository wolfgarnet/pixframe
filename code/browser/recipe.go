package browser

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/recipe"
)

// Kind is the browser's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/code/browser"

// Options say which files a recipe's browser shows: those of a folder, or
// those a diff changes. With neither, the user opens a folder.
type Options struct {
	// Folder is the folder browsed; a leading ~ is the home folder. The
	// user can open another, which is kept.
	Folder string `json:"folder,omitempty"`
	// Diff is a file holding a unified diff of whole files, as git diff
	// -U1000000 writes it: the files it changes are shown, not a folder's.
	Diff string `json:"diff,omitempty"`
	// Hidden lists the files and folders whose names begin with a dot too.
	Hidden bool `json:"hidden,omitempty"`
	// Ignore are names of files and folders left out, * matching any text,
	// as "node_modules".
	Ignore []string `json:"ignore,omitempty"`
	// Width is the tree's width to begin with, before scaling; 300 by
	// default.
	Width int `json:"width,omitempty"`
	// TabWidth is the columns between tab stops; 4 by default.
	TabWidth int `json:"tabWidth,omitempty"`
	// Split shows changes side by side to begin with, where there is room.
	Split bool `json:"split,omitempty"`
}

// kept is a recipe's browser's state: the browser's, and the folder the user
// opened, "" for the options'.
type kept struct {
	Folder  string `json:"folder,omitempty"`
	Browser State  `json:"browser"`
}

// Recipe is the browser's kind: its options are Options, as JSON. It opens
// folders with the app's files dialog, and keeps its State.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			if options.Folder != "" && options.Diff != "" {
				return nil, errors.New("diff: not with folder")
			}
			made := &part{Browser: New(app.Kit, Layout{Width: options.Width}), options: options, dialog: app.Files}
			made.Files.Tree.PressOpens = true
			made.View.TabWidth = options.TabWidth
			made.View.SetSplit(options.Split)
			made.OnList = func() {
				if made.Shown() == "" && made.Problem() == nil {
					if first := made.Files.First(); first != "" {
						made.Show(first)
					}
				}
			}
			if options.Diff != "" {
				changed, err := readDiff(options.Diff)
				if err != nil {
					return nil, err
				}
				made.Open(changed)
				return made, nil
			}
			made.open(recipe.Path(options.Folder))
			return made, nil
		})
}

// part is the browser as a recipe's part.
type part struct {
	*Browser
	options Options
	dialog  *files.Dialog
	window  *pixframe.Window
	// folder is the one browsed, and chosen that the user opened it.
	folder string
	chosen bool
}

func (made *part) Widget() widget.PreferredSizeLocateableWidget { return made.Container }

func (made *part) Register(window *pixframe.Window) {
	made.window = window
	made.Browser.Register(window)
}

func readDiff(path string) (Diff, error) {
	written, err := os.Open(recipe.Path(path))
	if err != nil {
		return nil, fmt.Errorf("reading the diff: %w", err)
	}
	defer written.Close()
	changed, err := diff.Parse(written)
	if err != nil {
		return nil, err
	}
	return changed, nil
}

// open browses a folder, "" for none yet.
func (made *part) open(folder string) {
	made.folder = folder
	if folder == "" {
		made.Open(nil)
		made.View.SetNotice("", "Open a folder to read the code in it")
		return
	}
	made.Open(Folder{FS: os.DirFS(folder), Name: filepath.Base(folder), Hidden: made.options.Hidden, Ignore: made.options.Ignore})
}

func (made *part) again() {
	if made.options.Diff == "" {
		made.Reload()
		return
	}
	changed, err := readDiff(made.options.Diff)
	if err != nil {
		if made.window != nil {
			made.window.Notices.Notify(err.Error())
		}
		return
	}
	made.Renew(changed)
}

// Actions are what can be done with the files, and with the one on show.
func (made *part) Actions() []pixframe.Action {
	actions := made.Browser.Actions()
	actions[0].Run = made.again
	if made.options.Diff != "" {
		return actions
	}
	return append([]pixframe.Action{{Name: "Open a folder…", Run: func() {
		made.dialog.Open(files.Request{Kind: files.PickFolder, Title: "Browse the code in", Folder: made.folder}, func(folder string) {
			made.chosen = true
			made.open(folder)
		})
	}}}, actions...)
}

// Summary says what is shown, for the status bar.
func (made *part) Summary() string {
	count := len(made.Files.List().Files)
	files := fmt.Sprintf("%d files", count)
	switch {
	case made.Problem() != nil:
		return sentence(made.Problem())
	case made.Listing() && count == 0:
		return "Listing the files…"
	case count == 1:
		files = "1 file"
	case made.Files.List().More:
		files = fmt.Sprintf("The first %d files", count)
	}
	if made.Shown() == "" {
		return files
	}
	if made.Unread() != nil || made.View.Changes() > 0 {
		return made.Shown() + " · " + files
	}
	return fmt.Sprintf("%s — %d lines · %s", made.Shown(), made.View.Lines(), files)
}

// State is how the user has the browser, and the folder they opened.
func (made *part) State() any {
	state := kept{Browser: made.Browser.State()}
	if made.chosen {
		state.Folder = made.folder
	}
	return state
}

// SetState takes what State gave, as JSON.
func (made *part) SetState(data json.RawMessage) error {
	var state kept
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("the browser's state: %w", err)
	}
	if state.Folder != "" && made.options.Diff == "" {
		made.chosen = true
		made.open(state.Folder)
	}
	made.Browser.SetState(state.Browser)
	return nil
}

// Of is the browser a recipe's part is, false for a part of another kind.
func Of(made recipe.Part) (*Browser, bool) {
	shown, ok := made.(*part)
	if !ok {
		return nil, false
	}
	return shown.Browser, true
}
