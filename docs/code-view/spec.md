# Code view

Code to read, and changes to code, in any app: coloured, numbered, folded,
changes marked, lines explained, and the function or type around a line
named.

**Status:** phase 1 done. Phases 2 to 8 planned, none started.

## Goal
1. **First:** codegrasp views and browses code with this component, and
   extends it for what is about reviewing. Its `codeview/` shrinks to that
   layer.
2. **Second:** productmanager uses the same component to explain what needs to
   be done, as notes on the lines it concerns, and to show what was changed,
   in place of the raw diff text it shows today.

**The rule:** this component is the authority on viewing and browsing code.
What both reading and reviewing need is written here, once. An app that has
to write such a thing again, as selection or scrolling, has found something
missing here, and it is added here.

## Non-goals
- Editing code, or applying a change.
- What a review means: which changes are checked, where notes are stored, a
  change's identity, groups, pull requests. Apps add these through the
  extension points of phase 5.
- Running git. Apps give a diff's text, or a text before and after.
- Finding definitions and references. The component says which name was
  pressed; the app knows where it leads.
- Three-way diffs and merge conflicts.
- Wrapping long lines. The view scrolls across, as now.

## Assumptions and constraints
- productmanager's Code page already uses `code.View`, `syntax/units` and
  `tree`. `SetText`, `Pick`, `Picked`, `OnPick`, `OnMenu`, `Find` and `Next`
  keep working as they do; what is new is off until asked for.
- codegrasp keeps its checks and notes in `.git/grasp/` by a hash of each
  change. The hash stays in codegrasp and must not change, or users lose
  their checks.
- codegrasp looks and works as it does now, apart from what a phase says.
- Only the rows on show are drawn, so a long file costs what is seen of it.
- Each app pins pixframe by commit: pixframe is pushed before an app's half of
  a phase is committed.

## Phases

### [x] Phase 1: source to read
`syntax`, `syntax/units`, `code`, its recipe kind and `recipes/code`, a tab in
the example, the guide. See "As built" below.

### [ ] Phase 2: one copy of the colouring and the units
- codegrasp uses pixframe's `syntax`; its own, the same source, is deleted.
- `syntax/units` gains what codegrasp's `scope/` has beyond it: the lines worth
  keeping around a range (`Around`), and the way of finding units given by
  name, for apps with settings per file type.
- `scope/` keeps only codegrasp's settings and patterns, over `units`.
- **Check:** `scope`'s tests pass unchanged in what they expect.

### [ ] Phase 3: changes shown
- **`diff/`**, new, plain data with no widget: files, lines and their kind;
  `Parse` of a unified diff; `Between(before, after)` of two texts, for a
  change that isn't in git, such as one proposed; `Changes`, the runs of
  changed lines; the words changed within a line.
  - It reads diffs of whole files, as codegrasp asks git for, and those with a
    few lines around each change. Lines left out show as a gap that can't be
    opened.
- **`code`** is built on rows, a row being a line, a fold or a gap. `SetText`
  is a file with no changes; `SetDiff(file)` shows one with them.
  - Added and removed lines coloured, changed words stronger, both line
    numbers.
  - Unchanged code folded, keeping what `units.Around` gives or a number of
    lines. A press opens a fold; an action opens or folds all.
  - The next and previous change, one of them in focus.
- The recipe's options gain a diff: a file holding one, or a file before and
  after.

### [ ] Phase 4: reading and finding one's way
- **Text selected by letter**, beside lines picked: `select` is `lines`, the
  default, or `text`.
- **Names:** the one under the mouse tinted; `OnHover` asks the app whether it
  leads somewhere, `OnNavigate` tells of a Ctrl+click. `Mark` highlights where
  one landed.
- **Places:** `Place` and `Restore`, and a history of them, back and forward,
  across files.
- **A margin** beside the code, its lines in runs, as for blame.
- **Bold and italic** kinds, and a size that follows `widgets.Zoom`.

### [ ] Phase 5: side by side, notes, and room for the app's own
- **Side by side**, falling back to one column where the width or the file
  doesn't suit it.
- **Notes**, simple ones: text of the app's under a line, or at the top of the
  file: a label, a summary, a body that opens, and the lines it is about, with
  a bar beside them. `NextNote` goes through them in the order given, so an
  app can lead a reader through an explanation.
- **Extension points**, for what the component doesn't know of:
  - **Own rows:** the app puts rows under a line, and draws them and takes
    their presses itself. The component places and scrolls them.
  - **Decoration:** the app draws behind a line or beside it, in room it asks
    for, and can fade a line's code.
  - **First refusal:** the app sees a press or a key before the component
    does, and can take it.
- **What was pressed:** `OnMenu` gains the change, the note, the side and the
  selection.
- The example uses each extension point, so they are shown to work without
  codegrasp.

### [ ] Phase 6: codegrasp on it
- `codeview.CodeView` becomes a layer over `code.View`, its own API kept where
  it can be, so `cmd/grasp` changes little.
- **Goes:** drawing code and line numbers, scrolling, diff colours, changed
  words, folds, side by side, selection, search, hover and presses on names,
  the blame margin, back and forward.
- **Stays:** checkboxes and the fading of what is checked, group bars, range
  notes, old notes and threads, the header, the footer, the review's keys and
  the context menu.
- `diff/` keeps only running git.
- **Check:** `codeview`'s tests of what goes are moved to pixframe, the rest
  pass; any dropped is listed in the report with why. The user compares the
  two by eye: unified, split, browsing, blame, threads, every built-in theme.

### [ ] Phase 7: files beside the code
- **`code/browser/`**, a part with a recipe kind: a tree of files beside the
  view. It is given a folder or an `fs.FS`, a list of changed files, or both.
  Changed files carry a sign: added, changed, gone.
  - Files open into their functions and types, as productmanager's do.
  - The file shown and the folders open are its `State`.
- codegrasp's browse tree and productmanager's Code page move to it.
  codegrasp's history, marks and outline panes stay its own, in the tree's
  place when on show.
- `recipes/code` becomes a folder to browse.

### [ ] Phase 8: productmanager explains and shows
- **What was changed:** the "What changed" window shows the changed files and
  their diffs in the browser. The spread over folders stays above.
- **What needs to be done:** where a plan's step or a proposal names code, the
  app shows that code with a note on its lines, one after another. A proposed
  text can show as a change, with `diff.Between`.
- The agent's reply must give a file, lines and their text for a note. They
  are found again by their text, as `question.Place.Find` does; one that isn't
  found says so rather than pointing at the wrong lines.
- Its spec has "Reviewing diffs line by line" as a non-goal. That stays true:
  changes are read, not checked off. The wording is updated to say so.

## Design notes
- **The diff display belongs here**, not in codegrasp: productmanager shows
  changes too. This replaces phase 1's decision to leave codegrasp's view
  where it was.
- **One view, not two.** A plain file is a file with no changes, so
  selection, finding, notes and the margin are written once.
- **Data in, events out,** first: the app sets a file, notes and a margin by
  plain values, and gets funcs called. The extension points are for what that
  can't say, and are extras beside the options, never the only way to a thing
  every app wants.
- **Actions, not keys.** What the view does is a list of named actions. It
  reads only the moving, copying and picking keys it has now.
- **Two forms of note:** the simple one here and codegrasp's richer ones as
  its own rows. codegrasp may use the simple one later where it fits.
- **Colours** are a struct with a colour for each use, worked out from
  `look.Theme` when left out. codegrasp fills it from its themes, and
  productmanager needs to set nothing.
- **Built beside, then swapped.** codegrasp keeps its view until phase 6, so
  it works after every phase before it.
- `code/browser` is apart from `code`, as an app may want the view alone.

## Risks
- **The extension points are an API to keep.** They are settled in phase 5
  against what codegrasp's checkboxes, group bars and threads need, before
  phase 6 depends on them.
- **Many small behaviours** of `codeview` are known only from its code and
  tests. Porting its tests first, in phases 3 to 5, is the guard.

## Open questions
None block phase 2.
- **Phase 7:** should codegrasp's list of changed files be the browser's tree
  too, or stay as it is? Suggested: stay. It groups by package and by what
  changes do, which is about reviewing.
- **Phase 8:** where does an explanation show in productmanager: on the Code
  page, or in a window over the plan? To settle when it can be tried.

## As built: phase 1
- `syntax` and `syntax/units` came from codegrasp, without what was about
  changes and reviews. They know nothing of any widget.
- **Read only.** A text is written in `textedit/editor`.
- **Lines, not letters, are picked.** What is asked about code is about
  lines; Ctrl+C copies them.
- **Colours** are chosen here, a set for light pages and one for dark, each
  checked to be readable on the themes. An app can give its own.
- **chroma** colours what isn't Go or JSON. It is pure Go.
- **Limits:** a file over 256 KB is shown plain. A letter is drawn as wide as
  `x`, so double-width letters overlap.

## Revision history
- v1: phase 1, `code` as a small view beside codegrasp's own.
- v2 (2026-12-30): the component is to replace codegrasp's view and to serve
  productmanager; phases 2 to 8 added.
- v3 (2026-12-30): codegrasp extends the component instead of giving up its
  view whole: extension points in phase 5, a review layer kept in phase 6. The
  component is the authority on viewing and browsing code.
