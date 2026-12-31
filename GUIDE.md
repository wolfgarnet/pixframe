# Building on pixframe

pixframe is a window framework for desktop tools in Go: a window that
runs the loop, a menu bar and a status bar, modals, tables of typed rows,
forms, export, a help page, themes and keys. It is built on ebiten and a
fork of ebitenui. This guide is for apps built on it.

Each part was built for an app that needed it, and is used by one app or
more: a code review tool uses the window, overlays, blocks, the help page,
themes and keys; a monitoring tool the menu and status bars, details,
tables, forms and export. A part fewer apps use has more rough edges:
report them (see "Asking the framework for something").

The guide ships inside the module, so an app reads the version it
builds against:

```bash
less "$(go list -m -f '{{.Dir}}' github.com/wolfgarnet/pixframe)/GUIDE.md"
```

## Where to learn

In this order:

1. **This guide:** how the window works, how to use each part, and how
   to tell a framework feature from an app feature.
2. **`example/main.go`:** the smallest app on the framework,
   in about 800 lines, its text in a proportional face. It shows the
   window, the menu and status bars, the command line,
   help, details, a table, forms, export, tabs in groups, a card and
   chips, a segmented switch, a dropdown, the colour picker, a live
   graph with a strip over it, a floating panel of totals, sales
   undocked into a window of their own, an overlay of its own, and work
   that blocks the window and can be cancelled. It does not show
   `markdown`, `palette`, `textedit`, `AddEscape`, `AddKeyTaker`,
   `OnUpdate`, `RunBlocked`, a block's Enter (aside) or progress text, or
   `Window.Effect`; this guide and `go doc` cover those. Start a new app
   by copying its shape, not by reading a larger app.
3. **`go doc`:** every exported name has a comment saying what it is
   and why. `go doc github.com/wolfgarnet/pixframe/table`.
4. **The tests** beside each package: they drive every part without a
   window, and show the calls in use.
5. **`docs/window-framework/spec.md`** in this repository: why
   things are as they are, phase by phase, with what changed after each
   was tried. Read it before proposing a change to the framework.

## Getting it

- **Give the app a module of its own** (its own `go.mod`), even when it
  lives in another project's repository: a subfolder with its own module
  keeps ebiten, cgo and the `replace` below out of that project's
  `go.mod`, and out of its `go test ./...` and CI, which would fail
  where there is no display.
- **Go 1.26 or later:** pixframe's `go.mod` asks for it.
- **cgo and a display.** ebiten builds with cgo and, on Linux, the X11
  and OpenGL headers (`CGO_ENABLED=0` fails). Its tests start ebiten,
  which panics without a display: run them with `xvfb-run go test ./...`
  where there is none, as in CI.
- Pin pixframe by commit:
  `go get github.com/wolfgarnet/pixframe@<commit>`.
- **Copy the ebitenui `replace` line from pixframe's `go.mod`** into the
  app's. A `replace` doesn't carry over to modules that depend on
  pixframe. Without it the build stops with
  `(*widget.List).EntryAt undefined`: pixframe names something only the
  fork has, so a missing `replace` can't go unnoticed and lose the fork's
  fixes, such as backgrounds that follow a theme switch.
- When bumping the pin, read `git log <old>..<new>` and the specs'
  revision histories first. Bump ebitenui's `replace` too when
  pixframe's changed: `git diff <old>..<new> -- go.mod` shows it. Copy
  it even when the app still builds with the old one: a fix in the fork
  changes nothing pixframe names, so the old one builds and keeps the
  bug. The API is young and changes when an app needs it to.
- **Moving from coreframe,** the framework's name while it lived inside
  an app's module: require `github.com/wolfgarnet/pixframe` in place of
  that module, change every import from `<module>/coreframe/...` to
  `pixframe/...` and `coreframe.` to `pixframe.`, and copy pixframe's
  ebitenui `replace`. Nothing else changed in the move.
- To try a framework change before it is pushed, point the app at a
  local checkout with a `go.work` or a `replace`. Never commit either.

## How the window works

`pixframe.Window` is the ebiten game. Set its fields, add the parts,
and run it with `ebiten.RunGame(window)`.

Each tick, in order:

1. **Polls** (`AddPoll`) run, always, even under a modal or the blocked
   screen. Background work hands its results to the UI here.
2. **The blocked screen**, when a block is up, takes all input.
3. **Openers** (`AddOpener`) run when no overlay is open: keys that open
   an overlay, so it takes the input that same tick.
4. **The top overlay open** takes the input, and the window stops here.
5. Otherwise **Ctrl+Q** and **Escape** handlers (`AddEscape`), then
   `OnUpdate(typing)`, then the ebitenui UI.

It draws `OnDraw` (what the app draws itself), the UI over it, the
overlays over that, the blocked screen over them, and the theme's effect
over everything.

**An app with a loop of its own,** as one that draws a scene or runs a UI
of its own making, runs it in `OnUpdate` and draws it in `OnDraw`,
leaving `UI` nil. A host that hands the window the screen's pixels
rather than the window's size, as one that lays out at the monitor's
density itself, calls `LayoutScreen(width, height)` from its own
`Layout` in place of `Layout`; `Scale` stays the density the window's own
parts are drawn at. When the window's run ends it hands the close button
back, so a launcher it was opened from can be closed again.

**Overlays** (`AddOverlay`) are modals: the menu when open, the help
page, detail modals, forms. Their order is fixed by the order added, not
by the order they open: the top one open takes the input. Add one that
opens from another after it. A good order: menu bar, help, the app's
own, forms, details last. A table is not an overlay: its `Register` adds
a key taker (while its filter is typed), an Escape handler (to clear
the filter) and a mouse cursor, so where it is registered matters only
for the order Escape closes things in.

**Typing:** `TakesKeys()` says whether a text box has the keys. Key
takers (`AddKeyTaker`) add to it; a table typing its filter is one.
Single-letter keys must check it.

**Escape** closes one thing per press, by the handlers' order of
registration. With nothing left to close, Escape twice quits, unless
`EscapeStays` is set: for an app whose own parts take Escape where the
window can't see them.

**Quitting:** Ctrl+Q and `Quit()` take effect only while no block or
overlay is up; Ctrl+Q also not while a text box has the keys.

**Unsaved work and the title:** `window.Unsaved` names what holds work
not saved, as the user calls it ("Notes", "report.csv"), and nothing
when all is saved. While it names something, the title set with
`SetTitle(name)` shows `UnsavedMark` ("• ") before the name, and
quitting asks first, "Quit without saving?", naming what would be lost:
Ctrl+Q, Escape twice, `Quit()` and the window's close button alike. Enter
there stays; q or the Quit button quits. `QuitNow()` quits without
asking. `ConfirmUnsaved(title, button, proceed)` asks the same before
what replaces work, as opening another file over one being edited, and
runs `proceed` at once when nothing is unsaved. Name the window with
`SetTitle`, not ebiten's, so the mark follows.

**Crashes** (`crash`, `GuardCrashes`): call `window.GuardCrashes()` in
`main` and a panic in the window's update or drawing, the app's code
included, writes a report and puts up the crash screen in place of the
app. So does a panic in a goroutine of the app's whose root defers
`crash.Recover(where, onCrash)`, deferred itself, not inside another
function; `onCrash` tells what depends on it. Only the first crash of the
process is reported; later ones go to stderr. The screen is drawn in its
own colours and Go Mono, nothing of the theme or the app's widgets: it
says what happened and where the report is. Escape or Quit ends the run
with a `*crash.Error`, so `log.Fatal(err)` exits naming the report.
`crash.SetDirectory(folder)` is where reports go, the newest ten kept;
unset, they go to stderr. A report has the time, where, the panic, Go
and the platform, then `crash.SetContext(key, value)`'s facts (the file
open), `crash.AddSection(title, write)`'s sections (the app's build, its
recent log), the stack that panicked, and every goroutine's.
`window.Crashed()` and `CrashLines()` say what the screen shows. Leave
the guard off in tests, where a panic should stay one; `crash.Isolate`
gives a test that crashes on purpose a crash state of its own.

**Questions:** `window.Ask(widgets.Question{Title, Text, Yes, No},
yes)` asks over everything but a block and runs `yes` if the answer is
yes: Enter or the first letter of Yes, or Escape or that of No for no. A
`Risky` question, whose yes loses something, takes Enter as no.

**Blocks** stop all input while work runs that must finish first.
`RunBlocked(message, task, done)` runs `task` in the background and
`done` on the UI goroutine. For more control, `Block(message, options)`
returns a handle that only `EndBlock(handle)` ends; `BlockOptions` give
what Escape (cancel) and Enter (let it run aside) do, a `Detail` line on
how it goes, and `Progress`, how many of how many are done, which draws
a bar under the message with the count and percentage. A click outside
the box, pressed and let go there, cancels as Escape does; a block with
no `Cancel` takes no clicks. A sun turns beside the message, smiling,
blinking now and then, in the theme's `Creature` colour. Work that needn't
stop the window runs in a goroutine and reports through a poll instead.

**Notices** (`window.Notices`) are a passing message and a problem that
stays until fixed. A problem shows before any notice, so set one only
for what stays wrong until something clears it; a failure the person
can simply retry, as a copy or an export, is a passing notice. The
status bar shows them, and ticks them so a notice goes after a few
seconds; without the status bar, call `Notices.Tick()` where they are
drawn.

**Themes:** `look.Live(&palette)` gives a theme whose colours read
`palette` each time they are used. Keep `palette` in the app, and switch
theme by overwriting it: `app.palette = look.Light`. Everything made
with the live theme follows. `look.Dark` and `look.Light` are built in;
`look.Make(base, source)` lays colours from settings over a base, each
an expression. Picking a theme by name from a settings file is
the app's for now, and comes to the framework with settings. Set
`Window.Effect` to
`func() look.Effect { return app.palette.Effect }`, or no theme's
effect is drawn.

**The mouse cursor** is set by place: an overlay's `Cursor` and
`TextBox`, and `AddCursor` for the window under them. Give the hand to
what a click opens or runs, and `CursorResize` to an edge that is
dragged.

**Threads:** everything that touches the UI runs on the UI goroutine,
in `Update`. Background work never touches widgets; it sends its result
on a channel that a poll reads. One exception: recording into a
`live.Counts`, which is safe from any goroutine.

**Work that can be cancelled,** as a query, is a block, a context, a
channel and a poll; `RunBlocked` can't cancel. From the example:

```go
func (app *app) startQuery() {
	if app.results != nil {
		return // one at a time
	}
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan result, 1)
	app.results, app.cancel = results, cancel
	app.block = app.window.Block("Querying", pixframe.BlockOptions{Cancel: cancel})
	go func() { results <- query(ctx) }() // query returns when ctx is done
}

// pollQuery is added with window.AddPoll.
func (app *app) pollQuery() {
	select {
	case found := <-app.results: // a nil channel never sends
		app.results = nil
		app.cancel()
		app.window.EndBlock(app.block)
		app.show(found)
	default:
	}
}
```

A helper for this belongs in the framework; until it is there, keep the
pattern in one place in the app.

## Building an app

The shape, from the example:

```go
theme := look.Live(&palette)           // widgets follow a theme switch
face := text.Face(&text.GoTextFace{Source: source, Size: 14 * scale})
kit := widgets.Kit{Theme: &theme, Scale: scale, Clipboard: clipboard, Text: &face}
window := &pixframe.Window{Theme: &theme, Face: &face, Scale: scale}

menus := menu.New(kit, menuList)         // root grid: menu bar,
status := status.New(kit)                // content, status bar
status.Notices = &window.Notices
window.UI = &ebitenui.UI{Container: root}

menus.Register(window)                   // overlays, in order
helpPage.Register(window)
sales.Register(window)                   // a table
forms.Register(window)
details.Register(window)

window.Unsaved = app.unsaved             // asked before quitting
window.SetTitle("myapp — " + fileName)   // marked while unsaved
pixframe.SetIcon(icon)                   // the app's icon, not a gear
ebiten.RunGameWithOptions(window, &ebiten.RunGameOptions{X11ClassName: "myapp"})
```

**The app's icon.** `pixframe.SetIcon(image)` gives the window its icon
in the taskbar, the dock and the window switcher; without one, Linux
shows a gear. Give one square image of 256 pixels or more, as a PNG
embedded with `//go:embed` and read with `png.Decode`: the sizes
desktops ask for are made from it (`pixframe.IconSizes`). macOS has no
window icons: there the app bundle's icon shows.

On Linux the window's X11 class, `X11ClassName`, is how a desktop matches
the window to its launcher; left out, every ebiten app is
"Ebitengine-Application" and they share one place in the dock. Name it
after the app. GNOME takes the dock's icon only from a launcher, never
from the window, and shows a gear without one; KDE prefers the
launcher's too. Install a `myapp.desktop` in
`~/.local/share/applications` with `StartupWMClass=myapp` and `Icon=` an
icon file's path, and the window shows that icon, pinned or not. A
program started by a snap is counted as the snap's, whatever its class:
with Go from the snap, `go run` shows a gear, and the built binary run
on its own shows the icon.

Build the whole app in a constructor that returns it without running
it, and takes the clipboard, as `newExample` does: `main` gives it
`clip.Open()`, tests a clipboard of their own.

### From a recipe

An app made only of parts needs no Go of its own: a recipe, a JSON
file, names the app and lists its parts (`recipe`).

```json
{
  "recipe": 1,
  "id": "dk.example.images",
  "name": "Images",
  "version": "1.0.0",
  "author": "A. Author",
  "icon": "icon.png",
  "window": { "width": 1400, "height": 900, "theme": "dark" },
  "parts": [
    { "id": "images", "kind": "github.com/wolfgarnet/pixframe/imagefs/browser",
      "options": { "engine": { "enabled": true } } }
  ],
  "layout": { "part": "images" },
  "menus": [ { "name": "Image", "actions": ["images:*"] } ],
  "status": { "left": "images" }
}
```

- **The app:** `recipe` (the format's version, `recipe.Version`), `id`
  (reverse domain: the app's folder and its window class), `name`, and
  `description`, `author`, `version`, `license`, `icon` (a PNG beside
  the recipe), `modules` (the Go modules parts come from, for building)
  and `window` (`title`, `width`, `height`, `theme` "dark" or "light",
  `escapeStays`).
- **Parts:** each an `id`, a `kind` (the Go package that makes it,
  with `#name` for one of several kinds of a package), a `name` shown
  on its tab, menu and help, and its `options` as the kind's JSON. An
  option or field the format doesn't have is an error, as is a kind
  the app hasn't got.
- **Layout:** `{"part": id}`; `{"split": "row" or "column", "parts":
  [...]}`, a row's `size` the first place's width, its edge dragged;
  `{"tabs": [...]}` and `{"switch": [...]}`, one place at a time, each
  labelled by its `name` or its part's. They nest. Left out, the only
  part with a widget fills the window.
- **Menus:** after the app's own (About, Find an action…, Keys, Switch
  theme, Quit), each `{"name", "actions"}`: `"images:*"` all a part's
  actions, `"images:Open image…"` one, `"-"` a line. Left out, a menu
  for each part with actions. The command line has every action.
- **Context menus:** `"context": [{"part": "files", "actions":
  ["files:View the file", "files:Save the file as…", "-",
  "files:Copy the file's path"]}]` opens a menu on a right click on
  one of the part's rows, or the Menu key or Shift+F10, with its
  actions by their own names (`"files:*"` all). As it opens, an action
  that doesn't apply to the row (`Action.Applies`) is left out, with a
  separator left with nothing on a side: one list makes a file's menu
  and a folder's. A part has one only when the recipe gives it, and
  only its own actions; a part with no rows (not `Contextual`) is an
  error, as an action it hasn't is. `App.Popup` is the menu.
- **Status:** `left` and `right` name parts whose `Summary` shows there.
- **Making it:** `recipe.Read(path)` (or `Parse(data, folder)`) reads
  and checks it, each problem with where it is
  (`layout.parts[1].part: no part "z"`). `recipe.Build(recipe,
  recipe.Options{Kinds, Scale, Clipboard, Folder, Fresh})` makes the
  app without running it: an `App` with the `Window`, the shell
  (`Menus`, `Status`, `Commands`, `Files`, `Help`, `Details`) and
  `Part(id)`. `recipe.Run(recipe, options)` runs it, with the system's
  clipboard and the monitor's scale, and keeps its state when it ends.
- **An app's main:** embed the recipe and its files, and hand them to
  `recipe.Main` with the kinds:

  ```go
  //go:embed recipe.json icon.png
  var files embed.FS

  func main() { recipe.Main(files, browser.Recipe()) }
  ```

  `-fresh` starts from the recipe alone; `-check` makes the app without
  running it and says what is wrong; `-schema` writes the JSON Schema
  of recipes of its kinds. `recipe.FromFiles(files)` reads the recipe,
  for a test that builds the app.
- **The tool:** `go install github.com/wolfgarnet/pixframe/cmd/pixframe`.
  `pixframe run app.json` runs a recipe, `check` says what is wrong
  with it, `build -o program app.json` builds it into a program of its
  own, `describe kind` (or `describe app.json`) lists a kind's options
  with their types, defaults and comments, `schema [app.json]` writes a
  JSON Schema for an editor, and `kinds` lists pixframe's own. A recipe
  of pixframe's own kinds (`recipe/builtin`) runs and is checked in the
  tool; one that names another module's kinds is built first with the
  Go toolchain: a module written with the recipe and its icon embedded,
  a `main.go` calling each kind's `Recipe()` (`RecipeName()` for
  `#name`), and a `go.mod` requiring pixframe and the recipe's
  `modules`, with pixframe's `replace` lines repeated. `-replace
  module=folder` builds with a module's source, `-pixframe folder or
  version` with a pixframe other than the tool's own (by default the
  version it was installed at, else the one the recipe's folder's
  module uses), and `-keep folder` keeps the module, for an app that
  grows Go of its own. Flags go before the recipe.
- **Keys and unsaved work:** an action's key runs only while its part
  is on screen (or has no place), so parts in two tabs can each have
  Ctrl+S. A part that is a `Keeper` (`Unsaved() []string`) names its
  unsaved work, and quitting asks first. `recipe.Path` makes a
  recipe's path the system's, a leading `~` the home folder.
- **State:** in the app's folder (the user's settings folder, by its
  `id`): the theme, the tab or switch shown, and each part's `State`,
  written whole at the end (`App.Save`) and read at the start; `Fresh`
  starts from the recipe alone. State that can't be read is a notice.
- **Data:** a recipe has no Go to give a table its rows, so they come
  from a source, a part of its own: a file, or a command's output
  (`source`, below). A table, a tree, a chart or a live graph names it
  by its id, `"source": "processes"`, and comes after it in the parts;
  several may show one source. Read again, they keep the user's place:
  the cursor, the sort, the rows open, the series hidden.

**A part for recipes.** A package offers a kind with `func Recipe()
recipe.Kind`, in its `recipe.go`, made with `recipe.KindOf(name,
defaults, make)`: `name` its package's path, `defaults` its options
as they are when left out, and `make(app, options)` the part. The
part is a `recipe.Part`: `Widget()` (nil for one that lies over the
window), `Register(window)` and `Actions()`. An action's `Key` is
run by the app, so the part doesn't read that key itself. It may also
be a `Summarizer` (the status bar), `Stateful` (`State()` and
`SetState(json)`), `Helper` (keys of its own for the help),
`Contextual` (`OnContext(open)`: it calls `open(point)` on a right
click on a row, the cursor on it, for the recipe's context menu) and a
`Closer`. It takes what it needs of the shell from the `App`, as the
files dialog, rather than being given it by a recipe. A package the
runtime itself uses (the editor, `markdown`, `help`) can't import
`recipe`, so its kind is in a part beside it: `textedit/textfile`,
`markdown/page`. `recipe.Basic`
is a part of a widget and actions, for a kind with no type of its own.
A kind of pixframe's own is listed in `recipe/builtin`, so the tool
runs recipes of it with no build. A kind of another module needs
nothing more: its package's path is its name.

## The parts

**What every part shares:**

- **The kit** (`widgets.Kit`): the theme, the scale, the faces and the
  clipboard. Every part is made with it, and copies and pastes through
  `Kit.Clipboard` (`Write`, `Read`), so it is given once. A part that
  copies says "Copied “…”" in the window's notices once registered, or
  "Not copied: …" as a passing notice, never a problem that stays.
- **A scale that follows the monitor** (`widgets.Scaling`,
  `window.Follow`), opt-in: without it the scale stays what the app
  gave. `widgets.NewScaling(scale, faces)` is a scale that can change,
  and the app's faces made at it (`faces(scale)` gives the text face and
  the monospaced one, nil for Go Mono). Put it in the kit
  (`Kit.Scaling`), leave `Kit.Text` and `Kit.Mono` unset so the kit
  draws with the Scaling's, set `window.Face` to `scaling.Text`, and call
  `window.Follow(scaling)`; `window.Follow(nil)` stops following, and
  `window.Following()` says which. At each layout the window reads the monitor's
  device factor; when the window has moved to a monitor of another, the
  faces are made again at it, in place, and the window stays sharp.
  Sizes, in points, stay: a bigger window still shows more. Parts read
  the scale with `kit.Factor()`, so what they draw by hand follows at
  once. Parts built of ebitenui widgets put their sizes right and are
  laid out again; the window lays its UI out again, and so do modals
  (`WindowModal`), panels, the dock and tooltips, which are outside it.
  Undocked viewers follow their own monitor when the app's window
  follows its. Two sizes stay as they were made, as ebitenui keeps a
  copy: the help page's and the guide's text padding, and the least size
  of a resizable panel's scroll handle.

  **The app's own widgets** follow when built with the kit's sizes:
  `kit.Insets(left, right, top, bottom)` and `kit.InsetsSimple(size)`,
  in points, are put right in place; `kit.Pixels(points)` for what
  ebitenui keeps by pointer; `kit.RowLayout(spacing, …)` and
  `kit.GridLayout(columnSpacing, rowSpacing, …)` for spacing;
  `kit.Background(container, make)` and `kit.ButtonLook(button, make)`
  for images sized by the scale. `widgets.Keep(kit, target, rescale)`
  does the same for anything else, holding the target weakly: rescale
  gets it back, and must not hold it. `Kit.OnRescale` tells of a change,
  and gives what stops it. A tree outside the window's UI is laid out
  again with `widgets.Relayout`; it reaches through containers and what
  embeds one. A resizable pane (`NewResizable`, `NewSideWidth`) and a
  `textedit/editor` are given the scale with their `Rescale`, from a
  `Keep`: the pane keeps the size it was dragged to, in points; the
  editor takes its face again, as it measures it once.
- **A part's own zoom** (`widgets.Zoom`): `widgets.NewZoom(kit)` is a
  scale of the part's own, the kit's times a factor, so one pane's text,
  rows and padding grow or shrink while the rest of the window stays.
  Build the part with `zoom.Kit()` and give it to `zoom.Part(part)`, to
  be laid out again at each change; everything that follows a window's
  scale follows the zoom. Its faces are the kit's own resized by the
  factor (Go Mono for a face that isn't a Go face), and it follows the
  kit's scale, so 120% stays 120% on another monitor. `Set(factor)`,
  between `LeastZoom` (0.5) and `MostZoom` (3); `Step(steps)`, by 10%
  steps, rounded to them; `Reset()`; `Factor()`; `OnChange(factor)`
  after each change, to say the size. Which part zooms is the app's: ask
  the zoom of the part under the mouse `Keys()` (Ctrl+= or the number
  pad's +, Ctrl+−, Ctrl+0, by physical key) and `Wheel()` (Ctrl+wheel, a
  step a notch, a touchpad's turns added up); each says whether it was
  used. Scrolls and the text editor leave Ctrl+wheel alone. A Markdown
  document follows its kit's scale: its text wraps again and the block
  at the top stays there; over its diagrams, `DiagramAt(point)`,
  Ctrl+wheel is theirs.
- **Faces** (`Kit.Text`, `Kit.Mono`): the parts draw with `Text`, which
  may be proportional. What lines up by counting characters draws with
  `Mono`: the table, a form's typed fields, the help page's keys and the
  colour picker. Text wraps by its width in the face, not by a count of
  characters. Unset, both are Go Mono: `Text` at `widgets.TextSize`,
  `Mono` at `Text`'s size. For a part in another face, make it with a
  copy of the kit that has that face. Give `textedit/editor` the
  monospaced face (`kit.MonoFace()`): it counts characters too.
- **Input methods,** for tests and for driving a part from the app. The
  menu, details, table and forms take `Key(key, modifiers)` for a key
  and `Pointer(point, pressed, released, modifiers)` for the mouse; the
  menu, table and forms also take `Typed(character)` for a character
  typed. `pixframe.Modifiers` says what was held: Shift, Control
  (Command counts) and Alt. Shortcuts arrive as `Key` with Control
  held: Ctrl+C is `Key(ebiten.KeyC, pixframe.Modifiers{Control: true})`.
  With Control held, a part acts only on its shortcuts. A key with Alt held is the app's: the
  table does nothing with Alt+←, so the app can use it for back, read
  with `keys.AltPressed`. The help page has none of these; it is driven
  by `Open` and `Close`.
- **`Register(window)`** adds the part's overlay, keys, Escape handler
  and cursor, as it needs.

`textedit/editor`, the framework's older multi-line editor, still takes `Copy` and `Paste` funcs and
`Key(key, shift, control)`. Enter calls its `Submit` and Shift+Enter adds
a line; with no `Submit`, Enter adds a line too. Left to itself it is as
narrow as it can be: stretch it in its layout.

**Actions and menus** (`pixframe.Action`, `menu`): an action is a name,
a key to show and a func, and `Applies`, whether it has something to
do now on what the cursor is on (nil: always; `Applicable()` asks). A
context menu leaves out an action that doesn't apply; the bar and the
command line show them all. Menus hold actions, submenus and separators;
`&` in a name marks its Alt letter. Showing a key in a menu doesn't bind
it: bind it with an opener, or in the part that owns it. The bar is in the
theme's panel colours; set `Bar.Background` and `Bar.Text` for a bar in
a colour of the app's own. `menu.Actions(menus)` gives the menus' actions
for a command line: a submenu's by its name and theirs ("Theme: Dark").

An item with `Off` set is dim and can't be picked, and is no action for a
command line: for one always looked for in its place, as Undo.

**Undo and redo** (`history`): the steps a user takes on a document, for
an app whose changes are more than typing; a field's and the text
editor's undo while typing are their own. A `history.History` is ready as
it is. After a change the app calls `Add(history.Step{Name, Join, Undo,
Redo})`: the name as the menu says it ("Undo: Delete card"), and two
funcs that put back what was before and what was after. Keeping the whole
document before and after is the simplest, and small documents can.
Steps with the same `Join` less than a second apart become one, as a
number stepped many times; `Break()` starts a new one. `Limit` is how
many are kept, 200 unless set. A change added while a step runs is
ignored, so a widget's `OnChange` may fire then.
`Items()` are Undo and Redo for a menu, off when there is nothing to do;
set the menus again in `OnChange`. `Register(window)` binds Ctrl+Z, and
Ctrl+Y or Ctrl+Shift+Z, except while a text field has the keys. A focused
sheet has them on a marked row too, so an app with one sets `Typing`,
from the sheet's `Typing()`, for undo to work there.
`MarkSaved()` when saved, and `Unsaved()` for the window's: undone back
to what was saved, nothing is unsaved. `Clear()` when another document
is opened. It is no part of a recipe: the changes are the app's.

**Context menus** (`menu.Popup`): a menu opened at a point, as a right
click opens one. `menu.NewPopup(kit)`, registered on the window; then
`Open(items, point, window.Bounds(), byKeyboard)` shows the items below
and right of the point, or above or left where the window has no room.
It is the bar's list, drawn and picked alike: hover, a click runs an
item, ↑ ↓ → ←, Enter, Escape, an item's letter; byKeyboard picks the
first item. A click anywhere else, or a right or middle click, closes
it and does nothing more. Separators at its ends or two together are
left out, and with no item left it doesn't open. `Items()`,
`Selected()` and `Box()` say what it shows. Open one from a tree's or a
table's `OnContext`, which a right press on a row and the Menu key or
Shift+F10 call; plain F10 stays the bar's.

**Command line** (`command`): a box over the window, the query on top
and what matches it under it, in sections; Enter runs the entry
selected. `command.New(kit, window, Options{Actions, Placeholder,
RecentPath, Sources})`, then `Register()`: Shift Shift (two quick taps) or
Ctrl+P open it while no text box has the keys. Register it last, so it
lies over the other overlays.
- **Actions** is a func asked each time the list is built, so it gives
  what makes sense now; `menu.Actions(app.menuList())` is a start.
  Matching is fuzzy, the runes matched drawn bright, the best first.
- **Sources** are what the app lists beside the actions, a section
  each, in order after them: files, records, fields. `Source{Name,
  Entries, Recall, Lead, Closed}`: `Entries(query)` gives the entries
  for what is typed, best first, matched with `palette.Match`; nil hides
  the section, as a source does that lists only for what is typed.
  `Lead` puts a section before Recent, as a "go to line" for a query of
  its own. A slow source starts its search in `Entries` when the query
  is new, gives what it has, and calls `line.Refresh()` from a poll when
  more came: the list is built again, the selection kept. `Closed` is
  told when the box closes, to stop a search.
- **Entries** (`command.Entry`): `Label`, `Hint` at the right (an
  action's key), `Positions` matched, `Run`. `Recent` is the key one is
  remembered by, "" for none; `Detail` shows under the list while it is
  selected; `Stay` runs it and keeps the box open, built again; `ShowAll`
  runs nothing and opens its section in full, the query emptied, as
  "Show all settings" ("Expanded()" says which section is, so a source
  can list all then). `Fit` and `Prefix` say how a long label is cut:
  the end, the start (a path), or around the match after a prefix (a
  line of text after its place).
- **Picks:** `line.Pick(&command.Pick{Heading, Entries, Back})` asks for
  one of a list, as "Move to a basket…" does: the box opens empty, the
  heading over the entries for what is typed. Picked from an entry that
  stays, it lies over the list it came from; with `Back`, Escape goes
  back there, the query as it was, rather than closing. After a pick the
  box opens next with what was typed before it.
- **Recent:** an entry run comes first under "Recent" next time, while
  it is still offered: an action, or an entry a source's `Recall` gives
  back for its key. `RecentPath` keeps them in a file across runs; ""
  keeps them while the app runs.
- **Sections** show eight entries each while others show too, and
  "… N more", which opens that section in full; Backspace with nothing
  typed goes back to all of them.
- **Keys:** ↑ ↓, Page Up and Down, Enter, Escape. A click on a row runs
  it, the wheel scrolls, a press outside closes. It opens with what was
  typed last, selected: Enter runs that again, typing replaces it.
- It draws in the kit's `Mono` face, and follows the scale. `Open`,
  `SetQuery`, `Selected` and `RunSelected` drive it from the app or a
  test.

**Status bar** (`status`): `Left` is the app's state, `Right` a quiet
hint; a notice or problem replaces `Left` while it shows. `Alert` draws
the bar in the problem colour, for a mode that must not be missed, such
as one that changes data. `Background` and `Text` draw it in a colour
of the app's own; a notice then shows in that text colour, and a
problem turns the whole bar the problem colour.

**Help page** (`help`): sections of keys and what they do. `Register`
binds ? and F1. Keep it in step with the keys; it is how people learn
them.

**Details** (`detail`): a title and sections of label and value pairs; a
value can be a `Link{Kind, ID}`. The framework never fetches: following
a link calls `OnLink(link)`, and the app shows what it found with
`Show(detail)`, at once or when a background query is done. Each opens on
top; Escape goes back one. A detail is a box with rounded corners, its
title on a bar in the lit button colour, each section's heading in the
accent colour with a rule, and the picked field with an accent stripe.

**Tables** (`table`): columns of a `Kind` (text, date, time, integer,
decimal, float, ID) and rows of cells. A cell is its text as shown plus
a number or time to sort and add by. `DecimalCell(shown, value)` keeps
the app's own decimal type out of the framework: the app writes the
text, the framework sorts by the float. A column with `Link` makes its
cells links (`LinkID` when the shown text is shortened); `Sum` totals it
per group and in the footer, with as many decimals as its cells have, or
as its `Format` writes it, for numbers shown their own way, such as
seconds as 1:02:03 (a func, so an undocked window's sums are plain). `Row.Detail` gives the fields a row shows when opened, asked
only then; a long value, or one with line breaks, takes as many lines as
it needs at the table's width; the cursor or the mouse on any of them
lights them all, ↑ and ↓ step over them as one, and Ctrl+C copies it
whole. A bar at the right shows when there are more lines than fit,
and one under the rows when the columns are wider than the table (not
while they wrap); the columns and lines give them room. Dragging one
scrolls, and a press on its track jumps there; the cursor stays where it
is, as with the wheel. Sorting, filtering, grouping, folding, marking and copying
need no app code; the app reads `Shown()` and `Marked()`. A click on a
column's name, or `s`, sorts by it alone: up, down, then not.
Shift+click, or `S`, adds it as the next column sorted by, for what the
ones before find equal: up, down, then out; each name then shows its
turn, "▲1" and "▼2". In code, `SortBy(column, descending)` sorts by one
and `SortByColumns([]table.Sort{{Column, Descending}, …})` by several;
`Sorts()` reads them, and `Sorting()` the first. Groups go the way
their column is sorted, wherever it is in the sort. Escape clears
the filter, then the column filters, then the marks; a table with no
place on screen takes no Escape. Every other row of a group is faintly shaded, the row under the
mouse lit, the cursor's row has an accent stripe down its left edge, a
group header is a bar with a stripe and a line above, and a link is
underlined only under the mouse; all in the theme's own colours. The
footer counts the rows and, for each `Sum` column, totals the marked rows
shown, or every row shown when none is marked, so the filters and marks
pick what is added up.

A column's edge in the names drags it wider or narrower, a character at
a time; the edge lights up under the mouse. A width set so outlasts
`SetRows`. `ColumnWidth(column)` gives a width in characters and whether
it was set by hand, and `SetColumnWidth(column, characters)` sets one,
or with 0 gives back the width the texts ask for: an app that keeps
widths between runs saves the one and restores with the other.

Marks are kept by a row's place in the rows given, and `SetRows` drops
them, with open rows and "only marked". An app that runs a query again
and wants the marks kept reads `Marked()` first, finds the same rows in
the new result by their IDs, and marks them again with `Mark`.

A right press on a row, or a field of one shown open, calls
`OnContext(row, point)` with the row's place in the rows given and
where the mouse is, the cursor moved there first; the Menu key or
Shift+F10 call it for the cursor's row, the point just below it. Not
on the names, a group's header or below the rows; unset, a right press
does nothing. `ContextPress(point)` is the right press, for a test.

**Forms** (`form`): fields of a kind (text, date, ID, integer, decimal,
choice) with a label, hint, default, whether needed, and the app's own
`Check`. A `Description` says what a field is for, under the fields
while it has focus; a `Required` field's label has a star. `Form.Text`
is read before the fields, under the title, for a question's warnings.
`Form.Check` checks fields against each other. Choices are a
`Dropdown` by default, or a `Stepper` for two or three known by heart.
A `Checklist` picks any number of its choices: space or a click opens
its list, where space or a click ticks an option or unticks it, and
Enter, Escape or Tab closes it. Its value is the picks joined by
`JoinPicked`; `Values.Picked` splits them.
A text field edits as `textedit` does on one line: Shift with the
arrows, Home or End selects, as do a drag and a Shift+click, and a
double-click selects a word. Ctrl+← → move by words and Ctrl+Backspace
or Delete delete one; Ctrl+A selects all, Ctrl+C, X and V copy, cut and
paste, pasted text on one line, and Ctrl+Z undoes, Ctrl+Y or
Shift+Ctrl+Z redoes.
`Open(form, submit)`: submit gets checked `Values` after the form has
closed, so it can start a query or open details.
A text field's `Browse` picks its value elsewhere, as a file: ctrl+o or
a click on the "…" at its end calls it with the field's text, and what
it puts back replaces the text. The form waits under what it opens.
**Dates in forms:** `Date` is a day ("2026-12-10"), `DateRange` a first
and a last day ("2026-12-03..2026-12-09"; one day is a range of one,
and the ends are put in order) and `Dates` any number of days
("2026-12-03, 2026-12-05", put in order, each once).
`Values.Date`, `DateRange` and `Dates` read them as `time.Time`s at
midnight UTC. Each has a calendar: alt+↓, ctrl+o or a click on the
icon at the field's end opens the form's date picker (`DatePicker()`,
or `OpenCalendar(index)` from code) beneath the field, on the days it
holds, in the mode its kind needs; what is picked is written in the
field, and typing still works. `Field.Calendar` (`*datepicker.Options`)
gives the picker its bounds, disabled days, week start, week numbers
or `MaxDays`; days it can't pick, and ranges or sets longer than
`MaxDays`, are refused when typed too. Set on another kind, as text
that takes an open range, `Calendar` gives it a calendar of
`Calendar.Mode` and checks nothing: the field's own `Check` does. An
app's own `Browse` goes before a calendar. `Register` registers the
picker over the form.

**Property sheets** (`sheet`): an object's settings edited in place, a
grid of names and values. `sheet.New(kit, rows)` and `Register(window)`;
put it in a pane or the work area, where it takes what height it is
given and scrolls. A `sheet.Row` is a form's field as a row: `Name`,
`Label`, `Kind`, `Value`, `Choices`, `Description`, `Hint`, `Check`,
`Required`, `ReadOnly`. The kinds are the form's (`Text`, `Integer`,
`Decimal`, `Date`, `ID`, `Choice`, `Checklist`) and `Toggle`, yes or no
as a switch, its value `sheet.Yes` or `sheet.No`. A `Date` row has a
calendar icon at its value's right: a click on it, or alt+↓ on the row
marked or in its open field, opens the sheet's date picker
(`Calendar()`, `OpenCalendar(path)`) beneath the value, on the day it
holds or the one typed; a day picked is kept as a typed one is, and a
cancel leaves the field as it was. `Row.Calendar` gives the picker its
options, as a form field's does, and its days are checked when typed. A click on a value
edits it: a typed one opens a field in its cell, a choice or checklist
its list, a toggle flips. Enter does the same on the marked row, and a
character typed there starts its field afresh. In a field, Enter or a
click elsewhere keeps what was typed, checked as a form's field is: a
wrong value stays, with its problem under the row, until it is right
or Escape puts back what was there. Tab keeps it and edits the next
typed row. Each value kept is told to `OnChange(path, value)`, once it
differs; `Values()`, `Value(path)` and `Set(path, value)` read and
change them from outside. A row whose value differs from what it was
given or last saved at has a bar and a dot: `Modified()` lists them,
for the window's `Unsaved`, and `MarkSaved()` is for once the app has
saved. The help at the foot says what the row under the mouse, or the
marked one, is for and what its value is; a value too long for its cell
is shown there whole. It has room for the longest description in the
sheet, up to five lines and a third of the height, so the rows stay
where they are. Longer than its room, the
sheet scrolls by the wheel or the bar at its right. A click in the sheet gives
it the keys, counted as typing; a click outside or Escape lets them go.

A `Group` row holds `Rows` of its own under a heading that folds; it
starts folded unless `Open`. A row's path is its name under its group's
path: `contact.phone`. A `List` row's `Rows` are its items, each a group
of rows, and its value is how many there are. "+ Add" at its end adds an
item from its `Template`; an item's "×", or Delete on its heading,
removes it, asking first when it has values. `ItemLabel(values)` names
an item's heading from its own rows' values; an item's path is its
place, `markets.0.city`, renumbered when one goes. `Add(path)` and
`Remove(path)` do the same from code, and `OnChange` is told the list's
new count. Items added are modified until saved, as is a list whose
count changed. ← → fold and open a group, or go out of it and into it;
a folded group shows the modified mark when something in it is.
`State()` gives the open groups to keep between runs and `Restore`
takes them back; `SetOpen` and `IsOpen` are by path, and `Mark(path)`
opens what a row is in. The find field at the sheet's head (a click, or
Ctrl+F) narrows the rows to those whose names have what is typed, with
the groups they are in, and everything in a group whose name has it;
Enter goes to the rows, Escape clears it. `Find(text)`, `Query()` and
`Shown()` do the same from code.

Richer values: `Duration` is typed as `20s` or `1m30s` and kept as Go
writes it. `Colour` is `#rrggbb`: Enter or a click opens the colour
picker over the window (Enter keeps the colour, Escape puts back what
was there), the sheet's other colours offered to start from; a
character typed starts a hex value. `Slider` is a number from `Min` to
`Max` in steps of `Step` (a hundredth of the range when 0), dragged,
moved with ← →, Shift for ten steps, or typed; `OnChange` is told when
it is let go. `Min` and `Max` bound an `Integer` or a `Decimal` too. A
row with a `Fallback` may be empty and reads "Not set · 1h"; Delete
empties it. `Inherits: &sheet.Inherited{From, Value}` makes a row stand
over a lower layer: empty, it shows the value it inherits and where
from, with Override, which edits it from that value; set, Reset (or
Delete) empties it again. `Override(path)` and `Reset(path)` do the
same from code; the app reads an empty value as "inherited". The help
line says the bounds, the steps, the fallback and what is inherited.

**From a struct:** `sheet.From(kit, &settings)` makes the rows from a
struct's exported fields and writes each value kept back into its
field, items added and removed too, so the struct is what the sheet
shows; `OnChange` is still told. The field's type gives the kind:
`string` text (a choice with `choices`), the integers whole numbers
and the floats decimals (sliders with `slider`), `bool` a toggle,
`time.Time` a date, `time.Duration` a duration, `color.Color` and
`color.NRGBA` a colour, `[]string` with `choices` a checklist, a struct
a group and a slice of structs a list. A row's name is its field's:
paths read `Contact.Phone` and `Markets.0.City`. The tag says the rest,
the label first, then options:
`sheet:"Opens at,hint=…,min=0,max=100,step=5,slider,choices=A|B,fallback=1h,kind=decimal,item=Market,open,required,readonly"`,
with `desc:"…"` the description. `kind` checks a string field as
another kind (integer, decimal, date, id, duration, colour), so it can
be empty, as a row that inherits is; give it with `Inherit(path,
&sheet.Inherited{…})`. With a `fallback`, a number's zero reads as not
set. `item` names a list's items by their first text field ("Market ·
North"). `sheet:"-"` leaves a field out; an untagged one is labelled
from its name, "OpensAt" as "Opens at". A value too large for its field
is a problem under the row, and a type the sheet can't show is an error
from `From`, naming the field. After the app changes the struct,
`Reload()` reads it again: values still judged against what was saved,
folds and the marked row kept.

**Rows as JSON:** a `Row` is plain data with JSON names (`name`,
`label`, `kind`, `value`, `choices`, `description`, `hint`,
`required`, `readOnly`, `rows`, `open`, `template`, `min`, `max`,
`step`, `fallback`, `inherits`, `calendar`), its kind by name ("text",
"integer", "decimal", "date", "id", "choice", "checklist", "toggle",
"group", "list", "duration", "colour", "slider"; text when left out).
`Check` and `ItemLabel` are funcs, set in Go only.

**Settings in a file** (`sheet.NewSettings(sheet, path, rows)`): the
rows' values kept in a JSON file, an object of each value by its path
("contact.phone"), a toggle as true or false and a number as a number,
so another program reads it as it would its own. Read when made (one
not there leaves the rows as given), `Save` whole (refused while a row
is wrong), `Revert`; `Summary` says the file and how many are changed,
`Unsaved` names it while any is. Lists aren't kept. In a recipe: the
kind `github.com/wolfgarnet/pixframe/sheet` (`sheet.Recipe()`), its
options `{"file": "~/.config/app/settings.json", "rows": [{"name":
"open", "kind": "toggle", "value": "true"}]}`; Save is Ctrl+S.
`sheet.SettingsOf(part)` is the `*Settings` of a part.

**Choices outside a form** (`dropdown`, `widgets.Segmented`): for a
pane's or a toolbar's setting. A `widgets.Choice` is a label and a
value. `kit.Segmented(choices, value, onPick)` shows two to four
short choices at once, the chosen one lit; `Step` moves it, for the
app's ← →. A longer list is a dropdown: make one `dropdown.New(kit)`
popup, `Register` it, and make each `popup.Dropdown(label,
choices, value, onPick)`; its button reads "Side: Any ▼" and opens the
list beneath it, or above where more fits. Both call `onPick` only when
the choice changes; `Show` sets the value for a change made elsewhere,
as by an undo, without calling it.

**Colour picker** (`widgets.ColourPicker`): sliders in OKLCH, the colour
it started from beside the one picked. `Begin(colour, from, palette,
inUse)` offers the palette's named swatches and the colours already in
use to start again from, so matching a colour is a click; a colour in
use that a palette entry has shows as the entry. `Expression` writes
what was picked as a theme does, keeping the palette entry's name where
only lightness or alpha moved.

**Date picker** (`datepicker`): a month to click days in, over the
window as a modal: one day, a range, or any number of days.
`picker := datepicker.New(kit)`, `Register(window)` after the forms,
then `Open(datepicker.Options{…}, picked)`. `picked` gets a `Selection`
of the `Mode`: `Date` for one day, `First` and `Last` for a range, and
`Dates`, in order, for a set. `Text()` writes it as a form's value:
"2026-12-20", "2026-12-03..2026-12-09" (the filters' range), or
"2026-12-03, 2026-12-05".

- **Modes** (`Options.Mode`): `Single`, the default, picks with a
  click and closes. `Range`: the first click sets the start, the days
  up to the mouse (or the key mark) are marked in either direction and
  across months, and the second click sets the end; a click after that
  starts again. `Multiple`: each click adds a day or takes it away.
  A range or a set is kept only by Confirm (or Ctrl+Enter); Clear lets
  go of all. `MaxDays` bounds a range's or a set's days. A range can't
  take in a day that can't be picked: its marks stop short, the foot
  says why, and a click past it is refused. The foot says what is
  picked: "3 – 9 Dec 2026 · 7 days" (`datepicker.RangeWords`), "4 days
  picked".
- **Dates** are `datepicker.Date{Year, Month, Day}`: a day with no time
  or zone, so it is the same day wherever it is read. `Of(time)`,
  `Today()`, `Parse("2026-12-20")`, `Time(zone)`, `AddDays`,
  `AddMonths` (kept in the month), `Compare`, `Words` ("Sunday 20
  December 2026") and `Short` ("20 Dec 2026"). The zero `Date` is no
  day.
- **Options** are plain data with JSON names, so a recipe can set them;
  each left out takes its default. `Mode` ("single", "range",
  "multiple" in JSON), `Title` ("Pick a date", "Pick a range of dates",
  "Pick dates"), `Value` (the day picked already, marked and shown
  first), `First` and `Last` (a range's), `Dates` (a set's), `MaxDays`,
  `Show` ("modal" or "beneath"), `Month` (another month
  to show first), `WeekStart` (a `Weekday`, ISO-numbered; Monday when
  left out), `Min` and `Max`, `DisabledWeekdays`, `DisabledDays` and
  `WeekNumbers` (ISO). In JSON a date is "2026-12-20" and a weekday its
  name ("sunday", or "sun"). `Disabled func(Date) bool` is the app's
  own rule, `Cancelled func()` hears of a cancel, and `Under` is what a
  picker shown beneath hangs from; being code, they stay out of JSON.
- **Beneath a field** (`Show: datepicker.Beneath`, `Under: func()
  image.Rectangle { return button.GetWidget().Rect }`): the picker
  hangs under what `Under` gives, at its left edge, or over it when it
  doesn't fit below and more fits above, moved in to stay inside the
  window. `Under` is asked each frame, so the picker follows a field
  that moves. It doesn't dim the window and has no title unless given
  one, as the field says what it is for. A press outside it cancels,
  as a dropdown's list closes. With `Show: Beneath` but no `Under`, or
  an empty rectangle, as from JSON alone, it is a modal. `Beneath()`
  says which it is.
- **Days that can't be picked** are muted and struck out; picking one
  leaves the picker open and the line at its foot says why ("Sundays
  can't be picked"). `options.Why(date)` and `Allowed(date)` say the
  same to the app. Months and years with no day within `Min` and `Max`
  are muted in their grids, and ‹ › stop at them.
- **The calendar:** ‹ and › step a month, and the wheel too. A click on
  the month's name shows the twelve months, on the year twelve years;
  choosing one goes back to the days, and Escape goes back without
  choosing. Six weeks always show, the days of the months either side
  muted; today is ringed. Today and Cancel are buttons at the foot, and
  for a range or a set Clear and Confirm, lit once there is something
  to confirm. A click outside the box does nothing.
- **Keys:** ← → ↑ ↓ a day or a week, Page Up and Down a month (Shift: a
  year), Home and End the week's ends, T today, Enter or Space picks
  (a range's end, or a day of a set), Ctrl+Enter confirms, Escape lets
  go of a range's first day and then cancels. In the grids, the arrows, Page Up and Down, Enter, and
  Escape back to the days.
- **In forms, sheets and filters** the picker comes with the field:
  see Forms and Property sheets. `datepicker.DrawIcon` draws the
  calendar icon their buttons have, for a button of the app's own.
- **For tests:** `Key`, `Typed`, `Pointer(point, pressed, released)`,
  `Wheel`; `Pick(date)`, `Confirm`, `Clear`, `Escape`, `MoveTo`,
  `Previous`, `Next`, `ShowMonths`, `ShowYears`, `Choose(cell)`;
  `Cursor`, `Month`, `View`, `Anchor`, `Preview`, `Range`, `Dates`,
  `CanConfirm`, `Problem`, `Line`. `picker.Today` sets today.

**Export** (`export`): `NewDialog(kit, formModal, table, Options)` asks
for the format (CSV, JSON, Markdown, text), the rows (marked or all
shown), the columns (all at first, then the last pick) and where to (the
kit's clipboard or a file), and reports through `Options.Done`. `SetLast`
gives it a last answer to start from, as one kept from an earlier run,
and `Options.Answered` reports each answer. With `Options.Files`, the
File field browses for where to save. `Write` and `WriteColumns` do it
without the dialog.

**Files** (`files`): a dialog to open a file, save one, or pick a
folder, drawn in the theme, not the desktop's. Make one `files.New(kit)`
and `Register` it after any form that opens it, so it shows over the
form. `Open(Request{Kind, Title, Folder, Name, Extensions}, chosen)`:
`PickFile`, `SaveFile` (a name field under the list) or `PickFolder`
(only folders); `chosen` gets a clean absolute path, and nothing when
cancelled. `Extensions` list only those files, and a name saved without
one gets the first. Folders come first, then files, by name; hidden ones
show with ctrl+h. Above the list, a row of places (home, the folder it
started in, the app's `Places`; alt+1 to 9) and the folder's path, whose
parts go there with a click. Enter goes into a folder or takes a file,
Backspace or alt+↑ goes up, a letter jumps to a name, ctrl+l types a
path, a double click opens; picking a folder, ctrl+Enter or Choose takes
the folder shown. Saving, typing goes to the name, ↑ ↓ still move in
the list, Tab takes the marked file's name, a folder's name goes into
it, and saving over a file asks first. A folder that can't be read says
why and the dialog stays. `Read`, `Resolve` and `Size` are the parts
it uses.
`files.Recent` keeps the files opened or saved, newest first, each once,
at most `Limit` (8). `Add` a file when it is opened or saved, `Remove`
one that couldn't be opened. `Items(open)` are the menu items of an
"Open recent" submenu, files gone left out; set the menus again when the
list changes. `State` and `Restore` keep it between runs, with the app's
settings.

**Column filters** (`table.ColumnFilter`, `filter`): `SetColumnFilter`
filters by one column, as well as by the text filter: values left out,
text the cell contains, or a range of numbers or days, both ends
included. They stay when `SetRows` gives new rows, and the footer names
the columns filtered by. `filter.NewDialog(formModal, table)` asks for
them in a form built from the columns: a checklist of a text column's
values when it has at most `MostChoices`, a range such as `100..500` or
`2026-01-01..` for a number, date or time column, and text to look for
in the rest. A date or time column's field has a calendar that picks a
range with both ends (alt+↓, or the icon at its end); an open end is
typed. Text is looked for ignoring case, and `*` in it matches any
text, in the text filter too (`table.Contains`). A time counts to its day in its `Time`'s own location, so
give a time cell's `Time` in the zone it is shown in. A value left out stays left out when it is gone from the
rows and comes back. Set `Table.OnFilterForm` to the dialog's `Open` and
f opens it.

**A filter of the app's own** (`table.RowFilter`): for what the rows
are filtered by that no column holds, as where a row's thing is.
`SetRowFilter(RowFilter{Name, Keep})` keeps the rows `Keep(row)` says,
by their place in `Rows`, with the other filters; the footer shows
`Name`, and Escape clears it with the column filters. `Keep` is asked
whenever the rows shown are worked out: when what it says changes (an
answer worked out in the background), set the filter again. It is not
in the `State`, so the app keeps what makes it, and reads
`RowFilter().Keep` to see whether Escape cleared it. The dialog asks
for it with an `Extra` in `Dialog.Extras`: `Field` makes its field as
the form opens, from the filter as it is, and `Apply` is given what was
typed when the form is submitted, after the columns' filters are set.
A key of the app's own that opens it while the table has the keys goes
in `Table.OnTyped`, given each character the table has no use for.

**Picking columns** (`columns`, `Table.OnColumns`): set `OnColumns`
and the table draws a small list icon at the right end of its names; a
click on it calls the func. `columns.New(kit)` is a dialog for it: `Open`
with a `Request` of `Entry` (a name, and whether it shows) in their
order, and a `Default` for its Reset button when there is one. Space or
a click on a box shows or hides a column, Alt+↑↓ or a drag on a name
moves it, a letter goes to the next name starting with it, and Enter
applies: `chosen` gets the entries in their new order. At least one
column shows. A table's columns are fixed when it is made, so the app
makes a table with the columns picked, and keeps the pick where it keeps
its settings. Register the dialog after the tables and forms.

**Masking:** a cell's `Out` and a detail field's `Out` are what leave
the window instead of the text on screen: copying a cell, a row or a
detail line, and every export format, write `Out` when it is set
(`Cell.OutText()`, `Field.OutValue()`). So a personal value can be read
in full on screen and still leave masked. Filtering and sorting use what
is on screen. Anything the app copies itself (`kit.Copy`) it masks
itself.

**Tags:** a cell's `Tags` and a detail field's `Tags` are drawn in front
of its text as `[resent, frozen]`: the names in the theme's `Tag` colour
(`Accent` when the theme has none), the brackets and commas in the text
colour. Tags are only drawn: they widen the column, but the cell sorts,
groups, filters, links, copies and exports by its text alone. A wrapped
field shows its tags on its first line. `widgets.TagSpans` and
`widgets.SplitTags` draw them the same way elsewhere, as in a header.

**Copy icons:** a column with `Copy` shows a copy icon at the right end
of the cell under the mouse, and a detail field with `Copy` shows one
after its value. A click on the icon copies the cell or field, as Ctrl+C
does, `Out` included, instead of opening its link. Use it for what people
paste elsewhere, such as IDs.

**Tips:** a column's `Tip` shows as a tooltip while the mouse rests on
its name, and a detail field's `Tip` while it rests on the field's label
in an open row. Say what the column or field is and how it is worked
out, when its name can't. A widget of your own that draws itself can
show tips the same way with `widgets.Tip`: `Hover` each tick with what
the mouse is on, `Draw` from `Render`.

**Wrapped rows:** `SetWrap(true)` lays a table's columns out in bands
when they don't fit its width: a column that would pass the right edge
starts the next band, under the first. Every row, group header, open
row's field and the names then take one line per band, with a line
between rows, and nothing scrolls sideways. Leave it to the user, from a
menu item: wrapped rows show every column but fewer rows.

**Records as rows:** values by field, as a source reads them, become a
table's with `table.ColumnsOf(given, fields, records)`: the columns
given as `table.Field` (`{"field", "name", "kind", "sum", "link",
"copy", "tip"}`), or one a field, each kind told by the values where
not given (`GuessKind`: whole numbers, numbers, days, moments, else
text). `RowsOf(columns, fields, records)` makes the rows, `CellOf(kind,
value)` one cell: a number written as it was, with its value. A
`Column`, its `Kind` ("text", "date", "time", "integer", "decimal",
"float", "id"), a `Sort`, a `ColumnFilter` and the `State` are plain
data with JSON names. `SetColumns(columns)` gives the table other
columns, keeping the sorts, filters, group and widths of those of the
same name; `ReplaceRows(rows)` puts rows read again in place, the
cursor and scroll where they were and a mark with a row whose first
cell is the same.

**A table of a source** (`table/sourced`, a part beside the table, as
it offers `export`): in a recipe, the kind
`github.com/wolfgarnet/pixframe/table/sourced`, its options `{"source":
"processes", "columns": [{"field": "pcpu", "name": "CPU %", "kind":
"decimal", "sum": true}], "sort": "-CPU %", "group": "User"}`: every
field when `columns` is left out; `sort` (a leading `-` from the
largest) and `group` until the user sorts or groups. Export… (Ctrl+E)
asks in a form of its own; Copy copies the cell picked, or the row,
as Ctrl+C does: from a context menu, the cell right-clicked. It is
`Contextual`, for a recipe's `context`. Its state is the table's but
its marks; `sourced.Of(part)`.

**Trees** (`tree`): rows that hold rows, as files in folders or menus in
a menu bar. The columns and cells are the table's (`table.Column`,
`table.TextCell`, …); the first column holds the names, indented by
depth after an arrow.

- **Rows:** `tree.New(kit, columns)`, then `SetRows([]*tree.Row)`. A
  `Row` has `Cells` and `Children`. `Lazy` says it has children not made
  yet: `Tree.Children(row)` is asked for them the first time it opens,
  so a big tree costs only what is opened of it. `Value` is the app's.
  Rows changed in place, or added under a row, need `Refresh()`.
- **Marks:** `Sign` is a short mark in the gutter ("+"), `Colour` the
  row's text and sign (nil for the theme's), `Struck` a line through
  it, `Note` dim text after its last column. The app picks them, as
  added, changed or deleted.
- **Folding:** `Open(row, open)` (it opens what the row is under too),
  `Opened`, `OpenAll(row)` (nil for all, making lazy rows), `FoldAll`.
  `PressOpens` has a press anywhere on a `Folder` do it.
- **Sort and filter:** `SortBy(column, descending)` sorts siblings among
  themselves; `FoldersFirst` puts rows that open first. `SetFilter`
  keeps the rows whose cells contain the text (`*` matches any) and the
  rows above them, shown open without changing what the user opened.
  Only rows made are looked in.
- **The cursor:** `Cursor()`, `SetCursor(row)` (opening what it is
  under), `OnCursor(row)` when it moves, but not to where `Settle()` left it, `OnActivate(row)` on Enter or a
  double click; unset, they open and fold. `Path(row)` is its keys from
  the root (`Row.Key`, else its first cell), `Find(path)` the row at one.
- **Context:** `OnContext(row, point)` is called on a right press on a
  row, the cursor moved there first, with where the mouse is; and by
  the Menu key or Shift+F10, for the cursor's row, the point just below
  it. Not on the column names or below the rows; unset, a right press
  does nothing. `ContextPress(point)` is the right press, for a test.
- **Two trees on show:** each reads the keys by itself, so where two
  show at once, as a side and its main view, give them `Keys`, which
  says whether a tree takes them now, and `OnPress`, told of a press in
  a tree, to give it the keys.
- **Keys:** ↑ ↓, Page Up and Down, Home, End; → opens or goes to the
  first child, ← folds or goes to the parent; `*` opens all under the
  row, `-` folds every row; a letter jumps to the next name starting
  with it, more letters typed quickly go on with the name; `/` filters,
  Escape clears it; Ctrl+C copies the row. A click on a column's name
  sorts (up, down, then not); its edge drags it wider.
- **State:** `State()` is plain data with JSON names: the rows open by
  path, the sort, the filter, the cursor and the widths. `SetState`
  after `SetRows` puts them back, making lazy rows on the way.
- **Folders:** `Row.Folder` makes a row a folder with nothing in it,
  so `FoldersFirst` puts it with the folders.
- `Register(window)` as for a table. A tree has no marks of the user's,
  groups or open details: those are the table's.

**A tree of a source:** `SetColumns(columns)` gives a tree other
columns, the sort and widths kept by name. In a recipe, the kind
`github.com/wolfgarnet/pixframe/tree`, its options `{"source":
"devices", "columns": [...], "key": "name", "foldersFirst": true}`: a
record's children, as its source reads them, are the rows under it,
and `key` names a row among its siblings, so the rows open stay open
when read again (the first column when left out).
`tree.SourcedOf(part)`.

**Charts** (`chart`): a `Chart` is a kind (bars, stacked bars, lines,
area, scatter, box plot, donut and pie), a title, axis labels and
series of points. A donut or pie slices one series by its places, or
gives several series a slice each; six slices at most, the rest as
Other, and nothing below zero. The legend gives each slice's share, and
a donut's hole the total, or the slice under the mouse. A new chart's
marks grow in over a third of a second; set `View.Still` for none.

The mouse, or ← → and ↑ ↓, picks a place, point or slice, and the
tooltip gives its numbers; a point's `Link` opens through
`View.OnLink` on a click or Enter. `View.OnDoubleClick` is a double
click off the legend, for an app to open the chart larger or undocked
(`host.OpenChart`); the first click does what a click does.
`View.Zoom` lets the wheel zoom along X about the mouse: a stretch of
numbers on a line chart, its axis exactly that stretch; a run of
categories otherwise, two at least. The values' axis fits what is
shown, a drag pans, the title says it is zoomed, and Escape shows it
all. It is off, as a chart in a pane that scrolls leaves the wheel to
the pane; a chart in a window of its own (`OpenChart`) always zooms.
`ZoomAt`, `Pan`, `ResetZoom` and `Zoomed` do it from code. From a table, a place in a column
with `Link` links as its cells do. `t` shows the chart's numbers as a
table in its place, which sorts, filters, marks and copies as any;
`View.Table()` gives it to an export dialog. Escape goes from the
numbers back to the chart, its filter and marks first. A box plot's points at one place are
the values its box sums up (median, quartiles, whiskers at 1.5 box
lengths, outliers); a series' `Values` with no place, or its `Summary`
of numbers known already, is a box named for the series. Keep a scatter
plot to three series: past that, colours are hard to tell apart where
points mix. Past eight series, the seven largest keep their colours
and the rest fold into one, Other, in a quiet colour (`Fold`): a split
by a column of many values still reads. X is `Categories` (a point's
`Label`), `Times` (grouped by `Period`: day, week, month, quarter,
year, every period from the first to the last shown) or `Numbers`. A
week starts on Monday and is labelled as ISO 8601 numbers it, "2026
W53", in the year that holds its Thursday. Points at one
place add up, so the app can hand over rows as they are. `Format`
writes values in tooltips, as money; the axes label their ticks
themselves. `Horizontal` lays bars along; `Smooth` curves lines without
overshooting; `BarNames` writes each bar's series name up under it, for
bars side by side read without the legend. A series with `Line` in a
bars or stacked bars chart is a line over the bars, through its
categories' middles, out of the stacks and their totals; its legend
entry is a line. `YRange` fixes the value axis to a least and a most,
values past it drawn at its edge. Both are for code: the chart form
and its setup don't offer them. `chart.New(kit)` makes the view, `SetChart` shows a
chart, `Register` gives it the hand over its legend. The mouse gets a
tooltip with each series' value, and a click on a legend entry hides or
shows a series, its colour kept. Series colours suit the theme's
background; an app with colours of its own sets `View.Colours`, and its
theme can say them with `SeriesColours()` (see `chart.Palette`).

**Mermaid charts** (`chart/mermaid`): `mermaid.Parse(source)` reads a
`pie` (`showData`, `title` on its line or its own, `"label" : value`
a slice each, none below zero) or an `xychart` / `xychart-beta`
(`horizontal`; `title`; `x-axis` with a title, `[categories]` or `least
--> most`; `y-axis` with a title and `least --> most` as `YRange`; `bar`
and `line`, each `[values]` with an optional `"name"` before). Bars and
lines together are bars with lines over them; lines alone, a lines
chart. Unnamed series are Bar and Line, numbered among their kind when
there are several. Comments, `%%{init}%%`, front matter, `accTitle` and
`accDescr` are read and left out. Another kind is
`mermaid.ErrNotChart`; a mistake names its line. A pie past six slices
folds the rest into Other, as any pie does.

**Show as chart:** `chart.NewDialog(kit, table, DialogOptions)`
charts a table's rows over the window, the marked ones when there are
some, else those shown. A `chart.Setup` says how, by column name: the
kind, the column along the bottom (a date by `Period`), the number
columns measured, a column to split series by, and how rows at one
place `Combine` (sum, count, average, least, most); a scatter plot
shows each row, and a box plot sums them up itself. `Open` charts by the
last answer (`SetLast`, `Last`), else the data source's (`SetInitial`),
else asks with a form filled from a guess; an answer that no longer fits
the table is said through `Done` and the form opens. `OpenForm` changes
it, over the chart; Escape goes back. `Answered` reports each setup, and
a `Setup` writes its kind, period and combine by name in JSON and YAML,
so an app can keep it. `FromTable` does the charting without the dialog.
`Register` the dialog after the forms it may open from.

**A chart of a source:** in a recipe, the kind
`github.com/wolfgarnet/pixframe/chart`, its options a `Setup` beside
the source and its columns: `{"source": "processes", "columns": [...],
"kind": "donut", "x": "User", "values": ["Memory %"], "combine":
"sum", "title": "Memory by user"}`. The setup names columns by their
names; with no `x` it is chosen as `Guess` does, the kind kept. Read
again, it is drawn at once, the series hidden kept.
`chart.SourcedOf(part)`.

**Live graphs** (`live`): events counted as they happen, graphed with
time along the bottom, now at the right edge, and how many fell in each
stretch up the side. Two parts: `Counts`, the model, and `View`, the
widget. The app keeps the `Counts` and hands it to its background work,
which calls `Record(series, time)`, or `RecordN` with an amount, from
any goroutine; the view reads it each `Interval` on the UI goroutine.

```go
events := live.NewCounts(live.CountsOptions{Bucket: time.Second, Keep: 6 * time.Hour})
events.Declare("errors", nil)            // first in the legend, from the start
graph := live.New(kit, events, live.Options{Span: time.Hour, Kind: live.Area, Title: "Requests"})
go watch(events)                         // events.Record("errors", time.Now())
```

`Bucket` is the finest stretch counted, `Keep` how far back history
goes: memory is `Keep / Bucket` numbers a series, twice over, so a day
by the second is about 1.4 MB a series. An event older than `Keep` is
dropped, one ahead of the clock counts now. The view cuts its `Span`
into about 120 stretches of a round length (`StepFor`: 30 seconds for
an hour) and says so up the side, "per 30 seconds"; the title gives the
total in the span. `Lines` draws each series from zero, `Area` and
`Bars` stack them. The stretch still counting is drawn faint, so a line
doesn't seem to dive at its end. The scale grows at once and shrinks
only once the counts have stayed under half its top for ten seconds,
easing either way; `Still` moves the graph on only each `Interval`,
rather than sliding with the clock. Series show in the order declared,
then first recorded; past eight, the rest fold into Other. `SetSpan` and
`SetKind` change the graph at once, its scale with them.
`Counts.Stretches` and `Totals` (by series name) give the numbers, for
an app that shows them some other way. An app whose events are stored
records them again at start, with their own times.

`Register` the graph: Escape then follows the clock again, and the
hand shows over its legend. The user moves it: `+` and `-` step
through `Options.Spans` (a minute to a day, those the counts keep,
when the app gives none), and Ctrl+wheel zooms smoothly between the
shortest and the longest, a fifth a notch, a touchpad by as much as it
moves. Either keeps the time under the mouse where it is, or with the
mouse off the plot, the right edge. Zooming in left of now pauses the
graph; zooming out past now stops at now and follows the clock again,
so on a live graph it keeps the right edge. A span zoomed to is said
rounded in the title, "in the last 8 minutes". `←` and `→`, the wheel, or a drag sideways look back and
forth: the graph pauses there, its title gives the times it shows, and
"Paused · End follows" shows at the right; counting goes on behind.
`Home` goes to the oldest kept, `End` or Escape follows again, and
reaching now follows by itself. A paused graph is kept within what the
counts keep, moving up as old counts go. The mouse on the plot shows a
tooltip with the stretch's times and each series' count, and their
total when they stack; a click on a legend entry hides or shows that
series, and the title's total and the scale leave it out. In code:
`ShowUntil`, `Follow`, `Paused`, `Zoom`, `ZoomAt`, `ZoomBy`, `SetHidden`, `Hidden`; `Key`,
`Typed`, `Wheel` and `Pointer` act as the keys and the mouse do, for
tests. With a strip lying over the graph (below), set `Covered` to
`widgets.OnStrip` of it, so the mouse there is the strip's.

**A live graph of a source:** a `Kind` is read and written by name
("lines", "area", "bars"). In a recipe, the kind
`github.com/wolfgarnet/pixframe/live`, its options `{"source":
"vmstat", "values": ["us", "sy"], "kind": "area", "span": "5m",
"bucket": "1s", "keep": "24h", "title": "CPU %"}`: each record
counted once, in the series its `series` field names (the source's
name when left out), or with `values` the numbers of those fields
added up, a series each. Best of a followed command, or one run
again now and then. `live.SourcedOf(part)`.

**Graphs** (`graph`): nodes and the arrows between them, laid out in
layers, as calls, imports and a flow's steps read best.
- **The data:** a `Graph` of `Node`s (`ID`, `Label`, a dimmer `Detail`
  under it, a colour `Group`, and `Cut`, a count of nodes left out
  shown as "+12", and a `Shape`: `Rounded`, the default, `Square`,
  `Stadium`, `Circle`, `Diamond`; a label of several lines is split by
  "\n") and `Edge`s (`From`, `To` by ID, a `Label`, `Dashed` for
  another sort of edge, `Thick`, and `Bare` for one with no arrow), a
  `Direction` (`LeftToRight`, the default, `TopToBottom`,
  `RightToLeft`, `BottomToTop`), and a `Centre`, the node it is about,
  marked. An app with a large graph cuts it itself, and says so with
  `Cut`.
- **Clusters:** `Graph.Clusters`, each an `ID`, a `Label`, its `Nodes`
  and a `Parent` cluster, are boxes around nodes that belong together.
  Their nodes are kept beside each other in each layer and the boxes
  apart; a node in two belongs to the first.
- **Mermaid** (`graph/mermaid`): `mermaid.Parse(source)` reads a
  flowchart into a `Graph`: `graph` or `flowchart` with `TD`, `TB`,
  `LR`, `RL` or `BT`; nodes with their shapes (`[box]`, `(rounded)`,
  `([stadium])`, `((circle))`, `{decision}`, quoted text, `<br>`);
  links (`-->`, `---`, `-.->`, `==>`, `-- text -->`, `-->|text|`),
  chains and `&`; `subgraph` … `end` as clusters. Styling and clicks
  are read and left out. Another kind of diagram is
  `mermaid.ErrNotFlowchart`; a mistake names its line.
- **The layout:** `graph.Lay(graph, measure, spacing)` is pure: layers
  by the edges (a cycle is laid out as if broken, and drawn the right
  way), few crossings, each node near its neighbours, long edges bent
  around the nodes. An edge's label goes in the first gap between
  layers the edge crosses (`Route.Label`), the gap made deep enough to
  hold it clear of the nodes. The view does it; an app needs it only to place
  something of its own.
- **The view:** `graph.New(kit)`, then `SetGraph(graph)`. A new graph
  fits the view, or, too large to read whole, shows its centre at a
  zoom that reads; a graph with the same centre as the one before
  keeps it where it was on the screen, so showing a step more or less
  around it doesn't jump. `Register(window)` gives it the hand over
  nodes and Escape.
- **The mouse and keys:** a drag pans, the wheel scrolls, Shift+wheel
  or a wheel turned sideways scrolls sideways, Ctrl+wheel zooms about
  the mouse. Hovering a node lights it, its edges and its
  neighbours, and dims the rest; an edge's label shows as a tooltip.
  The arrows move the pick along the edges (→ to what it points to,
  ← back; ↓ ↑ when top to bottom) and through a layer, Enter clicks it.
- **Hooks:** `OnClick(node)`, `OnDoubleClick(node)` after the click,
  `OnHover(node)` ("" as it leaves). `Pick(node)`, `Picked()`,
  `Hovered()`, `NodeAt(point)`, `EdgeAt(point)`.
- **Actions:** `Actions()` are Fit the graph in, Zoom in and Zoom out;
  their keys are the app's. `Fit()`, `ZoomAt(point, factor)`, `Pan`.
- **Colours:** a node's group picks the chart's palette for the theme,
  or `Colours` when the app sets it.
- **For tests:** `Mouse(point, pressed, held, released)`, `Key(key)`.

**A graph of a source:** in a recipe, the kind
`github.com/wolfgarnet/pixframe/graph`, its options `{"source":
"steps", "from": "from", "to": "to", "label": "why", "group": "team",
"direction": "top-to-bottom", "centre": "build"}` (`direction` also
`right-to-left` or `bottom-to-top`): each record an
edge, its nodes the values of `from` and `to` ("from" and "to" when
left out), in the order they first come; a record with one end only
names a node alone. `group` colours the node a record leads to (or
names alone), by the first record that does.
`graph.SourcedOf(part)`, and `graph.GraphOf(records, options)` for the
same graph without a source.

**A sequence diagram** (`sequence`): who talks to whom, in order:
participants side by side, their lifelines down, messages between
them, with notes, activations and blocks.
- **The diagram:** `sequence.Diagram`: `Participants` (`ID`, `Label`,
  `Actor` for a figure), `Steps` in order, `Numbered`. A step's `Kind`
  is a `Message` (`From`, `To`, `Label`, `Line` solid or dotted, `Head`
  none, arrow, cross or open, `Both`, `Activates` and `Deactivates`), a
  `Note` (`Side` left of, right of or over, `From` and `To` for two), an
  `Activate` or a `Deactivate` (`From`), or a block's `BlockStart`,
  `BlockSection` and `BlockEnd` (`Block`: loop, alt, opt, par,
  critical, break, rect).
- **Mermaid** (`sequence/mermaid`): `mermaid.Parse(source)` reads
  `sequenceDiagram`: `participant` and `actor` with `as`, every arrow
  (`->`, `-->`, `->>`, `-->>`, `-x`, `--x`, `-)`, `--)`, `<<->>`), `+`
  and `-`, `activate` and `deactivate`, `Note left of / right of /
  over`, the blocks with `else`, `and` and `option`, `autonumber`. A
  `box` keeps its participants; titles, colours and links are read and
  left out. Another kind is `mermaid.ErrNotSequence`; a mistake names
  its line.
- **The layout:** `sequence.Lay(diagram, measure, spacing)` is pure:
  the gaps between participants as wide as the labels between them
  need, a row a step, bars where activated, frames around their steps,
  the boxes again at the bottom past ten steps.
- **The view:** `sequence.New(kit)`, then `SetDiagram(diagram)`. It
  fits the width and shows the top; the whole when it fits at a size
  that reads. A drag pans, the wheel scrolls, Shift+wheel or a wheel
  turned sideways scrolls sideways, Ctrl+wheel zooms; with the mouse
  over it, the arrows pan unless `IgnoreKeys`. `Embedded` leaves the
  wheel down to a page that scrolls; sideways still pans. Embedded, a
  new width fits it again, a new height alone keeps the zoom;
  `Fitted()` is the zoom the last fit chose. Hovering a participant (its
  box or lifeline) lights it and its messages; a message, it and its
  ends. `OnClick(participant)`; `Actions()` fit and zoom, their keys
  the app's; `Problem()`.
- **In a recipe** (`sequence/page`): the kind
  `github.com/wolfgarnet/pixframe/sequence/page`, its options `{"text":
  "sequenceDiagram …"}` or `{"file": "~/flow.mmd"}`, the file read
  again when it changes and by F5; `page.Of(part)`.

**Pan and zoom of your own** (`camera`): for a view that draws a layout
of its own, as the graph and the sequence diagram do. `camera.New(least,
most)`, its `Rect` set with the widget's; `ToScreen`, `ToDrawing`,
`ZoomAt`, `Pan`, `Look(focus, zoom)`, `Keep(height, margin)` (a
drawing back into a rectangle grown or shrunk, its zoom kept); `Wheel(...)` (Ctrl zooms, Shift
or sideways pans sideways, down pans down unless embedded) and `Drag(...)`
take the mouse, the latter saying when a press was a click.
`camera.NewFaces(face).At(zoom)` is the face, sharp at each zoom.

**Tabs** (`widgets.Tabs`): a row of tab buttons over one page at a
time. `kit.Tabs(onShow)`, then `Add(widgets.Tab{Label, Value, Group,
Page})`; the first added is shown. Only the page shown is in the tree,
so a hidden one takes no room and no Tab. Give tabs a `Group` when
there are many: a row of groups goes above, the tab row shows only the
shown group's, and a group's button goes back to the tab last shown in
it. A tab in no group shows whatever group is shown. `Pick` shows a tab
as a click does and tells `onShow`; `Show` doesn't tell, for a tab
shown some other way; `Step` moves through every tab, across groups,
for the app's Ctrl+Tab. `Group` and `Shown` say what is in view.

**Cards and chips** (`widgets`): ways to set something off in a pane.
`kit.Card()` is one thing shown whole, a column on the raised surface
with an edge; start it with `kit.CardTitle(title, action)`, where the
action is a `kit.FlatButton(label, tip, onClick)` (no surface until
the mouse is on it) or nil. `kit.Chip(label, colour)` is one short fact
as a pill, led by a swatch when colour isn't nil, dim when it is.
`kit.Chips(relayout, chips...)` lays them along, wrapping onto more
lines, with `widgets.NewFlowLayout(spacing, relayout)`, which any
container can use. A flow is as tall as its lines at the width it was
last given, which it learns only when laid out: `relayout` is called
when that width changes, so give it the window root's
`RequestRelayout` where a wrap would need more room, or nil.

**Side panes** (`widgets.SidePane`, `Section`, `PropertyRow`): the frame
of a tool's left column, so every pane reads as part of one window.
`kit.SidePane(title)` has a header with the title, `SetCount` beside it
(dim) and `AddAction(label, tip, run)` flat buttons at its right; then
the body, given the height the frame leaves, and `SetFooter` at its foot
(nil takes it away). `SetBody` takes any widget, as tabs or a list that
scroll themselves; `ScrollingBody()` makes the body a column that
scrolls and gives it back to fill. In it, `kit.Section(title)` is a
heading that folds its `Body()`, in capitals with a marker, `SetCount`
at its right and `OnFold` to keep folds; folded, it takes only its
heading's height. `kit.PropertyRow(name, control)` is a setting: its
name dim in a column `PropertyNameWidth` wide, so the controls of rows
line up, and the control beside it; `kit.PropertyValue(text)` is a
value that only says. `kit.Column()` stacks widgets with the pane's
gap, and `kit.Scroll(column)` scrolls one anywhere: by the wheel, or by
the bar at its right, shown only when the column is longer than its
room. Ctrl+wheel (or Cmd) and Shift+wheel don't scroll it: they are left
to what is under the mouse, so a map or image in the column can zoom
and pan sideways by them while the wheel alone scrolls. A scroll asks for little height, so put it where a grid or a
pane stretches it.

**Something that comes in** (`widgets.Entering`): a message or a card
that is new, faded and a little under its place at first and there a
moment later, so the eye finds it.
`kit.Entering(child, began, length)` takes the child's place in its
container, with its layout data. Its room is its own from the start:
nothing around it moves, and it can be pressed at once. Give it when it
began, so an app that makes its widgets again meanwhile gives the same
time and it goes on; keep that time with what is shown, and wrap only
what is new. A length under a fifth of a second shows without making
anyone wait, and 0 shows it as it is: let the user choose that. While
it comes in it is drawn to an image as large as the window, and after
that straight to the window. As with a `Scroll`, Tab doesn't reach what
is in it.

**Scrollbars drawn by hand** (`widgets.Bar`): for a widget that draws
and scrolls itself. `kit.Bar(vertical)` keeps only whether its thumb is
held; give it a `widgets.Span{Track, Total, Shown, At}` each time,
in lines or pixels as the widget counts. `Thumb(span)` is the thumb,
`Press(point, span)` and `Drag(point, span)` say where to scroll to,
`Release()` lets go, and `Draw(screen, span)` draws it in the theme's
`ScrollTrack` and `ScrollThumb`; nothing shows while all fits
(`span.Needed()`). Give it `widgets.BarSize` times the scale of room.
Tables and sheets use it.

**Strips over a canvas** (`widgets.Strip`, `widgets.Over`): a small
row of controls lying over a drawn view, as a chart or a graph, pinned
to a corner: for how the view is shown, which changes the view and not
what is in it. `kit.Over(canvas, kit.Strip(widgets.BottomLeft,
controls...))` lets the canvas fill the area and keeps the strip in
its corner, a margin in, through every resize; put the `Over` where
the canvas went. Strips are drawn on top, but a canvas reading the
mouse itself still sees it there: have it leave points where
`widgets.OnStrip(over, point)` is true alone. `OverLayout` and `Pin`
do the same for a container of an app's own.

**Floating panels** (`panel`): a small window over the app that
doesn't block it, for a status or a preview the user wants in view
while working. `panel.New(kit, window, Options{Title, Width})`: a title
bar the user drags it by, and a body, `Content()`, to fill; the width
is fixed (before scaling) and `Fit` sizes the height to the body after
a change. `Show` and `Hide` are the app's: whether the panel has
anything to show, as with a tab or a view it belongs to; it comes back
where it was. `Place(point)` is the app's default place, once it knows
where its content is (`Placed` says whether it has one); from then on
the panel stays where the user drags it, kept inside the window as the
window shrinks. A panel waits, as the rest of the window does, while an
overlay is open.

The user can put a panel away. `panel.NewDock(kit, window, area)` is a
strip of chips at the bottom-left of an area the app gives as a func,
as its content's or a tab page's rectangle; it shows only while it
holds a chip. `SetDock(dock)` gives a panel a "–" in its title bar that
puts it in the dock; its chip reads "▲ Title", or what
`SetChipLabel(func() string)` gives, as "Check · 2 problems", so a
panel put away still says how things stand. A click on the chip brings
it back where it was. `Show` and `Hide` stay the app's: a panel hidden
has no chip either, and shown again comes back as the user left it,
put away or not. `SetPutAway` and `PutAway` do the same in code. A
panel with no dock is never put away.

To keep panels as the user left them between runs, set `OnChange`: it
gets a `panel.State` (put away or not, and where the user dragged it)
when they put it away, bring it back or end a drag. Keep it in the
app's settings, and give it to `Restore` before the panel is first
shown at the next start. Places are in window units before scaling, so
a change of scale keeps them; one kept from a larger window is moved
inside this one. Only a place the user dragged to is kept: the app's
`Place` stays its default, and a place restored or dragged to goes
before it, so an app can call `Place` whenever it knows where its
content is.

A panel made with `Options.Resizable` is sized by dragging its sides,
its bottom and its bottom corners (the top is the title bar, which moves
it); the edge lights under the mouse, with the resize arrows. It goes
no smaller than its title and a line, and no larger than the window.
Its body scrolls, with the wheel or a scrollbar, when smaller than
what is in it. Once the user has sized it, `Fit` keeps their size, and
`State` keeps it too (`Sized`, `Width`, `Height`), for `Restore`.

**Undocked windows** (`undock`): the user takes a view out of the app
into a window of its own on the desktop, to compare it with the next
query's, or to move it to another monitor. Ebiten has one window to a
process, so an undocked window is the app's own binary started again as
a *viewer*: the app sends it a kind and a payload, and the viewer builds
the view from them with the app's code.

- **Kinds.** `kinds := undock.NewKinds()`, then
  `undock.Register(kinds, "query", func(viewer *undock.Viewer, payload Query) error)`
  for each kind. Make them in one function: the app and its viewers need
  the same. A payload crosses by `encoding/gob`: its exported fields go,
  its functions and channels stay behind (a `table.Row`'s `Detail`).
  NaN and time zones cross.
- **Serve, first in `main`.** `if undock.Serve(kinds, options) { return }`
  before anything else: before the app opens its database, takes a
  lock, reads or writes its settings or its recent files, or parses its
  flags. A viewer runs the whole binary, and would do all that again.
  `ServeOptions.Text` makes the app's face, at a scale, for the viewer's
  text.
- **The host, in the app.** `undock.NewHost(kinds, window, HostOptions{Class})`,
  with the X11 class the app runs with, so the taskbar groups its
  viewers with it. `host.Open("query", payload, undock.Options{Title})`
  checks the payload's type and writes it before it starts anything;
  its error is the app's to show. A viewer that fails to build tells the
  app, which shows "Not undocked: …" as a notice. `Windows()` is how many
  are open. The viewers have the app's theme (`HostOptions.Theme`, or
  the window's), scale and icon (`pixframe.Icon`, what `SetIcon` was
  given).
- **The viewer.** A builder gets a `*undock.Viewer`: `Kit` and `Window`
  to make and register the view with, `SetContent` to put it in,
  `SetMenus` for its menus (a Window menu with Close is always last),
  and `Status`. `Theme` is the app's whole theme as a `look.Source`, for
  an app with colours of its own to `look.Make` its theme from; `Kit`
  has the window's colours of it.
- **Viewers ask, they don't open.** What only the app holds, such as
  rows from a database with one connection, a viewer asks for:
  `undock.Ask(viewer, "rows", request, func(rows []Row, err error))`.
  The app answers with `undock.Handle(host, "rows", func(request
  Request) ([]Row, error))`, on the UI's goroutine, in turn with its own
  work on the connection; slow work answers from the background with
  `HandleLater`. The answer comes at a later tick; the window goes on
  meanwhile, so show that it waits. An error crosses as its text. Once
  the app has quit, asks fail with `undock.ErrAppClosed` and the viewer
  keeps what it shows. Files that several processes can read (assets,
  images) a viewer reads itself.
- **A payload is not a snapshot.** A viewer that asks for its rows gets
  them as they are now. To show exactly what the user saw, send the rows
  in the payload, or use a snapshot.
- **Snapshots** need no kind of the app's. `host.OpenTable(table,
  undock.TableOptions{Options})` sends a table's columns, every row it
  holds and its `State` (sorts, filters, groups, widths, marks), so the
  window opens as the user had it; there the user sorts, filters,
  marks, copies, exports (Ctrl+E) and charts (Ctrl+G) as in the app.
  `TableOptions.Chart` opens it as that chart of the rows, the table
  under it. A row's `Detail` is a function, so the window asks the app
  for it when the row opens, and the host keeps the rows until the
  window closes. `host.OpenChart(view, undock.ChartOptions{Options,
  Format})` sends a chart, its series' colours and the series hidden. A
  chart's `Format` is a function too: name one of `ServeOptions.Formats`
  instead.
- **Links** in snapshots (a cell's, an open row's field's, a chart
  point's) are the app's: `undock.HandleLinks(host, func(link
  detail.Link) (detail.Detail, error))` answers with the detail it would
  show, and the window shows it. Without it, links are plain text.
- **Lifetime.** Viewers close when the app quits, or crashes.
  `HostOptions.Outlive` keeps them open instead, with what they show;
  their asks fail. `host.CloseAll()` closes them, outliving or not.
- **Look.** A viewer follows the app's theme: the host looks a few
  times a second, and sends a theme that changed. The kit's colours
  follow, as a live theme's do; a builder with colours of its own sets
  `Viewer.OnTheme`, and makes them again from `Viewer.Theme`. Viewers
  open a step down and right from the app's window, each further than
  the last; some desktops place windows themselves.
- **Heavy content** goes the cheapest way that works. By reference: the
  payload names an asset, and the viewer reads and plays it with the
  app's code. Run in the viewer: the payload is a preview's setup, and
  the viewer runs it. By value: the payload or an answer carries the
  data, in chunks, for megabytes, not gigabytes. By stream: frames only
  the app can make, as a game's view.
- **Streams.** `stream, err := host.OpenStream(undock.StreamOptions{Options,
  FrameWidth, FrameHeight})` opens a window that shows the frames fit to
  it. `stream.Send(image)` reads an image's pixels back from the GPU, in
  Update or Draw; `SendPixels` takes RGBA with alpha premultiplied. The
  pixels go through memory both processes map, three frames of it: the
  latest wins, the app never waits, and a slow window skips frames. The
  cost is the read back and the upload, about 8 MB each way for a
  1920×1080 frame: keep frames small, or send by reference.
  `stream.OnClick` gets a click on the frame, at its pixel, a trip
  between the processes away. `Open` says whether the window is still
  there; a frame sent after it closed fails with `ErrStreamClosed`.
  `Close` closes it.
- **Frames in a window of the app's own.** `host.OpenStreaming(kind,
  payload, undock.StreamOptions{…})` opens one of the app's kinds with
  frames, and gives the `Stream`. Its builder gets them with
  `viewer.Frames()`, an `undock.FrameView`: a widget it lays out with
  its own controls, such as play and pause buttons or a timeline, which
  ask the app (`Handle`) to change what it draws. `stream.Tag`, a number
  of the app's, goes with each frame sent; `FrameView.Tag()` is the shown
  frame's, and `OnFrame` hears of each, so a timeline follows without
  asking. `FrameView.OnClick` sends clicks to `Stream.OnClick`; set your
  own, or nil. In a window opened without frames, `Frames` fails with
  `ErrNoFrames`. `OpenStream` is the framework's window of frames
  alone.
- **Platforms.** On Linux and macOS the channel is two pipes on file
  descriptors 3 and 4, and a stream's memory is on 5; on Windows they are
  handles the viewer inherits, named in `PIXFRAME_UNDOCK_HANDLES`, and the
  memory is a file mapping. Either way the viewer's stdout stays its own.

**Container images** (`imagefs`): an image's files, read without an
engine, for an app that shows or checks what is inside one. No window:
`imagefs/browser` shows it.

- **Sources:** an archive as `docker save` or `podman save` writes it
  (the older layout and the OCI one), or an OCI image layout in a
  folder or a tar; any tar may be gzipped. Layers may be tar, gzip or
  zstd. `imagefs.List(path, options)` gives the images a source holds
  (`Ref`: `Name`, `Tags`, `Platform`, `ID`, `Size`, `Layers`).
- **Loading:** `image, err := imagefs.Load(ctx, path, imagefs.Options{
  Image, Platform, TempDir, Progress})` reads the config and each
  layer's entries once, keeping where their contents are, not the
  contents. `Image` picks by tag or ID (or its start), `Platform` by
  "linux/arm64"; left out, the first image, for the machine's platform
  when there is one. `Progress(read, total)` is told the bytes read;
  it runs on Load's goroutine, so run Load as cancellable work (a
  block, a context, a channel and a poll, as under "Work that can be
  cancelled") and hand progress to the UI. Cancel the context to stop it. A gzipped
  source is unpacked to `TempDir` first. `Close()` the image when done.
- **Checked:** each layer against its digest and its diff ID; an error
  names the source and the layer ("layer 2 (3f2a…): its content
  doesn't match its digest").
- **Files as trees:** `image.Files()` is all layers together,
  `image.Layers[i].Files()` a layer's own view (what it added and
  modified, what it deleted, and the folders they are in), and
  `image.UpTo(i)` the image once layer i is put on. A `Node` has its
  `Entry` (`Path`, `Kind`, `Size`, `Mode`, owner, `Modified`, `Target`,
  `Layer`, `Change`: added, modified, deleted or unchanged, `Opaque`),
  `Children()` by name, `Lookup(path)`, `Walk`, and `Size()` and
  `Files()` summed over a folder. A `Layer` has its `Command` and
  `Created` from the history, `Size`, `FilesSize`, `Compression`, and
  `Added`, `Modified` and `Deleted` counts; folders that are only the
  parents of its files don't count.
- **Whiteouts:** `.wh.<name>` deletes a name below and `.wh..wh..opq`
  empties a folder of what is below; both are applied, and shown as
  deletions in the layer's own view, which keep what they took away.
- **As `fs.FS`:** `image.FS()`, and `image.FSOf(node)` for any view.
  Symlinks are followed within the image (an absolute one from its
  root); `ReadLink` and `Lstat` give the links. `image.Open(path)` and
  `OpenEntry(entry)` read a file: in place from an uncompressed layer,
  unpacked from the layer's start up to it from a compressed one, which
  takes longer. A hard link reads its file. `OpenEntryContext` stops with a context.
- **The config:** `image.Config`: entrypoint, command, environment,
  working folder, user, ports, volumes, labels, and the `History` of
  steps, each with the layer it made, or -1.
- **The local engine:** `imagefs.Engine{List, Save}` reaches Docker or
  Podman through its command line, so Podman, a remote context or a
  wrapper work by changing the commands; by default `DefaultList`
  (`docker image ls --format '{{json .}}'`) and `DefaultSave`
  (`docker save {image}`). A command is split into words as a shell
  does, quotes kept together, and run without a shell; `{image}` is
  the image's reference, added at the end when left out.
  `engine.Images(ctx)` lists the `Local` images (`Repository`, `Tag`,
  `ID`, `Created`, `Size` as the engine says it and `Bytes` read from
  it; `Reference()` names one, its ID when it has no name) from JSON a
  line or an array. `engine.Saving(ctx, reference)` gives what the
  engine writes as it comes; a command that failed is an error at the
  end of the read, with the last line it wrote to its error output, so
  what was read isn't taken for the image. `Close` it: one closed
  before the end is stopped.
- **Running containers:** `Engine.ContainerCommands{List, Exec, Copy,
  Inspect}` (JSON `"containers"`), Docker's by default (`docker ps`,
  `docker exec {container}`, `docker cp -L {container}:{path} -`,
  `docker inspect {container}`); `{container}` is added at the end
  when left out. `engine.Containers(ctx)` lists them (`ID`, `Name`,
  `Image`, `Status`, and a compose app's `Project` and `Service` from
  its labels; `Label()` reads "project/service"), Docker's JSON a line
  or Podman's array. `engine.Live(container)` opens one by name or ID,
  running nothing yet; safe from any goroutine. `List(ctx, folder)`
  lists one folder, by one `exec`: GNU `find` with `-printf`, else
  `ls -lnA --full-time` (GNU, and busybox since 1.3x), else an older
  busybox's `ls -lnAe`, the first listing telling which, a link to a
  folder listing where it points. With none, `ErrNoLister`.
  `Read(ctx, path)` copies one file through `Copy`, which needs nothing
  in the container, links followed: its `*Entry` and a reader, `Close`
  it to stop. `Mounts(ctx)` are its mounts (`Destination`, `Source`,
  `Kind`, `ReadOnly`), from `Inspect`. `FS(ctx)` is the container as
  an `fs.FS`, `fs.ReadDirFS` and `fs.StatFS`: folders listed and files
  copied as they are asked for. Its entries have no layers.
- **Images for tests:** `imagefs/imagetest` writes images from a
  description (`Image`, `Layer`, `File`: content, folders, links,
  whiteouts, opaque folders, compression) as `WriteDocker`,
  `WriteLayout` and `WriteLayoutTar`; images of one name and several
  platforms go under one index. `Script(folder, name, body)` writes a
  shell script and gives the command that runs it: an engine in tests.
  `WriteContainerFiles(root)` and `FakeContainers(folder, root, kind)`
  stand for docker over a folder, a container's files, run as the user
  shop in /work: its commands as
  `ContainerScripts`, as GNU, busybox, an older busybox or a distroless
  container would answer them (`ContainerKinds`).

**Browsing an image** (`imagefs/browser`): a view of an image's files,
for an app made of it or one that has it as a page.

- **Making it:** `browser.New(kit, browser.Options{…})`, place its
  `Container`, set `Files` to the app's files dialog, and `Register` it
  on the window. Its `Options` are plain data with JSON names, each
  with a default: `Source` (an image to open at the start), `Image` and
  `Platform` (which of several), `UpToLayer`, `OnlyChanged`, `Columns`
  (of `AllColumns`: name, size, mode, owner, layer, modified, target;
  the name always first), `TempDir`, `MaxPreview` (the most bytes a
  file shows; 1 MiB), `Engine` (`Enabled`, off by default, and the
  commands, as `{"enabled": true, "save": "podman save {image}"}`) and
  `KeepSaved` (a folder for images from the engine). Set `Commands` to
  the app's command line, which Open from Docker… asks in. `Options()`
  gives them back as
  the user has them now, to keep.
- **What it shows:** the layers on the left, as a tree of one level
  (All layers, then each from the bottom, with its size, what it added,
  modified and deleted, and the command that made it), a column whose
  edge drags. On the right the files of the layer picked: all of them
  for All layers; a layer's own, signed `+` `~` `−` and coloured
  (Link, Notice, Problem), deletions struck through, folders only there
  for what changed dim. `UpToLayer` shows the image up to the layer,
  what it changed marked; with `OnlyChanged`, only that. Folders are
  made as they open, and what is open stays as another layer is
  picked. An empty folder, with nothing to open, is dim and reads
  "empty" for its size. The line at the foot is the file under the
  cursor: its path, size, mode, owner and layer.
- **Opening:** `Open(path)` reads off the window's goroutine behind a
  block with progress; Escape cancels, and a failure is a notice, the
  image shown staying. `Loading()`, `Image()`, `Source()`, `Close()`.
  `OnImage(image)` is told of each image shown (nil when closed);
  `Summary()` says what it is ("name · platform · size · n layers"),
  for the app's status bar.
- **From the engine:** with `Engine.Enabled`, Open from Docker…
  (`AskForLocal`) lists the local images behind the block and asks for
  one in `Commands`, matched as typed, its size and ID beside it.
  `OpenLocal(local)` has the engine write it out, the bytes counted
  against the size listed, then reads it, the block saying which; Escape
  stops either. It goes to a temporary file in `TempDir`, removed once
  the image is closed, or with `KeepSaved` to that folder, named by
  `SavedName` (its reference and ID), where opening it again finds it
  without the engine; a new build of a tag takes the place of the one
  kept before. In a recipe, a leading `~` is the home folder. `ListLocal(listed)` lists for an app that asks
  its own way. A failure is a notice with what the engine said.
- **One folder shown:** `Options.Root` (`"/home/dev"`) shows only
  that folder of an image or container: its files are the tree's top,
  the links on the way to it followed. Paths stay whole, in the foot,
  when copied and saved. Nothing above it is gone to: a link, a mount
  or a reveal outside says so. The side lists only the mounts in it. An
  image or container without it isn't opened; a layer's own files
  without it show nothing.
- **Where it starts:** `Options.Start` is the folder the files start
  in, opened with the cursor on it, when an image or container opens
  with no state of the last run to put back: `"home"` (the default),
  the home of the user it runs as (its config's `User`, by its
  `/etc/passwd`), else, for root or none, its only regular user's (IDs
  1000 up), else root's; `"workdir"`, the folder it runs in; `"/"`, the
  root; any other path, that path. One that isn't there leaves the
  root, as does one outside `Root`. `imagefs.HomeFolder(passwd, user)`
  is the lookup; `Live.Inspect` gives a container's user, folder and
  mounts.
- **Links:** Enter or a double click on a link to a folder goes where
  it points, as the container resolves it (a relative target from the
  link's folder, the links on the way followed, as many as Linux
  follows), and opens it there; Back (Alt+←, `Back()`) returns to the
  link. A link to a file shows the file. The Target column ends a
  folder's target with `/`, in a container once the folder is read. A
  link that goes nowhere, or in a layer's own files to what a lower
  layer has, says so. In a container the folders on the way are read
  first.
- **A file's contents:** Enter or a double click on a file, or `View`,
  reads its first `MaxPreview` bytes off the window's goroutine and
  shows them over the window: text by numbered lines, tabs as spaces;
  anything with a zero byte or not UTF-8 as hex, 16 bytes a line; `h`
  turns one into the other. A file cut short says so. A link shows what
  it leads to, within the image as shown; a deletion shows the file as
  it was in the layers below. `SaveAs(node)` (Ctrl+S in the viewer)
  asks with `Files` and writes the file whole, streamed, readable and
  writable by the user; `CopyPath` (Ctrl+C) copies "/etc/hosts".
  Register the browser before the files dialog, so the dialog opens
  over its viewer.
- **Actions:** `Actions()` for the app's menus and command line: Open
  image…, Open image folder… (a layout's folder), Image details (the
  config as a detail modal: what it runs, environment, labels,
  history), Open from Docker… when enabled, View the file, Save the file as…,
  Put a file here… with `PutInto`, Copy the file's path,
  the two views, and Close. `PickLayer(n)`, `-1` for
  all; `Layers()` and `FilesTree()` are the two trees.
- **Keys:** the side and the files take the keys one at a time: the
  files at first, the one pressed in last after, and the files again
  once Enter on a mount goes to its folder.
- **Context menus:** the browser is `Contextual`: a right click on a
  file's row, or the Menu key, opens the recipe's `context`. Its
  actions say where they apply: View the file and Save the file as… on
  a file or a link that leads to one; Put a file here… on a folder
  `PutInto` allows, or a file or link in one; Copy the file's path on
  any row; Back once a link was followed; the views with an image
  shown; details and Close with anything shown. A container's link
  into a folder not read yet counts as leading to a file, and a folder
  on the way not read as allowed: running the action says.
- **Running containers:** with `Engine.Containers.Enabled`, Open
  running container… (`AskForContainer`) lists them behind the block
  and asks in `Commands`, a compose service as "project/service".
  `OpenContainer(container)` reads its mounts and root, and closes what
  was shown. The side shows the container, then its mounts; Enter on
  one goes to its folder (`Reveal(path)`). A folder is read when it
  opens, off the window's goroutine, one at a time: "Reading…" under it
  meanwhile, or "Not read: …" in the problem colour; one read and empty
  says so. A mounted folder or file is signed ↔ in the link colour, its
  kind as its note ("bind from /home/…, read only"). Viewing, saving
  and copying a path work as for an image, through the engine's copy;
  a link to a file reads as the file. Read the folders again (F5,
  `ReadAgain`) reads what was read again, what is open and the cursor
  kept. `ShownContainer()`, `Listing()`; `Summary()` and Image details
  say what the container is. Containers have no layers.
- **One container:** `Engine.Containers.Open` names a container to
  open at the start (`"godev"`), so an app made for one needn't ask. A
  kept state of another container is ignored. When it isn't running, a
  notice says so, and Read the folders again (F5) tries again. Open
  running container… still picks another.
- **Containers only:** `ContainersOnly` hides what is for images: Open
  image…, Open image folder…, Open from Docker…, the layers' two views
  and the layer column; Image details is Container details, and the
  side has a container's columns from the start.
- **Putting a file in:** with `PutInto` listing folders of a running
  container, Put a file here… (`AskToPut`) asks with `Files` for one
  file of the machine, and puts it in the folder the cursor is in, or
  on; `Put(folder, path)` does it without asking for the file. Only in
  a folder of `PutInto`, or under one, where its links lead: a link in
  the work folder to `/etc` is refused, saying where it leads. The
  folder is read again first: a file by the name asks "Replace
  /work/notes.md in the container?" with the window's question; a
  folder by it is refused. A container that runs as root (no user, or
  root or 0) asks before putting: "It will belong to root: the
  container sets no user." The file goes in as a tar made in Go (its
  base name, mode 0644, its time) on the input of the container
  command `put`, `DefaultPut` = `docker cp -a - {container}:{folder}`:
  `-a` gives it the container's user. Docker replaces a link in the
  way; it isn't written through. Then the folder is read again and the
  cursor put on the file. `imagefs.Live.Put` is the engine's part: a
  file that changes size while it is put fails, the engine stopped.
- **State:** `State()` is how the user left it: `Source` (none for an
  image from the engine not kept), `UpToLayer`, `OnlyChanged`, `Layer`
  and the files' `tree.State`, or with a container open its name
  (`Container`); `SetState` opens the image or container (when
  registered) and puts the layer and the folders back once it is read,
  a container's folders as they are read.
  `HelpKeys()` are its keys, for the app's help page.
- **In a recipe:** the kind `github.com/wolfgarnet/pixframe/imagefs/browser`
  (`browser.Recipe()`, `browser.Kind`), its options `Options` as JSON:
  `{"source": "…", "image": "…", "platform": "linux/arm64",
  "upToLayer": true, "onlyChanged": true, "columns": ["name", "size"],
  "tempDir": "…", "maxPreview": 1048576, "start": "home", "root": "/home/dev", "engine": {"enabled": true,
  "list": "…", "save": "…", "containers": {"enabled": true, "open":
  "godev", "list": "…", "exec": "…", "copy": "…", "inspect": "…",
  "put": "…"}}, "keepSaved": "…", "putInto": ["/home/dev/work"],
  "containersOnly": true}`. It takes the app's
  files dialog and command line, gives its `Summary` to the status bar,
  its help keys, and keeps its `State`. `browser.Of(part)` is the
  `*Browser` of a part. `recipes/images` is an app made of it alone.

**What floats over the window** (`Window.AddCover`, `Covered`): a panel
takes the clicks on it before ebitenui's widgets under it, but parts
that read the mouse themselves would react under it too. A
`pixframe.Cover` says where something floats (`At`) and, when set, the
mouse cursor over it (`Cursor`), which is asked there instead of those
from `AddCursor`. A panel adds itself as a cover; the table, `chart` and `live` leave a covered point
alone unless a drag started on them, and the cursors from `AddCursor`
aren't asked there. A part of an app's own that reads the mouse asks
`window.Covered(point)` the same way. The cursors include
`CursorResizeVertical` and the corners' `CursorResizeCornerLeft` and
`CursorResizeCornerRight`, beside `CursorResize`. For something lying over one part
only, as a strip, there are `table.Table.Covered` and
`live.View.Covered`.

**A text file edited** (`textedit/textfile`): `textfile.New(kit, path,
textfile.Options{Placeholder, TabWidth})` reads the file (one not there
is empty, and made when saved) into an editor that fills its place
(`editor.Options.Fill`). `Container()` to place, `Register(window)`;
`Save` (whole, its mode kept), `SaveAndSay`, `Revert`, `Changed`,
`Text`, `Editor()`. Ctrl+S saves while writing. `Summary` and
`Unsaved` name the file while it is changed. In a recipe: the kind
`github.com/wolfgarnet/pixframe/textedit/textfile`, its options
`{"file": "~/notes.md", "placeholder": "…", "tabWidth": 4}`;
`textfile.Of(part)`.

**Source code to read** (`code`): `code.New(kit)` is a widget to place;
`SetText(name, source)` shows a file, coloured by its name, its lines
numbered; `SetDiff(file, options)` a change to one, see below. It changes
nothing.
- **None to show:** `SetNotice(name, why)` puts why in the text's place.
- **Lines** are picked by a press and a drag, shift going on from where it
  began, or by `Pick(first, last)`; `Picked`, `PickedText` and `OnPick`
  tell which, 0-based, the last included. `Reveal` scrolls to one.
- **Text by letter:** with `Selecting = code.ByText` a drag selects letters,
  and `Selection` tells which; `SelectText` selects some. A press alone still
  picks its line, and shift, or a drag along the numbers, whole lines.
  `Picked` and `OnPick` tell of the lines touched, `PickedText` and Ctrl+C
  give the text.
- **A right press** picks its line and calls `OnMenu(line, point)`, for the
  app's own menu.
- **Finding:** `Find(text)` marks and counts, `Next(1)` and `Next(-1)` go to
  the places. A capital in the text makes its case count.
- **Where a line is** on the screen, as to open a menu by it: `Where(side,
  line)`; false when it is folded or out of sight.
- **Keys** are the view's after a press in it, or when `Keys` says so: the
  arrows, Page Up and Down, Home and End, with shift to pick on, Ctrl+C and
  Ctrl+A. `Register(window)` makes it give way to what is typed in and to
  what floats over it.
- **Colours** are a set for light pages or for dark, told by the theme's
  background; `Colour` sets an app's own.
- **Names:** the one under the mouse is tinted. With `OnNavigate(name)` set,
  Ctrl+click tells of it: its text, line, bytes and side, and whether shift is
  held. `OnHover(name)` is asked first, once for each, whether it leads
  somewhere, and from which byte to which: that is underlined. `Mark(piece)`
  scrolls to where one leads and highlights it until the next press.
- **Back and forward:** `Place()` is where the reader is and `Restore(place)`
  goes back there; it says false for a place in another file, which the app
  shows first. `code.Trail[code.Place]` keeps them as a browser does: `Push`
  before a jump, then `Back` and `Forward`. `OnBack` and `OnForward` are the
  mouse's buttons.
- **A margin** left of the numbers, as for who changed what:
  `SetMargin(&code.Margin{Lines: …})`, once the text is set. Lines after each
  other with the same `Key` are a run, whose text shows once. `OnMarginHover`
  and `OnMarginClick` tell of a run.
- **Bold and italic:** `Style` gives a kind of code's `look.Style`. They are Go
  Mono's, so letters of another width stay plain.
- **Zoom:** build it with a `widgets.Zoom`'s kit. The line at the top stays
  there, and the one picked in sight.
- **Scrolling** glides, by parts of a row. A text just set is at its place at
  once.
- **State:** `State()` is where the reader is, the folds and notes they opened and the layout, plain
  data; `SetState` puts them back once the text is set.
- In a recipe: the kind `github.com/wolfgarnet/pixframe/code`; `code.Of(part)`.
  Its options are one of these, each with `"tabWidth": 4`, `"select": "text"`
  and `"styles": {"keyword": "bold", "comment": "italic"}` if wanted:
  - `{"file": "~/main.go"}`, a file;
  - `{"file": "~/main.go", "before": "~/main.old.go"}`, what changed in it;
  - `{"diff": "~/work.diff", "show": "cmd/main.go"}`, a file of a diff, the
    first without `show`.

  A change can begin side by side with `"split": true`; the reader's own
  choice is kept in the state.

**Files beside code** (`code/browser`): a tree of files, and the code of the
one picked beside it. `browser.New(kit, browser.Layout{})`, place its
`Container`, `Register(window)` it, then `Open(source)`.
- **A `Source`** lists the files (`List`, on a goroutine of its own, as it can
  take a while) and reads one (`Read`). What is left out, too large or kept
  from being read is its own to say: an error of `Read` is shown in the file's
  place, and `Unread` and `Problem` tell of one. `browser.Folder{FS:
  os.DirFS(path)}` is the files of a folder and `browser.Diff(files)` those a
  diff changes.
- **A `File`** has a path, a `Change` (`Added`, `Changed`, `Gone`), which signs
  and colours it, and a `Note` beside it. Its `Content` is a text, or a
  `Change` with its `DiffOptions`. `List.Top` names a row over them all.
- **A file opens** into its functions and types where its language has them
  (`units.Outlines`); picking one picks its lines. A folder that only holds
  another is one row with it. With `Files.Tree.PressOpens` a press anywhere on
  a folder opens it, not only one on its arrow.
- **Going about:** `Show(path)` shows a file and picks it in the tree, `Clear`
  none; `Shown` is which. `Back` and `Forward`, and the mouse's buttons, go
  through those shown. `OnPick` tells of what the user picks, `OnShow` of each
  file shown, `OnList` when they are listed. `View` is the code's, for all of
  its own.
- **As files change:** `Reload` lists again and reads the one on show, keeping
  the reader's place; `Refresh` reads that one only; `Renew(source)` is
  `Reload` from another source. `Files.Restyle` after a switch of theme.
- **Around the code,** `Layout.Above` and `Below` are the app's own. `Leave`
  when the app puts something else in the browser's place.
- **In an overlay** of the app's own, `RegisterOver(window)` it instead: one
  registered as usual leaves the keys and the mouse to any overlay open. The
  overlay asks `Escape` before it closes, and gives `CursorAt` as its `Cursor`.
- **State:** the tree's, the file shown and where in it; `SetState` waits until
  the files are listed.
- **The tree alone** is `browser.NewFiles(kit)`, for an app with a place of its
  own for the code: place and register its `Tree`, then `SetFiles`, `Show`,
  `Picked`, `First` and `OnPick`.
- In a recipe: the kind `github.com/wolfgarnet/pixframe/code/browser`;
  `browser.Of(part)`. Its options are `{"folder": "~/code", "hidden": true,
  "ignore": ["node_modules"]}` or `{"diff": "~/work.diff", "split": true}`,
  and `"width": 300` and `"tabWidth": 4`. With neither folder nor diff the
  user opens a folder, which is kept. `recipes/code` is an app of it alone.

**Changes to code** (`code`, `diff`): `view.SetDiff(file, code.DiffOptions{})`
shows a changed file whole, added and removed lines coloured, the words
changed in them stronger, both sides' numbers, and unchanged code folded.
- **The file** is a `diff.File`, plain data: `diff.Between(name, before,
  after)` works it out from two texts, for a new file with `before` empty;
  `diff.Parse(reader)` reads a unified diff. The diff is to hold files whole,
  as `git diff -U1000000` writes them: one seen to be short is
  `diff.ErrShort`. Far too different texts are one change.
- **A line has a side,** `diff.New` or `diff.Old`. `Lines`, `Text`, `Pick`,
  `Picked`, `OnPick`, `LineAt`, `Reveal` and `OnMenu` are about the new one.
  Beside them are `TextOn`, `PickOn`, `PickedOn`, `OnPickOld`, `LineOn` and
  `RevealOn`. Picking stays on the side it began on: a removed line's is the
  old, any other's the new.
- **Folds:** the function, type or block around each change is kept, and a few
  lines. `DiffOptions.Keep` gives the lines to keep instead, on either side,
  and `MinFold` the fewest worth folding. A press opens a fold; `OpenFolds`
  opens or folds all; a line revealed, picked or found opens its own.
  `OnFolds` tells that it happened, for an app that keeps them by file.
- **Coloured already:** `DiffOptions.Spans` takes the lines' colours from an
  app that has them; else they are worked out each time a file is shown.
- **Side by side:** `SetSplit(true)` shows the old text left and the new one
  right, where the file has both and each has room for 60 columns; else one
  column. `Split` is what was chosen, `SplitShown` what shows. A pane's lines
  are of its side, unchanged ones too: picking in the left one is
  `OnPickOld`'s. A name of an unchanged line is told by the new side in
  either. The margin doesn't show then.
- **Going through them:** `NextChange(1)` and `NextChange(-1)` say which they
  went to; `Changes`, `Change` and `GoToChange`; `SetChange` puts one in focus
  without scrolling. Each has a tick beside the scrollbar. `Actions()` has these and the
  folds, for a menu.
- **Colours,** and those of names and marks, are mixed from the theme;
  `Palette` gives an app's own, those
  left out staying the theme's. It also has a colour for the row the mouse is
  on (`Row`), which is left alone otherwise.

**Notes on code** (`code`): `view.SetNotes([]code.Note{…})`, once the text is
set, puts text under lines, or with `Line: -1` at the top of the file: to
explain code, to talk about it, or for a check's message.
- **A note** with a `Summary` is that one row until pressed, then its `Body`
  follows, wrapped; one without always shows its body. `Label` and `Tone`
  (`talk`, `done`, `warning`, `failure`) say what it is. With `Scope` it is
  about the lines from `First` to `Line`: a bar is beside them, and a box
  around them while it is open.
- **Leading a reader:** `NextNote(1)` and `NextNote(-1)` go through the notes
  in the order given, opening each; `ShowNote(key)` goes to one. `OnNote`
  tells of a press on one, as to edit it. `HighlightNote(key)` boxes its lines
  only. `OpenNotes` opens or closes all.
- **Kept:** what the reader opened is in the `State`, by `Key`, and stays when
  notes are set again.
- In a recipe: `"notes": [{"line": 11, "first": 9, "scope": true, "label":
  "why", "tone": "talk", "summary": "…", "body": "…"}]` in the code's options.
  The rest are `key`, `old`, `openSummary` and `open`.

**A few lines of code in a page** (`code`), beside what is said of them:
`code.NewSnippet(kit, excerpt)` is a widget as high as its lines, for a column
or a card. It is still: the wheel and the mouse stay the page's, and it isn't
registered. Give it `RowLayoutData{Stretch: true}` as its widget's `LayoutData`.
- **An `Excerpt`** is lines with the numbers and colours they have in the whole
  text, less what they are all indented by: `code.ExcerptOf(name, source, first,
  last)`, or `code.ExcerptOfChange(file, around)` for a `diff.File`, from its
  first change to its last. `Lines`, `Cut(most)`, `Text` and
  `Unnumbered`, for code that is in no file, are its own.
- **It is plain data,** worked out from all of the text: keep it while that is
  the same, and make the widget from it as often as the page is made.
- **A line too long** ends in "…": show the file in a `View` to read all of it.
- It has no recipe kind: it is a piece of an app's own page, as a card is.

**An app's own on code** (`code`), for what the view knows nothing of:
- **`Decoration`** has `Room`, in letters, kept left of all else, and funcs to
  draw `Beside` a row there and `Behind` a line. Each is told the line, its
  change, whether that begins there, and the rectangle. With `Fades` a line's
  code is drawn faded, as one ticked off; how, is the `Palette`'s `Faded`,
  `AddedFaded` and `RemovedFaded`. `Tick` gives a change's colour beside the
  scrollbar.
- **`TakePress(spot, point)` and `TakeKey(key, shift, control)`** are asked
  before the view acts on a press or one of its keys; true takes it.
- **`OnMenuAt(spot, point)`** tells of a right press anywhere, for a menu of
  the app's. A `Spot` is the line and side, change, note, name and what is
  selected there, and whether it is in the room beside; `SpotAt(point)` gives
  it any time.

**Code coloured, and its units** (`syntax`, `syntax/units`), without a
view: `syntax.Highlight(source, syntax.Guess(name, source))` is each line's
spans of kinds. `units.Enclosing(name, source, line, tabWidth)` is the
function, type, object, rule or block around a line, with its name;
`units.Outline(name, source)` a file's named units, for Go, Python,
TypeScript, JavaScript and CSS; `units.Outlines(name)` says whether it can have
any. All read the text alone, so no build is needed.
- **What to show around some lines**, as around a change:
  `units.NewFinder(way, source, units.Limits{}).Around(first, last)` is the
  unit they are in, wider while it keeps to the limits, and whether it is
  whole; of one too long, only the lines that name it.
- **The way units are found** is told by the name and content
  (`units.WayOf`); `units.EnclosingBy` and `NewFinder` take one, for an app
  whose user says how a kind of file is read.
- **Go by name:** `units.GoSymbol(source, line)` is `Name` or `Type.Method`,
  and `units.FindGoSymbol(source, name)` where it is, to find a place again
  after the file changed.
- **Python by name:** `units.PythonSymbol` and `units.FindPythonSymbol` are the
  same for Python: `Name`, or `Class.method`. Its units are functions and
  classes with their decorators and the comment right above, and at the top
  level a value or a block; an `if` in a function is part of that function.

**A Markdown document** (`markdown/document`): Markdown as blocks in a
column, scrolled as one. `document.New(kit)`, then `SetText(source)`.
- **Blocks:** `markdown.Blocks(source)` cuts it into text, code and
  diagrams, a fenced block in `mermaid` being a diagram. Text and code
  show as `markdown.Render` writes them, wrapped to the column.
- **Diagrams:** a flowchart is drawn by a graph view, a sequence diagram
  by a sequence view, as tall as it needs up to `DiagramShare` of the
  document's height (0.6); a larger one fits inside. A sequence
  diagram's height is the one its width allows. Zoomed in past its
  fit, a diagram's box grows with it, up to 90% of the document's
  height, and the text below moves down; fitted again, it shrinks back. The wheel scrolls the document; Ctrl+wheel zooms
  the diagram under the mouse, Shift+wheel or a wheel turned sideways
  pans it sideways, a drag pans it. A `pie` or an `xychart` is drawn by
  a chart view (see Mermaid charts), its share of the document's
  height up to 280 pixels at scale 1, the chart's tooltips and legend
  working; the wheel and the keys stay the document's. One that can't
  be read shows as its code, the reason above it; one of no kind known
  says which kinds are.
- **Links:** `OnLink(target)` is given a clicked link's target as
  written (`docs/guide.md`, `https://…`); without it, links show and do
  nothing. `markdown.Style.Targets` makes `Render`'s links clickable
  elsewhere.
- **Text arriving:** `SetText` with text that starts as the last did
  keeps the scroll, and diagrams unchanged keep their views, as an
  answer streaming in wants; a diagram whose fence isn't closed yet
  shows as code. `Restyle()` after a theme switch.
- **Colours:** `Style`, when set, gives the renderer's colours each time
  the text is shown; the theme's otherwise.
- **For tests:** `Shown()`, `Links()`, `Click(place)`, `Diagrams()`
  (the flowcharts), `Sequences()`, `Charts()`.

**A page of Markdown** (`markdown/page`): `page.New(kit, text, path)`
shows Markdown as a document, in the theme's colours: the text, or the
file at path, read again when it changes (looked at each second) and by
`Reload` (F5), and shown again when the theme switches. A file not
there says so, and shows once it is. `Document()` is the document, for
its links. In a recipe: the kind
`github.com/wolfgarnet/pixframe/markdown/page`, its options `{"text":
"# …"}` or `{"file": "~/notes.md"}`; `page.Of(part)`.

**Data from files and commands** (`source`): records of values by
field, for the parts that show them. `source.New(options, folder)`;
`Register(window)` reads, and reads again as the options say, on the
window's loop; `Read()` reads now and waits, for a test.
`Watch(func(Data))` is told every record each time, at once when read
already; `Follow(func([]Record))` only the new ones, to count them.
`Data()` (`Fields` in the order first met, `Records`, `Read`),
`Problem()`, `Summary()`, `Refresh()`, `Close()`. A `Record` is
`Values` by field and, for a tree, `Children`. The options:

- `file`: read, and read again when it changes (looked at each second,
  or `every`). `~` is the home folder; a relative path is one beside
  the recipe, given with the app.
- `command`: run without a shell (its words split as a shell would,
  `shell.Split`), its output read; again `every` ("5s") and by its
  action. `follow` reads one that goes on (`vmstat 1`, `tail -f`) a
  line at a time, keeping the latest `keep` records (10000).
- `format`: `json` (objects, arrays of them, one a line; a JSON
  object's fields keep their order, and `rows` names the field that
  holds the records, `children` those under a record), `csv`, `tsv`,
  `fields` (values parted by spaces under a header, as a command lines
  them up, the last taking the rest of the line) or `lines` (a record
  a line, in the field `line`). Left out, the file's extension or the
  text's start tells; a followed command's first line tells JSON from
  lines.
- `fields` names the values by place, where there is no header, or
  one to `skip` (lines unread first).

Numbers stay as they were written (`json.Number`, or text), so a cell
shows "2.50" as given. A command that fails says why, its last line of
errors, as a notice and in the summary; what was read stays. In a
recipe, the kind `github.com/wolfgarnet/pixframe/source`, with no
place; `source.Of(part)`, and `source.Find(app, id)` for a kind that
shows one.

**Smaller parts:** `keys` (shortcuts by physical key, characters as
typed), `clip` (the clipboard), `look` (themes, colours, effects),
`widgets` (house-style lists, buttons, rounded buttons, edged
surfaces, tooltips, resizable panes), `markdown` (Markdown as coloured text), `palette`
(fuzzy matching), `textedit` (multi-line text), `atomicfile` (files
written whole or not at all: `Write` from bytes, `WriteFrom` from a
reader), `shell` (`Split`: a command line in words, as a shell splits
it, to run without one), `notice`, `fonts`.

## Pitfalls

- **A typed character arrives a tick after its key press.** Open text
  inputs on key release, or ignore characters for the first ticks, as
  forms do, or the key's letter lands in the input.
- **Keys are physical positions.** Match characters such as `/`, `?`,
  `=` with `keys.Typed` or `ebiten.AppendInputChars`, so other layouts
  work. Match shortcuts (Ctrl+C) by key.
- **ebitenui fires events a tick later, and for changes made in code
  too.** `list.SetSelectedEntry` reports a selection exactly as a click
  does. Don't open things from a selection handler unless the input this
  tick says a person did it.
- **A hidden widget still takes space in a grid.** Add and remove rows
  instead. A widget removed keeps its last place, and so still takes
  the mouse and a table's Escape there: give it `SetLocation(image.Rectangle{})`
  as it goes. A table given no place also stops typing its filter (the
  filter stays), so it doesn't hold the window's keys from a page not
  shown.
- **A `List` asks for the height of every entry.** Wrap it in
  `widgets.FixedHeight`.
- **The UI's update doesn't run while an overlay is open,** so widgets
  under a modal don't see input, and ebitenui doesn't reset the cursor.
  The window handles the cursor; anything else that must run every tick
  is a poll.
- **A smooth fill waits for its own image.** ebiten holds back what is
  filled with antialiasing (`vector.FillPath`, `StrokePath`, a
  `FillRect` with antialiasing) until the very image it was drawn on is
  used again, and a sub-image taken each frame never is: nothing shows,
  and no test sees it. A widget that draws its own marks on a
  sub-image, to clip them, calls `widgets.Settle` on it when done.
- **Never block the UI goroutine** on I/O or a query. Use `RunBlocked`
  or a goroutine and a poll.
- **A chart takes the keys as a table does,** whenever nothing else
  does: the arrows, Enter and `t`. Showing a chart beside a table, set
  `View.IgnoreKeys`, or both act on the arrows.
- **A live graph takes keys too,** whenever nothing else does: `←`,
  `→`, Home, End, `+` and `-`. Showing one beside a table, set
  `View.IgnoreKeys`, or both act on the arrows.
- **One table per window.** A table has no focus: it takes the keys
  whenever no overlay or text box does. Two tables would both act, and
  an app's own single-key shortcuts clash with the table's. The table
  owns: the arrows, Page Up and Down, Home, End, Enter, Space, `/`,
  `s`, `g`, `+`, `-`, `=`, `i`, `m`, Ctrl+A, Ctrl+C, Shift with the
  arrows and pages, and Shift- and Ctrl-clicks on its rows. Put the
  app's own keys on Ctrl or the menus until tables get focus.

## Testing an app

- Build the app with its constructor, never `RunGame`.
- Drive it through the parts' own methods, as people do: `Key`,
  `Typed`, `Pointer`, `Submit`, `OpenMenu`; and `window.Update()` for
  a whole tick.
- Fonts load in tests (`fonts.Face`). No window opens, but ebiten
  starts with the test binary and needs a display: run the tests with
  `xvfb-run` where there is none.
- A character a face has no glyph for draws as a box. Go Mono, the
  built-in face, has no ✓ ✗ ▸ ▾, so use √ × ► ▼. `fonts.Missing(text)`
  says which characters of a text Go Mono lacks, and
  `fonts.MissingFrom(font, text)` the same for the app's own font, given
  as the data its face was made from; run an app's labels through them
  in a test, as pixframe's own fonts test does.
- Never touch the real clipboard: give the kit a `Clipboard` of the
  test's own, a type with `Write` and `Read` that keeps what was copied.
- Background work: wait for it by calling `window.Update()` until
  `Working()` is false.
- Undocked windows: `host.UseLoop(undock.NewLoop(kinds, options, clipboard))`
  opens them in the test's process, with no process started and no
  window shown; `loop.Next()` builds the one opened, as `Serve` would.
  Update both windows until the asks are answered.
- The look is checked by a person running the app.

## Framework or app?

Ask of a feature:

| Framework | App |
|---|---|
| Knows nothing of the app's domain | Names the domain: employees, runs, accounts |
| A second app would plausibly want it | Only this app's workflow needs it |
| How the window behaves: input, drawing, layout, modals, focus | What the data is, where it comes from, what it means |
| A kind of value (a decimal column, a date field) | A particular value (an amount in a currency, a period) |
| A way to ask (a form, a check hook) | What to ask and the rule checked |

When it is both, split it: **the framework gets the hook, the app the
knowledge.** That is how the parts are built:

- Tables sort decimals by a float, and the app writes their text: the
  app's decimal type and its rounding stay in the app.
- Details call `OnLink`; the app decides what a link means and fetches
  it.
- Forms check that a date is a date; `Field.Check` and `Form.Check`
  check what a date must be for this app.

Signs a feature belongs in the framework after all: the app is copying
framework code to change it; it reaches into a part's behaviour from
outside, such as reading input meant for a widget; or it builds the same
widget twice. Signs it doesn't: the change would make a part take an app
type, or the framework would need to call the app's data layer.

## Asking the framework for something

1. **Write it down in the app:** what is needed, why, the case that
   showed it, and what the app does meanwhile. One short note per need.
2. **Work around it in the app, behind one function or type,** so the
   workaround is swapped out in one place when the framework has it.
   Don't fork framework code into the app.
3. **Bring it to this repository** as a change to pixframe:
   small work as one commit, larger work as a phase in
   `docs/window-framework/spec.md`. It comes with tests, and the example
   uses it, so building the example shows it works alone.
4. **Bump the pin** in the app and remove the workaround.

A framework change must not break the apps on it: build and test them
against the change, with a `go.work` pointing at a local checkout,
before they bump their pins.

## Conventions

The framework follows the conventions in its `CLAUDE.md`: real
words for names, one-word receivers, the type repeated on every
parameter, errors wrapped with `%w`, comments that say why, testify and
table-driven tests. An app may keep its own, but code sent to the
framework follows these.
