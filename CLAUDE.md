# pixframe

A window framework for desktop tools in Go, on ebiten and a fork of
ebitenui: the loop, overlays, a menu bar and a status bar, modals, tables,
forms, charts, export, help, themes and keys. `GUIDE.md` is for apps built
on it; keep it in step with every change.

## Commands

```bash
GOWORK=off go build ./...
GOWORK=off go test ./...
GOWORK=off go vet ./...
```

Use `GOWORK=off`: a local `go.work` may point at a sibling `../ebitenui`.
The tests start ebiten and need a display; use `xvfb-run` without one.

## Layout

```
pixframe       Window: the loop, overlays, Escape, polls, blocks, effects,
               the title, unsaved work asked about before quitting, its
               questions; Action, Modifiers, Cursor, the app's icon
atomicfile/    files written whole or not at all
crash/         a panic at a goroutine's root as a report; the window's
               crash screen watches it
clip/          clipboard
palette/       fuzzy matching for a command line
command/       the command line: a box that finds an action and runs it
markdown/      Markdown as coloured text (BBCode), and as blocks;
               document/ shows the blocks, diagrams drawn; page/, a
               document of a text or a file
look/          window colours: theme, names, expressions, picker, effects
notice/        the window's notice and problem, and how long a notice shows
history/       undo and redo of steps the app gives, for a menu and keys, and
               whether it is as saved
help/          a page of an app's keys, in sections, with a filter
menu/          the menu bar: menus of actions, submenus, mouse and keys
status/        the status bar: the app's state, or a notice or problem
detail/        modals of label and value pairs; links open more on top
table/         typed rows: sort, filter, groups with sums, marks, links;
               rows of records; sourced/, a table of a source
tree/          rows that hold rows: folding, lazy children, sort, filter
filter/        a column's filter: values to pick, ranges, text
columns/       which columns show, and their order: a dialog
form/          modal forms of typed fields that check what was typed
sheet/         property sheets: settings edited in place, marked until saved;
               settings kept in a JSON file
export/        a table's rows as JSON, CSV, Markdown or text; its dialog
files/         dialogs to open a file, save one, or pick a folder; the
               recent files
chart/         charts of typed data in the theme's colours; links
graph/         directed graphs: laid out in layers, and the widget that
               shows them, pans, zooms and picks a node; mermaid/, its
               flowcharts read
sequence/      sequence diagrams: participants, messages, notes and
               blocks laid out, and the widget that shows them;
               mermaid/, its sequence diagrams read; page/, its recipe
               kind
camera/        pan and zoom of a drawing in a widget, for views that
               draw their own layouts
live/          events counted as they happen, and graphed on a clock
source/        data for the parts that show it: files and commands read
               as records, again as they change
shell/         a command line split into words, as a shell would
panel/         floating panels over the app, that don't block it
undock/        views taken out into windows of their own: viewers run
               the app's binary, built from a payload, and ask the app;
               snapshots of tables and charts; streams of frames
fonts/         Go Mono in its four styles
keys/          shortcuts by physical key, characters as typed
dropdown/      a button that opens a list of choices beneath it
datepicker/    a month to click a day in: options as plain data
widgets/       house-style lists, buttons, tooltips, modal, resizable panes,
               segmented switch, colour picker, tabs, cards and chips,
               a flow layout, strips over a canvas, a question,
               side panes of sections and property rows, a scroll,
               scrollbars drawn by hand, a widget that comes in
syntax/        source code coloured: each line's spans of kinds, Go,
               Python and JSON by our own, the rest through chroma;
               units/, the function, type or block around a line, and
               a file's outline
diff/          changes to text as data: a unified diff read, or worked out
               from two texts; the words changed in a line
code/          source code to read, and changes to it: coloured, numbered,
               lines or letters picked, text found, names followed, a
               margin, what is unchanged folded, side by side,
               notes under lines, room for an app's own drawing; a few
               lines as a piece of a page;
               browser/, a tree of files beside it, or that alone
textedit/      multi-line text: the model, and its widget in editor/; a
               text file edited in textfile/
imagefs/       container images read from files: layers, whiteouts, the
               files as trees and fs.FS; the local engine through its
               commands, running containers read live; imagetest/
               writes images and stands for docker; browser/ shows
               them: layers, files marked by change, contents, the
               engine's images and running containers
recipe/        apps made from parts by a JSON recipe: the format, kinds,
               the shell, layouts, menus, keys, state and schema;
               builtin/ lists pixframe's own kinds
cmd/pixframe/  the tool: runs, checks, builds and describes recipes
recipes/       apps made from recipes alone: images/, the image browser;
               code/, the code in a folder;
               notes/, notes beside their preview; plan/, a job's steps
               as a graph; system/, processes, disks and load from the
               machine's commands
example/       the smallest app on the framework; built by its test
docs/          living specs
```

## Dependencies

- ebitenui is a fork, pinned by commit with a `replace` in `go.mod`.
- To bump it: push the fork, run
  `GOWORK=off go mod download -json github.com/wolfgarnet/ebitenui@<commit>`,
  and put its `Version` in the `replace` line. Apps copy that line, so
  say in the commit that they must.

## Conventions

- Standard Go naming. Short lowercase file names.
- Use real words for names. No single letters.
- Receiver names are one word, not one letter.
- Repeat the type on every parameter: `f(a string, b string)`.
- Wrap errors with `fmt.Errorf("context: %w", err)`. Never format an error
  with `%v` or `%s`.
- Comments say why, briefly.
- The framework knows nothing of its apps: apps give data, it gives views
  and behaviour. Name no app in code or in `GUIDE.md`; specs may, as they
  record the work done with them.
- A new part comes with tests, a section in `GUIDE.md`, and a place in the
  example, so building the example shows it works alone.

## Recipes

Every part an app places must be able to go in a recipe (`recipe`,
`docs/recipe/spec.md`), so an app can be made from parts alone:

- It has a kind: `func Recipe() recipe.Kind` in its `recipe.go`, made
  with `recipe.KindOf`, named by its package's path, tested by making
  it from JSON, and listed in `recipe/builtin`.
- Its options' fields have comments: `pixframe describe` shows them.
- Its options are one struct of plain data with JSON names, the zero
  value of each its default, so a recipe leaves out what it doesn't
  change. Funcs and interfaces are extras beside them, `json:"-"`,
  never the only way to set something.
- Data an app would give it comes from a source (`source`), named by
  id in its options and found with `source.Find`.
- What it does is a list of named actions; their keys are run by the
  app, not read by the part. What the user changes that should last is
  a `State` of plain data.
- It names no other part: it takes the shell's (the files dialog, the
  command line) from `recipe.App`.
- A package `recipe` imports (the editor, `markdown`, `help`, …) can't
  import it back: its kind goes in a part of its own beside it, as
  `textedit/textfile` and `markdown/page`.
- Its place is a recipe in `recipes/`, built by a test.
- Its `GUIDE.md` section lists its kind and its options' JSON.

## Testing

- Use testify: `assert`, and `require` when a test cannot go on.
- Prefer table-driven tests with `t.Run`.
- ebitenui fires a click's handlers later: call `event.ExecuteDeferred()`
  after `Click()` in a test.

## UI

- Never launch the window or touch the clipboard. The user checks visuals.
- ebitenui gotchas:
  - A hidden widget still takes space in a grid. Add and remove rows instead.
  - A `List` asks for the height of every entry. Wrap it in
    `widgets.FixedHeight`.
  - A typed character arrives a tick after its key press. Open text inputs
    on key release, or the key's letter lands in the input.
  - Ebiten keys are physical positions. Match characters like `/` and `<`
    with `typed`, so other keyboard layouts work.

## Git

- The main branch is `master`.
- Commit only when the user asks. Push only when asked.
- One-line summary, short body.

## Living specs

- Large work gets a spec in `docs/<topic>/spec.md`: goal, non-goals, phases,
  design notes, open questions, revision history.
- Small work gets no spec and one commit.
- Confirm each phase before starting it.
- After a phase: update the spec, report, and wait for the user to confirm.
  Then commit. One phase is one commit here, and one in each app it
  changes.
- Reports use short labelled bullets: what changed, what differed from the
  plan, what to verify.
