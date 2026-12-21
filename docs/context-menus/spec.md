# Context menus: actions on what was right-clicked

Status: **phases 1–2 done**. Phases wait for confirmation.

## Goal
A right click on a row opens a small menu beside the mouse, with what
can be done to that row, and only that: on a container's file, "View
the file" and "Save the file as…"; on a folder, "Put a file here…" and
what else fits a folder. The menu is the recipe's to fill, from the
part's actions by their own names, as the menu bar is; an app made from
parts alone gets one without Go. (Asked for 2026-12-21, for the dev
container's browser.)

## Non-goals
- Actions that know which row they run on. The click moves the cursor
  to the row first, and the actions run on the cursor, as they do from
  the menu bar and the command line.
- Names other than the actions' own: the menu shows the framework's
  names, as the bar and the command line do (decided 2026-12-21).
- Greying out or hiding items in the bar and the command line: they
  stay as they are; only the context menu leaves out what doesn't
  apply. See Later.
- Context menus in text, charts or forms.

## Design notes

### The pop-up (`menu`)
- `menu.Popup` opens a list of `menu.Item`s at a point, kept inside the
  window: below and right of it, or above or left where there is no
  room. Submenus and separators as the bar's.
- It is the bar's list: drawn, sized and driven by the same code (the
  bar's lists move to a type both use), so it looks and works the same:
  arrows, Enter, an item's underlined letter, Escape; a click on an
  item runs it; a click anywhere else, or a right click, closes it, and
  that click does nothing else.
- An overlay, as an open menu is: it takes every key and click until
  it closes. One at a time; opening the bar closes it.

### Right-click on rows (`tree`, `table`)
- `tree.Tree` and `table.Table` get `OnContext func(row *tree.Row,
  point image.Point)` (the table's with its row). A right press on a
  row moves the cursor to it, as a left press does, then calls it with
  where the mouse is. Not on the column names or empty space.
- From the keys: the Menu key, or Shift+F10, calls it on the cursor's
  row, the point by the row's name, so a context menu needs no mouse.
  These are the tree's own keys, as its arrows are, not the app's.
- Nil, the default, and a right click does nothing, as now.

### Actions that apply (`pixframe.Action`)
- `Action` gets `Applies func() bool`: whether it has something to do
  now, on the cursor's row. Nil, the default, is always. A context
  menu leaves out an item whose action doesn't apply as it opens, and
  a separator with nothing left on one side of it.
- So one list in the recipe makes a file's menu and a folder's: the
  part says what fits each, not the recipe. A menu with nothing left
  doesn't open.

### Parts that have one (`recipe`)
- A part says it can show one by `recipe.Contextual`: `OnContext(open
  func(point image.Point))`, which it calls when one of its rows is
  right-clicked. The image browser does so for its files; a sourced
  table for its rows.
- The recipe fills it, per part:
  ```json
  "context": [
    { "part": "files", "actions": [
      "files:View the file", "files:Save the file as…", "files:Put a file here…",
      "-", "files:Copy the file's path", "files:Read the folders again"
    ]}
  ]
  ```
  An item is an action as the bar's menus name it, `"part:Action"`, or
  `"-"`; shown by its own name, its key beside it.
- `pixframe check` says what is wrong as it does for menus: a part not
  there, an action the part hasn't, a part that can't show one.
- A part with no `context` has no context menu; right clicks do nothing.

### The image browser (`imagefs/browser`)
- `OnContext` for the files: right-click on a file, a folder or a link,
  in an image or a container. The side (layers, mounts) has none.
- The actions already act on the cursor's row; they now say where they
  apply:

  | Action | Applies on |
  |---|---|
  | View the file, Save the file as… | a file, or a link that leads to one |
  | Put a file here… | a folder `putInto` allows, or a file or link in one; links on the way followed as far as the folders read show |
  | Copy the file's path | any row |
  | Back | when a link was followed |
  | Read the folders again | a container shown |
  | Image details / Container details, Close | something shown |
  | Show the image up to the layer, Show only what the layer changed | an image shown |

  With the example recipe above, a file in `/home/dev/work` gets View,
  Save, Put here, Copy its path and Read again; a folder there gets Put
  here, Copy its path and Read again; a file in `/home/dev/repos` gets
  View, Save, Copy and Read again.

### Tests
- `menu.Popup`: placed inside the window at its edges; keys, a click on
  an item, a click outside, Escape. Driven by `Pointer`, `Key` and
  `Typed`, as the bar's tests are; no window run.
- `tree` and `table`: a right press moves the cursor and calls
  `OnContext` with the row; none on the names; Shift+F10 on the cursor.
- `recipe`: a recipe's `context` built into the part's menu, items
  that don't apply left out with their spare separators, and each
  problem `check` reports.
- The browser: each action's `Applies` on a file, a folder, a link to
  each, in and out of `putInto`; a right click on a file opens its
  menu, and running "View the file" from it views the file clicked; a
  folder's menu has no View or Save.
- The example gets a context menu, so building it shows it alone.

## Phases
- [x] **Phase 1 — The pop-up and right clicks.** `menu.Popup`, the
  bar's lists shared; `OnContext` on `tree` and `table`, the Menu key
  and Shift+F10. Tested; GUIDE.
- [x] **Phase 2 — In recipes.** `Action.Applies`; `context` in the
  recipe, items that don't apply left out; `recipe.Contextual`; the
  image browser's files, its actions saying where they apply, and the
  sourced table; check, schema, describe; the example. Tested; GUIDE.

### Phase 1, as done
- The bar's lists (sizes, places, drawing, picking by letter, hovering,
  submenus) are a type, `lists`, the bar and `Popup` both hold; the
  bar's own tests pass unchanged.
- `Popup.Open(items, point, area, byKeyboard)`: the area is passed, the
  window's bounds, so the pop-up needs no window to be placed and
  tested. Separators at the ends or two together are left out, and an
  empty menu doesn't open: phase 2 leaves items out, and needn't tidy.
- In the pop-up, ← at the first level does nothing (the bar's goes to
  the menu before); F10 and the Menu key close it.
- `OnContext` is told after the cursor moved and `OnCursor` was told,
  so a part reads its cursor's row as usual. In a table, a right press
  also picks the column pressed, as a left press does.
- The bar's F10 now ignores Shift+F10, which is the context menu's.
- `ContextPress(point)` is exported on both, as `Pointer` is, for
  tests.
- The example's context menu waits for phase 2, where a recipe fills
  it.

### Phase 2, as done
- `Action.Applies`, and `Applicable()` that reads nil as yes.
- The recipe's `context` is checked with the recipe (a part not there
  or given two, no actions, another part's action) and when the app is
  built (an action the part hasn't, a part that isn't `Contextual`).
  The items are worked out each time the menu opens, from the actions
  the part offers then.
- The menu opens with nothing picked, by the mouse or the keys alike;
  ↓ picks the first.
- The browser: a row that only says something ("Reading…", "Not read:
  …") opens none. A container's link whose target's folder isn't read
  yet counts as leading to a file, and a folder on the way to where a
  file would be put as allowed: the action, run, reads and says.
  Reading folders to decide what a menu offers would make it wait.
- The sourced table got a Copy action (the cell picked, or the row), as
  a context menu is little use on a table with only Export….
- `recipes/images` has a context menu (View, Save, Copy the path,
  Back); its test right-clicks a folder and a file. The example's
  sales table has one of its own, made in Go.

## Decisions
- The framework's action names, not names of the recipe's
  (2026-12-21).
- A folder's menu is a folder's, a file's a file's: each action says
  where it applies, and the menu leaves out the rest (2026-12-21).
- The cursor moves to the row right-clicked, and actions run on the
  cursor: no new kind of action, and every action already written works
  from the menu (decided 2026-12-21, in planning).

## Open questions
- None.

## Later
- The bar and the command line using `Applies`: greyed in the bar,
  left out of the command line.
- Context menus on the side's rows (a mount, a layer).

## Revision history
- v1 (2026-12-21): planned.
- v2 (2026-12-21): the framework's names; a folder's menu its own, by
  `Action.Applies`.
- v3 (2026-12-21): phase 1 done.
- v4 (2026-12-21): phase 2 done.
