# coreframe for a game's editor — Living Spec

## Goal
A game's configuration editor moves onto coreframe. The editor runs in
a window of its own, on `coreframe.Window`, and uses the framework's
parts: the status bar, notices, Escape, blocks, the help page, details,
tables and charts, and the command line once the framework has it. In
return the framework takes the editor's generic parts that every app can
use: an editable property grid with layers and comparison, a crash guard,
an automatic UI scale, save and undo as actions, and its dialogs.

The editor is the framework's third app, after goreview and the payroll
monitor (see docs/window-framework/spec.md, "Second app"). Its host is
generic already: a window with a menu, tabs, a left pane and a work area,
into which about eighteen editor tabs plug. That makes it a good test of
the framework, and its best parts a good source for it.

## Non-goals
- Moving the editor's game-specific parts: its canvas and camera, map
  painting, tool palette, sprite preview, tile grid, mod layers, and its
  graph view (until a second app wants a graph).
- Rewriting the editor at once. It moves in steps, each leaving it
  working as before.
- Hosting the editor inside the game's own window. The editor gets a
  window of its own; a game that offers it launches that window.
- Changing goreview's behaviour, beyond what it gains from the new parts
  (settings on the property grid, the crash guard, the UI scale).

## Assumptions & constraints
- coreframe imports nothing of goreview's. Outside the standard library
  it needs ebiten, the ebitenui fork, go-text, the clipboard library, and
  `golang.org/x/image` and `x/exp`; none of goreview's own (chroma,
  `x/tools`).
- Both apps pin the same branch of the ebitenui fork, the editor at an
  older commit. The editor moves to the framework's commit before it
  runs on the framework. A dependency's `replace` is not used by those
  who import it, so each app keeps its own `replace` of the fork.
- The editor draws with a proportional font at a density-aware UI scale.
  coreframe ships Go Mono only, and some parts measure text by the width
  of "x" (`detail`, `textedit` so far).
- The editor reads input through an input library and a modal capture of
  its own; coreframe reads keys directly, and the top overlay open takes
  them all.
- The editor has its own window entry point today: an ebiten game that
  wraps the editor host. That wrapper is where the framework goes in.
- The framework stays free of the apps' types: apps give data, the
  framework gives views and behaviour (window-framework, decision 7).
- No app is named in the framework's code or docs.

## Phases
From phase 1 the framework has a repository of its own: a phase is a
commit there, and a commit in goreview where goreview changes with it.
The editor's side, where there is one, is its own work in its
repository. Phase 3 is a gate, as the second app's was.

1. **A repository of its own.** ✅ coreframe leaves goreview for
   `github.com/wolfgarnet/pixframe`, renamed **pixframe**:
   - **The new repository.** `git subtree split --prefix=coreframe`
     keeps its history. On top of it, one commit: a `go.mod` (module
     `github.com/wolfgarnet/pixframe`, Go 1.26, the ebitenui `replace`),
     the root package renamed to `pixframe`, its imports changed, and the
     standalone test dropped, as a repository of its own can't reach
     into goreview by accident. `GUIDE.md`, the window-framework spec and
     this spec move with it; it gets a `CLAUDE.md` of its own (commands,
     conventions, ebitenui pitfalls, living specs) and a short README.
     It builds, vets and tests on its own, the example too. Created
     public on GitHub and pushed, it resolves by commit:
     `go mod download -json github.com/wolfgarnet/pixframe@<commit>`.
   - **goreview's commit.** `coreframe/` goes; goreview requires
     pixframe pinned by commit, as the fork is, and keeps its own
     ebitenui `replace`. Every import and `coreframe.` qualifier
     changes. Its `CLAUDE.md` says how to bump pixframe, and that a local
     `go.work` pointing at `../pixframe` tries a change before it is
     pushed, never committed. The moved specs leave a one-line pointer.
   - **The guide's "Getting it"** says how an app pins pixframe, and what
     an app pinning goreview for coreframe changes: its imports, its
     `require`, and its ebitenui `replace`.

   As built: the history came over whole (42 commits). pixframe requires
   the same versions of ebiten, the clipboard library and the rest as
   goreview, so the move changes nothing else; `go mod tidy` alone would
   have pulled newer ones. The window-framework and charts specs moved
   too. goreview's check that colours come from the theme no longer
   reaches the framework's folders: pixframe checks `look` and `markdown`
   itself (`colours_test.go`). The guide names no app; it says what kinds
   of app use which parts.
2. **Faces of the app's choosing.** ✅ The kit carries the faces an app
   draws with: a text face, and a monospaced one for code and columns.
   Go Mono stays the default for both, so goreview is unchanged. Every
   part measures the text it draws rather than "x"; the text editor and
   aligned columns keep the monospaced face. `fonts.Missing` checks any
   face's source.

   As built: `Kit.Text` and `Kit.Mono`, read through `TextFace()` and
   `MonoFace()`; unset, Go Mono, `Text` at `widgets.TextSize` and `Mono`
   at `Text`'s size. Every constructor dropped its face argument
   (`table.New(kit, columns)`); a part in another face is made with a
   copy of the kit. `WrapWords` wraps at a width in a face. Monospaced:
   the table (its columns are sized by counting characters), a form's
   typed fields, the help page's keys and the colour picker; the rest
   draw in the text face. `fonts.MissingFrom(font, text)` checks an
   app's own font. The example draws its text in Go's proportional
   face. `Window.Face` stays: the window is not made with a kit.
3. **The editor runs on the window — gate.** The editor's entry point
   runs it in `coreframe.Window`: its UI as the window's, its update as
   `OnUpdate`, its keys through `TakesKeys` and the window's Escape. It
   looks and acts as before. Its side: moving to the framework's ebitenui
   commit, and one rule for who owns a key (see Design notes). Then a
   "Third app" section in this spec lists what the editor needs next,
   and phases 4–8 are trimmed to fit and confirmed.

   Tried, and undone (2026-12-17): the third app would be
   pixelmaster's game configuration editor (`./game config-editor`, and
   the launcher's "Game Configuration"). It ran in the window, its tests
   passing, keeping its loop, its UI and its keys: the window ran it in
   `OnUpdate`, drew it in `OnDraw`, and owned quitting. That replaced
   only the editor's quit question and close-button handling, about 30
   lines; every part inside stayed the editor's, so the move was undone
   in pixelmaster until it pays. The window kept four additions from it,
   general to any app:
   - `OnDraw`: what the app draws itself, under the UI, for an app
     whose UI is its own.
   - `LayoutScreen`: for a host that hands the game the screen's device
     pixels, as the editor's crash guard does; `Scale` stays the density.
   - `EscapeStays`: for an app whose own parts take Escape where the
     window can't see them.
   - The close button is handed back when the run ends, for a launcher
     that outlives the window.

   Not yet built: the editor on the window in pixelmaster, with its fork
   moved to the framework's commit (73145df to c36f4c4, which the trial
   needed no change for).
4. **Crash guard and UI scale.** The window recovers a panic in the
   app's update or draw: it shows a crash screen with where to find the
   report, and writes the report (stacks, build, recent log lines the
   app hands it). The UI scale follows the monitor unless the app sets
   one, and the window opens at a size that reads well. goreview gets
   both.

   Split (2026-12-18): the crash guard first, in the framework alone;
   the UI scale later, with a plan of its own. Every part is built at
   the kit's scale once, so a scale that follows the monitor rebuilds
   them all as the window moves: the editor's way (a density read at
   each layout, faces made again at it, a resize swept through every
   part) reaches every package. goreview takes either when asked.

   **The crash guard** (`crash/`, and the window), after the editor's:
   - `crash.Recover(where, onCrash)`, deferred at a goroutine's root:
     the first panic of the process writes a report and trips a latch
     (`Crashed()`, `Last()`); later ones are only consequences.
   - The report: when, where, the panic, Go and the platform, the
     app's context (`SetContext(key, value)`), the app's own sections
     (`AddSection(title, write)`: its build, its recent log), the
     panicking goroutine's stack, then every goroutine's. Written to
     `SetDirectory`'s folder, the newest ten kept; with none, or when
     it can't be, to stderr.
   - `window.GuardCrashes()` turns the guard on: a panic in the
     window's update or draw, the app's included, or any goroutine's
     recovered by `crash.Recover`, puts up the crash screen in place of
     the app. Off by default, so an app's tests still see a panic.
   - The crash screen: plain colours and Go Mono, nothing of the theme
     or the app's widgets, which may be what broke. What happened, and
     where the report is; Quit, or Escape, ends the run with a
     `*crash.Error`, so the program exits non-zero naming the report.
   - Example: View → Crash on purpose.

   As built ✅ (the crash guard): as planned. The report's first lines
   say Go and the platform; the app's build is a section of its own, as
   the framework has no build stamp. `Window.CrashLines` gives what the
   screen says, for tests. A crash in the drawing shows from the next
   frame; in the update, from the next tick. Not seen on screen yet.

   **Following the monitor's density** (phase 4b, built ✅):
   - What it is: apps set `Scale` to the monitor's device factor (2 on
     Retina, 1.5 at Windows' 150%) once, at the start. A window dragged
     to a monitor of another factor keeps the old one: the right size,
     but blurred or jagged. Following it keeps the window sharp. Sizes,
     in points, don't change: a bigger window or monitor still shows
     more. Zoom, the editor's other scale (the user's 1×, 2×, 3×, or
     one picked by the monitor's size), shows less, bigger: not built
     until an app asks; it would ride on the same plumbing.
   - Opt-in. By default the scale stays what the app gave, as today. An
     app that never opts in changes nothing.
   - Where the work is: every part keeps a copy of the kit and reads
     `kit.Scale` (about 130 places, while drawing or when built); parts
     built of ebitenui widgets fix paddings, spacing and button images
     at the scale when built. Faces are shared already: the kit holds
     pointers, so a face made again at the new size reaches every part
     that holds the pointer.
   - The design: a `widgets.Scaling`, shared by pointer through every
     copy of a kit: the scale, the faces, and who to tell of a change.
     Parts read the scale through `kit.Factor()` (the Scaling's, or
     `Scale` without one), so what they draw by hand follows at once.
     Parts built of widgets register a rescale with the Scaling and put
     their paddings and images right when it changes; parts that measure
     and keep it (column widths, line heights) measure again. The window,
     told to follow (`window.Follow(scaling)`), reads the monitor's
     factor at each layout and, when it changes, sets the Scaling: the
     faces are made again at the new size (the app gives how,
     `Scaling.Faces`), then the parts are told.
   - Rebuilding the app at the new scale instead was weighed and left:
     every part's state (a table's sort and filter, an open form) would
     have to be carried across, and every overlay and key taker the old
     parts registered taken out of the window.
   - Phases, each a commit:
     1. The plumbing and the window: `Scaling`, `kit.Factor()` in every
        part that draws by hand, the window following the monitor, its
        own blocked screen, question and crash screen; tests that a
        change reaches them.
     2. The parts built of widgets: widgets/ (lists, buttons, cards,
        tabs, panes, scrolls, segmented, dock), then menu, status,
        modals, forms, dialogs (files, export, columns), help, panels,
        dropdown, sheet, undocked viewers. Each rescales without losing
        what it shows or holds.
     3. The example follows (View → Follow the monitor's density, on by
        default there), the guide, and a test that rescales the whole
        example at once.
   - Risks: an ebitenui widget whose size can't be set after it is built
     would have to be built again in place, as the editor does for a few;
     a part missed shows at the old scale until rebuilt, so phase 3's
     whole-example test is the net. Monitor changes can't be tested
     without a second monitor: the tests set the factor by hand.

   Phase 4b-1 as built ✅: `widgets.Scaling` (`NewScaling(scale,
   faces)`, `Set`, `OnRescale`, which gives what stops it), `Kit.Scaling`
   and `Kit.Factor()`; every read of the kit's scale in the parts became
   `Factor()` (104 places), so what they draw by hand follows, and what
   they fix when built takes the scale of the moment, for phase 2 to put
   right. A kit with a Scaling and no faces of its own draws with the
   Scaling's, or Go Mono at the scale. `window.Follow(scaling)` reads the
   monitor's device factor at each layout (`LayoutScreen` too); with no
   monitor to ask, the scale stays. The window's question takes the
   Scaling; its blocked screen reads `Scale` as it draws, and its crash
   screen makes its face again when the scale changed. Faces are made
   again in place: a part holding the pointer draws with the new.

   Phase 4b-2 as built ✅: sizes given to ebitenui are pointers it keeps
   (insets, a handle's least size) or options applied to a layout kept
   (spacing), so a part keeps them and they are put right in place; no
   change to the fork. The kit gives them (`Insets`, `InsetsSimple`,
   `Pixels`, `RowLayout`, `GridLayout`, `Background`, `ButtonLook`, and
   `Keep` for the rest), each held weakly through `weak`, so what is let
   go is let go. Moved onto them: widgets (cards, title rows, flat
   buttons, chips, strips, the over layout, the segmented switch, tabs,
   tooltips, scrolls, side panes, sections, property rows, the slider and
   list styles), the dropdown, help and guide, the chart dialog, panels
   (their edges, title bar, and place and size, kept in points) and the
   dock, the sheet's colour picker. The window lays its UI out again
   after a change, modals and the parts outside the tree their own. An
   ebitenui text keeps its measure while its label and face pointer stay,
   and the face is made again in place: `Relayout` has each text, and
   each button's, measure again. Undocked viewers follow their own
   monitor when the app's window follows (`Follow` in the hello). Not
   followed, as ebitenui copies them: a text area's padding (the help
   and guide pages) and a resizable panel's scroll handle's least size.
   Tests: each part built at one scale is about twice the size at twice
   it; sizes given; what is let go is let go; a panel keeps its place in
   points; a viewer follows when the app does.

   Phase 4b-3 as built ✅: the example follows, on by default, with View
   → Follow the monitor's density to turn it off and on
   (`window.Follow(nil)` stops; `Following()` says which). Its own sizes
   moved onto the kit's. The whole-example test found what phase 2 had
   missed: `Relayout` went down only through `*widget.Container`, so
   nothing inside a resizable pane or a scroll measured again; it now
   goes through anything that holds children, and ebitenui's scroll
   container. The resizable panes and `textedit/editor` took their
   scale only when built: they have `Rescale`, which the app calls from
   a `Keep`. A modal never opened has texts with no face yet; they are
   passed by. Tests: the whole example at twice its scale is about twice
   the size, its menu bar, status bar and content, and every part in it
   (checked by hand once, part by part); the toggle; the panes and the
   editor rescaled.
5. **The command line.** Window-framework phase 10, resumed and shaped
   by both apps: providers the app registers (actions, records, fields,
   files), each with its own sections, fuzzy matching and recent entries;
   picking modes as goreview's "Move to group…" uses. The editor finds
   any record or field across its tabs from one box.

   **Plan** (confirmed 2026-12-18): goreview's command line, about 800
   lines in its `cmd/goreview`, moves into `palette/`, beside the
   matching it already uses.
   - Drawn by hand, as goreview's is: a box over the window shaded, the
     query on top, the matches under it in sections. It follows the scale
     through `Factor()`.
   - The app gives data: actions, as a func giving what makes sense now;
     sources, named sections giving entries for the query, a slow one
     saying when its results came so the list is built again without the
     selection moving; and a file for recent entries, so one remembered
     comes back while it still exists.
   - The framework gives the behaviour: eight entries a section and
     "… N more", which opens the rest; arrows, Page Up and Down, Enter,
     Escape, Backspace out of a section opened in full; a click, the
     wheel, a press outside to close; labels cut to fit; a detail line
     for the entry selected; Shift Shift and Ctrl+P open it, with what
     was last typed selected; a picking mode, as "Move to group…".
   - Phases, each a commit:
     1. The box: actions, recent entries, sections, keys, mouse, opening.
        Tests, the guide, the example's actions in it.
     2. Sources, at once and slow; the detail line; picking. The example
        gets a source of fruit and "Move to a basket…".
     3. goreview moves onto it, keeping grep, files, symbols and settings
        as its sources. A change in goreview's repository: confirmed on
        its own before it starts.
   - The editor's use, a record or field across its tabs, is a source,
     when the editor moves onto the framework.

   Phase 5-1 as built ✅: the box is `command/`, not `palette/`:
   `palette` keeps a test that holds it to the standard library, so the
   box, which needs ebiten, the window and the editor, is a package of
   its own that uses it. `command.New(kit, window, Options{Actions,
   Placeholder, RecentPath})` and `Register()` (Shift Shift, Ctrl+P);
   sections Recent and Actions, eight each and "… N more"; keys, mouse,
   labels cut to fit (`Fit`, for sources to come), recent entries saved
   whole through `atomicfile`. It draws by hand in the kit's `Mono`
   face, so it follows the scale, and its query box is rescaled with a
   `Keep`. `Selected` and `RunSelected` drive it from a test. New in
   `menu`: `Actions(menus)`, the menus as actions, a submenu's by its
   name ("Fruit: cherry"). The example's command line lists its menus;
   View → Find an action… opens it too. Ported from goreview with its
   tests: the double tap, label fitting. As goreview's, a page's move
   wraps round a list shorter than a page.

   Phase 5-2 as built ✅: `Options.Sources`, each `Source{Name, Entries,
   Recall, Lead, Closed}`; `Refresh` for a slow one, the selection kept;
   entries a source gives are left out of its section while under
   Recent. Entries gained `Detail` (a row under the list, kept while any
   entry has one), `Stay` and `ShowAll`, which goreview's settings need
   ("Show all settings", a value set without closing). Picks are
   general: `Pick{Heading, Entries, Back}`, stacked, so goreview's
   setting edit is a pick with `Back`, and "Move to group…" one
   without; `Picking()` and `Expanded()` for a source to ask. The
   example lists its fruit as a source (recalled when recent, a detail
   each) and moves the fruit picked to a basket by a pick, a new one by
   the name typed; it leaves its Fruit submenu out of the actions, as
   the source lists them.
6. **The property grid.** An editable sheet of typed rows, non-modal,
   beside `detail` (read-only) and `form` (modal):
   - rows of a kind (text, number, duration, choice, yes/no, list,
     colour, suggestion), each checked as typed and when done;
   - sections that fold, a help line for the row under the pointer, a
     box that finds a row, and an unsaved mark on a row edited;
   - layers: a row left unset shows what it falls back to and where
     from, with Override and Reset;
   - comparison: two records side by side, rows paired by key, the
     ones that differ marked.
   goreview's settings page and setting modal move onto it, with its
   layers (user, repository, private, this run); this is window-framework
   phase 11's settings, reshaped.
7. **Save, undo and dialogs.** Save, undo and redo as actions with their
   usual keys, run on what is on show and said to be impossible when it
   can't; a yes/no confirm; a file chooser, which the export dialog uses
   too.
8. **Smaller parts, as asked.** Panels that float, fold into a dock and
   are remembered between runs, only when an app asks for it. The easy
   ones were built ahead, in phase 0.

### Third app: what the editor needs next
Found by the trial of phase 3, a look at the editor, not a phase built. The editor is large (its shell and parts about 27,000
lines, its tabs more) and already has its own version of most of what
phases 4–8 offer: a crash guard and a UI scale that follows the monitor
(its `window` package), Ctrl+S, Ctrl+Z and Ctrl+Y on the tab on show, a
property grid with layers and comparison (which `sheet/` followed), file
dialogs, floating panels and docks. For the editor those phases are
swaps, worth it only where they take code out of it. What it needs:

1. **Its notices shown.** The window's `Notices` aren't drawn: the
   editor has its own status line (`Report`). Nothing posts to them yet;
   once a framework part does, the app forwards them. App side, small.
2. **One kind of dialog.** The window's question and the editor's
   modals are two systems in two looks. Its dialogs moving onto the
   window's overlays is phase 7's "dialogs", and then the editor's keys
   must ask `TakesKeys` (the rule for who owns a key).
3. **One theme.** `look.Theme` is filled from the editor's theme in the
   app, nine colours for the question. Any framework part the editor
   takes needs all of it: a full mapping, kept in the app.
4. **Previews undocked.** Its sprite preview (`RenderingWindow`) is a
   floating window inside the editor. With undock's frames in the app's
   own kinds it can be an OS window beside the editor, and a map or
   game view after it. Needs `undock.Serve` first in the game's `main`,
   whose subcommands then serve viewers too.
5. **The crash guard and the scale, for the other apps.** The editor's
   are the models for phase 4; it keeps its own until the framework's
   do what they do.

Proposed, not confirmed: phase 4 takes the editor's crash guard and scale
into the framework; phase 5 (the command line) waits for an app to ask;
phases 6 and 8 are done (`sheet/`, `panel/`), and phase 7's dialogs are
(`files/`), and undo and redo (`history/`, 2026-12-23), asked for by
pixelmaster's board game editor; new work is
the editor's previews undocked (4 above), then its dialogs on the window
(2 and 3).

Built ahead of the phases, before the split:

0. **Easy parts.** ✅ A dropdown (`dropdown`): a button reading
   "Side: Any ▼" that opens its choices beneath it, or above where more
   fit, by keys, typing and mouse; one popup registered on the window
   shows whichever is open. A segmented switch (`widgets.Segmented`) for
   two to four choices seen at once. The colour picker moves from
   goreview into the framework (`widgets.ColourPicker`) and offers the
   colours in use as swatches beside the palette's; goreview's theme
   editor passes it the colours of its rows.

## Design notes
- **Module path.** The rename to pixframe changes every import, so it
  rides with the split: apps change their pin and their imports once.
  The guide says what an app pinning goreview for the framework changes.
- **Two repositories.** A framework change is a commit in pixframe,
  pushed, then a pin bump in goreview, as the ebitenui fork is bumped.
  While working, an uncommitted `go.work` points goreview at
  `../pixframe`; goreview's commands keep `GOWORK=off`, so what is
  committed builds against what is pinned.
- **Who owns a key.** While a coreframe overlay is open it has every
  key; the app's input library must not act then. The app asks the
  window (`TopOverlay`, `TakesKeys`) before its own bindings run, and
  registers its text fields as key takers. The editor's own modal
  windows stay its own until phase 7 replaces them with the framework's.
- **Faces.** A proportional face changes what lines up by spaces: the
  overview's columns, the help page's keys. Parts that align columns
  keep the monospaced face or draw each column at its own x.
- **The crash report's contents** stay the app's: the framework gives
  the screen, the recovery and a place to write, the app adds its build
  stamp and log lines.
- **Recent entries** keep reading goreview's present store format when
  the command line moves (window-framework, phase 10 note).
- **The property grid's layers** generalise goreview's settings files:
  the framework knows layers by name and order, the app reads and writes
  them.

## Open questions
1. **A proportional font built in?** Ship one family (with its licence)
   so apps get a good text face for nothing, or leave the text face to
   each app with Go Mono as the default?
2. **Versions.** Pin pixframe by commit only, as the fork is, or tag
   it (`v0.x.y`) once the other apps depend on it?
3. **The payroll app's pin.** It moves to the new module in its own
   time; does phase 1 wait for it, or does the guide's note do?
4. **UI scale.** One `Scale` looked enough in the trial: the editor
   lays out in device pixels itself (`LayoutScreen`) and sets `Scale` to
   its density, UI scale times device factor, at each layout. Not seen
   on screen.
5. **A licence.** pixframe is public; goreview has no licence file and
   the ebitenui fork is MIT. Which licence, if any?

## Decisions
- The editor runs in a window of its own, built on `coreframe.Window`,
  not inside the game's window.
- The framework takes the editor's generic parts; game-specific parts
  stay with the game.
- The framework is named **pixframe** (phase 1): the frame apps are
  built on, of the same family as the game; read as `pixframe.Window`;
  no local is called that. It replaces appframe.
- The kit carries the faces, and constructors take none: one place
  says how an app looks, and the apps changed their calls once, with
  their imports.
- pixframe is a repository of its own, `github.com/wolfgarnet/pixframe`,
  public, not a module nested in goreview: its import path names no app.
- A gate after phase 3: the phases after it are trimmed to what the
  editor then asks for.

## Revision history
- v1 (2026-12-12): goal, phases and design, from a review of the
  editor's host and tabs.
- v2 (2026-12-13): the module is named appframe, renamed in phase 1.
- v3 (2026-12-13): the easy parts of phase 8 built ahead, as phase 0:
  dropdown, segmented switch, colours in use in the colour picker.
- v4 (2026-12-13): the framework is named pixframe and gets a repository
  of its own, `github.com/wolfgarnet/pixframe`; phase 1 rewritten for
  it.
- v5 (2026-12-13): phase 1 built; the spec moved here from goreview. A
  licence is an open question.
- v6 (2026-12-13): phase 2 built: faces in the kit, constructors without
  them, the table monospaced.
- v7 (2026-12-17): phase 3 tried and undone in pixelmaster: the window
  only wrapped the editor. The window keeps `OnDraw`, `LayoutScreen`,
  `EscapeStays` and the close button handed back. "Third app" records
  what the trial found.
- v8 (2026-12-18): phase 4 split: the crash guard built (`crash/`,
  `GuardCrashes`); the UI scale waits for a plan of its own.
- v9 (2026-12-18): plan for phase 4b, following the monitor's density,
  opt-in; zoom left until asked.
- v10 (2026-12-18): phase 4b-1 built: `Scaling`, `Factor`, the window
  following.
- v11 (2026-12-18): phase 4b-2 built: the parts built of widgets follow.
- v12 (2026-12-18): phase 4b-3 built: the example follows; `Relayout`
  reaches through wrappers; panes and the editor rescale.
- v13 (2026-12-18): plan for phase 5, the command line, in three.
- v14 (2026-12-18): phase 5-1 built: the box, in `command/`.
- v15 (2026-12-18): phase 5-2 built: sources, the detail line, picks.
