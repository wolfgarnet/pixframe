# Building on coreframe

coreframe is a window framework for desktop tools in Go: a window that
runs the loop, a menu bar and a status bar, modals, tables of typed rows,
forms, export, a help page, themes and keys. It is built on ebiten and a
fork of ebitenui. goreview is its first app; this guide is for the next
ones.

The guide ships inside the module, so an app reads the version it
builds against:

```bash
less "$(go list -m -f '{{.Dir}}' github.com/wolfgarnet/goreview)/coreframe/GUIDE.md"
```

## Where to learn

In this order:

1. **This guide:** how the window works, how to use each part, and how
   to tell a framework feature from an app feature.
2. **`coreframe/example/main.go`:** the smallest app on the framework.
   It uses every part, in under 600 lines. Start a new app by copying its
   shape, not by reading goreview.
3. **`go doc`:** every exported name has a comment saying what it is
   and why. `go doc github.com/wolfgarnet/goreview/coreframe/table`.
4. **The tests** beside each package: they drive every part without a
   window, and show the calls in use.
5. **`docs/window-framework/spec.md`** in the goreview repository: why
   things are as they are, phase by phase, with what changed after each
   was tried. Read it before proposing a change to the framework.

## Getting it

- Pin goreview by commit:
  `go get github.com/wolfgarnet/goreview@<commit>`.
- **Copy the ebitenui `replace` line from goreview's `go.mod`** into the
  app's. A `replace` doesn't carry over to modules that depend on
  goreview; without it the app builds against upstream ebitenui and
  fails or misbehaves.
- When bumping the pin, read `git log <old>..<new> -- coreframe` and the
  spec's revision history first. The API is young and changes when an
  app needs it to.
- Import only `coreframe/...`. The rest of goreview is goreview's.
- To try a framework change before it is pushed, point the app at a
  local checkout with a `go.work` or a `replace`. Never commit either.

## How the window works

`coreframe.Window` is the ebiten game. Set its fields, add the parts,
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

It draws the UI, the overlays over it, the blocked screen over them, and
the theme's effect over everything.

**Overlays** (`AddOverlay`) are modals: the menu when open, the help
page, detail modals, forms. Their order is fixed by the order added, not
by the order they open: the top one open takes the input. Add one that
opens from another after it. A good order: menu bar, help, the app's
own, table, forms, details last.

**Typing:** `TakesKeys()` says whether a text box has the keys. Key
takers (`AddKeyTaker`) add to it; a table typing its filter is one.
Single-letter keys must check it.

**Escape** closes one thing per press, by the handlers' order of
registration. With nothing left to close, Escape twice quits.

**Blocks** stop all input while work runs that must finish first.
`RunBlocked(message, task, done)` runs `task` in the background and
`done` on the UI goroutine. For more control, `Block(message, options)`
returns a handle that only `EndBlock(handle)` ends; `BlockOptions` give
what Escape (cancel) and Enter (let it run aside) do. Work that needn't
stop the window runs in a goroutine and reports through a poll instead.

**Notices** (`window.Notices`) are a passing message and a problem that
stays until fixed. The status bar shows them.

**The mouse cursor** is set by place: an overlay's `Cursor` and
`TextBox`, and `AddCursor` for the window under them. Give the hand to
what a click opens or runs.

**Threads:** everything that touches the UI runs on the UI goroutine,
in `Update`. Background work never touches widgets; it sends its result
on a channel that a poll reads.

## Building an app

The shape, from the example:

```go
theme := look.Live(&palette)           // widgets follow a theme switch
kit := widgets.Kit{Theme: &theme, Scale: scale}
plain, err := fonts.Face(0, 14*scale)
face := text.Face(plain)
window := &coreframe.Window{Theme: &theme, Face: &face, Scale: scale}

menus := menu.New(kit, &face, menuList)  // root grid: menu bar,
status := status.New(kit, &face)          // content, status bar
status.Notices = &window.Notices
window.UI = &ebitenui.UI{Container: root}

menus.Register(window)                   // overlays, in order
helpPage.Register(window)
sales.Register(window)                   // a table
forms.Register(window)
details.Register(window)

ebiten.RunGame(window)
```

Build the whole app in a constructor that returns it without running
it, as `newExample` does, so tests can build it.

## The parts

**Actions and menus** (`coreframe.Action`, `menu`): an action is a name,
a key to show and a func. Menus hold actions, submenus and separators;
`&` in a name marks its Alt letter. Showing a key in a menu doesn't bind
it: bind it with an opener, or in the part that owns it.

**Status bar** (`status`): `Left` is the app's state, `Right` a quiet
hint; a notice or problem replaces `Left` while it shows.

**Help page** (`help`): sections of keys and what they do. `Register`
binds ? and F1. Keep it in step with the keys; it is how people learn
them.

**Details** (`detail`): a title and sections of label and value pairs; a
value can be a `Link{Kind, ID}`. The framework never fetches: following
a link calls `OnLink(link)`, and the app shows what it found with
`Show(detail)`, at once or when a background query is done. Each opens on
top; Escape goes back one.

**Tables** (`table`): columns of a `Kind` (text, date, time, integer,
decimal, float, ID) and rows of cells. A cell is its text as shown plus
a number or time to sort and add by. `DecimalCell(shown, value)` keeps
the app's own decimal type out of the framework: the app writes the
text, the framework sorts by the float. A column with `Link` makes its
cells links (`LinkID` when the shown text is shortened); `Sum` totals it
per group. `Row.Detail` gives the fields a row shows when opened, asked
only then. Sorting, filtering, grouping, folding, marking and copying
need no app code; the app reads `Shown()` and `Marked()`.

**Forms** (`form`): fields of a kind (text, date, ID, integer, decimal,
choice) with a label, hint, default, whether needed, and the app's own
`Check`. `Form.Check` checks fields against each other. Choices are a
`Dropdown` by default, or a `Stepper` for two or three known by heart.
`Open(form, submit)`: submit gets checked `Values` after the form has
closed, so it can start a query or open details.

**Export** (`export`): `NewDialog(formModal, table, Options)` asks for
the format (CSV, JSON, Markdown, text), the rows (marked or all shown)
and where to (clipboard or a file). `Write` does it without the dialog.
`Options.Copy` is the clipboard, so tests can fake it.

**Smaller parts:** `keys` (shortcuts by physical key, characters as
typed), `clip` (the clipboard), `look` (themes, colours, effects),
`widgets` (house-style lists, buttons, tooltips, resizable panes),
`markdown` (Markdown as coloured text), `palette` (fuzzy matching),
`textedit` (multi-line text), `atomicfile` (files written whole or not
at all), `notice`, `fonts`.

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
  instead.
- **A `List` asks for the height of every entry.** Wrap it in
  `widgets.FixedHeight`.
- **The UI's update doesn't run while an overlay is open,** so widgets
  under a modal don't see input, and ebitenui doesn't reset the cursor.
  The window handles the cursor; anything else that must run every tick
  is a poll.
- **Never block the UI goroutine** on I/O or a query. Use `RunBlocked`
  or a goroutine and a poll.

## Testing an app

- Build the app with its constructor, never `RunGame`.
- Drive it through the parts' own methods, as people do: `Key`,
  `Typed`, `Pointer`, `Click`, `Submit`, `OpenMenu`; and
  `window.Update()` for a whole tick.
- Fonts load in tests (`fonts.Face`); nothing needs a screen.
- Never touch the real clipboard: give `Copy` and `Paste` fakes.
- Background work: wait for it by calling `window.Update()` until
  `Working()` is false.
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
3. **Bring it to the goreview repository** as a change to coreframe:
   small work as one commit, larger work as a phase in
   `docs/window-framework/spec.md`. It comes with tests, and the example
   uses it, so building the example shows it works alone.
4. **Bump the pin** in the app and remove the workaround.

A framework change must not break goreview: run goreview's tests, and
keep `coreframe` free of goreview's own packages (`standalone_test.go`
fails otherwise).

## Conventions

The framework follows goreview's conventions (its `CLAUDE.md`): real
words for names, one-word receivers, the type repeated on every
parameter, errors wrapped with `%w`, comments that say why, testify and
table-driven tests. An app may keep its own, but code sent to the
framework follows these.
