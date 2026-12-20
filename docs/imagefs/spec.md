# Container images: their files, browsed

Status: **done**: all five phases.

## Goal
An app shows what is inside a container image without running it: the
files of every layer and of all layers together, what each layer
added, changed and deleted, how big each is, and the image's own
settings (its command, environment, ports, labels, history). The user
moves through the files as through folders, opens a text file to read
it, and saves a file out. Images come from files on disk — what
`docker save` and `podman save` write, and OCI image layouts — or, when
configured, from the local Docker or Podman through its command line.

Every choice is an option with a default, and the options are plain
data with JSON names, so a recipe can set them.

## Non-goals
- Running images, building them, or changing them.
- Pulling from registries, and their logins. See Later.
- Comparing two images side by side. See Later.
- A Docker SDK. The engine is reached, when it is, through its command
  line, which the user already has and which Podman answers too.
- Images that aren't Linux file systems (Windows images' layers).

## Design notes

### Three parts
- **`imagefs`** reads images and knows nothing of the window: formats,
  manifests, platforms, the config, layers, whiteouts, the merged view.
  Plain Go, tested without a display, and useful to an app on its own.
- **`tree`** is a new framework part: a tree of typed rows, drawn by
  hand as the table is (columns, folding, keys, sort, a filter, marks).
  The image browser needs it, and so does any app with nested data, so
  it is made on its own and shown in the example on its own.
- **`imagefs/browser`** is the view: the layers, the tree of files, the
  image's details, a file's contents, and opening an image.

### Reading images (`imagefs`)
- **Sources:**
  - A `docker save` or `podman save` archive (a tar): its
    `manifest.json`, and its config and layers, in the older layout
    (`<id>/layer.tar`) and the newer, which is an OCI layout in a tar.
  - An OCI image layout: a folder with `oci-layout`, `index.json` and
    `blobs/sha256/…`, or the same in a tar.
  - Any of them gzipped (`.tar.gz`).
- **Several images in one source:** an archive may hold several
  (`docker save a b`), and an index several platforms. `Images()` lists
  them by tag and platform; one is opened. The option `Platform`
  ("linux/amd64") picks the platform; when it is left out, the
  machine's own is picked, else the first.
- **Layers:** tar, gzip or zstd. Each layer's entries are read once,
  in a stream, and kept as an index: path, kind (file, folder, link,
  symlink, device), size, mode, owner, time, link target, and where
  its content is. Contents are not kept.
- **Whiteouts:** `.wh.<name>` deletes a name from the layers below,
  and `.wh..wh..opq` empties a folder of them. They are applied to
  make the merged view, and shown in a layer's own view as deletions.
- **Changes:** each entry of a layer is marked as added, changed (a
  layer below had it) or deleted. A folder's size is what is under it.
- **`io/fs.FS`:** the merged view and each layer are an `fs.FS`, so an
  app can walk them, test against them, or give them to anything that
  takes one.
- **Contents:** `Open(path)` reads a file's bytes from its layer. An
  uncompressed layer in an archive is read from where its entry
  starts; a compressed one is read from its start to the entry, so the
  browser says when that takes a while. Hard links and symlinks are
  followed within the image.
- **Big images:** reading runs off the UI goroutine with progress
  (bytes read of the total) and can be cancelled, as the window's work
  is. Only the index is kept in memory.
- **Bad input:** a missing blob, a digest that doesn't match, or a
  layer that isn't a tar is an error that names the layer and the
  path; an archive that is cut short says so.

### The tree (`tree`)
- Rows of typed cells, as the table's (`table.Kind`s), each with
  children, folded or open. Columns can be sorted (siblings sort among
  themselves) and filtered by text: a match keeps its parents and
  opens them.
- Keys: ↑ ↓ mark a row, ← → fold and open (or go to the parent and the
  first child), Enter acts, Home, End, page up and down; `*` opens all
  under the row marked. A typed letter jumps to the next name starting
  with it.
- A row can carry a mark the app colours (added, changed, deleted, by
  the theme's roles) and a note at its end.
- `OnActivate(row)`, `OnMark(row)`; `State()` and `Restore` keep what
  is open between runs. Lazily filled children: `Children(row)` asked
  when a row is first opened, for trees too big to make at once.

### The browser (`imagefs/browser`)
- **Layout:** layers on the left, the tree of files on the right, a
  line at the foot for the file marked (path, size, mode, owner, the
  layer it is from). The window's status bar has the image: its name,
  platform, size and layer count.
- **Layers:** "All layers" first, then each layer from the bottom up:
  its size, the number of files it adds, changes and deletes, and the
  command that made it (from the config's history). Picking "All
  layers" shows the merged files; picking a layer shows that layer's
  own entries, marked by change, or, with a switch, the image as it is
  up to that layer.
- **Files:** the tree, with columns name, size, mode, owner, changed
  in (the layer), and the link target. Filters: a name, only changed
  files, and hide folders that hold nothing that matches.
- **A file:** Enter on a file opens it: text read in a viewer, with
  its lines numbered; anything else as hex. Files over `MaxPreview` are
  shown to that size, with a line saying so. "Save as…" writes the file
  out through the files dialog; "Copy path" copies the path.
- **The image's details:** a detail modal of the config: entrypoint,
  command, working folder, user, environment, exposed ports, volumes,
  labels, and each history step with its date and size.
- **Opening:** `Open(source)` opens an image from a path; "Open
  image…" asks for one with the files dialog (archives and layouts).
  With the engine configured, "Open from Docker…" lists the local
  images and opens the one picked.

### The local engine (the last phase)
- Through commands, set as options so Podman or a remote context work:
  `List` (default `docker image ls --format {{json .}}`) and `Save`
  (default `docker save {image}`), `{image}` replaced by the image's
  reference. What `Save` writes is read as a stream, so no copy of the
  image need be kept; `KeepSaved` keeps it in a folder instead, so
  opening it again is quick.
- A command that isn't found, or fails, shows its error output as a
  problem.

### Options
`browser.Options`, plain data with JSON names:

| Option | What it does | Default |
|---|---|---|
| `Source` | a path to open at the start | none |
| `Platform` | the platform picked from an index | the machine's |
| `MaxPreview` | the most bytes of a file shown | 1 MiB |
| `UpToLayer` | a layer picked shows the image up to it, not its own entries | false |
| `OnlyChanged` | up to a layer, only what it changed shows | false |
| `Image` | which of several images in a source | the first |
| `TempDir` | where a gzipped source is unpacked | the system's |
| `Columns` | the tree's columns, and their order | all |
| `Engine.List` | the command that lists local images | `docker image ls --format '{{json .}}'` |
| `Engine.Save` | the command that writes an image | `docker save {image}` |
| `Engine.Enabled` | whether "Open from Docker…" shows | false |
| `KeepSaved` | a folder to keep saved images in | none |

### Example
The example makes a small image itself at its start, in a temporary
folder, so no engine is needed: a few layers that add, change and
delete files. "Browse an image" in its View menu opens it.

## Phases
- [x] **Phase 1 — Reading images.** `imagefs`: archives and layouts,
  gzip and zstd, several images and platforms, the config, layers'
  indexes, whiteouts, changes, sizes, the merged view, `fs.FS`, `Open`,
  progress and cancel, errors. Tests on images the tests build. No UI;
  a section in `GUIDE.md`.
- [x] **Phase 2 — The tree.** `tree`: rows, columns, folding, keys,
  sort, filter, marks, lazy children, state. The example shows its own
  menus as a tree.
- [x] **Phase 3 — The browser.** `imagefs/browser`: layers, the tree of
  files with changes marked, the line at the foot, the status, the
  image's details, opening a file from disk. The example's image.
- [x] **Phase 4 — A file's contents.** The text and hex viewer,
  `MaxPreview`, Save as, Copy path.
- [x] **Phase 5 — The local engine.** `Engine` commands, the list of
  local images, saving as a stream with progress and cancel,
  `KeepSaved`.

## Decisions
- Every choice is an option with a default, as plain data for recipes
  (decided 2026-12-20).
- Files inside images, not a registry's catalogue; files on disk first,
  the engine through its command line last (planned 2026-12-20).
- zstd layers through `github.com/klauspost/compress/zstd`, a
  dependency of `imagefs` only (decided 2026-12-20).
- The names `imagefs` and `imagefs/browser` (decided 2026-12-20).
- Files can be saved out of an image, not only read (decided
  2026-12-20).
- The tree is a framework part of its own, `tree`, so a recipe can
  place one anywhere (decided 2026-12-20).
- The browser is meant to be a recipe's component: an app is to be made
  of it from a recipe, so everything it needs is an option or a source
  a recipe can name.

- Phase 1: `imagefs.List` and `imagefs.Load(ctx, path, Options{Image,
  Platform, TempDir, Progress})`, not a source object kept open: a
  source is opened, read and, for Load, kept by the image until
  `Close`. docker's `manifest.json` goes before `index.json` when both
  are there, as it names the tags; an index's attestation manifests
  (platform "unknown") are skipped. A gzipped source is unpacked to a
  temporary file once, as gzip can't be read from the middle; a tar's
  entries are read in place, found by counting what the tar reader
  read (it reads exactly a header's blocks). Older archives' layers
  that are links to another layer's tar are followed. Each entry keeps
  its offset in its layer's unpacked tar: a file of an uncompressed
  layer is read in place, one of a compressed layer by unpacking from
  the start and skipping to it. Layers are checked against their blob
  digest and the config's diff ID while they are read, in the same
  stream. A layer's changes: a folder that is only there as its files'
  parent is Unchanged unless its mode or owner differ, and isn't
  counted; an opaque folder is Modified, and what it hides is listed
  as deleted, as are whiteouts, each keeping the kind and size of what
  it took away. A path met twice in one layer: the last counts. The
  views are trees of `Node`s; `fs.FS` is made over any of them
  (`FS`, `FSOf`), with `ReadLink` and `Lstat` (`fs.ReadLinkFS`), and
  passes `fstest.TestFS`. `UpTo(layer)` is made again each time it is
  asked for, from the layers' kept entries, rather than kept for each
  layer. `imagefs/imagetest` writes images in every form, so the tests
  and the example need no engine. A section in `GUIDE.md`; the example
  gets its place in phase 3, with the browser.

- Phase 2: `tree` takes the table's `Column` and `Cell`, so a column
  sorts by its kind and lines up as the table's do; its rows are
  `*tree.Row`s the app keeps, rather than indexes, as a tree's rows are
  made a part at a time. A row is open by its own flag, kept by the
  tree; a filter shows what matches open without changing the flags,
  so clearing it gives back what the user had open. ← on a row a
  filter opens goes to its parent, as there is nothing to fold. "Marks"
  are the app's: `Sign`, `Colour`, `Struck` and `Note`, which the
  browser will set by change; the tree has no marks of the user's, as
  the table has, nor groups, open details or wrapped columns. A letter
  jumps by name, so `/` starts the filter, as in the table. A double
  click activates; a press on the arrow opens and folds. The example
  shows its menus as a tree, on the view switch ("Menus"): menus are
  lazy rows, actions with a key are signed, and Enter runs an action.

- Phase 3: `ShowLayerOnly`, true by default, became `UpToLayer`,
  false by default, so every option's zero value is its default and a
  recipe leaves out what it doesn't change. `OnlyChanged`, `Image` and
  `TempDir` are options too. The layers are a `tree` of one level, in a
  column whose edge drags, so they sort, jump by letter and keep their
  widths as the files do. A layer's own view marks Added `+` in Link,
  Modified `~` in Notice and Deleted `−` in Problem, struck through; a
  folder there only for what changed is dim; one new to the layer is
  `+`. The status bar is the app's: the browser says what to put there
  (`OnImage`, `Summary`), and gives its actions (`Actions`) rather than
  a menu of its own, so the app places them. Opening a layout's folder
  is its own action, as the files dialog picks a file or a folder. The
  tree got `Row.Folder`, so an empty folder sorts with the folders. The
  example writes a shop's image of three layers to the temporary folder
  when "Browse an image" is picked, and has "Image" on its view switch
  and an Image submenu in View.

- Phase 4: the viewer is the browser's own overlay, drawn by hand, not
  a framework part: it reads, it doesn't edit, and nothing else needs
  it yet. Text is UTF-8 with no zero byte, a rune cut where the read
  stopped forgiven; `h` turns text to hex and back. A link is followed
  within the image as shown (all layers, or up to the layer picked), so
  a layer's link reaches the layers below; a deletion shows the file as
  it was before, which the plan didn't have. Reading, saving and
  opening share one job behind the window's block, so Escape cancels
  any of them; `imagefs` got `OpenEntryContext`, so a read from a
  compressed layer stops when cancelled. Saving streams the file whole
  (not cut to `MaxPreview`) through `atomicfile.WriteFrom`, new, with
  the file's mode and the user's read and write; the dialog starts in
  the folder saved to last, else home. Copy path and Save as are
  actions, and Ctrl+C and Ctrl+S in the viewer. The browser must be
  registered before the files dialog, so the dialog opens over the
  viewer.

- Phase 5: the commands are `imagefs.Engine`, no UI, and the browser's
  `Engine` adds `Enabled`, its JSON flat. A command is split into words
  as a shell does and run without one, so the default list command is
  quoted: `docker image ls --format '{{json .}}'`; `{image}` left out
  puts the reference at the end. The list is read as JSON a line
  (Docker, Podman's `{{json .}}`) or an array (Podman's `json`), sizes
  read from "77.9MB" and numbers alike. What `Save` writes is read as a
  stream, but not into the image: `imagefs` reads files from their
  place in the archive, so the stream goes to a file, a temporary one
  removed when the image closes, or with `KeepSaved` one named by the
  reference and the ID, so a tag moved isn't taken for the old image.
  A failed command is an error at the end of the read, not at its
  close, so `atomicfile.WriteFrom` keeps nothing. The local images are
  picked in the command line (`Commands`, as `Files` is the files
  dialog), not a dialog of the browser's: it matches as typed and shows
  the size and ID. The block's message changes from saving to reading;
  the size listed is the total, grown when passed. The example turns
  the engine on: without Docker, Open from Docker… says why.

## Open questions
- None yet.

## Later
- Registries: list a repository's tags and read an image's layers over
  HTTP, with logins.
- Two images compared: what differs, file by file.
- Wasted space: files written in one layer and deleted or replaced in a
  later one, summed, as `dive` reports it.
- Undocking a file's contents into a window of its own.

## Revision history
- v1 (2026-12-20): planned.
- v2 (2026-12-20): zstd, the names, saving files and the tree decided.
- v3 (2026-12-20): phase 1 done.
- v4 (2026-12-20): phase 2 done.
- v5 (2026-12-20): phase 3 done.
- v6 (2026-12-20): phase 4 done.
- v7 (2026-12-20): phase 5 done; the spec is done.
