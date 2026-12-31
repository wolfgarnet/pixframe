# Code view

Code to read, and changes to code, in any app: coloured, numbered, folded,
changes marked, lines explained, and the function or type around a line
named.

**Status:** done, all nine phases, and snippets after them.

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
  extension points of phase 6.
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
- **Whole files only.** A diff with a few lines around each change can't be
  coloured or folded rightly, as a side put together from it joins lines that
  aren't neighbours. Apps ask git for whole files, or give both texts.
- Each app pins pixframe by commit: pixframe is pushed before an app's half of
  a phase is committed.

## Phases

### [x] Phase 1: source to read
`syntax`, `syntax/units`, `code`, its recipe kind and `recipes/code`, a tab in
the example, the guide. See "As built" below.

### [x] Phase 2: one copy of the colouring and the units
- codegrasp uses pixframe's `syntax`; its own, the same source, is deleted.
- `syntax/units` gains what codegrasp's `scope/` has beyond it: the lines worth
  keeping around a range (`Around`), and the way of finding units given by
  name, for apps with settings per file type.
- `scope/` keeps only codegrasp's settings and patterns, over `units`.
- **Check:** `scope`'s tests pass unchanged in what they expect.
- **Built:**
  - `units.Way`, `WayOf`, `WayFor` and `EnclosingBy`: the way given by name.
    `Enclosing` and `Outline` are as they were.
  - `units.NewFinder(way, source, limits).Around(first, last)`: the source is
    read once for all of a file's changes. A limit left out is the default.
  - `units.GoSymbol` and `FindGoSymbol`, not planned: finding a Go
    declaration by name is about reading, so it came along.
  - codegrasp's `syntax/` is deleted, and `scope/` is `scope.go`: file types,
    settings, and which side of a change is read. `scope.Kind` is
    `units.Way`, with its own `Auto` and `Lines`.
  - Not planned: the newer pixframe has a theme colour, `warning`.
    codegrasp's follows `modifiedMarker`, the colour its warnings have.

### [x] Phase 3: changes shown
- **`diff/`**, new, plain data with no widget: files, lines and their kind;
  `Parse` of a unified diff of whole files, which says so when given a short
  one; `Between(before, after)` of two texts, for a file git doesn't know or a
  change only proposed; `Changes`, the runs of changed lines; the words
  changed within a line.
  - `Between` and the changed words have a limit to their work, as codegrasp's
    `wordBudget`: past it, a file is all removed and all added, and words are
    not marked.
- **A line has a side.** In public a line is a side, old or new, and its
  0-based number in that side's text. `Pick`, `Picked`, `OnPick`, `LineAt` and
  `Text` keep their form and are about the new side; what is about the old one
  is asked for beside them. Rows, and places in the diff, stay inside.
- **Rows have two sides from the start,** and what is picked, found or marked
  knows its side, though one column is all that is drawn until phase 5. A row
  is a pair of lines or a fold. `SetText` is a file with no changes;
  `SetDiff(file, options)` shows one with them.
  - Added and removed lines coloured, changed words stronger, both line
    numbers.
- **Folding:** the options hold the lines to keep, as ranges on either side,
  and the least worth folding. Left out, `units.Around` is asked for each
  change on both sides, with a number of lines around it. The language can be
  given too. codegrasp's `scope` goes on working out its own ranges, from its
  settings by file type.
  - A press opens a fold; an action opens or folds all.
- **Scrolling by parts of a row,** gliding to where it goes, as codegrasp
  scrolls.
- The next and previous change, one of them in focus.
- **State:** the folds opened and the place.
- The recipe's options gain a diff file, or a file before and after. Of a diff
  of several files, `show` names the one shown; the first when left out.
- **Built:**
  - `diff/`: `Parse`, `Between`, `Changes`, `Words`, and `File.Text(side)`, a
    side put together. `Parse` reads other tools' diffs too, and counts a
    hunk's lines, so a removed line can't be taken for a header.
  - A short diff is told by what it leaves out before or between its changes.
    Lines left out after the last one can't be told from the diff, so the
    file ends early there.
  - Past its limit, 1500 lines added and removed, `Between` keeps the common
    start and end, and makes the rest one change: better than the whole file.
  - `code` is on rows. For the old side: `PickOn`, `PickedOn`, `OnPickOld`,
    `LineOn`, `RevealOn`, `TextOn`, and `Match.Side`. Picking stays on the
    side it began on. `Text`, of a change, is the new side.
  - `DiffOptions`: `Language`, `Keep`, `MinFold`, and `ColourMaxBytes`, not
    planned, as codegrasp has it as a setting.
  - A right press on a removed line picks it and calls nothing: `OnMenu` is
    about the new text, and `OnMenuAt` comes in phase 6.
  - `Palette`: a struct for the colours of changes and folds. `Colour` stays
    for the kinds of code, as productmanager may use it.
  - Not planned: a line picked, found or revealed opens the fold it is in.

### [x] Phase 4: reading and finding one's way
- **Text selected by letter**, beside lines picked: `select` is `lines`, the
  default, or `text`. A selection keeps to one side.
- **Names:** the one under the mouse tinted; `OnHover` asks the app whether it
  leads somewhere, `OnNavigate` tells of a Ctrl+click. `Mark` highlights where
  one landed.
- **Places:** `Place` and `Restore`, and a history of them, back and forward,
  across files.
- **A margin** beside the code, its lines in runs, as for blame.
- **Bold and italic** kinds, and a size that follows `widgets.Zoom`.
- **Built:**
  - `Selecting` is `ByLine` or `ByText`. By text, a press alone picks its line
    and shift+click whole lines from it, as codegrasp does; so does a drag
    along the numbers. `Picked` is the lines touched. Folded lines in a
    selection are copied too, and lines of the other side are not: codegrasp's
    one column copies both sides and leaves folds out.
  - `OnHover` is asked once for each name, not each column, and may answer
    with a wider or narrower piece. Names of removed lines are told of too,
    with their side: the app says that they lead nowhere.
  - `Place` has the file's name; `Trail` is generic, so codegrasp's stops can
    hold its review too. The mouse's buttons are `OnBack` and `OnForward`.
  - The margin goes when another text is shown, so codegrasp sets it after.
  - `Style` is a func; recipes have `styles`, plain data, for it. A margin has
    no recipe option yet: it would need a source, and nothing asks for it.
  - Not planned: a tab under the mouse is no name, over all its width;
    codegrasp takes the name after it.

### [x] Phase 5: side by side
- The two sides in panes, falling back to one column where the width or the
  file doesn't suit it. The layout chosen is part of the `State`.
- Selection, names, marks and finding work in both panes.
- **Built:**
  - `SetSplit`, `Split` (what was chosen) and `SplitShown` (what shows). A pane
    needs room for 60 columns, as in codegrasp. A file with one side, or with
    no line changed, is in one column.
  - `code/panes.go`: drawing, the mouse and scrolling all ask `panes()`, one
    or two, so nothing is written twice.
  - A press in a pane tells of the line by that pane's side, unchanged lines
    too. Names of those are told by the new side in either pane, as that is
    where they lead from; `LineAt` and `OnMenu` too.
  - Keys stay in the pane, and go past its empty halves.
  - Going back to a `Place` leaves the layout as the reader has it now.
  - The margin shows in one column only, as in codegrasp.

### [x] Phase 6: notes, and room for the app's own
- **Notes** are codegrasp's `Annotation`, moved here: text under a line, or at
  the top of the file; a label, a tone, a summary, a body that opens, and the
  lines it is about, with a bar beside them and a box while open. Its threads
  and check messages use it as they do now.
  - New: `OnNote` tells of a press, and `NextNote` goes through them in the
    order given, so an app can lead a reader through an explanation.
- **Extension points**, for what the component doesn't know of:
  - **Decoration:** the app draws behind a line or beside it, in room it asks
    for, and can fade a line's code.
  - **First refusal:** the app sees a press or a key before the component
    does, and can take it.
  - **Own rows:** the app puts rows under a line, and draws them and takes
    their presses itself. Only if codegrasp's notes on changes and on lines
    can't be notes as above: tried first, and left out if they can.
- **What was pressed:** `OnMenuAt`, a new callback, tells of the line and its
  side, the change, the note and the selection. `OnMenu` stays as it is.
- The example uses each extension point, so they are shown to work without
  codegrasp.
- **Built:**
  - **No own rows.** codegrasp's notes on changes and lines are notes without
    a summary: always open, with a tone and `OnNote` to edit them. Notes whose
    lines are gone are notes at line -1.
  - `Note` is codegrasp's `Annotation`, plain data with JSON names. Lines are
    by number on a side, not by place in the diff.
  - A note is given its colours by tone in `Palette.Notes`. codegrasp's own
    colour for notes is `TonePlain`'s.
  - `NextNote` opens the note, boxes its lines, and scrolls to both.
  - `Decoration`: `Room`, `Beside`, `Behind`, `Fades`. The room is left of the
    margin; codegrasp has its checkboxes right of it.
  - `TakePress` and `TakeKey` are asked first. The scrollbars stay the view's.
  - `OnMenuAt` is told a `Spot`, which `SpotAt` gives any time. It picks the
    line first, as `OnMenu` does; codegrasp's right press picks nothing.
  - Recipes have `notes` in the options.
  - Notes on a file with no lines, as one not text or only renamed, don't
    show. codegrasp shows old notes there: to settle in phase 7.

### [x] Phase 7: codegrasp on it
- `codeview.CodeView` becomes a layer over `code.View`, its own API kept where
  it can be, so `cmd/grasp` changes little.
- **Goes:** drawing code and line numbers, scrolling, diff colours, changed
  words, folds, side by side, selection, search, hover and presses on names,
  the blame margin, back and forward, annotations.
- **Stays:** checkboxes and the fading of what is checked, group bars, what
  notes and threads are and where they are kept, the header, the footer, the
  review's keys and the context menu.
- `diff/` keeps only running git.
- **Check:** `codeview`'s tests of what goes are moved to pixframe, the rest
  pass; any dropped is listed in the report with why. The user compares the
  two by eye: unified, split, browsing, blame, threads, every built-in theme.

### [x] Phase 8: files beside the code
- **`code/browser/`**, a part with a recipe kind: a tree of files beside the
  view. Changed files carry a sign: added, changed, gone.
  - **The app gives the list and the reader,** so what is ignored, too many or
    kept from being read is its own to say, with the reason shown in the
    file's place. A folder or an `fs.FS` is for recipes and simple apps.
  - Files open into their functions and types, as productmanager's do.
  - The file shown and the folders open are its `State`, with the view's.
- codegrasp's browse tree and No Rocks' (productmanager's, until it was
  renamed on 2026-12-30) Code page move to it.
  codegrasp's history, marks and outline panes stay its own, in the tree's
  place when on show.
- `recipes/code` becomes a folder to browse.

### [x] Phase 9: productmanager explains and shows
- **What was changed:** the "What changed" window shows the changed files and
  their diffs in the browser. The spread over folders stays above.
  - Each is made with `diff.Between`, from the text when the build began and
    the text now, so a new file git doesn't know shows like any other. One
    that is too large or no text says so in its place.
  - `build.Diff` stays short: it also goes to the agent that checks the work.
- **What needs to be done:** where a plan's step or a proposal names code, the
  app shows that code with a note on its lines, one after another. A proposed
  text can show as a change, with `diff.Between`.
- The agent's reply must give a file, lines and their text for a note. They
  are found again by their text, as `question.Place.Find` does.
  - One not found is said to be gone, and no lines are picked. `codePage.open`
    now picks the old lines in that case, and is changed too.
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
- **One form of note,** codegrasp's own, as its threads already have what an
  explanation needs. Two would be the same thing written twice.
- **Side by side before notes,** so notes and the extension points are made
  with both panes there.
- **Colours** are a struct with a colour for each use, worked out from
  `look.Theme` when left out. codegrasp fills them from its themes, and
  productmanager needs to set nothing.
- **Built beside, then swapped.** codegrasp keeps its view until phase 7, so
  it works after every phase before it.
- `code/browser` is apart from `code`, as an app may want the view alone.

## Risks
- **The extension points are an API to keep.** They are settled in phase 6
  against what codegrasp's checkboxes, group bars and notes need, before
  phase 7 depends on them.
- **Many small behaviours** of `codeview` are known only from its code and
  tests. Porting its tests first, in phases 3 to 6, is the guard.

## Open questions
None left. As they were settled:
- **Phase 8:** should codegrasp's list of changed files be the browser's tree
  too, or stay as it is? It stays. It groups by package and by what
  changes do, which is about reviewing.
- **Phase 9:** where does an explanation show in productmanager: on the Code
  page, or in a window over the plan? On the Code page: there it can be read
  around, asked about and searched.

## As built: phase 1
- `syntax` and `syntax/units` came from codegrasp, without what was about
  changes and reviews. They know nothing of any widget.
- **Read only.** A text is written in `textedit/editor`.
- **Lines, not letters, are picked.** What is asked about code is about
  lines; Ctrl+C copies them.
- **Colours** are chosen here, a set for light pages and one for dark, each
  checked to be readable on the themes. An app can give its own.
- **chroma** colours what isn't Go, Python or JSON. It is pure Go.
- **Limits:** a file over 256 KB is shown plain. A letter is drawn as wide as
  `x`, so double-width letters overlap.

## As built: phase 7
- **`codeview` is a layer of about 2,700 lines,** from 4,800. It gives the
  code its file, colours, notes and margin, and draws checkboxes, group bars,
  the header, the footer and the menu.
- **`diff/` in codegrasp only runs git.** The types and the parser are ours. It
  is strict where codegrasp's was not: a hunk whose header counts wrong is an
  error. git writes none.
- **The component gained** what reading any change can use: colours given with
  a diff, `OnFolds`, `SetChange`, `Where`, ticks beside the scrollbar, a
  capital making the case count when finding, notes on a file with no lines,
  and more colours in the `Palette`.
- **Compared:** old view and new on real diffs of three repositories, 481
  files, each unified and side by side, 233,000 lines in all: every line on
  the same row, or in the same fold. The identities of 1,944 changes, which checks
  and notes are kept by, are the same.
- **Different in codegrasp,** following the component:
  - text selected across a change is that of one side, the one it began on,
    and what is folded within it is copied too;
  - a right press marks its line;
  - rows are a little lower: 1.35 times the letters' size, not 1.5;
  - a file only read has no room for checkboxes, so it begins further left;
  - a scrollbar across is at the bottom;
  - a file with no changes, as one browsed, has one column of numbers.

## As built: phase 8
- **Two parts in `code/browser`:** `Files`, the tree alone, and `Browser`, that
  with the view beside it. codegrasp takes the first, as its view is a layer in
  a place of its own; No Rocks takes both.
- **A diff is a source too,** beside a folder: phase 9 needs it, and the signs
  of what changed can be tried in a recipe.
- **Back and forward** between files are the browser's.
- **The tree gained** `PressOpens` and `Settle`, and takes the mouse while a
  text box has the keys, as the code view does. The view gained `SetNotice`,
  and `units` `Outlines`.
- **codegrasp's list of changed files stays,** as decided: it groups by package
  and by what the changes do.
- **Different in codegrasp:** the tree has its own head and foot, and
  "generated" stands beside a name in full. A file doesn't open into its
  functions there: its outline pane does that.
- **Different in No Rocks:** a folder that only holds another is one row with
  it, names sort with case aside, why a file can't be shown is in its place
  and not in the header, and the mouse's back and forward go between files.
- `recipes/code` asks for a folder the first time, and keeps it.

## As built: phase 9
- **In No Rocks alone,** but for one thing: a browser in an overlay of the app's
  is registered with `RegisterOver`, or it leaves its keys to that overlay.
- **"What changed"** is the browser over a build's changes, each from two whole
  texts. What can't be shown says why in its place.
- **An explanation** is places in the code, gone through on the Code page, each
  with one open note under its lines. What the lines would become shows as a
  change to the file.
- **Different from the plan:**
  - answers to questions name places too, not only steps and proposals;
  - lines that differ only in blanks are found, as an agent doesn't always copy
    them exactly;
  - what is found in a review names none: it is about a copy of the code, and
    the Code page shows the application's own.
- **Not tried with a real agent yet:** how often the lines it gives are found.

## As built: snippets
Asked for by No Rocks on 2026-12-30: a few lines of code beside what is said of them.
- **`code.Snippet`** is a view drawn bare, with no scrollbars and no input, as
  high as its lines. A view in a page would take the wheel from it.
- **`code.Excerpt`** is what it shows, apart from it: it needs the whole text
  coloured, which is too dear to do each time a page is made.
- Long lines are cut, not wrapped, as decided for the view.

## Revision history
- v1: phase 1, `code` as a small view beside codegrasp's own.
- v2 (2026-12-30): the component is to replace codegrasp's view and to serve
  productmanager; phases 2 to 8 added.
- v3 (2026-12-30): codegrasp extends the component instead of giving up its
  view whole: extension points in phase 5, a review layer kept in phase 6. The
  component is the authority on viewing and browsing code.
- v4 (2026-12-30): after a review: a line has a side; rows have two from the
  start; whole files only; ranges to keep and the language are given; scrolling
  by parts of a row; side by side a phase of its own, before notes; codegrasp's
  annotation is the note; `OnMenuAt` beside `OnMenu`; the browser's list and
  reader are the app's. Nine phases.
- v5 (2026-12-30): phase 9 built, the last.
- v6 (2026-12-30): snippets.
