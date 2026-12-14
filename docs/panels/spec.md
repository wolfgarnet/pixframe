# Floating panels and the dock

Status: **phase 4 done**. All phases done. Phases wait for confirmation.

## Goal
Small windows that float over the app without blocking it: a status or
a preview the user wants in view while working, as a check of what is
being edited, or totals of what is shown. The user drags a panel where
it suits, puts it away in a dock along the bottom of an area, where its
chip can keep saying how things stand, and brings it back where it was
with a click. The app says whether a panel has anything to show; the
user says where it goes and whether it is put away; the app keeps that
between runs if it wants.

Taken from Pixel Master Pro's editor (`client/editor/floatingPanel.go`,
`dock.go`, its `docs/dockable-panels/spec.md`), rewritten on pixframe's
kit and theme, and made to know nothing of the app.

## Non-goals
- Docking panels into a side pane, or into each other as tabs or splits
  (see Later).
- Modal windows: those are overlays and `WindowModal`, as now.
- Storing anything: the framework gives a panel's state and takes it
  back; the app writes it where it keeps its settings.

## Design notes

### Package
A new package `panel`: a `Panel` and a `Dock`. They hold state and tie
to the `pixframe.Window`, more than the plain widgets in `widgets` do.

### A panel
- `panel.New(kit, window, Options{Name, Title, Width})`: a title bar the
  mouse drags it by, and a body (`Content()`) the app fills. Width is
  fixed (before scaling); the height follows the body (`Fit` after a
  change).
- It is an ebitenui window over the window's UI, so it draws over the
  app, takes clicks before what is under it, and freezes, as the rest
  does, while an overlay is open.
- **Wanted and put away.** `Show` and `Hide` are the app's: whether the
  panel has anything to say. Putting it away is the user's. On screen =
  wanted and not put away; a chip in the dock = wanted and put away.
  An app shows a tab's panels with the tab by `Show` and `Hide`.
- **Place.** `Place(point)` is the app's default, once it knows where
  its content is; after that the panel stays where the user drags it.
  A panel is kept inside the window when the window shrinks, its title
  bar always reachable.
- **What is under it.** Parts that read the mouse themselves (the table,
  charts, the live graph) would react under a panel. The window learns
  what covers it: `Window.AddCover(Cover)`, and
  `Window.Covered(point)`; the table, `chart` and `live` leave covered
  points alone, unless a drag started on them. Panels and docks add
  themselves. `live.View.Covered` stays, for strips, and goes through
  the same check.

### The dock
- `panel.NewDock(kit, window, area func() image.Rectangle)`: a strip of
  chips pinned to the bottom-left of an area, a margin in: the app's
  content, or a tab's page. On screen only while it holds a chip.
- `panel.SetDock(dock)` gives the panel a "–" in its title bar that puts
  it away. A chip reads "▴ Title", or the panel's `ChipLabel` func when
  set, as "Check · ✓ fine", so a panel put away still says how things
  stand. A click on the chip brings it back where it was.
- A panel with no dock has no "–" and is never put away.

### Kept between runs
- `State{PutAway bool; Moved bool; X, Y int}`: put away or not, and
  where the user dragged it, in window units before scaling, so a
  change of scale keeps it in the same place.
- `Restore(state)` before the panel is first shown; `OnChange(state)`
  when the user puts it away, brings it back or ends a drag (not every
  frame of one). Only a place the user dragged to is given: the app's
  own `Place` stays its default, so another window size still gets a
  sensible one. A place restored is kept inside the window.

### Resizing (phase 4)
- `Options.Resizable`: the user drags a panel's edges and corners. Until
  then, and in a panel that isn't resizable, the width is fixed and the
  height follows the body.
- A panel smaller than its body scrolls it. A smallest size keeps the
  title bar and a line of the body.
- The edges light up under the mouse, with resize cursors: pixframe's
  `Cursor` gains the up-down and diagonal shapes ebiten has.
- The size is kept with the place in `State`, in window units.
- Try ebitenui's `Resizeable` window first; build it by hand if it doesn't
  fit.

### Example
A "Totals" panel over the sales table: the sum of the rows shown, which
follows the filter. Its chip reads "Totals · 12 345". It keeps its state
in memory for the run, as an app would keep it in its settings.

## Phases
- [x] **Phase 1 — Floating panels.** `Panel`: title bar, dragging,
  body, `Show`/`Hide`, `Place`, `Fit`, kept inside the window.
  `Window.AddCover`/`Covered`; the table, `chart` and `live` leave
  covered points alone. The example's Totals panel, shown with the
  table. Tests, `GUIDE.md`.
- [x] **Phase 2 — The dock.** `Dock`, `SetDock`, the "–" button,
  chips with `ChipLabel`, back where it was. The example docks Totals.
- [x] **Phase 3 — Kept between runs.** `State`, `Restore`, `OnChange`;
  the example keeps it for the run.
- [x] **Phase 4 — Resizing.** `Options.Resizable`, edges and corners
  dragged, the body scrolling, resize cursors, the size kept in `State`.
  The example's Totals panel is resizable.

## Decisions
- Its own package, `panel`.
- Phase 1: a panel is an ebitenui `Window` added to the window's UI
  when shown and closed when hidden; a poll puts it up once the UI is
  set, and keeps it inside the window. The edge goes round the body;
  the title bar is set off by its own colour (`Raised`).
- Phase 1: `table.Table` gained `Covered`, as `live.View` has, so the
  chart's own table, made without a window, gets the window's covers
  from the chart.
- Phase 2: the dock is an ebitenui `Window` with no title bar, pinned by
  a poll each tick, and covering what is under it. Its chips are made
  again only when their labels or panels change. A panel tells its dock
  at once when shown, hidden, put away or brought back, so a chip and
  its panel never show together. Panels and chips are in the order
  `SetDock` was called. In code: `SetPutAway`, `PutAway`, `ChipLabel`,
  `Dock.Docked`, `Dock.Chips`, `Dock.Rect`.
- Phase 3: `Place` is ignored once the user has a place (dragged or
  restored), so the app needn't ask first. A drag that ends where it
  began, as a click on the title or its "–", tells nothing; nor does a
  move made by the window shrinking. A panel restored as put away but
  given no dock shows, having nowhere else to be. `State()` gives the
  state at any time.
- Phase 4: built by hand. ebitenui's `Resizeable` takes only the right
  and bottom edges, a fixed 6 pixels, with no corners, no light and no
  diagonal cursor. The top isn't an edge: it is the title bar, which
  moves the panel. The bands are inside the panel's edge, which is as
  wide as a band in a resizable panel, so a press there doesn't reach
  the body or its scrollbar. Input is read in the panel's poll while no
  overlay or block is up. `AddCover` takes a `pixframe.Cover` with an
  optional `Cursor`, as `Overlay` has. The fork gained the two diagonal
  cursor names, so `Cursor` has the corners.
- The app gives the dock its area; the framework doesn't know tabs.
- Places are kept in window units before scaling.

## Open questions
- None yet.

## Later
- Docking into a side pane, and panels into each other as tabs and
  splits, as an IDE does: a tree of splits and tabs, drop targets shown
  while dragging, layouts kept. A spec of its own, once a side pane
  exists to dock into.

## Revision history
- v1 (2026-12-14): planned, from Pixel Master Pro's editor.
- v2 (2026-12-14): phase 4, resizing, added; docking into panes moved to
  Later. Storing stays the app's: the framework knows no app's files.
- v3 (2026-12-14): phase 1 done. `Covered` added to the table too.
- v4 (2026-12-14): phase 2 done as planned.
- v5 (2026-12-14): phase 3 done; `Place` gives way to the user's place.
- v6 (2026-12-14): phase 4 done, by hand; no top edge; `Cover` with a
  cursor; the fork's diagonal cursors.
