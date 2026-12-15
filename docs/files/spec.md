# Files: dialogs, unsaved work, recent files

Status: **phase 2 done**. All phases done.

## Goal
An app that works on files lets the user pick them, not type them: a
dialog to move through folders and pick a file to open, the same with a
name field to save, and one to pick a folder. An app that holds work
says so: the window's title carries a mark while something is unsaved,
and quitting asks before throwing it away, naming what would go. Files
opened before come back from "Open recent".

Taken from Pixel Master Pro's editor (`client/editor/fileSelector.go`,
`fileSaveDialog.go`, `filenameInput.go`, `fileEntry.go`, `unsaved.go`,
`windowtitle.go`, `memory.go`), rewritten on pixframe's kit, theme and
overlays, and made to know nothing of the app.

## Non-goals
- The desktop's own file dialogs (GTK, the portal, zenity): they look
  like another program, need helpers the user may not have, and can't
  run in a test. The dialogs are drawn by pixframe.
- Browsing anything but the disk, such as archives or an app's own
  packages. The listing goes through one function, so it can come later.
- Reading and writing the files: the app does, as it does now
  (`atomicfile` helps). The framework gives paths and asks questions.
- Storing the recent files or the last folder: the framework gives them
  and takes them back; the app keeps them with its settings, as panels'
  `State`.
- Autosave and undo.

## Design notes

### Package
A new package `files`: the dialogs and the recent files. The unsaved
guard and the title go in the window, next to quitting.

### The dialogs (phase 1)
- `files.New(kit)` makes the dialog; `Register(window)` adds it as an
  overlay, as `form.Modal` is. One dialog serves every kind.
- `Open(Request{Kind, Title, Folder, Name, Extensions}, chosen func(path string))`:
  - `Kind`: `PickFile` (open), `SaveFile` (a name field under the list),
    `PickFolder` (folders only; "Choose" or ctrl+Enter takes the one
    shown).
  - `Folder` is where it starts, `Name` the name field's text when
    saving. `Extensions` (".csv", ".json") shows only those files, and
    saving adds the first when the name has none.
  - `chosen` gets a clean, absolute path. Escape or Cancel gives nothing.
- **The list:** folders first, then files, each sorted by name, case
  ignored; size and time changed in columns. Hidden files (a leading
  dot) are left out until ctrl+h. A folder that can't be read says so in
  a problem line and the dialog stays where it was.
- **Above the list:** the folder as a path whose parts are clicked to go
  there, and a row of places: home, the folder it started in, and the
  app's own (`Options.Places`, as a name and a path).
- **Keys:** up and down, page up and down, home and end move; Enter goes
  into a folder or takes a file; Backspace goes up; a typed letter jumps
  to the next name starting with it (while picking; when saving, typing
  goes to the name field, and up and down still move in the list).
  ctrl+l types a path. Escape closes.
- **Mouse:** a click marks, a double click opens or takes, the wheel
  scrolls.
- **Saving over a file** asks first, in the dialog: "Replace
  report.csv?". Picking a file while saving puts its name in the field.
- **Size:** most of the window, as the help page, so long names fit; the
  same size whichever folder is shown.
- **In a form:** a `form.Text` field gains `Browse`: a func the form
  calls on ctrl+o, or a click on the field's "…", with the field's text
  and a func to put a path back. The dialog opens over the form, which
  waits. The export dialog's "File" field browses with `SaveFile`.

### Unsaved work and the title (phase 2)
- `Window.SetTitle(name)` names the window. The title shows the name, and
  a "• " before it while there is unsaved work. Set only when it changes;
  the unsaved question is asked four times a second, not every frame.
- `Window.Unsaved func() []string`: what holds unsaved work, as the user
  calls it ("Notes", "report.csv"); empty for nothing. Nil means nothing
  is ever unsaved.
- **Quitting asks.** ctrl+q, Escape twice, `Quit()` and the window's close
  button all ask while `Unsaved` names something: "Quit without saving?",
  with what would go, one per line, and "Quit" or "Stay". The close
  button needs ebiten's `SetWindowClosingHandled`; the window takes care
  of that. `QuitNow()` quits without asking, for an app that has saved.
- **Before replacing work.** `Window.ConfirmUnsaved(title, button, proceed)`
  runs proceed at once when nothing is unsaved, and asks otherwise, in
  the same words: for opening another file over one being edited.
- **The question** is `widgets.Ask`: a title, text, and two buttons,
  Enter for yes and Escape for no. The window shows it with
  `Window.Ask`, over every overlay. A `Risky` question, as quitting
  unsaved, takes Enter as no: yes is its button or its first letter.

### Recent files (phase 2)
- `files.Recent` keeps paths, newest first, the same one once, at most
  `Limit` (8 by default). `Add(path)` when a file is opened or saved;
  `Paths()`; `Remove(path)`.
- `Items(open func(path string))` gives menu items for an "Open recent"
  submenu: a file's name, with its folder when two share a name. A file
  no longer there is left out. The app sets its menus again when the
  list changes, as it does for any menu that follows its state.
- `State()` and `Restore(paths)` keep it between runs, as the app wants.

### Example
- Phase 1: Export's "File" field browses, and a "Pick a folder" item
  in the File menu shows the folder picked in a notice.
- Phase 2: a "Notes" tab: a text editor with File → New, Open…, Save,
  Save as… and Open recent. The title is "pixframe example — notes.txt",
  marked while the notes are unsaved; quitting and opening over them ask.

## Phases
- [x] **Phase 1 — File dialogs.** `files` dialog: picking a file, saving
  one, picking a folder; the list, places, path, keys, mouse, hidden
  files, replace asked. `form` `Browse`; export browses. The example's
  folder pick. Tests, `GUIDE.md`.
- [x] **Phase 2 — Unsaved work and recent files.** `SetTitle` and its
  mark, `Unsaved`, quitting asks (keys, `Quit`, the close button),
  `QuitNow`, `ConfirmUnsaved`, `widgets.Ask`; `files.Recent` and its
  menu items. The example's Notes tab. Tests, `GUIDE.md`.

## Decisions
- Its own package, `files`; the guard and the title in the window,
  since quitting is the window's.
- Drawn by pixframe, not the desktop's dialogs (see Non-goals).
- Places are a row above the list, not a side list (decided
  2026-12-15).
- Phase 1: picking a folder, Choose takes the folder shown; Enter goes
  into the one marked. Saving, Backspace in an empty name goes up, Tab
  puts the marked file's name in the field, and Home and End edit the
  name, so they move the list only while picking. alt+1 to 9 go to the
  places. ctrl+l, when saving, selects the name, which takes a path
  already; when picking, it opens a "Go to" field in the name's place.
  A missing start folder gives way to the nearest one above it. The
  example adds the temporary folder as a place of its own. In code:
  `Read`, `Listing`, `Resolve`, `Size`, `Go`, `Up`, `Mark`, `SetHidden`,
  `Enter`, `Choose`, `Activate`; the form's `Modal.Browse`.
- Phase 2: the question can't be an overlay an app registers, as
  `widgets` doesn't know the window: the window keeps it, as `Ask`, and
  `TopOverlay` gives it first, so it takes the input and the cursor over
  any overlay. Enter on a risky question answers no, so a reflex Enter
  after ctrl+q loses nothing (the plan had Enter for the first button).
  The close button is taken (`SetWindowClosingHandled`) only once
  `Unsaved` is set, and asks even over an overlay; keys ask only where
  they quit before, with no overlay up. `QuitNow` ends even under an
  overlay. In code: `Title`, `UnsavedMark`, `Asking`, `Answer`.
  The example's notes are in the side pane, under Garden; ctrl+s saves
  them, also while writing, and a click outside gives the keys back.
  The editor (`textedit/editor`) now adds a line on Enter when it has no
  `Submit`; before, Enter did nothing there.

## Open questions
- Should quitting with unsaved work offer "Save and quit" too? It would
  need the app's save, which may itself ask for a name. Built without:
  "Quit" or "Stay".

## Revision history
- v1 (2026-12-15): planned, from Pixel Master Pro's editor.
- v2 (2026-12-15): places as a row, decided. Phase 1 done; Choose takes
  the folder shown.
- v3 (2026-12-15): phase 2 done; the window keeps the question, and a
  risky one takes Enter as no.
