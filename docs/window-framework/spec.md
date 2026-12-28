# Window framework — Living Spec

## Goal
Split goreview in two: a **window framework** that other desktop tools
can be built on, and **goreview** on top of it. For now the framework is
a folder of packages in this repository that imports nothing of
goreview's. A module of its own can come later. It is named
`coreframe`; see Decisions 1.

**Where it stands (2026-12-11):** phases 1 to 9 are built and pushed.
Work stopped there, so the second app can be built on it first; the
command line (phase 10) and settings (phase 11), both listed below, are
not in the framework yet. Apps learn it from `coreframe/GUIDE.md`.

The framework gives an app, out of the box:

- A window: HiDPI scale, the Go Mono faces and their styles, the
  theme's effect over what is drawn, a double Escape or Ctrl+Q to quit.
- Overlays: pages and modals drawn over the window, each its own
  widget tree, kept on a stack. The top one takes the keys.
- Escape handled in a fixed order that the app sets.
- Background work: polls run each tick, plus one way to block the window
  while work runs, with cancelling made explicit.
- Notices and problems: their state and timing. The app decides where
  they are drawn.
- Commands: actions with a name and a key, a menu bar that shows them,
  a command line (Shift Shift) that finds them, and a help page that
  lists their keys.
- A status bar along the bottom, for what the app always shows.
- Links that open a modal about what they point to, one on another.
- A table of typed columns: sorting, expanding rows, marks, filter,
  group totals, links. Forms of typed fields. Export as JSON, CSV,
  Markdown or text.
- Settings: a struct of the app's, read from layered YAML files, a
  settings page and modal to change them, the sample's comments, and a
  theme picked by name.
- Themes: chrome colours and roles, palettes and expressions, OKLCH,
  effects, a dark and a light chrome theme. All of it works on the
  app's own theme type, which embeds the framework's.
- Widgets in the house style: lists, sliders, buttons, tooltips, the
  text cursor, a side column of fixed width, `fixedHeight`.
- Leaf helpers: files written whole, the clipboard, fuzzy matching,
  Markdown to BBCode.

## Non-goals
- A separate module or repository. Later, once a second app uses it.
- A general GUI toolkit. The framework is the house style and the
  plumbing goreview already has, not a replacement for ebitenui.
- Changing what goreview does or looks like. Where a phase changes
  behaviour, the spec says so and why (see Visible changes).
- A stack for the panels inside the window. Ask, discussion, send,
  references, search, the note editor and reply are widgets in the one
  grid and can be open together. They stay goreview's.
- The code view. It knows diffs, changes and checks; it stays
  goreview's.
- Syntax highlighting. It stays goreview's until a second app wants it.
- The theme editor, until a second app needs one (see Later).

## Assumptions & constraints
- Same module, `github.com/wolfgarnet/goreview/coreframe/...`. Nothing
  under `coreframe/` imports a goreview package; a test enforces it.
- The ebitenui fork stays the one dependency for widgets.
- Tests move with their code and keep passing at every phase.
- The project-wide conventions in CLAUDE.md apply to `coreframe/` too.
- Theme and settings files keep working unchanged.

## What goes where
From a read of the code as of 696f19f.

| Today | Framework | goreview |
|---|---|---|
| `atomicfile/`, `clip/`, `palette/`, `markdown/` | moved whole | — |
| `themes/` | chrome colours and roles, expressions, OKLCH, picker, effects, `Style`, the reflection walks, dark and light chrome | review and syntax colours, the four built-in themes |
| `codeview/faces.go` | Go Mono faces by `Style` | — |
| `config/` | layers by app name, YAML rewrite (`Set`, `Remove`), keys by reflection, sample comments, theme by name (`ThemeNamed`, `AddTheme`, `SaveTheme`) | `Config` and its fields, its defaults and checks, the repository and private layers (git) |
| `cmd/goreview/` effects, modal, tooltip, cursor, block, creature, style | moved | — |
| `cmd/goreview/` `newList`, `sliderParams`, buttons, `sideWidth`, `fixedHeight`, key helpers | moved | — |
| `cmd/goreview/` `Update`, `Draw` | the loop, the overlay stack, polls | its overlays, its polls |
| `cmd/goreview/` `handleEscape` | runs the handlers in order, then quits | the handlers, in today's order |
| `cmd/goreview/` command line, help page | the box, the matching, the recent list, the page | its actions, key sections and extra sources |
| `cmd/goreview/` settings page, modal, command-line editing | generic over the app's struct | which keys are fixed, choices for some, applying a change |
| `cmd/goreview/` theme editor | — (see Later) | stays |
| `codeview/` notice and problem | their state and timing | the code view draws them in its footer, as today |
| everything else | — | stays |

## Second app
A development monitor for a payroll backend. It starts as a prototype
that replaces, step by step, a command-line tool the backend has today.
It is defined as it goes; this section covers its first iteration.

**Where it lives.** In the backend's repository, on a long-lived branch,
until it is split into a project of its own. It imports this module,
pinned by commit, with a local `replace` while both change together.
Nothing is shared before the owner says so. So `coreframe` needs no
module of its own yet.

**First iteration: investigating.** Reading data, not changing it:
an employee's transactions, pay calculations, payslips, payrolls,
workflows and shipments.

- A menu bar along the top, with submenus. A menu item runs a query.
- A form for a query's parameters: employee, dates, a period, account
  names with wildcards.
- Results in a table: dates, text, integers, decimals, floats and IDs.
  Sort by any column, both ways. Expand a row for more about it. Filter
  rows. Totals per group, as the tool sums each account today.
- IDs as links: an employee, employment, company, payroll, workflow or
  shipment ID opens a modal about it. A link in that modal opens another
  on top, and Escape goes back one. Pages may come later.
- Mark rows, or all of them, and export them as JSON, CSV, Markdown or
  text. Copy a cell or a row.
- Results of thousands of rows.
- Slow queries block the window, with Cancel.
- Themes and fonts as goreview has them.

**The app's own work, not the framework's.**
- **Modules give data.** The backend's modules become data providers
  rather than one-off commands: each describes its parameters, runs a
  query and returns typed data. The command-line tool and the app both
  render that data. The parameters give the tool its flags and the app
  its forms.
- **Which database.** The app always shows the environment it is
  connected to, and that it only reads, in the framework's status bar.
- **Masking** of personal numbers and names, as the tool does today,
  exports included.
- **Refresh and history:** run a query again, and go back to recent
  ones.

**Later iterations.** The app has since added finding employees, an
employee's users, payrolls and payslips, and commands that change data
(terminating, rehiring and releasing a payslip's registrations), each
behind a write mode and a confirmation. Restarting, resending and the
command line to jump to an ID may follow. Each
iteration's needs from the framework are met as their own commits, and
listed in the app's spec under "Framework needs":

| Need | Met by |
|---|---|
| Text to copy and export that differs from the text shown, so personal data reads in full on screen and leaves masked | `Cell.Out`, `Field.Out` |
| A form's title that wraps, for a confirmation's warnings and question | The form grows to hold its title |
| A copy icon on an ID, in a table cell and a detail field | `Column.Copy`, `Field.Copy` |
| An app's tags in front of a value, the names in a colour of their own, that don't change how the value sorts, filters or copies | `Cell.Tags`, `Field.Tags`, `Theme.Tag`, `widgets.TagSpans` |
| Every column of a wide table without scrolling sideways | `Table.SetWrap`: columns in bands, a row a line per band |
| The wheel scrolling a table of thousands of rows | The cursor is followed only when it moves, not every frame |
| A form field's purpose, as the tool's flag help gives it | `Field.Description`, under the fields while the field has focus |
| Required fields marked before the form is submitted | A star on the label, explained in the hint line |
| A question's warnings above a form's fields | `Form.Text` |
| Escape clearing a table's marks once its filter is clear | The table's Escape; a table with no place on screen takes none |
| A mode that changes data, impossible to miss | `Bar.Alert`: the status bar in the problem colour |
| Exporting only some of a table's columns | `form.Checklist`, and the export dialog's Columns field over `WriteColumns` |
| An export dialog that starts from answers kept from an earlier run, and reports each answer to keep | `Dialog.SetLast`, `Dialog.Last`, `Options.Answered` |
| A menu bar and a status bar in the app's brand colour | `menu.Bar` and `status.Bar`'s `Background` and `Text` |
| A side column that reads apart from what is beside it | `SideWidth.Gap` fills the gap |
| Buttons that read as a list: clear at rest, filled with rounded corners under the mouse, the one on show lit with a stripe | `widgets.RoundedButtonImage`, `RoundedImage` |
| Table rows easy to follow: every other row shaded, the row under the mouse lit, a stripe on the cursor's row, groups as bars, links underlined under the mouse | The table draws them from the theme's colours |
| Details that read as cards: rounded, a title bar, ruled section headings, a stripe on the picked field | The detail stack draws them from the theme's colours |
| Only characters the font can draw | `fonts.Missing`, and a test over coreframe's strings |
| Alt+← and Alt+→ for back and forward through listings | The table leaves keys with Alt to the app; `keys.AltPressed` |

**What it needs from the framework,** phase by phase:

| Need | Phase |
|---|---|
| Overlays, Escape, polls, blocking with Cancel | 4a, 4b |
| Menu bar, status bar, actions, help page | 5 |
| Links that open a modal, modals on modals | 6 |
| Table | 7 |
| Forms | 8 |
| Export | 9 |
| Command line | 10, later |
| Settings | 11, decided after the first versions |
| Themes, fonts, keys, widgets | done |
| Code view, syntax highlighting, theme editor | not needed |

## Phases
Each phase leaves goreview building and passing. The reviewer sees no
change unless the phase says so.

### Phase 1 — Leaves
Move `atomicfile`, `clip`, `palette` and `markdown` under `coreframe/`.
Renames and import paths only. Add the test that nothing under `coreframe/`
imports goreview.

### Phase 2 — Theme split
`coreframe/look` gets the chrome as a `Theme` struct. goreview's
`themes.Theme` embeds it and adds the review and syntax colours.

This phase is the split only. The built-ins stay Go literals.

- **Pin first.** Before anything moves, add a test that records
  `ColourNames()` and every built-in theme's colours by name. The pin
  is today's names plus the four new roles (below), listed explicitly.
  The split must leave every old name and every old colour exactly as
  it was.
- **Walks see embedded fields.** `ColourNames`, `Colour`, `set`,
  `Live` and `config.AddTheme` use `reflect.VisibleFields`. With
  `NumField` they would skip the chrome colours, with no error.
- **Generic over the app's theme.** `Make`, the expression resolver
  and the walks take the app's type as a type parameter. Go can't
  constrain a type to embed a struct, so `*look.Theme` gets a
  method, `Chrome() *look.Theme`. Through embedding, the app's
  pointer type has that method too. The constraint is
  `interface{ *T; Chrome() *look.Theme }`. This shapes every
  signature in phases 2 and 11. Expressions cross the boundary: an app
  colour can be `mix(background, …)`, and a chrome role can point at an
  app colour.
- **A hook for app fields that aren't colours.** `Live` treats `Syntax`
  (a map) and `Groups` (a list) on their own. The app gives a function
  for its own map and list fields.
- **Roles for chrome that borrows review colours.** The footer uses
  `RemovedMarker` and `Fresh`, the help page `Fresh`, Markdown links
  and the command line `Note`. The framework gets its own roles: `notice`,
  `problem`, `link` and `highlight`. When a theme leaves a role out, it
  gets a default expression that the app supplies. goreview's defaults
  are `fresh`, `removedMarker`, `note` and `fresh`, so no theme file
  changes and no colour moves.
  - `AddTheme` writes every name as a resolved hex value. It leaves out
    a role that is still at its default expression, so a saved theme's
    `notice` keeps following `fresh` instead of freezing at today's
    value.
  - `goreview.sample.yaml` lists the four roles, so `sample_test`
    passes.
- **Built-ins as nested literals.** The four built-in themes become
  `Theme{Theme: look.Theme{…}, …}`. The change is large but
  mechanical: gofmt lays it out and the pin test proves it. The theme
  editor reads `themes.Builtin` and keeps working unchanged.
- **The framework's own dark and light.** The framework ships dark and
  light chrome themes as Go values, so an app with no theme of its own
  has both. goreview's built-ins don't use them; each sets its chrome
  in full, as today.

### Phase 3 — Widgets and faces
Move the house-style widgets and helpers:
- List and slider styles, and buttons.
- The tooltip, the text cursor and the modal over the window.
- `sideWidth` and `fixedHeight`.
- `controlKeyPressed` and `typedCharacter`.
- The Go Mono faces and `Style` (`codeview/faces.go`).

They take the framework's theme and a scale instead of `*app`.

The example app starts here: `coreframe/example/` opens a window with a
list and a button in the house style. A test builds it; it is never run.
`Window` doesn't exist until phase 4b, so the example has its own small
`ebiten.Game` for now, and 4b replaces it. The example grows with each
phase after this one.

### Gate — what does the second app need?
Phases 1–3 pay off whatever the second app is. The phases after them
build an API, and that API should have a real second user in view.

To pass the gate:
- add a "Second app" section to this spec, listing what that app needs
  from the framework: overlays, commands, settings, themes, code;
- have the list confirmed;
- drop or defer the phases it doesn't need.

**Status: passed** on 2026-12-10. The second app is described in
"Second app" above, for its first iteration, and the section is
confirmed. The
app is defined as it goes, so the section and the phases after 4b are
revised with each iteration.

### Phase 4a — Reshape in place
Inside `cmd/goreview`, with nothing moved yet:

- **Overlays as layers.** The settings page, theme editor, setting
  modal, help page, command line and blocked screen each implement
  `Update`, `Draw` and `Open`. A stack replaces `Update`'s `if` and
  `switch`. Modal overlays let polls run but no other input.
- **Escape as ordered handlers.** The app registers handlers in a fixed
  order. Each one says whether it took the press. The first to take it
  ends the press. If none does, the double-press quit runs. The order
  is today's, item for item: the view's menu, note editor, reply,
  search, a running question (stopped, not closed), a running grouping,
  the AI panel, pull list, send, description, discussion, references,
  search highlights, the selection. Order is set by priority, not by
  what opened last.
- **Takes keys.** One question, asked of the overlays and of the app's
  typing panels, replaces `typing` and the `…HasKeys` calls.
- **One poll registry.** A poll is a function the app registers. It
  runs once a tick on the UI goroutine and takes whatever a goroutine
  has finished. The polls run in the order registered, which is
  today's order. Every poll runs every tick in every state (see Polls
  under Design notes, and Visible changes).
- **One blocking API.** `block`, `blockWhile` and `runBlocked` become
  `Block(message, options)`, which returns a handle. The options are
  `Cancel` (a function, or nil for work that can't be cancelled),
  `Aside` and `Detail`. The `cancelFetch` fallback in plain `block`
  becomes an explicit `Cancel` passed by the pull request code.
  Ending a block takes its handle. Today `unblock` clears whatever
  block is up, so a poll could end a block it didn't start.
- **What happens while blocked is defined.** Today it is safe only by
  luck. With polls running in every state, a poll can start a fetch
  (`fetchPull` blocks) under another block.
  - **The blocked screen is pinned on top**, above the overlay stack
    rather than on it. An overlay opened while blocked goes on the
    stack under it and shows once the block ends.
  - **A second `Block` waits in line.** Its work starts at once; only
    its screen waits. The window stays blocked while any block is up.
    The screen shows the oldest block, and Escape and Enter act on that
    one. When it ends, the next one shows. Refusing the second block
    ("Still busy", as `runBlocked` does today) would drop a fetch a
    poll started, with no one there to try again. `runBlocked` keeps
    "Still busy" for a second send, which only the reviewer can start.
- **Notices and problems.** A small type owns the notice, the problem
  and their timing. The code view reads it and draws its footer where
  and how it does today, with its key help and indexing status. The 100
  `view.Notify` and `view.SetProblem` calls point at the new type.
  "Problem until the next check saves" stays goreview's logic.

The reviewer should see no change, apart from the polls.

### Phase 4b — Move
Move what 4a shaped into `coreframe/`: the loop, overlay stack, Escape
handlers, poll registry, blocking work, creature, effects and notices.
Renames and import paths only. The example app gets an overlay and a
blocking task.

### Phase 5 — Actions, menu bar and status bar
Actions (`Name`, `Key`, `Run`) move from `codeview` to the framework,
with the help page that lists their keys.

- **Menu bar** along the top of the window. It shows actions in menus
  and submenus, with their keys beside them. It opens with the mouse,
  with Alt and a menu's underlined letter, or with F10. The arrow keys
  move through it, Enter runs an item, and Escape closes it.
- **Status bar** along the bottom. The app puts text in it, left and
  right, in the theme's colours; the second app shows its environment
  there. Notices and problems (phase 4a) can show there too, for an app
  that has no footer of its own.

goreview gets neither bar: it gives the help page its actions and
sections, as today, and its code view keeps its footer. The example app
gets a menu and a status bar.

### Phase 6 — Detail modals
A link opens a modal about what it points to. The app gives the
modal's content, as label and value pairs, tables or both. A link in a
modal opens another on top of it, and Escape closes the top one, so
following links and coming back works without pages. The example app's
rows open a modal.

### Phase 7 — Table
A table drawn by hand, as the code view is, so that thousands of rows
cost only the ones on screen. Results run to thousands of rows, so sort
and filter run on every key press over the whole result, in memory.

- **Typed columns:** date, time, text, integer, decimal, float and ID.
  Each kind has its own sorting and alignment.
- **Sorting** by a click on the header, ascending then descending.
- **Rows that expand** to show more about them: label and value pairs
  under the row, given by the app when it opens. A value can be a link.
  Sorting, marks and export see the row as before. A row that needs a
  table of its own links to a modal instead (phase 6).
- **Marks:** mark rows by click or key, mark all, clear marks.
- **Links:** an ID cell names what it points to. A click asks the app
  to open it in a modal (phase 6).
- **Filter** by text, across the table or in one column.
- **Groups with sums:** rows grouped by a column, under a header with
  a total per group in the number columns. A group folds open and shut,
  so an account's transactions sit under its sum.
- **Copy** a cell or a row.

The example app shows a table of made-up data.

### Phase 8 — Forms
A form of typed fields: text, date, ID, number and a choice. A field
checks what was typed and says what is wrong. A form opens as a modal,
and its result runs a query. The app describes the fields; the
framework draws and checks them. The example app's table gets a form
that filters it.

### Phase 9 — Export
A table's rows, marked or all, written as JSON, CSV, Markdown or plain
text, to a file or the clipboard. Markdown is a table in Markdown's pipe
syntax. Text is the table as it looks, in aligned columns. Exporting works on the table's model, so it needs no app code.
The example app exports its table.

### Phase 10 — Command line
The command line's box, scoring and recent list become the framework's.
goreview gives them its actions and its extra sources (files, symbols,
settings). The second app doesn't need it in its first iteration.

### Phase 11 — Settings
Requires phase 10: a setting is edited through the command line
(`settingEntries` returns command-line entries).

- `coreframe/settings`: `Load[T]`, `Get`, `With`, `Set`, `Remove`,
  comments from the sample, all generic over the app's struct.
- **Layers by app name.** The framework gives the user layer,
  `<config dir>/<app name>/config`. The app adds its own layers:
  goreview adds the repository and private layers, which it finds
  through git.
- **Theme by name.** `ThemeNamed`, making a theme from settings,
  `AddTheme` and `SaveTheme` move into the framework, generic over the
  theme type, so no app writes them again.
- **Two hooks:** one to apply a changed setting (`useSettings` today)
  and one to give a key's choices (`agentChoices` today).
- The settings page and modal move and work on any struct.
- The example app gets a setting.

## Built
### Phase 1 — Leaves (done)
- `atomicfile`, `clip`, `palette` and `markdown` moved under
  `coreframe/` with `git mv`. Importers changed their import paths only.
- `coreframe/doc.go` holds the package comment.
- `coreframe/standalone_test.go` parses every Go file under
  `coreframe/` and fails on an import of the module outside
  `coreframe/`. Checking direct imports is enough, because nothing
  outside can be reached except through one. A probe file importing
  `review` from `coreframe/clip` made it fail, as it should.
- `cmd/goreview/theme_test.go` scanned `../../markdown` for hard-coded
  colours; it now scans `../../coreframe/markdown`.
- The layout in CLAUDE.md lists the new folders.

### Phase 2 — Theme split (done)
- **Pinned first.** `themes/pin_test.go` and `themes/testdata/pinned.json`
  were written from the code before anything moved. The JSON holds the 65
  old names, and every colour, group, fade, effect and style of the four
  built-ins. After the split, each old name gives the same colour, and
  the only new names are the roles, each equal to the colour it follows.
- **`coreframe/look`**:
  - The window's `Theme`: 30 chrome colours, 7 roles, `Palette` and
    `Effect`.
  - `Chrome()` and the `Themed[T]` constraint.
  - `ColourNames[T]`, `ColourOf`, `Make`, `Live`, `WithRoles` and
    `FollowsDefault`, all walking `reflect.VisibleFields`.
  - Moved from `themes/` with `git mv`: expressions, OKLab, the picker
    and effects.
  - `Style`, `ParseStyle` and `FormatStyle`.
  - Its own `Dark` and `Light`.
  - Hooks an app's theme implements: `Extended` and `ExtendedSetter`
    (colours that aren't fields, such as goreview's code colours),
    `Roled` (role defaults) and `LiveRest` (what `Live` leaves to the
    app).
- **`themes.Theme`** embeds `look.Theme` and keeps the review and code
  colours, `Groups`, `Fade` and `Styles`. Its `Make` hands the colours to
  `look.Make` and does the rest itself: the code colours' map, the
  groups' list, styles and fade. The four built-ins are nested literals
  wrapped in `look.WithRoles`.
- **Roles in use:**
  - The footer draws in `problem` and `notice`.
  - The help page draws in `highlight`.
  - Markdown links use `link`.
  - The command line draws matched letters in `matchText` and its box in
    `border`.
  - The blocked box and the side column's grips use `border`.
  - Tooltips use `tooltipBackground` and `border`.
- **Saving and the sample:** `AddTheme` leaves out a role still at its
  default. `goreview.sample.yaml` lists the roles and what each follows.
- **Tests:** the generic tests moved to `look`, and a new `app_test.go`
  covers an app's theme through embedding. The check for hard-coded
  colours now covers `coreframe/look` too.

Differences from the plan:
- **The package is `look`, not `theme`.** goreview already uses `theme`
  as a local name in 93 places, and a package of that name would be
  shadowed there.
- **Seven roles, not four.** The added three are `matchText` (the
  command line's matched letters were `note`, which isn't a link),
  `border` (tooltips, the blocked box, the command line and the grips
  used `tickChecked`) and `tooltipBackground` (tooltips used
  `foldBackground`).
- **`Make` returns an `Evaluate`** beside the theme. The app uses it to
  work out its own lists (goreview's groups) with the source's names. An
  unknown name is `look.ErrNoSuchColour`; goreview adds its hint about
  the sample.
- **The order of `ColourNames` changed.** It is now the chrome first,
  then goreview's colours, then the code kinds. `AddTheme` writes a copy
  in this order, and the pin test compares names as a set.
- **The code view's right-click menu still uses `tickChecked`.** It is
  goreview's, not chrome.

### Phase 3 — Widgets and faces (done)
- **`coreframe/widgets`:**
  - `Kit` holds a `*look.Theme` and the scale, and makes `List`,
    `SliderParams`, `ToggleImage`, `ChoiceImage`, `Tooltip` and
    `WindowModal`. goreview's app holds one in `app.kit`, made in
    `startTheme` from its live theme.
  - Also moved: `ButtonImage`, `MarginLayout`, `ModalRect`,
    `ModalMargin`, `WrapWords`, `TextBoxAt`, `EntryPadding`.
  - `FixedHeight` (with `NewResizable`) and `SideWidth` (with
    `NewSideWidth`). `FixedHeight.Height` is exported, since goreview
    sets it.
- **`coreframe/keys`:** `ControlPressed` and `Typed`.
- **`coreframe/fonts`:** Go Mono in its four styles, read once.
  `codeview/faces.go` keeps only the view's cache, and main takes its
  plain face from there.
- **`coreframe/textedit`:** moved whole with `git mv`.
- **`coreframe/example`:** its own small `ebiten.Game`, with a list in a
  `SideWidth` column, a button with a tooltip, and a count. A test builds
  it on the dark and the light theme and presses the button, without
  opening a window. Phase 4b replaces its game with `Window`.
- **Tests moved with their code:** `WrapWords` and `gripSize` to
  `widgets`. New tests: the fonts, and the example.

Differences from the plan:
- **`textedit` moved too.** `TextBoxAt` recognises its editor widget,
  and the package was already written to be taken out: its own test kept
  it free of goreview. Moving it was simpler than a hook to name the
  editor.
- **Faces are a package of their own, `fonts`, not part of `widgets`.**
  The code view uses them, and it has no other need of the widgets.
- **The example shows its count in a text, not on the button.** A
  button's label isn't there until the button is first laid out.

### Phase 4a — Reshape in place (done)
- **Overlays** (`overlay.go`): the settings page, theme editor, setting
  modal, help page and command line are each an `overlay` with `open`,
  `update`, `draw` and `textBox`. They are listed in draw order, and the
  top one open takes the input. `Update`'s `if` and `switch` over them
  are gone; so is `cursor.go`, whose switch asks the top overlay now.
- **The command line split in two:** `watchCommandKeys` opens it on
  Shift Shift, Ctrl+P or Ctrl+G while the window takes input, and
  `updateCommandLine` is its overlay update.
- **Escape** (`escape.go`): `registerEscapes` lists the handlers in
  today's order, each made by `closes(open, close)`. `handleEscape` runs
  them until one takes the press, else arms or does the quit.
- **Takes keys:** `takesKeys` asks the top overlay and the panels in
  `registerKeyTakers` (note editor, search, AI question, pull list,
  send, reply).
- **Polls:** `registerPolls` lists eight, run at the start of every
  tick in every state. Input is skipped for a tick that began blocked,
  even when a poll ends the block in it.
- **Blocks** (`block.go`): `startBlock(message, blockOptions)` returns a
  handle, and `endBlock` takes it. `blockOptions` are `cancel`, `aside`
  and `detail`. Blocks wait in line; the oldest shows, and Escape and
  Enter act on it through `cancelBlock` and `asideBlock`. The fetch
  passes its own `cancel`, which says "Cancelled". `runBlocked` keeps
  "Still busy". The blocked screen is drawn after the overlays.
- **Notices:** `coreframe/notice.Board` holds the notice, the problem and
  the notice's time. The code view has it as `Notices`, ticks it in its
  update and draws it in its footer. The app's 100 calls go to
  `app.notices`; the code view's own go to `view.Notices`.
- **Tests:** Escape's order, a question stopped rather than closed, the
  queue of blocks, a block ended only by its handle, polls in every
  state, the top overlay, the notice's time.

Differences from the plan:
- **`notice` went straight into `coreframe/`** instead of waiting for
  4b. It is new code, not a move, and the code view had to import it
  from somewhere; a package in `codeview` would only have moved again.
- **The overlays' order is fixed, not the order they opened in.** No
  overlay opens over one that lies above it: the setting modal and the
  theme editor open from the settings page, and help and the command
  line only from the window. So a fixed order gives the same result
  without tracking opens and closes in every overlay.
- **Eight polls, not seven.** `pollAsk` ran inside `updateAsk`, so only
  while the window took input. It is in the registry now. The command
  line's `pollCommandSearch` stays inside the command line: it decides
  whether the open list is built again.
- **The text cursor now follows the theme editor and the command
  line.** The old switch left out the theme editor, and wasn't called
  while the command line was open.

### Phase 4b — Move (done)
- **`coreframe.Window`** is the ebiten game. The app sets `UI`, `Theme`,
  `Face`, `Scale`, `Effect` and `OnUpdate`, and adds its parts with
  `AddOverlay`, `AddEscape` (handlers made by `Closes`), `AddKeyTaker`,
  `AddOpener` and `AddPoll`. `Notices` is a field; goreview's code view
  points at it.
- **Each tick:** the polls, then the work `RunBlocked` started, then the
  blocked screen, the openers, the top overlay, Ctrl+Q and Escape, the
  app's `OnUpdate(typing)`, the UI, and the text cursor.
- **Blocks:** `Block`, `EndBlock`, `ShownBlock`, `BlockedMessage`,
  `CancelBlock`, `AsideBlock`, `RunBlocked`, `Working`, with
  `BlockOptions{Cancel, Aside, Detail}`.
- **Also moved:** the effects, the creature, and the blocked screen's
  drawing, with their tests. `Bounds` replaces goreview's `screenSize`,
  and `Quit` its `quitting`.
- **goreview** keeps `updateWindow` (the settings and help keys, its
  panels, and pausing the view's keys), and registers its overlays,
  Escape handlers, key takers and polls on the window. The command
  line's keys are an opener.
- **The example app** runs on `Window`. It gains an About overlay that
  Escape closes, and a Work button that blocks the window for three
  seconds, with Escape cancelling it through a poll.
- **Tests:** the window's own, with fake overlays: the queue of blocks,
  ending by handle, aside, `RunBlocked` and "Still busy", polls in every
  state, the top overlay, openers, Escape's order, quitting. goreview
  keeps its Escape tests on the real panels. The example's test opens
  the overlay and cancels the work.

Differences from the plan:
- **The window is in the `coreframe` package itself**, as Decision 1's
  `coreframe.Window` has it, not in a folder of its own.
- **Ctrl+Q and Escape now come before the settings and help keys.**
  Those are goreview's and run in `OnUpdate`, after the window's own
  keys. Only a press of Escape and Ctrl+, in the same tick could tell.
- **`AddOpener` is new.** The command line opens on keys while the
  window takes input, and must take the input that same tick, so its
  keys can't wait for `OnUpdate`, which runs after the overlays.
- **`Quitting` and `Working` were added for tests**, which check that
  the quit action and sends work without running the loop.

### Phase 5 — Actions, menu bar and status bar (done)
- **`coreframe.Action`** (`Name`, `Key`, `Run`) replaces
  `codeview.Action`. The code view's `Actions` and goreview's command
  line use it.
- **`coreframe/help`:** the page, its filter and `Text`, from
  goreview's. The app gives it `[]help.Section`; `Register` adds it as
  an overlay and ? and F1 as an opener, so every app gets the keys. The
  page ignores its keys on the tick it opens, which the key that opened
  it is still in. goreview keeps only its sections. The
  bracket escape moved to `markdown.KeepBrackets`, which the theme editor
  uses too.
- **`coreframe/menu`:** `Bar`, a widget for the top of the layout, with
  `Menu` and `Item` (an action, a submenu, or a separator). `Register`
  adds the open menu as an overlay and its keys as an opener. Keys: Alt
  and the letter marked by & (else the first), F10 for the first menu,
  the arrows, Enter, Escape for one level. Mouse: a press on a name
  opens, hovering moves between menus and opens submenus, a press and
  release runs, a press outside closes. Hovering acts only when the
  mouse moves, so it doesn't undo what the keys picked. A submenu with
  no room on the right opens on the left.
  - **Letters in an open menu:** an item's letter (marked by &, else
    its first) is underlined; typing it runs the item or opens its
    submenu, and with several items sharing it, picks the next of them.
    Letters here are matched as typed, so æ, ø and å work.
  - **A tap of Alt** (pressed and let go with nothing else) lights the
    bar: a menu's letter, or Down or Enter on the menu lit, opens it;
    Left and Right light another; Escape, Alt again, or a click
    elsewhere puts it out.
- **`coreframe/status`:** `Bar`, a widget for the bottom, with `Left`,
  `Right` and optional `Notices`: a problem, then a fresh notice, take
  the left's place. The bar ticks the notices it shows.
- **The example** has both bars: File (Press, Work, Quit), View
  (About, and a Fruit submenu that picks from the list) and Help (Keys),
  and a help page of its keys, and a status
  bar with the fruit picked and the window's notices.
- **Tests:** the help's text, filter and columns; the menu's letters,
  picking past separators, keys, mouse, a resting mouse, registering as
  an overlay, letters in an open menu, shared letters, the Alt tap and
  the lit bar; the status bar's order of problem, notice and text; the
  example's menu and status bar.

Differences from the plan:
- **Menus and the status bar are packages of their own**, not part of
  `Window`. They are widgets the app lays out, and they use `Window`
  only through `Register` and `Notices`.
- **Alt and a letter uses the key's place** on a US keyboard, as ebiten
  reports keys by place. On layouts that move letters, such as Y and Z
  on German keyboards, the underlined letter and the key differ. F10
  works everywhere.
- **Letters in open menus and the Alt tap were added** after a try in
  the window, where a plain F was expected to open File.
- **No disabled items yet.** An app leaves out what it can't do now, as
  goreview's actions do. A menu that greys items out instead is for when
  the second app needs it.

### Phase 6 — Detail modals (done)
- **`coreframe/detail`:** a `Detail` is a title and sections of
  `Field`s, each a label and a value; a value with a `Link` (a kind and
  an ID) is a link. `Stack` shows details as modals, the top one taking
  the input. `Register` adds the stack as an overlay.
- **Following links:** the stack calls the app's `OnLink` with the link,
  and the app shows what it points to with `Show`, at once or when a
  query in the background is done. A link in a modal so opens another on
  top, and Escape, or a press outside the top modal, goes back one. Each
  modal sits a little down and right of the one under it, which is
  dimmed.
- **In a modal:** labels in a dim column, values beside them, wrapped
  between words; links in the link colour, underlined. ↑ ↓ pick a field
  (the first link is picked at first), Enter opens its link, Page Up and
  Down and the wheel scroll, hovering picks, a click on a link opens it.
  Ctrl+C gives the picked field's value to the app's `OnCopy`.
- **The example:** a click on a fruit shows its details, with a link to
  the plant it grows on, whose details link back to its fruit. View has
  "Details of the fruit picked". Ctrl+C copies a value and says so in
  the status bar.
- **Tests:** following links and coming back by keys, copying, the
  mouse (a click on a link, a press outside), wrapping, registering; the
  example's links three deep.

Differences from the plan:
- **Fields only, no tables in a modal yet.** Tables come in phase 7;
  a modal can then hold one.
- **The app shows a detail when it has it**, through `OnLink` and
  `Show`, rather than the stack asking for it and waiting. A query can
  so run in the background, under a block or not, as the app chooses.
- **Copying was added**, as the second app's investigating mostly means
  copying IDs elsewhere.

### Phase 7 — Table (done)
- **`coreframe/table`:** `Column`s of a `Kind` (text, date, time,
  integer, decimal, float, ID), and `Row`s of `Cell`s. A cell is its
  text, and a number or a time to sort and add by; `DecimalCell` takes
  the app's text and a float, so the app's own decimal type never
  reaches the framework. A column with `Link` makes its cells links;
  `LinkID` lets a cell show a short ID and link by the long one.
- **Drawn by hand:** only the lines on show are drawn. Sorting, the
  filter and grouping build a list of lines again over every row; 20 000
  rows take well under a second in the test.
- **Lines:** the names on top, with the sort's arrow; a footer of rows
  shown and marked, and the filter. Numbers line up right. Long texts
  are cut with …; a column is at most 48 characters, scrolled sideways
  when wider than the window.
- **Keys:** ↑ ↓, Page Up and Down, Home and End move; ← → pick a column,
  and left of the first the whole row; Enter opens the picked cell's
  link, else opens or closes the row, or a group. Space marks and moves
  on, Ctrl+A marks every row shown. s sorts by the picked column, up,
  down, then not; g groups by it, or ungroups; + and - open and close
  every group. / types the filter; Escape clears it. Ctrl+C copies the
  cell, or the row with tabs between cells.
- **Mouse:** a click on a name sorts; a click on a cell picks it, and
  opens it only when it is a link; a click in the gutter picks the whole
  row, so Ctrl+C copies it, and on the mark marks the row, on the arrow
  opens it; a click on a group folds it. The wheel scrolls, sideways
  with Shift.
- **Filter:** rows containing the text, ignoring case, in any column;
  `name:text` looks in one column.
- **Groups:** a header per group, "Market: North · 12 rows", on the
  header colour, with the sums of the
  columns marked `Sum`, written with as many decimals as their values.
  Rows are sorted within each group.
- **The example:** 2000 made-up sales, a fruit's link opening its
  details, each row opening to its takings and the plant, linked.
- **Tests:** sorting by each kind, the filter, groups and sums, folding,
  keys, typed keys, the cursor keeping its row, the mouse, Escape, the
  footer, cutting, 20 000 rows; the example's link from a sale.

Differences from the plan:
- **The table gets its keys whenever no text box or overlay has
  them.** One table per window for now; a table in a modal, or two
  side by side, will need focus.
- **Marks are by the row's place in the rows given**, and go when the
  rows are replaced.
- **No menu items for the table** in the example; its keys are on the
  help page.
- **After a try in the window:** a click on a plain cell opened and
  closed its row, so picking cells kept changing the rows; it now only
  picks. The gutter picks the whole row, which could not be picked by
  mouse before. A group's header said only "(2)" and now says what it
  groups by. Enter no longer repeats while held.

### Phase 8 — Forms (done)
- **`coreframe/form`:** a `Form` is a title, `Field`s and the name of
  what it does. A field has a name, a label, a `Kind` (text, date, ID,
  integer, decimal, choice), a starting value, a hint shown while it is
  empty, choices, whether it is needed, and the app's own check.
  `Form.Check` checks the values together, as a period's end after its
  start, and names the field to blame.
- **Checks:** a date as 2026-12-10, an ID without spaces, a whole
  number, a decimal (a comma taken as a point), one of the choices. A
  field is checked when it is left and when the form runs; what is wrong
  shows under it in the problem colour, and typing clears it. The form
  runs only when every field is right, focusing the first wrong one.
- **Values:** by field name, as checked, with `Date`, `Integer`,
  `Decimal` (text with a point, for the app's own decimal type) and
  `Float`. The modal closes before the app gets them, so the app can
  open a detail or block the window for its query.
- **The modal:** drawn by hand, as the detail modals are, so typing
  needs no ebitenui focus. Tab, Shift+Tab, ↑ ↓ move between fields;
  ← → Home End Backspace Delete edit; Ctrl+V pastes; in a choice, ← →,
  space or a letter pick another. Enter runs, Escape cancels. A click
  focuses a field and puts the cursor there, picks the next choice, or
  presses a button; a click outside keeps the form, as what was typed
  would be lost. Characters are ignored for two ticks after opening, so
  the key that opened the form doesn't land in it.
- **The example:** a Sales menu (Find… Ctrl+F, Show all, Mark all
  shown, Clear marks). Find asks for a fruit, a market, a period, at
  least kilos and a sale, refuses a To before From, shows what it found
  in the table, says how many in the status bar, and opens again on
  what was asked last.
- **Tests:** every check, the values, typing and running, the form's
  own check, Escape, the mouse, pasted control characters, registering;
  the example's find.

Differences from the plan:
- **No ebitenui text inputs.** Hand-drawn fields keep typing in the
  overlay, away from the gotchas of focus and late characters.
- **A form-wide check was added**, for fields that depend on each other.
- **No date picker.** Dates are typed.
- **After a try in the window:**
  - **The mouse cursor follows what is under it.** `Overlay.Cursor`
    and `Window.AddCursor` give a shape by place: the hand over what a
    click opens or runs (menu names and items, links in details and
    tables, a form's buttons and choices, a table's column names, group
    headers, and a row's mark and arrow), the text cursor over a field.
    While an overlay is open the window now sets the shape every tick:
    ebitenui puts the arrow back only in its own update, which an
    overlay skips, so a text cursor stayed after leaving a field.
  - **Hints are fainter**, between the dim colour and the field's
    background, so they don't read as typed.

### Phase 9 — Export (done)
- **`coreframe/export`:** `Write(format, columns, rows, places)` writes
  rows in the order shown. `Rows(table, marked)` gives the marked rows,
  or every row shown when none are marked or marked is false.
- **Formats:**
  - **CSV:** a header of the names, then the texts as shown.
  - **JSON:** a list of objects, keys in the columns' order. Numbers
    are JSON numbers written as shown, so a decimal keeps its digits;
    one not written as a JSON number (as "1 234,50") is written by its
    value; an empty number is null; the rest are strings.
  - **Markdown:** a pipe table, numbers aligned right, | escaped and
    line breaks made spaces.
  - **Text:** the table as it looks: names, a rule, columns as wide as
    their widest text, numbers aligned right.
- **The dialog:** `NewDialog(formModal, table, Options)` asks in a form
  for the format, the rows (marked first when there are some), and
  where to: the clipboard, or a file. The file is the name given, or
  the options' name, with the format's extension when it has none, in
  the options' directory unless a full path or ~/ is given; it is
  written whole or not at all. `Done` reports what was done, or the
  error. The dialog starts from the last answer.
- **The example:** Sales → Export… (Ctrl+E) exports the sales to the
  clipboard or a file in the home directory, saying so in the status
  bar.
- **Tests:** every format, including quotes, pipes, line breaks, empty
  and unusual numbers and wide letters; paths; the dialog to the
  clipboard and to a file, marked rows first, the last answer, a file
  that can't be written; the example's export.

Differences from the plan:
- **The dialog uses the form modal**, so it comes with the form's keys
  and checks. An app passes the modal it already has.
- **No file picker.** The path is typed.
- **Choices became dropdowns** after a try in the window, so what can
  be picked shows. A choice shows its value and ▾; a click or Space
  opens its list under it (over it when there is no room). In the list
  ↑ ↓ Home End and letters light an option, Enter or Space or a click
  picks it, Tab picks it and goes on, Escape or a click elsewhere
  closes the list and leaves the form open. With the list shut, ← →
  and letters still pick without it.
- **Steppers stay, beside dropdowns.** `Field.Picker` is `Dropdown`
  (the default) or `Stepper`, "‹ value ›": Space and ← → step, a click
  on the left half steps back and on the right half on. The export's
  Rows and To, of two choices each, are steppers; Format a dropdown.
- **More ways to mark, in the table**, asked for after a try:
  - **Shift+click** marks from the anchor, the row last clicked or
    marked, to the row clicked; the anchor stays. **Shift with ↑ ↓,
    Page Up and Down** marks on the way.
  - **Ctrl+click** marks or unmarks a row anywhere on it, a link
    included, or every row of a group on its header. **Ctrl and a drag**
    marks the rows passed, as a drag down the marks does.
  - **The cursor on a marked row is a frame** in the accent colour, so
    the mark shows under it as soon as it is made; before, the cursor's
    colour hid it until the cursor moved on.
  - **A press on a row's mark** marks it, and **dragged** on marks the
    rows passed, or unmarks them when the first was marked.
  - **=** marks every row whose picked cell has the cursor's value.
  - **Space on a group's header** marks its rows, folded or not, or
    unmarks them when all are marked.
  - **i** inverts the marks of the rows shown; **m** shows only the
    marked rows, or all again, said in the footer.
  - A range runs over the rows as shown: headers and open rows' fields
    are passed over, and rows filtered out or folded away are not in
    it. A plain click still only picks, so marks stay until cleared.
- **The example opened apple's details at the start**: the list says
  a pick made in code as it says a click, a tick later, and once more as
  it is built. The details now open only on a click or Enter.
- **What is exported is the cells' texts as shown**, not the app's
  values, except for numbers in JSON. Long texts are whole, not cut as
  on screen. Open rows' details are not exported.

## Visible changes
- **Phase 4a, polls.** An index, discussion, detection or viewed result
  can now land while the window is blocked, under the blocked screen.
  It used to wait until the block ended. To check: block on a fetch
  while indexing, and see that the window is right when the block ends.
- **Phase 4a, the AI answer.** An answer under way keeps streaming
  under an overlay or the blocked screen, instead of pausing until they
  close. To check: ask a question, open the settings page (Ctrl+,)
  while it answers, close it, and see the answer is whole.
- **Phase 4a, the text cursor.** It shows over the theme editor's text
  boxes and the command line's input, as it already did elsewhere.

## Design notes
- **Overlays stack; panels don't.** Overlays are their own widget trees
  (`newWindowModal`) drawn over the window, and one opens on another.
  Panels share the window's grid, can be open together, and Escape
  closes them by priority. Putting panels on a stack would change which
  one Escape closes.
- **Polls.** Background work in goreview runs on goroutines and hands
  its result over a channel. Each tick, a poll on the UI goroutine does
  a non-blocking receive and applies the result. There are seven:

  | Poll | Takes | Then |
  |---|---|---|
  | `pollIndex` | the Go index | sets the footer status; navigation works |
  | `pollPull` | a fetched pull request | ends the fetch's block, swaps the review in |
  | `pollDiscussion` | threads, reviews, checks | fills the banner and the discussion panel |
  | `pollDetect` | the branch's pull request | starts using it |
  | `pollViewed` | a "viewed" mark sent to GitHub | sends the next one |
  | `pollGroups` | the agent's grouping events | fills the groups; ends grouping's block. Also fits the summary to the width each tick |
  | `pollWork` | a send or reply that finished | ends its block, runs `done` |

  `Update` calls them in three lists:
  - **Blocked:** pull, groups and work, the three whose result ends a
    block. Without them the window would stay blocked.
  - **An overlay or the command line open:** all but work.
  - **Normal:** all but work.

  The lists differ for two reasons, and neither needs to survive:
  - `pollWork` is missing outside the blocked state because work always
    blocks (`runBlocked`) and only `pollWork` ends that block. Outside a
    block there is never work to take, so running it there does
    nothing.
  - The other four were left out while blocked because nothing needed
    them there. Their results wait in the channel until the block ends,
    so nothing is lost either way.

  Running all seven always gives one list and no state rule. The cost is
  the one visible change: an index, discussion, detection or viewed
  result can land under the blocked screen. All four only update
  state, the banner or a panel. None of them blocks or unblocks, so the
  block itself is safe. Handles make that safety a rule rather than
  luck: a poll can end only its own block.

  A "runs while blocked" flag would keep today's exact behaviour: pull,
  groups and work would set it. It was dropped. Every poll author would
  have to think about it, and forgetting it on a poll that ends a block
  leaves the window blocked for good. That bug is worse than the one
  the flag prevents.
- **App, not god-object.** Today `app` holds about 70 fields and every
  panel is a method on it. The framework owns the window, overlays, Escape,
  polls, notices, theme and settings. goreview's panels hold the
  window and their own state.
- **Generic over the app's types.** Themes (phase 2) and settings
  (phase 11) both work on the app's struct, by reflection over visible
  fields, with the type as a type parameter.
- **Moves and reshapes in separate phases.** Phases 1, 3 and 4b are
  moves. Phases 2, 4a, 5, 10 and 11 reshape; 6 to 9 are new. Reshaping
  4a in place means the API comes from goreview's real code, not a
  guess.
- **Views, not data.** The framework gives a set of views: the menu
  bar, the status bar, detail modals, the table, forms and export.
  They define what an app can show without drawing its own widgets.
  The framework never sees an app's types. The app turns its data into
  the views' terms: columns of a kind, rows of values, fields of a
  form, links that name what they point to. A view the framework lacks,
  the app draws itself, as goreview draws its code view. When a second
  app wants the same view, it moves into the framework.
- **Values carry their own sorting.** A decimal from the app's own
  number type reaches the table as its text and a value to sort by, so
  the framework needs no decimal library.
- **The example app keeps the framework honest.** It grows each phase, from
  phase 3 on, so a missing piece shows while that phase is still open.

## Later
- **Built-ins as configured defaults.** Dark, light, retro and salary
  become theme entries in a defaults settings layer, which settings can
  modify or remove. This is a new feature, not part of the split, and
  it brings a behaviour change in theme files. It gets a spec of its
  own (`docs/configured-themes/spec.md`) and is scheduled on its own
  merits, before or after the gate. Things that spec has to settle,
  found in review:
  - **Palette.** The built-ins are hex literals with no palette, so
    changing `themes.dark.palette.ink` would change nothing. They need
    rewriting as palette expressions, which is design work; the pin
    test guards the result.
  - **A root for bases.** `makeTheme` starts every chain at a built-in
    Go literal, and an empty base means `themes.Names[0]`. With YAML
    built-ins, what does a chain start from, and what does `base: ""`
    mean once dark is removed? It also needs a rule for removing a
    theme that another theme uses as its base.
  - **Merge by key is new code.** When YAML decodes into an existing map
    of structs, an entry of the same name replaces the old one. Themes,
    and their `Palette` and `Colours` maps, need a merge written by
    hand.
  - **A check goes.** `validateThemes` refuses a theme named like a
    built-in. Modifying dark by name means removing that check.
  - **Two sources of defaults.** Other settings' defaults come from
    `config.Default()` in Go. Say whether the defaults layer holds
    themes only, and how the settings page's source and overridden
    columns show it.
  - **The theme editor** reads `themes.Builtin` and changes with it.
  - **Removing a theme:** `null`, a warning when the picked theme is
    gone, and a fallback that can't be removed for when none is left.
- **Theme editor.** About 1,400 lines, bound to goreview's colours.
  Once themes and settings are generic, it could split the same way:
  the framework gets the page, rows, picker and saving, and the app gives
  its rows. A phase of its own, if the second app wants it.
- **Syntax highlighting.** If the second app shows code, `syntax/` and
  its colours move into the framework.
- **A module of its own**, once a second app uses the framework.
- **Pages** with back and forward, for when modals on modals are not
  enough. A page replaces the window's content, where an overlay is
  drawn over it.
- **Nested tables** in an expanded row, with their own columns, sorting
  and marks. Groups that fold and links to a modal cover the first
  iteration.
- **Excel export.** It needs a library; the app can add it rather than
  the framework.

## Open questions
1. **Settings in the first iteration:** does the app need its own
   settings file (theme, scale, last environment), or does the
   backend's configuration cover it? Decided after the first versions;
   if it does, phase 11 moves up.

## Decisions
1. **Name: `coreframe`.** It doesn't shadow ebiten's `frame` locals,
   and it reads clearly: `coreframe.Window`, `coreframe/look`.
2. **Roles default to app expressions** (phase 2), rather than the
   framework taking over goreview's colour names.
3. **Built-ins as configured defaults** that settings can modify or
   remove: dark, light, retro and salary. This is kept as a goal, but
   moved out of phase 2 into a spec of its own (see Later). Phase 2 is
   the split alone.
4. **A firm gate before phase 4a.** Phase 4a does not start until a
   "Second app" section in this spec lists what that app needs
   (overlays, commands, settings, themes, code) and the list is
   confirmed. The phases are then trimmed to fit. Until the second app
   is relevant, the work stops after phase 3.
5. **Polls run in every state** (phase 4a), with no "runs while
   blocked" flag. See Polls under Design notes.
6. **The second app lives on a branch** of its backend's repository and
   imports this module by commit until it is split out. `coreframe`
   stays in this module for now.
7. **The framework defines the views; the app gives the data.** See
   Views, not data under Design notes.
8. **Modals before pages.** A link opens a modal, and modals stack.
   Pages wait until modals prove too little (see Later).
9. **Export as Markdown too**, beside JSON, CSV and text.
10. **Thousands of rows**, sorted and filtered in memory.
11. **The status bar is the framework's**, beside the menu bar.
12. **The menu works by keyboard** from the start: Alt and a letter,
    F10, the arrows.
13. **Expanded rows show label and value pairs,** and groups fold.
    Nested tables wait until the first versions show a need (see
    Later).

## Revision history
- 2026-12-09: First draft, from a read of the code.
- 2026-12-09: Suggested answers to the open questions.
- 2026-12-09: After review.
  - Overlays stack, but in-window panels don't. Escape runs ordered
    handlers that the app registers.
  - Phase 4 split into 4a (reshape in place) and 4b (move). A firm gate
    before phase 4.
  - Phase 2 is generic over the app's theme type, walks visible fields,
    pins the colour names, and adds chrome roles with defaults from the
    app.
  - The footer stays in the code view; the framework owns notices and
    problems.
  - One blocking API with explicit cancel. The poll change is noted as
    visible.
  - Settings get layers by app name and theme by name; phase 6
    requires phase 5.
  - The faces move in phase 3. The example app grows from phase 3 on.
  - The theme editor moves to Later.
  - The name and the other unconfirmed answers are open questions again.
- 2026-12-09: Named `coreframe`. Dark and light are configured defaults
  that can be modified or removed. Theme roles default to app
  expressions. Polls are explained, and blocks get handles.
- 2026-12-09: Retro and salary are configured defaults too. The gate
  before phase 4a is firm.
- 2026-12-09: The "runs while blocked" flag is dropped; polls run in
  every state. Work waits at the gate after phase 3 until the second
  app is relevant. No questions are open.
- 2026-12-09: Second review.
  - Phase 2 is the split alone, with nested literals. Configured
    built-ins move to Later, with the problems the review found.
  - The pin test covers the old names plus the four roles. `AddTheme`
    leaves out roles still at their default.
  - The generic constraint goes through a `Chrome()` method.
  - The blocked screen is pinned on top of the overlays, and a second
    block waits in line.
  - Phase 3's example has its own small game until phase 4b.
- 2026-12-09: Phase 1 built.
- 2026-12-09: Phase 2 built.
- 2026-12-09: Phase 3 built. Work now waits at the gate.
- 2026-12-10: The second app's first iteration is described. New phases
  for the menu bar, pages, the table, forms and export. Commands split:
  actions and the menu bar come first, the command line later. Settings
  become phase 11.
- 2026-12-10: Answers. Links open modals, and pages move to Later.
  Export adds Markdown. Thousands of rows. The status bar is the
  framework's, in phase 5 with the menu bar, which works by keyboard.
  Settings wait for the first versions.
- 2026-12-10: Expanded rows show label and value pairs; groups fold.
  Nested tables move to Later.
- 2026-12-10: "Second app" confirmed; the gate is passed.
- 2026-12-10: Phase 4a built.
- 2026-12-10: Phase 4b built.
- 2026-12-10: Phase 5 built.
- 2026-12-10: Phase 6 built.
- 2026-12-10: Phase 7 built.
- 2026-12-10: Phase 8 built.
- 2026-12-10: Phase 9 built.
- 2026-12-10: Paused after phase 9; phases 10 and 11 wait for the
  second app. `coreframe/GUIDE.md` added for apps built on the framework.
- 2026-12-11: After a review of the split and the guide: the guide
  corrected (a display and cgo are needed; the app gets a module of its
  own; the example's coverage; the table is not an overlay) and
  extended (one table per window and its keys, marks and `SetRows`,
  masking, cancellable work, themes, notices, quitting, the parts' hook
  shapes). coreframe names `(*widget.List).EntryAt`, which only the
  ebitenui fork has, so a missing `replace` stops the build. goreview's
  words taken out of framework comments.
- 2026-12-11: The parts' hooks made alike, before another module pins a
  version: the clipboard is `widgets.Kit.Clipboard`, given once, and
  parts that copy say so in the window's notices (`OnCopy`, export's
  `Copy` and the form's `Paste` are gone; `NewDialog` takes the kit).
  The menu, details, table and forms take
  `Key(key, coreframe.Modifiers)` and
  `Pointer(point, pressed, released, coreframe.Modifiers)`, and those
  that take characters `Typed(rune)`; the help page is driven by `Open`
  and `Close`. Shortcuts such as Ctrl+C arrive as `Key` with Control
  held, and with Control held a part acts only on its shortcuts: Ctrl
  with Backspace or the arrows in a form, the arrows in the table and
  Escape in details, which acted as without Control, now do nothing.
  The form's `Type(string)` and `Click` are gone. `textedit/editor`
  keeps its own. A failed copy is a passing notice, not a problem: a
  problem stays, and would hide every notice after it.
- 2026-12-11: Masking on the way out: `table.Cell` and `detail.Field`
  take an `Out` text that copying and export write instead of what is
  on screen, so a value can be read in full and leave masked.
