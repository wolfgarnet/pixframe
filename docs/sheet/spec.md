# Property sheets and the side pane

Status: **all phases done**. Phases wait for confirmation.

## Goal
An app edits an object's settings in place, beside what they describe:
a grid of names and values, each value edited where it is shown, typed
as forms are, checked as it is typed, and marked while it differs from
what was saved. Settings that belong together fold into groups; a list
of like things grows and shrinks; a value can be left to a lower layer
and say what it inherits. Around it, a side pane gives every tool's
left column the same frame: a header with a title, a count and actions,
sections that fold, and rows of a name and a control.

Taken from Pixel Master Pro's editor (`client/editor/sheet/`,
`sidePane.go`, `section.go`, `propertyRow.go`, `sheetHeader.go`), and
its specs `docs/sheet-redesign/` and `docs/side-pane/`. Rewritten on
pixframe's kit, theme and forms, and made to know nothing of the app:
no game, no layers of its own, no files.

## Non-goals
- Reading and writing the app's data. The sheet gives values and takes
  them; the app maps them to its records, as it does a form's.
- Undo across the sheet. A field undoes its typing as a form's does;
  undoing committed values is the app's, if it wants it.
- Comparing two records side by side (see Later).
- A sheet in a modal: that is a form.

## Design notes

### Two parts
- **The side pane** (`widgets`): ebitenui containers in the house
  style, for any widgets. `kit.SidePane(Pane{Title, Count, Actions})`,
  its `Body` scrolling under the header and an optional footer.
  `kit.Section(title, body)` folds, with a count on its heading
  ("FILTERS · 3"); a folded one takes its heading's height.
  `kit.PropertyRow(label, control)` is a name in a fixed column, muted,
  and the control filling the rest, so the controls of rows line up.
- **The sheet** (`sheet`): drawn by pixframe, as the table is, so every
  row, cell and field is its own to place, mark and test. It is a widget
  that goes in a pane, a section or the work area; it reads the mouse and,
  while focused, the keys.

### Rows
- `sheet.Row{Name, Label, Kind, Value, Choices, Description, Hint,
  Check, Required, ReadOnly}` — the form's field, as a row. `Name` is
  how the app knows it; in a group, the row's path is the group's name,
  a dot, and its own ("shop.opens").
- **Kinds:** the form's (`Text`, `Integer`, `Decimal`, `Date`, `ID`,
  `Choice`, `Checklist`), and the sheet's own: `Toggle` (yes or no, a
  switch), `Colour` (the colour picker, in a modal), `Duration` ("20s",
  "1m30s"), `Slider` (a number between `Min` and `Max`, dragged or
  typed), `Group` (rows of its own, folding) and `List` (groups made
  from a template, added and removed).
- **Values** are text, as a form's are: `Values()` gives every row's,
  by path, with the form's typed getters (`Integer`, `Decimal`, `Date`,
  `Picked`). `Set(path, value)` changes one from outside without
  calling back.
- `OnChange(path, value)` is called when a value is committed: Enter or
  a click away from a field, a choice picked, a toggle flipped, a
  slider let go. Not while typing. A committed value is the app's at
  once: there is no Apply; the marks say what isn't saved yet.

### From Go structs (phase 5)
- `sheet.From(&value)` makes the rows from a struct's exported fields,
  and writes each value committed back into its field, so the app's data
  is what the sheet shows. `Reload()` reads the fields again after the
  app changed them.
- A field's type gives the row's kind: `string` text, the integers
  `Integer`, the floats `Decimal`, `bool` `Toggle`, `time.Time` `Date`,
  `time.Duration` `Duration`, `color.Color` `Colour`, a struct `Group`,
  a slice of structs `List`, a slice of strings with choices
  `Checklist`.
- A tag says the rest: `sheet:"Opens at,hint=09:00,min=0,max=100,choices=EUR|DKK,required,readonly"`,
  and `desc:"…"` the description. `sheet:"-"` leaves a field out. A
  field with no tag is labelled from its name ("OpensAt" → "Opens at").
- A type it can't show is an error from `From`, naming the field, not a
  row left out quietly.

### Editing in place
- A click on a value, or Enter on the row marked, opens its editor in
  the cell: a field for typed kinds; a list under the cell for a
  choice, as the form's dropdown; a checklist the same; a toggle flips
  at once; a colour opens the picker over the window.
- Enter or a click elsewhere commits; Escape puts back what was there.
  Tab commits and opens the next row that is typed in, Shift+Tab the one
  before, round again.
- What is typed is checked as the form checks it (`form.Check`, the
  row's `Check`). A wrong value stays in its field, with the problem
  under the row, until it is right or Escape puts the old one back.
- The keys, when no field is open: ↑ ↓ mark a row, ← → fold and unfold
  a group, Enter edits, space flips a toggle, Home and End, page up and
  down.

### Marks
- **Modified:** a row whose value differs from its baseline, the value
  it was given or last saved at, has a bar at its edge and a dot after
  its name. Edited back, it is no longer marked. `Modified()` lists the
  paths, for the window's `Unsaved`; `MarkSaved()` makes the values
  the baseline.
- **Unset and fallback:** a row may be empty; `Fallback` says what the
  app uses then, shown muted as "Not set · 20s".
- **Inherited:** `Inherits{From, Value}` makes a row stand over a lower
  layer: unset, it shows the value inherited, muted, and where from,
  with Override; set, it says it is its own, with Reset, which empties
  it.
- **The help line:** the marked or hovered row's description and what
  its value is ("a whole number from 0 to 100"), at the sheet's foot,
  so names can stay short.

### Groups and lists
- A `Group` row is a heading with a fold marker and, folded, a summary
  ("4 settings"; "3 items" for a list). Groups start folded unless
  `Open`. Folds stay as the user left them, and `State` gives them to
  keep between runs.
- A `List` row holds items made from its `Template` rows. "+ Add" at its
  end adds one; each item's heading has "×" to remove it, asked first
  when the item has values. `Label(item)` names an item's heading from
  its values ("Market · North").
- **Find:** a field at the sheet's head; typing narrows the rows to
  names containing it, groups opened to show them.

### Example
A "Shop" sheet in the work area, beside the table: the shop's name,
when it opens (a duration), its currency (a choice), the discount (a
slider), whether it is open (a toggle), its colour, and a list of
markets, each a group of name, city and stall count. Its unsaved
values join the notes in the window's `Unsaved`; File → Save shop
settings marks them saved. The side pane's pages move into
`SidePane`, `Section` and `PropertyRow`.

## Phases
- [x] **Phase 1 — The side pane.** `SidePane` (header, count, actions,
  scrolling body, footer), `Section` (folding, count), `PropertyRow`.
  The example's side pane in them. Tests, `GUIDE.md`.
- [x] **Phase 2 — The sheet.** Rows of the form's kinds and `Toggle`,
  edited in place; checks, Tab, the keys, scrolling; modified marks,
  `MarkSaved`, `Values`, `Set`, `OnChange`; the help line. The
  example's Shop sheet, its unsaved values asked about on quitting.
- [x] **Phase 3 — Groups, lists and find.** `Group` and `List`, folds
  kept, add and remove, item labels; the find field.
- [x] **Phase 4 — Richer values.** `Colour`, `Duration`, `Slider`;
  `Fallback`; `Inherits` with Override and Reset; hints of kind and
  bounds in the help line.
- [x] **Phase 5 — From Go structs.** `From`, kinds from types, tags,
  written back, `Reload`. The example's Shop sheet made from its struct.

## Decisions
- Values are text, as a form's, so the sheet and forms share kinds and
  checks; the app converts, as it does now, or `From` does.
- Sheets also from Go structs (decided 2026-12-15).
- A committed value is the app's at once, written into its struct when
  bound to one; no Apply and Revert (decided 2026-12-15).
- Phase 1: `kit.SidePane(title)`, `SetCount`, `AddAction`, `SetBody`,
  `ScrollingBody`, `SetFooter`. The fork's containers can't change
  their layout, so the pane's rows are a grid made again inside it when
  the footer or body comes or goes. A body that scrolls is a new
  `kit.Scroll(column)`: the wheel, and a bar dragged or pressed, shown
  only when needed; it asks for little height so it takes what is left.
  `kit.Column()` stacks with the pane's gap. `Section` folds by taking
  its body out; its marker is "▼"/"►" before the title in capitals.
  `PropertyNameWidth` is 92, before scaling. No switch under the header
  (Pixel Master's has one): tabs in the body do that. The example's side
  pane is titled Market, counts the fruit, has About, and its Plants
  page is two sections, the chips and three property rows.
- Phase 2: the sheet is drawn by hand, as the table is. A press in it
  gives it the keys (`Register` makes it a key taker, so the table and
  the window's letters wait); a press outside or Escape lets them go.
  Escape closes one thing a press: a list, a field (put back), then the
  keys. Losing the keys commits a field, or puts back a wrong value,
  as nothing would show its problem. A character on a typed row opens
  its field afresh, as a spreadsheet does; on a choice it picks the next
  choice with that letter. ↑ ↓ in a field keep the value and move. A
  checklist's ticks are told one by one. The names' column is as wide
  as the longest name, within `PropertyNameWidth` and two fifths of the
  sheet. In code: `Rows`, `SetRows`, `Value`, `Mark`, `Marked`,
  `Editing`, `Field`, `Problem`, `Activate`, `Escape`, `Help`,
  `Scroll`, `Focus`. The example's Shop sheet is a fourth view beside
  Table, Chart and Live; File → Save shop settings marks it saved.
- Phase 3: a list's items are its `Rows`, each a group (its kind
  needn't be set), and the list's value is its count, so `Modified`
  sees items added and removed, and `OnChange` is told the count. Items
  added are open; rows added are modified until saved. An item's path
  is its place, renumbered when one goes. Delete on an item's heading
  removes it as its "×" does. A find opens the groups it shows without
  changing their folds, shows all of a group whose name it has, and
  hides "+ Add"; Ctrl+F or a click starts it, Enter or ↓ goes to the
  rows, Escape clears it. A folded group carries the modified mark of
  what is in it. In code: `Add`, `Remove`, `SetOpen`, `IsOpen`,
  `State`, `Restore`, `Find`, `Query`, `Finding`, `StartFind`, `Shown`.
  The example's Shop has a Contact group and a list of markets; its
  checklist became the days it opens.
- Phase 4: `Row` gains `Min`, `Max`, `Step`, `Fallback` and
  `Inherits *Inherited{From, Value}`. A colour's picker is the sheet's
  own overlay, registered with it; Enter keeps the colour, Escape puts
  it back, and a character typed on a colour row starts a hex value. A
  slider's number has as many decimals as its step ("2.5" → "3.0" for
  a step of 0.5); ← → on a slider move it rather than fold. `Min` and
  `Max` bound integers and decimals too. Delete empties a row with a
  fallback or an inherited value; Override edits from the value
  inherited (a toggle flips from it). In code: `Override`, `Reset`,
  `Picking`, `Picker`, `KeepColour`, `Sliding`, `Slide`, `Release`.
  The example's Shop has a slider for its discount, VAT inherited from
  the country, a delivery time with a fallback, the colour of its signs,
  and a receipt line with a fallback.
- Phase 5: `From(kit, &value)`, as a sheet needs a kit. Names are the
  fields' own, so paths read `Contact.Phone`. Tags gained `kind` (a
  string checked as another kind, so it can be empty and inherit),
  `item` (a list's items named after a noun and their first text
  field) and `slider`; `color.NRGBA` is a colour as `color.Color` is.
  With a fallback, a number's zero reads as not set. A value too large
  for its field (300 in an `int8`) is a problem under its row; bounds
  are said before it. `Set` doesn't write back: it is the app's own
  change. `Inherit(path, inherited)` gives a row what it inherits,
  since a tag can't. `Reload` keeps baselines by path, so rows the app
  added are modified. The example's Shop is made from its
  `shopSettings` struct, its VAT inheriting from the country's.
- The sheet is drawn by pixframe; the side pane is ebitenui containers,
  since it holds any widget.

## Open questions
- None yet.

## Later
- Comparing two records: one pinned beside the other, differing rows
  marked.
- Several objects selected at once, rows they disagree on shown as
  mixed.

## Revision history
- v1 (2026-12-15): planned, from Pixel Master Pro's editor.
- v2 (2026-12-15): from Go structs, as phase 5; values are the app's
  once committed.
- v3 (2026-12-15): phase 1 done; `Scroll` and `Column` added.
- v4 (2026-12-15): phase 2 done.
- v5 (2026-12-16): phase 3 done.
- v6 (2026-12-16): phase 4 done.
- v7 (2026-12-16): phase 5 done.
