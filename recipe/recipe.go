// Package recipe makes an app from a recipe: a JSON file that names the
// app and lists the parts it is made of, their options, where they go,
// the menus and the status bar. A part is made by a Kind, named by the
// Go package that offers it, so parts can come from any module.
//
// Read reads a recipe, Build makes the app from it without running it,
// and Run runs it.
package recipe

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Version is the recipe format this package reads.
const Version = 1

// Recipe is an app: what it is called, and what it is made of. Every
// field but Recipe, ID, Name and Parts may be left out.
type Recipe struct {
	// Recipe is the format's version: Version.
	Recipe int `json:"recipe"`
	// ID names the app's folder for its settings and state, and its
	// window to the desktop: reverse domain, as "dk.example.images".
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Author      string `json:"author,omitempty"`
	// Version is the app's own, as semver.
	Version string `json:"version,omitempty"`
	License string `json:"license,omitempty"`
	// Icon is a PNG, its path relative to the recipe.
	Icon string `json:"icon,omitempty"`
	// Modules are the Go modules parts come from beside pixframe, by
	// path, with their versions: for building the app.
	Modules map[string]string `json:"modules,omitempty"`
	Window  Window            `json:"window,omitzero"`
	Parts   []PartEntry       `json:"parts"`
	// Layout is where the parts go; with none, the only part with a
	// widget fills the window.
	Layout *Layout `json:"layout,omitempty"`
	// Menus are the menus after the app's own; with none, each part with
	// actions has a menu of them, by its name.
	Menus []Menu `json:"menus,omitempty"`
	// Context are the context menus: what a right click on a part's row
	// offers, of its actions. A part with none has none.
	Context []ContextMenu `json:"context,omitempty"`
	Status  Status        `json:"status,omitzero"`

	// Folder is where the recipe's own files, as the icon, are read.
	Folder fs.FS `json:"-"`
}

// Window is how the window starts.
type Window struct {
	// Title is the window's; the app's name by default.
	Title string `json:"title,omitempty"`
	// Width and Height are its size in points; 1200 by 800 by default.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// Theme is "dark" (the default) or "light"; the user's switch is
	// kept as state.
	Theme string `json:"theme,omitempty"`
	// EscapeStays keeps the window open when Escape finds nothing to
	// close; by default Escape twice quits.
	EscapeStays bool `json:"escapeStays,omitempty"`
}

// PartEntry is a part of the app: its kind, and its options as the
// kind's JSON.
type PartEntry struct {
	// ID is what the recipe calls the part by, in the layout, the menus
	// and the status.
	ID string `json:"id"`
	// Kind names the kind that makes it: its Go package's path, with
	// "#name" for one of several kinds of a package.
	Kind string `json:"kind"`
	// Name is what the user sees it called: on its tab, its menu, its
	// help; the ID by default.
	Name    string          `json:"name,omitempty"`
	Options json.RawMessage `json:"options,omitempty"`
}

// Title is the part's name as shown.
func (entry PartEntry) Title() string {
	if entry.Name != "" {
		return entry.Name
	}
	return entry.ID
}

// Layout places parts. It is one of: a part (Part), parts side by side or
// one over another (Split), or one of several at a time by tabs (Tabs) or
// by a switch (Switch). Layouts nest.
type Layout struct {
	// Part is a part's ID: the part fills the place.
	Part string `json:"part,omitempty"`
	// Split is "row" or "column", of Parts.
	Split string   `json:"split,omitempty"`
	Parts []Layout `json:"parts,omitempty"`
	// Size is, in a row, the first place's width in points, which the
	// user drags; 0 shares the width. A column shares the height.
	Size int `json:"size,omitempty"`
	// Tabs and Switch show one place at a time; the one shown is kept.
	Tabs   []Layout `json:"tabs,omitempty"`
	Switch []Layout `json:"switch,omitempty"`
	// Name labels the place on its tab or switch; the part's name by
	// default.
	Name string `json:"name,omitempty"`
}

// Menu is a menu of the parts' actions: "images:*" is all of a part's,
// "images:Open image…" one, and "-" a line between.
type Menu struct {
	Name    string   `json:"name"`
	Actions []string `json:"actions"`
}

// ContextMenu is a part's context menu: its actions by name, as a menu
// names them, "files:View the file", "files:*" for all, or "-" for a line
// between. As it opens, an action that doesn't apply to the row is left
// out, so one list serves every kind of row.
type ContextMenu struct {
	Part    string   `json:"part"`
	Actions []string `json:"actions"`
}

// Status says which parts' summaries show in the status bar.
type Status struct {
	Left  string `json:"left,omitempty"`
	Right string `json:"right,omitempty"`
}

// idPattern is what an app's ID may be: words of letters, digits and
// dashes, between dots.
var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]*(\.[A-Za-z0-9][A-Za-z0-9-]*)*$`)

// Read reads a recipe from a file; its own files are read beside it.
func Read(path string) (Recipe, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Recipe{}, fmt.Errorf("reading the recipe: %w", err)
	}
	recipe, err := Parse(data, os.DirFS(filepath.Dir(path)))
	if err != nil {
		return Recipe{}, fmt.Errorf("%s: %w", path, err)
	}
	return recipe, nil
}

// Parse reads a recipe from its JSON, its own files read from folder.
// A field the format doesn't have is an error, so a typo is found. What
// needs the kinds, as their options, is checked by Build.
func Parse(data []byte, folder fs.FS) (Recipe, error) {
	var recipe Recipe
	if err := strictly(data, &recipe); err != nil {
		return Recipe{}, fmt.Errorf("reading the recipe: %w", err)
	}
	recipe.Folder = folder
	if err := recipe.Check(); err != nil {
		return Recipe{}, err
	}
	return recipe, nil
}

// strictly reads JSON into target, a field it doesn't have an error.
func strictly(data []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if decoder.More() {
		return errors.New("more after the JSON")
	}
	return nil
}

// Check finds what is wrong in the recipe alone, without its kinds: each
// problem with where it is.
func (recipe Recipe) Check() error {
	var problems []error
	problem := func(format string, values ...any) {
		problems = append(problems, fmt.Errorf(format, values...))
	}
	switch {
	case recipe.Recipe == 0:
		problem("recipe: the format's version is missing; this is %d", Version)
	case recipe.Recipe > Version:
		problem("recipe: version %d is newer than this framework reads (%d)", recipe.Recipe, Version)
	}
	if !idPattern.MatchString(recipe.ID) {
		problem("id: %q is no app ID: words of letters, digits and dashes, between dots", recipe.ID)
	}
	if strings.TrimSpace(recipe.Name) == "" {
		problem("name: missing")
	}
	switch recipe.Window.Theme {
	case "", "dark", "light":
	default:
		problem("window.theme: %q is neither dark nor light", recipe.Window.Theme)
	}
	if recipe.Window.Width < 0 || recipe.Window.Height < 0 {
		problem("window: a size can't be less than 0")
	}
	for module, version := range recipe.Modules {
		if module == "" || !strings.HasPrefix(version, "v") {
			problem("modules: %q at %q: a module's path and its version, as v1.2.0", module, version)
		}
	}
	if len(recipe.Parts) == 0 {
		problem("parts: an app has a part at least")
	}
	ids := map[string]bool{}
	for index, entry := range recipe.Parts {
		where := fmt.Sprintf("parts[%d]", index)
		switch {
		case entry.ID == "":
			problem("%s.id: missing", where)
		case strings.ContainsAny(entry.ID, ":/ "):
			problem("%s.id: %q has a colon, a slash or a space", where, entry.ID)
		case ids[entry.ID]:
			problem("%s.id: %q is another part's too", where, entry.ID)
		}
		ids[entry.ID] = true
		if entry.Kind == "" {
			problem("%s.kind: missing", where)
		}
	}
	if recipe.Layout != nil {
		placed := map[string]bool{}
		recipe.Layout.check("layout", ids, placed, problem)
	}
	for index, menu := range recipe.Menus {
		where := fmt.Sprintf("menus[%d]", index)
		if strings.TrimSpace(menu.Name) == "" {
			problem("%s.name: missing", where)
		}
		for at, action := range menu.Actions {
			if action == "-" {
				continue
			}
			id, _, found := strings.Cut(action, ":")
			switch {
			case !found:
				problem("%s.actions[%d]: %q is not part:action, part:* or -", where, at, action)
			case !ids[id]:
				problem("%s.actions[%d]: no part %q", where, at, id)
			}
		}
	}
	withMenu := map[string]bool{}
	for index, context := range recipe.Context {
		where := fmt.Sprintf("context[%d]", index)
		switch {
		case !ids[context.Part]:
			problem("%s.part: no part %q", where, context.Part)
		case withMenu[context.Part]:
			problem("%s.part: %q has a context menu already", where, context.Part)
		}
		withMenu[context.Part] = true
		if len(context.Actions) == 0 {
			problem("%s.actions: none", where)
		}
		for at, action := range context.Actions {
			if action == "-" {
				continue
			}
			id, _, found := strings.Cut(action, ":")
			switch {
			case !found:
				problem("%s.actions[%d]: %q is not part:action, part:* or -", where, at, action)
			case id != context.Part:
				problem("%s.actions[%d]: %q is another part's: a context menu holds its own part's actions", where, at, action)
			}
		}
	}
	for where, id := range map[string]string{"status.left": recipe.Status.Left, "status.right": recipe.Status.Right} {
		if id != "" && !ids[id] {
			problem("%s: no part %q", where, id)
		}
	}
	return errors.Join(problems...)
}

// check finds what is wrong in a layout: a part not there, placed twice,
// or a place that is none or more than one kind of place.
func (layout Layout) check(where string, ids map[string]bool, placed map[string]bool, problem func(format string, values ...any)) {
	kinds := 0
	for _, set := range []bool{layout.Part != "", layout.Split != "", layout.Tabs != nil, layout.Switch != nil} {
		if set {
			kinds++
		}
	}
	if kinds != 1 {
		problem("%s: a place is one of part, split, tabs and switch", where)
		return
	}
	children := func(name string, places []Layout) {
		if len(places) == 0 {
			problem("%s.%s: empty", where, name)
		}
		for index, place := range places {
			place.check(fmt.Sprintf("%s.%s[%d]", where, name, index), ids, placed, problem)
		}
	}
	switch {
	case layout.Part != "":
		if !ids[layout.Part] {
			problem("%s.part: no part %q", where, layout.Part)
		} else if placed[layout.Part] {
			problem("%s.part: %q is placed already", where, layout.Part)
		}
		placed[layout.Part] = true
	case layout.Split != "":
		if layout.Split != "row" && layout.Split != "column" {
			problem("%s.split: %q is neither row nor column", where, layout.Split)
		}
		children("parts", layout.Parts)
	case layout.Tabs != nil:
		children("tabs", layout.Tabs)
	default:
		children("switch", layout.Switch)
	}
}
