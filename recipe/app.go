package recipe

import (
	"bytes"
	"errors"
	"fmt"
	stdimage "image"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/command"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/help"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/menu"
	"github.com/wolfgarnet/pixframe/status"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Options say how an app is made from a recipe.
type Options struct {
	// Kinds are the kinds the recipe's parts are made by.
	Kinds []Kind
	// Scale is the window's: its pixels a point; 1 by default.
	Scale float64
	// Clipboard is what copying goes to; Run gives the system's.
	Clipboard widgets.Clipboard
	// Folder is the app's folder for its state; by default its ID's in
	// the user's settings folder.
	Folder string
	// Fresh starts from the recipe alone, the state kept left unread.
	Fresh bool
}

// App is an app made from a recipe: its window, the shell every app has,
// and its parts. Parts get the shell from it.
type App struct {
	Recipe Recipe
	Kit    widgets.Kit
	Window *pixframe.Window
	// The shell: the menu bar and the status bar, the command line, the
	// files dialog, the help page and the detail modals (About).
	Menus *menu.Bar
	// Popup is the context menus', one open at a time.
	Popup    *menu.Popup
	Status   *status.Bar
	Commands *command.Line
	Files    *files.Dialog
	Help     *help.Page
	Details  *detail.Stack
	// Folder is where the app keeps its state.
	Folder string
	// Icon is the recipe's icon, nil for none.
	Icon stdimage.Image

	theme   look.Theme
	palette *look.Theme
	parts   []made
	byID    map[string]Part
	keys    []binding
	// shown is the place shown of each tabs and switch, by its path in
	// the layout.
	shown    map[string]string
	choosers []chooser
	kept     kept
}

// made is a part and the entry it was made from.
type made struct {
	entry PartEntry
	part  Part
}

// binding is a part's action run by its key.
type binding struct {
	key    shortcut
	part   Part
	action string
}

// Part is the part the recipe calls id, nil for none: for a part that
// works with one made before it.
func (app *App) Part(id string) Part { return app.byID[id] }

// Parts are the parts' IDs, in the recipe's order.
func (app *App) Parts() []string {
	ids := make([]string, len(app.parts))
	for index, part := range app.parts {
		ids[index] = part.entry.ID
	}
	return ids
}

// Build makes the app from a recipe, without running it: each part from
// its kind and options, the shell, the layout, the menus and the keys,
// and the state kept since the last run. What is wrong is an error that
// says where.
func Build(recipe Recipe, options Options) (*App, error) {
	if err := recipe.Check(); err != nil {
		return nil, err
	}
	kinds := map[string]Kind{}
	for _, kind := range options.Kinds {
		kinds[kind.Name] = kind
	}
	app := &App{Recipe: recipe, byID: map[string]Part{}, shown: map[string]string{}, Folder: options.Folder}
	if app.Folder == "" {
		settings, err := os.UserConfigDir()
		if err != nil {
			return nil, fmt.Errorf("the app's folder: %w", err)
		}
		app.Folder = filepath.Join(settings, recipe.ID)
	}
	var stateProblem error
	if !options.Fresh {
		app.kept, stateProblem = readKept(app.statePath())
	}
	if err := app.readIcon(); err != nil {
		return nil, err
	}
	if err := app.makeShell(options); err != nil {
		return nil, err
	}

	var problems []error
	for index, entry := range recipe.Parts {
		part, err := app.makePart(kinds, entry)
		if err != nil {
			problems = append(problems, fmt.Errorf("parts[%d] (%s): %w", index, entry.ID, err))
			continue
		}
		app.parts = append(app.parts, made{entry: entry, part: part})
		app.byID[entry.ID] = part
	}
	if err := errors.Join(problems...); err != nil {
		return nil, err
	}
	menus, err := app.menus()
	if err != nil {
		return nil, err
	}
	if err := app.contexts(); err != nil {
		return nil, err
	}
	if err := app.bindKeys(); err != nil {
		return nil, err
	}
	content, err := app.content()
	if err != nil {
		return nil, err
	}
	app.restore()
	if stateProblem != nil {
		app.Window.Notices.Notify("The state kept wasn't read: " + stateProblem.Error())
	}
	app.Menus.SetMenus(menus)
	app.Help = help.New(app.Kit, app.helpSections())

	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(app.theme.Background)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true, false}),
		)),
	)
	root.AddChild(app.Menus, content, app.Status)
	app.Window.UI = &ebitenui.UI{Container: root}
	app.register()
	return app, nil
}

// readIcon reads the recipe's icon, so a missing one is found when the
// app is made.
func (app *App) readIcon() error {
	if app.Recipe.Icon == "" {
		return nil
	}
	if app.Recipe.Folder == nil {
		return fmt.Errorf("icon: %s: the recipe has no folder to read it from", app.Recipe.Icon)
	}
	data, err := fs.ReadFile(app.Recipe.Folder, app.Recipe.Icon)
	if err != nil {
		return fmt.Errorf("icon: %w", err)
	}
	icon, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("icon: %s: %w", app.Recipe.Icon, err)
	}
	app.Icon = icon
	return nil
}

// makeShell makes the window and what every app has, before the parts,
// so they can take what they use of it.
func (app *App) makeShell(options Options) error {
	scale := options.Scale
	if scale <= 0 {
		scale = 1
	}
	palette := look.Dark
	if theme := app.kept.Theme; theme == "light" || theme == "" && app.Recipe.Window.Theme == "light" {
		palette = look.Light
	}
	// A live theme, so the widgets follow when the palette is switched.
	app.palette = &palette
	app.theme = look.Live(app.palette)
	source, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		return fmt.Errorf("the window's face: %w", err)
	}
	scaling := widgets.NewScaling(scale, func(at float64) (text.Face, text.Face) {
		return &text.GoTextFace{Source: source, Size: 14 * at}, nil
	})
	app.Kit = widgets.Kit{Theme: &app.theme, Scale: scale, Scaling: scaling, Clipboard: options.Clipboard}
	app.Window = &pixframe.Window{Theme: &app.theme, Face: app.Kit.TextFace(), Scale: scale, EscapeStays: app.Recipe.Window.EscapeStays}
	app.Window.Follow(scaling)
	title := app.Recipe.Window.Title
	if title == "" {
		title = app.Recipe.Name
	}
	app.Window.SetTitle(title)

	app.Menus = menu.New(app.Kit, nil)
	app.Popup = menu.NewPopup(app.Kit)
	app.Status = status.New(app.Kit)
	app.Status.Notices = &app.Window.Notices
	app.Files = files.New(app.Kit)
	app.Details = detail.New(app.Kit)
	app.Commands = command.New(app.Kit, app.Window, command.Options{
		Actions:     app.allActions,
		Placeholder: "Find an action — Enter runs it, Escape closes",
		RecentPath:  filepath.Join(app.Folder, "commands.json"),
	})
	return nil
}

// makePart makes a part from its kind and options.
func (app *App) makePart(kinds map[string]Kind, entry PartEntry) (Part, error) {
	kind, ok := kinds[entry.Kind]
	if !ok {
		return nil, fmt.Errorf("kind: %q is not a kind this app has", entry.Kind)
	}
	options := kind.Options()
	if len(entry.Options) > 0 {
		if err := strictly(entry.Options, options); err != nil {
			return nil, fmt.Errorf("options: %w", err)
		}
	}
	part, err := kind.Make(app, options)
	if err != nil {
		return nil, fmt.Errorf("making it: %w", err)
	}
	if part == nil {
		return nil, errors.New("making it: its kind made nothing")
	}
	return part, nil
}

// register registers everything on the window, in the order they lie
// over each other: the menus, the parts, then the dialogs that open over
// them, and last the command line, over everything.
func (app *App) register() {
	app.Menus.Register(app.Window)
	for _, part := range app.parts {
		part.part.Register(app.Window)
	}
	app.Popup.Register(app.Window)
	app.Files.Register(app.Window)
	app.Help.Register(app.Window)
	app.Details.Register(app.Window)
	app.Commands.Register()
	app.Window.AddOpener(app.runKeys)
	app.Window.Unsaved = app.unsaved
	app.Window.AddPoll(app.showStatus)
	app.showStatus()
}

// showStatus puts the parts' summaries in the status bar.
func (app *App) showStatus() {
	summary := func(id string) string {
		if summarizer, ok := app.byID[id].(Summarizer); ok {
			return summarizer.Summary()
		}
		return ""
	}
	app.Status.Left = summary(app.Recipe.Status.Left)
	app.Status.Right = summary(app.Recipe.Status.Right)
}

// ownActions are the app's own: its name's menu.
func (app *App) ownActions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "About " + app.Recipe.Name, Run: app.ShowAbout},
		{Name: "Find an action…", Key: "ctrl+p", Run: app.Commands.Open},
		{Name: "Keys", Key: "F1", Run: func() { app.Help.Open() }},
		{Name: "Switch theme", Run: app.SwitchTheme},
		{Name: "Quit", Key: "ctrl+q", Run: app.Window.Quit},
	}
}

// allActions are every action there is now, for the command line: the
// app's own, then each part's, named after the part when there are
// several parts with actions.
func (app *App) allActions() []pixframe.Action {
	actions := app.ownActions()
	offering := 0
	for _, part := range app.parts {
		if len(part.part.Actions()) > 0 {
			offering++
		}
	}
	for _, part := range app.parts {
		for _, action := range part.part.Actions() {
			if offering > 1 {
				action.Name = part.entry.Title() + ": " + action.Name
			}
			actions = append(actions, action)
		}
	}
	return actions
}

// menus are the app's own menu and the recipe's, or with none in the
// recipe a menu for each part with actions.
func (app *App) menus() ([]menu.Menu, error) {
	own := app.ownActions()
	menus := []menu.Menu{{Name: "&" + app.Recipe.Name, Items: []menu.Item{
		menu.Action(own[0]), menu.Separator, menu.Action(own[1]), menu.Action(own[2]), menu.Action(own[3]),
		menu.Separator, menu.Action(own[4]),
	}}}
	if len(app.Recipe.Menus) == 0 {
		for _, part := range app.parts {
			var items []menu.Item
			for _, action := range part.part.Actions() {
				items = append(items, app.item(part.part, action))
			}
			if len(items) > 0 {
				menus = append(menus, menu.Menu{Name: part.entry.Title(), Items: items})
			}
		}
		return menus, nil
	}
	var problems []error
	for index, wanted := range app.Recipe.Menus {
		var items []menu.Item
		for at, name := range wanted.Actions {
			if name == "-" {
				items = append(items, menu.Separator)
				continue
			}
			id, actionName, _ := strings.Cut(name, ":")
			part := app.byID[id]
			found := false
			for _, action := range part.Actions() {
				if actionName == "*" || action.Name == actionName {
					items = append(items, app.item(part, action))
					found = true
				}
			}
			if !found && actionName != "*" {
				problems = append(problems, fmt.Errorf("menus[%d].actions[%d]: %s has no action %q", index, at, id, actionName))
			}
		}
		menus = append(menus, menu.Menu{Name: wanted.Name, Items: items})
	}
	return menus, errors.Join(problems...)
}

// contexts gives each part the recipe has a context menu for what opens
// it. A part that can't show one, or an action it hasn't, is an error,
// as in a menu.
func (app *App) contexts() error {
	var problems []error
	for index, context := range app.Recipe.Context {
		part := app.byID[context.Part]
		contextual, ok := part.(Contextual)
		if !ok {
			problems = append(problems, fmt.Errorf("context[%d].part: %s has no rows to open a context menu on", index, context.Part))
			continue
		}
		var names []string
		for at, name := range context.Actions {
			if name == "-" {
				names = append(names, "")
				continue
			}
			_, actionName, _ := strings.Cut(name, ":")
			found := false
			for _, action := range part.Actions() {
				if actionName == "*" || action.Name == actionName {
					names = append(names, action.Name)
					found = true
				}
			}
			if !found && actionName != "*" {
				problems = append(problems, fmt.Errorf("context[%d].actions[%d]: %s has no action %q", index, at, context.Part, actionName))
			}
		}
		contextual.OnContext(func(point stdimage.Point) {
			app.Popup.Open(app.contextItems(part, names), point, app.Window.Bounds(), false)
		})
	}
	return errors.Join(problems...)
}

// contextItems are a context menu's items as it opens: the part's
// actions by name, "" a separator, as the part offers them now, those
// that don't apply left out.
func (app *App) contextItems(part Part, names []string) []menu.Item {
	offered := part.Actions()
	var items []menu.Item
	for _, name := range names {
		if name == "" {
			items = append(items, menu.Separator)
			continue
		}
		for _, action := range offered {
			if action.Name == name && action.Applicable() {
				items = append(items, app.item(part, action))
				break
			}
		}
	}
	return items
}

// item is a part's action in a menu. It runs the action as the part
// offers it when picked, and nothing when the part no longer offers it.
func (app *App) item(part Part, action pixframe.Action) menu.Item {
	name := action.Name
	return menu.Item{Name: name, Key: action.Key, Run: func() { runAction(part, name) }}
}

// runAction runs a part's action by its name, as the part offers it now.
func runAction(part Part, name string) {
	for _, action := range part.Actions() {
		if action.Name == name && action.Run != nil {
			action.Run()
			return
		}
	}
}

// bindKeys reads the keys of the parts' actions. A key that can't be
// read is the part's mistake, and an error.
func (app *App) bindKeys() error {
	var problems []error
	for _, part := range app.parts {
		for _, action := range part.part.Actions() {
			if action.Key == "" {
				continue
			}
			key, err := parseShortcut(action.Key)
			if err != nil {
				problems = append(problems, fmt.Errorf("%s: action %q: %w", part.entry.Kind, action.Name, err))
				continue
			}
			app.keys = append(app.keys, binding{key: key, part: part.part, action: action.Name})
		}
	}
	return errors.Join(problems...)
}

// runKeys runs the action whose key was pressed, unless typing goes
// elsewhere.
func (app *App) runKeys(typing bool) {
	if typing {
		return
	}
	for _, binding := range app.keys {
		if binding.key.pressed() && isShown(binding.part) {
			runAction(binding.part, binding.action)
			return
		}
	}
}

// isShown says whether a part is on screen, or has no place: a key of a
// part in a tab not shown isn't its to run, so two parts can share one.
func isShown(part Part) bool {
	placed := part.Widget()
	return placed == nil || !placed.GetWidget().Rect.Empty()
}

// unsaved names the work the parts hold unsaved.
func (app *App) unsaved() []string {
	var names []string
	for _, part := range app.parts {
		if keeper, ok := part.part.(Keeper); ok {
			names = append(names, keeper.Unsaved()...)
		}
	}
	return names
}

// helpSections are the keys anywhere, then each part's: its actions'
// keys and its own.
func (app *App) helpSections() []help.Section {
	anywhere := []help.Key{
		{Key: "? or F1", Does: "this help"},
		{Key: "shift shift, ctrl+p", Does: "the command line: find an action and run it"},
		{Key: "alt+letter, F10", Does: "open a menu"},
		{Key: "ctrl+q", Does: "quit"},
	}
	if !app.Recipe.Window.EscapeStays {
		anywhere = append(anywhere, help.Key{Key: "esc esc", Does: "quit"})
	}
	sections := []help.Section{{Name: "Anywhere", Keys: anywhere}}
	for _, part := range app.parts {
		var keys []help.Key
		for _, action := range part.part.Actions() {
			if action.Key != "" {
				keys = append(keys, help.Key{Key: action.Key, Does: action.Name})
			}
		}
		if helper, ok := part.part.(Helper); ok {
			keys = append(keys, helper.Help()...)
		}
		if len(keys) > 0 {
			sections = append(sections, help.Section{Name: part.entry.Title(), Keys: keys})
		}
	}
	return sections
}

// ShowAbout shows what the app is: its name, version, author, licence
// and description.
func (app *App) ShowAbout() {
	recipe := app.Recipe
	var fields []detail.Field
	for _, field := range []detail.Field{
		{Label: "Version", Value: recipe.Version},
		{Label: "Author", Value: recipe.Author},
		{Label: "Licence", Value: recipe.License},
		{Label: "About", Value: recipe.Description},
	} {
		if field.Value != "" {
			fields = append(fields, field)
		}
	}
	fields = append(fields, detail.Field{Label: "Made with", Value: fmt.Sprintf("pixframe, from a recipe (format %d)", recipe.Recipe)})
	app.Details.Show(detail.Detail{Title: recipe.Name, Sections: []detail.Section{{Fields: fields}}})
}

// SwitchTheme switches between the dark theme and the light, and keeps
// the choice.
func (app *App) SwitchTheme() {
	if look.Format(app.palette.Background) == look.Format(look.Dark.Background) {
		*app.palette = look.Light
		app.kept.Theme = "light"
		app.Window.Notices.Notify("Theme: light")
		return
	}
	*app.palette = look.Dark
	app.kept.Theme = "dark"
	app.Window.Notices.Notify("Theme: dark")
}

// Close keeps the app's state and lets go of what the parts hold: once
// the window has ended.
func (app *App) Close() error {
	err := app.Save()
	for _, part := range app.parts {
		if closer, ok := part.part.(Closer); ok {
			closer.Close()
		}
	}
	return err
}
