# Recipes: apps made from parts, described in JSON

Status: **phase 5 done**: every phase. Phases wait for confirmation.

## Goal
An app is made from a recipe alone: a JSON file that names the app
(name, author, version, icon, …) and lists the parts it is made of, how
they are set up, and where they go in the window. No Go is written for
it. The parts are pixframe's own, or come from other Go modules, so a
repo can offer parts that any recipe uses.

For that, every part of the framework that an app places is described
in one way: a kind with a name, options as plain data with defaults,
the actions it offers, and the state it keeps. That way is a rule in
`CLAUDE.md`, so every part made from now on can go in a recipe.

The first app made from a recipe is an image browser:
`imagefs/browser` in a window of its own, with its menus, its status
and the user's choices kept between runs.

## Non-goals
- Logic in the recipe: no expressions, scripts or event handlers. What
  a recipe can't say, a part of Go says, and the recipe uses the part.
- A visual editor of recipes. See Later.
- Parts loaded at run time (plugins, shared libraries, WebAssembly). Go
  links parts in when it builds; a recipe that names a part from
  another module is built, not interpreted. See "Two ways to run".
- Changing the window's shell per recipe beyond its options: the menu
  bar, status bar, command line, files dialog, help and notices are
  always there, as every app on the framework has them.
- Other formats than JSON (YAML, TOML).

## Design notes

### The recipe file
```json
{
  "recipe": 1,
  "id": "dk.example.images",
  "name": "Images",
  "description": "What is inside a container image",
  "author": "A. Author <a@example.com>",
  "version": "1.0.0",
  "license": "MIT",
  "icon": "icon.png",
  "modules": {
    "github.com/someone/parts": "v1.4.0"
  },
  "window": { "title": "Images", "width": 1400, "height": 900, "theme": "dark" },
  "parts": [
    {
      "id": "images",
      "kind": "github.com/wolfgarnet/pixframe/imagefs/browser",
      "options": { "engine": { "enabled": true }, "maxPreview": 4194304 }
    }
  ],
  "layout": { "part": "images" },
  "menus": [
    { "name": "Image", "actions": ["images:*"] }
  ],
  "status": { "left": "images" }
}
```
- **`recipe`** is the format's version, so a later framework can read
  an older recipe or say it can't.
- **The app:** `id` (reverse domain: names the app's folders for
  settings and state, and its window class), `name`, `description`,
  `author`, `version` (semver), `license`, `icon` (a PNG, relative to
  the recipe; set with `SetIcon`, in the sizes `IconSizes` makes).
- **`modules`:** the Go modules parts come from beside pixframe, with
  their versions, as `go.mod` pins them. pixframe's own version is the
  framework that builds the recipe.
- **`window`:** its title (the name by default), size, theme, scale,
  and `escapeStays`. Each left out has its default.
- **`parts`:** each with an `id` the recipe calls it by, its `kind`,
  and its `options`, as the kind's JSON. Options left out take their
  defaults; an option the kind doesn't have is an error, not ignored,
  so a typo is found.
- **`layout`:** where the parts go (see Layout).
- **`menus`:** menus by name, each a list of actions: `"images:*"` is
  all a part's actions, `"images:Open image…"` one, `"-"` a line
  between. Parts' actions not placed still show in the command line.
  The app's own menus (the app's name: About, Quit; View: theme, scale;
  Help: keys) are always there.
- **`status`:** which part's summary shows at the left and right of
  the status bar.

### Kinds: how a part is described
A kind is named by the Go package that makes it, so a part from another
repo needs no registry: `github.com/wolfgarnet/pixframe/imagefs/browser`.
A package that makes more than one kind names each after a `#`:
`…/widgets#segmented`.

Each package with a kind has a function `Recipe() recipe.Kind` (or one
per kind, `RecipeSegmented()`), in a file `recipe.go`:
```go
type Kind struct {
    Name    string
    // Options is a new Options holding the defaults, for the recipe's
    // JSON to be read into.
    Options func() any
    // Make makes the part from its options, in the app it goes in.
    Make func(app recipe.App, options any) (recipe.Part, error)
}

type Part interface {
    // Widget is what is placed in the layout; nil for a part that only
    // offers actions or lies over the window (a dialog).
    Widget() widget.PreferredSizeLocateableWidget
    Register(window *pixframe.Window)
    Actions() []pixframe.Action
}
```
A part may also have:
- `Summary() string`, for the status bar, with `OnChange(func())` to
  say when it changed;
- `State() any` and `SetState(any)`, plain data with JSON names, kept
  between runs in the app's state folder (the tree's `State`, the
  browser's `Options()`);
- `Close()`, run when the app quits;
- `Children([]recipe.Part)`, for a layout that holds parts.

`recipe.App` is what a part gets of the app: the kit, the window, the
shell's parts (the files dialog, the command line, the status bar, the
help), the app's folders, and `Part(id)` for a part that works with
another by its id. The browser takes `Files` and `Commands` from it, so
a recipe never wires them.

### The rule for every part
The rule goes in `CLAUDE.md` with phase 1:
- A part an app places has a kind: `Recipe()` in its `recipe.go`,
  tested by making it from JSON.
- Its options are one struct of plain data with JSON names. The zero
  value of each is its default, so a recipe leaves out what it doesn't
  change. Funcs and interfaces are extras beside them, `json:"-"`,
  never the only way to set something.
- What it does is a list of named actions; what the user changes that
  should last is a `State` of plain data.
- It names no other part: it gets the shell's from `recipe.App`.
- `GUIDE.md`'s section on it lists its kind and its options' JSON.

### Layout
Layouts are kinds too, from `recipe/layout`, each holding parts by id:
- `{ "part": "images" }`: one part filling the window.
- `{ "split": "row", "parts": ["files", "preview"], "sizes": [1, 3],
  "resizable": true }`: side by side, or `"column"` one over another.
- `{ "tabs": ["sales", "sold"] }` and `{ "switch": [...] }`: one at a
  time, by tabs or by the segmented switch, the one shown kept as
  state.
- A layout's place takes a layout in place of a part's id, so they
  nest.

### Data
Parts like the table and the chart show the app's data; a recipe has
no Go to give it. Data comes from sources, which are kinds too: a file
(JSON, CSV), read again when it changes, and a command's output, run
again on an action or a timer. A part's options name the source:
`"rows": { "source": "sales" }`. Sources come in a phase of their own,
after the parts that need no data.

### Two ways to run
- **Run:** `pixframe run app.json` runs a recipe that uses only
  pixframe's own kinds, with no build: one binary holds them all. Good
  for trying a recipe while it is written.
- **Build:** `pixframe build app.json -o images` writes a Go module
  into a temporary folder (a `go.mod` with pixframe and the recipe's
  `modules`, and a `main.go` that imports each kind's package, embeds
  the recipe and its icon, and runs it), and builds it with the Go
  toolchain. The result is one binary that needs nothing beside it.
  `-keep` keeps the module, for an app that later grows Go of its own.
- **Check:** `pixframe check app.json` reads the recipe, every kind's
  options and every action named, and says each problem with where it
  is (`parts[0].options.engine.enabeld: not an option of …/browser`),
  without opening a window.
- **Describe:** `pixframe describe <kind>` lists a kind's options:
  their JSON names, types, defaults and the comments on their fields,
  read from the package's source. `pixframe schema` writes a JSON
  Schema of recipes with the kinds it knows, for an editor's checks
  and completion.

The tool is `cmd/pixframe`; its `run` and the built apps share the
runtime in `recipe`.

### Settings and state
The app's folders are named by its `id`: its settings (the theme, the
scale), its recent files, and the parts' `State`, written with
`atomicfile` when they change and when the app quits, and read when it
starts. A recipe's options are where a part starts; its state, once
kept, is where it goes on. `--fresh` starts from the recipe alone.

### Errors
A recipe that can't be read, a kind not known, a module not found, an
option that is wrong: the app doesn't start, and says why and where in
the recipe. A built app's recipe was checked when it was built.

### The undock word
undock's GUIDE section calls a viewer's request a "recipe" ("A recipe
is not a snapshot"). Phase 1 renames it there, so the word means one
thing.

## Phases
- [x] **Phase 1 — The format and the runtime.** `recipe`: the file
  read and checked, `Kind`, `Part`, `App`, the window and its shell
  made from it (menus, status, command line, files dialog, help, the
  icon, the app's folders and state). Layouts: one part, split, tabs,
  switch. The rule in `CLAUDE.md`. Tests make apps from recipes without
  a window.
- [x] **Phase 2 — The image browser as a kind, and the first app.**
  `imagefs/browser.Recipe()`, the tree's kind, and `recipes/images/`:
  the image browser's recipe and icon. A test builds the app from it.
- [x] **Phase 3 — The tool.** `cmd/pixframe`: `run`, `build`, `check`,
  `describe`, `schema`. Parts from another module: a test module with a
  kind of its own, built into an app.
- [x] **Phase 4 — The rest of the parts.** A kind for each part an app
  places that has no data to be given: help, notices, the date picker,
  forms' fields, panels, the text editor, the colour picker, the
  dropdown, files' recent list, … Their options made plain data where
  they aren't yet. The example's recipe: as much of the example as
  needs no data.
- [x] **Phase 5 — Data sources.** Files and commands as sources; the
  table, the tree, the chart and `live` given rows by a source, and
  their kinds; export of what they show.

## Decisions
- JSON, with the fields the user named: name, author, version, the
  app's icon, and the parts' configuration (asked for 2026-12-20).
- Every choice is an option with a default, as plain data (decided
  2026-12-20, and followed since by the date picker and the image
  browser).
- Parts may come from other repos (asked for 2026-12-20).
- The rule goes in `CLAUDE.md`, so every part made from now on can go
  in a recipe (asked for 2026-12-20).
- The image browser's app lives in pixframe, in `recipes/images/`
  (decided 2026-12-20). The other-repo path is shown by a test module
  in phase 3.

- Phase 1: `recipe`: `Recipe` read strictly (a field the format hasn't
  got is an error) and checked alone (`Check`), every problem joined
  with where it is; `Build` checks what needs the kinds: a kind not
  there, options read strictly into the kind's, a part that fails, an
  action a menu names that isn't there, a key that can't be read. A
  wrong option says the part and the JSON's own words
  (`parts[0] (images): options: json: unknown field "enabeld"`), not a
  full path into the options. Layouts are part of the format, not kinds
  of `recipe/layout`: they hold parts and nothing else, so kinds would
  add only names. A row's `size` is its first place's width, dragged
  (`widgets.SideWidth`); there are no ratios, as ebitenui's grid only
  stretches or doesn't; a column shares its height. The window has no
  `scale`: it follows the monitor's. `KindOf` makes a kind with typed
  options; `Basic` is a part of a widget and actions. A part may be a
  `Summarizer`, `Stateful`, `Helper` (help keys of its own) or `Closer`.
  The status bar asks the summaries each tick rather than being told of
  changes. Menus are made once, at `Build`; an item runs the action as
  the part offers it when picked. Actions' keys ("ctrl+shift+e", "F5")
  are read at `Build` and run by the app; the app's own keys are its
  shell's (Ctrl+Q the window's, F1 the help's, Ctrl+P the command
  line's). With several parts with actions, the command line names
  each after its part. State is `state.json` in the app's folder: the
  theme, the place shown of each tabs and switch (by its path, as
  `layout.parts[1]`), and the parts' states; the command line's recent
  actions are beside it. Unreadable state is a notice, and the app
  starts afresh. undock's "recipe" in `GUIDE.md` became "payload". The
  rule is in `CLAUDE.md`. No place in the example: the recipe's place
  is `recipes/images/`, in phase 2.

- Phase 2: `browser.Recipe()`, its part a thin type around the
  `Browser` (`Widget` is its container; `browser.Of(part)` gives the
  browser back). Its state is a `browser.State` of what the user
  changes (the image open, the two views, the layer, the files' tree
  state), not its `Options`, so a recipe's options changed later still
  count; it is put once the image is read, as the folders to open are
  made then. A state with no image closes the one the recipe opens.
  The browser's help keys are `HelpKeys`. The tree has no kind yet:
  alone it needs rows, which come with data sources (phase 5). The app
  is `recipes/images/`: the recipe, an icon (three layers stacked), and
  a `main.go` of three lines, as `pixframe build` will write it, on
  `recipe.Main` (`-fresh`, `-check`) and `recipe.FromFiles`. Its menus
  are the recipe's: Image (open, details, views, close) and File (the
  file's view, save and path). The engine is on.

- Phase 3: `cmd/pixframe` with `run`, `build`, `check`, `describe`,
  `schema`, and `kinds`. pixframe's own kinds are listed in
  `recipe/builtin`; a recipe of only those runs and is checked in the
  tool, and one that names another module's is built first. A built
  module repeats pixframe's `replace` lines, as Go reads none of a
  dependency's: without them the ebitenui fork isn't used. pixframe
  comes from `-pixframe` (a folder or a version), else the version the
  tool was installed at, else the module around the recipe's folder;
  `-replace module=folder` builds with a module's source, as the recipe
  has no way to say that, and a local module isn't fetched. The schema
  is made by reflection on each kind's options (`recipe.SchemaOf`,
  `KindSchema`, `RecipeSchema`), with the options' defaults, and each
  property names its Go field (`x-go`), whose comment the tool reads
  from the package's source (`go list`, `go/parser`) to describe it. A
  built app answers `-schema` with its kinds', so the tool describes
  another module's kinds by building the recipe that names them:
  `describe app.json`. `check`'s problems are the runtime's, at the
  depth it gives them (the part, then encoding/json's words), not a
  path into the options. A recipe's `modules` must have versions. The
  test module `cmd/pixframe/testdata/parts` has two kinds, one by `#`,
  built into a program that checks itself and writes its schema.

- Phase 4: kinds for the parts that stand alone, not for every part
  the plan listed. A date picker, a colour picker, a dropdown, a form's
  field or the recent files give a value to someone; with no way yet
  for one part to hand another a value (Later), each would be a part
  that does nothing, so they wait for that. The kinds: `markdown/page`,
  Markdown shown scrolled, of a text or of a file read again when it
  changes; `textedit/textfile`, a text file edited, saved and reverted;
  and `sheet`'s settings, rows kept in a JSON file, typed. The editor
  and `markdown` are imported by the runtime (the command line, the
  help), so they can't import `recipe`: their kinds are new parts
  beside them, which the rule in `CLAUDE.md` now says. The editor got
  `Fill`, to fill its place. `sheet.Row` became plain data with JSON
  names, its `Kind` read by name. The runtime got `Keeper` (unsaved
  work, asked about before quitting), `recipe.Path` (`~`), keys run
  only for a part on screen, and tabs that take the place of the pages
  they hide. No recipe of the example: it is made of data the app
  gives, which phase 5 brings; `recipes/notes/` is the recipe of this
  phase, notes in a file beside their preview, and a page about
  Markdown. The settings have no app: a settings file that nothing
  reads would show them working but do nothing.

- Phase 5: data comes from `source`, a kind with no place: a file read
  again when it changes, or a command run again `every` so often, or
  followed as it writes. It reads JSON (an object's fields kept in
  order, so the columns are), CSV, TSV, space-parted fields under a
  header (as `ps` and `df` write them, the last taking the rest of the
  line) and lines. Commands run without a shell, split by `shell`,
  taken out of `imagefs`, which split its engine's commands the same
  way. A part names its source by id and comes after it in the parts;
  `source.Find` says so when it doesn't. The source knows nothing of
  tables: records are values by field, and `table` turns them into
  columns and rows (`ColumnsOf`, `RowsOf`, kinds told by the values),
  which the tree and the chart use too. The table's kind is a part
  beside it, `table/sourced`, as it offers `export`, which imports the
  table; the tree's, chart's and live graph's are in their packages.
  Read again, each keeps the user's place: the table got `ReplaceRows`
  and `SetColumns`, the tree `SetColumns`; the chart is drawn at once
  with its hidden series kept. A state kept from the last run waits
  for the first rows, whose columns it names. The table's columns,
  kinds, sorts, filters and state, and the live graph's kinds, became
  plain data with JSON names. `recipes/system/` is the phase's recipe:
  processes, disks and load from `ps`, `df`, `lsblk` and `vmstat`, a
  table and a donut, a tree and a table, a live graph. The example
  gives its own data in Go, so it gets no source.

## Open questions
- **Other repos' parts mean building.** Go can't load a part at run
  time, so a recipe that names another module's kind is built into a
  binary by `pixframe build`, with the Go toolchain on the machine.
  Recipes of pixframe's own kinds also run without a build. Is that
  right, or should every recipe be built?
- **Data in phase 5 or not at all.** Settled: made, at the user's go
  ahead (2026-12-20).
- **Sources named in other parts' options.** The rule says a part names
  no other; a source is the exception, as data is what one part hands
  another. Should the same way (an id in the options) hand a picked
  value along later, for the date picker and the rest?
- **The tool's name.** `pixframe` (`pixframe build app.json`), or
  something of its own?

## Later
- An editor of recipes: the parts listed, their options as a property
  sheet, the app shown as it is changed.
- Recipes that include other recipes: a part made of parts, as a
  sub-recipe with options of its own.
- Parts that talk without Go: one's value given to another's option
  (the image picked in one, shown in another).

## Revision history
- v1 (2026-12-20): planned.
- v2 (2026-12-20): the image browser's app lives in pixframe.
- v3 (2026-12-20): phase 1 done.
- v4 (2026-12-20): phase 2 done.
- v5 (2026-12-20): phase 3 done.
- v6 (2026-12-20): phase 4 done.
- v7 (2026-12-20): phase 5 done.
