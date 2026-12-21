# Running containers: their files, browsed live

Status: **phases 1–4 done**. Phases wait for confirmation.

## Goal
The image browser also opens a running container and shows its files
as they are now, folder by folder, as the user opens them: what the
container sees, mounted volumes included. A file is read and saved out
as an image's is. Opening is quick, as nothing is saved first: each
folder is listed when it is opened, by a command the engine runs in
the container.

It complements images, as `docker save` can't: an image is what was
built, with its layers; a container is what runs, with what is mounted
into it. A dev container's `work/` folder is empty in its image and
full in the container.

Every choice is an option with a default, as plain data with JSON
names, so a recipe sets them; the engine's commands are options, so
Podman works as Docker does.

## Non-goals
- Layers in a container. A running container has one merged view;
  `docker container diff` could mark what the container changed over
  its image. See Later.
- Changing a container beyond putting a file in a folder the recipe
  allows (phase 4): no removing, renaming or making folders, no shell
  in it.
- Stopped containers. `exec` needs a running one. See Open questions.
- Watching folders for changes as they happen. A folder is read again
  when asked (F5), not polled.
- Containers on another host than the engine's.

## Design notes

### The engine (`imagefs`)
- **Listing containers:** `docker ps --format '{{json .}}'`: the
  container's name, ID, image, status, and a compose project's and
  service's names from its labels (`com.docker.compose.project`,
  `com.docker.compose.service`), so a compose app's containers read as
  its services. Asked for as the engine's images are: the list behind
  the block, then picked in the command line, matched as typed.
- **Listing a folder:** `docker exec {container} find {folder}
  -mindepth 1 -maxdepth 1 -printf '%y\t%s\t%m\t%U\t%G\t%T@\t%l\t%f\0'`:
  each entry's kind, size, mode, owner, time, link target and name,
  parted by tabs, ended by a zero byte, so no name can break a line.
  One `exec` a folder, about a tenth of a second.
- **Without GNU find:** busybox's `find` has no `-printf`. The first
  listing tells which the container has; without it, `ls -lan
  --full-time` (busybox: `ls -lane`) is read, as columns, the name
  last. Names with a newline in them are rare; they read wrong there.
  (As done: `--full-time` for GNU and busybox since 1.3x, `-e` for an
  older busybox; see Phase 1, as done.)
- **Without either** (distroless, scratch): see Open questions.
- **Reading a file:** `docker cp {container}:{path} -`, a tar of the
  one file, read as any. It needs nothing in the container, and
  follows the same limit as an image's file: the first `MaxPreview`
  bytes to view, all of it to save.
- **Mounts:** `docker inspect {container}`: each mount's destination,
  source and kind (volume, bind, tmpfs), and whether it is read only.
- **Commands as options:** `containers` (list), `exec` (a command run
  in the container, the listing appended), `copy` (read a file),
  `inspect`; Docker's by default, `{container}` and `{path}` replaced.
- A container is an `fs.FS` too, as an image's view is, its folders
  read when first asked for, so an app can walk it without the window.

### The browser (`imagefs/browser`)
- **Open running container…** beside Open from Docker…, with the
  engine on. The left pane shows the container instead of layers: its
  name, image, status, and its mounts, each a row; picking a mount goes
  to its folder.
- **Folders read as they open,** off the window's goroutine: a folder
  being read shows a row "Reading…" under it, put in place when the
  listing comes. One that fails says why under it ("Permission
  denied"); the rest of the tree stays usable. Only one command runs at
  a time per container; opening many folders queues them.
- **Mounted folders are marked,** a sign and the mount's kind beside
  the name (`work/  ↔ bind`), so a folder full in the container and
  empty in its image explains itself.
- **F5 reads the open folders again,** what is open and the cursor
  kept. A folder that went away closes.
- **The foot line, viewing, saving, copying a path** are as for an
  image, but for the layer: the container has none.
- **Sizes** are the entry's own; a folder's isn't summed, as its
  contents aren't read until opened. The Size column says "—" for a
  folder not read yet.
- **State:** the container picked last (by name, as an ID changes
  when it is made again), and the folders open, by path.

### Options
`Engine` grows a `Containers` part, plain data, off by default:
```json
{"engine": {"enabled": true,
  "containers": {"enabled": true,
    "list": "docker ps --format '{{json .}}'",
    "exec": "docker exec {container}",
    "copy": "docker cp {container}:{path} -",
    "inspect": "docker inspect {container}"}}}
```
Each command left out is Docker's.

### Example
The example has no engine; `recipes/images` turns containers on. The
fake engine of the tests (scripts standing for `docker`) answers
`ps`, `exec`, `cp` and `inspect` from a folder on disk, so the whole
path is tested without Docker.

### Phase 4: putting files in, one container, containers only
A dev container where an assistant works is browsed to see what it is
doing and to take its documents out; a file is also put in, for it to
work with. The app is made for one container, and has no use for
images. (Asked for 2026-12-21, for a compose app's dev service.)

**Putting a file in.**
- **Put a file here…**: the files dialog picks a file on the machine,
  and it is put in the folder the cursor is in (or on).
- **Only where the options allow:** `putInto` lists the folders a
  file may go in, with what is under them; none by default, and then
  the action isn't offered. A recipe that lets a container's work
  folder take files, and nothing else, says
  `"putInto": ["/home/dev/work"]`. (Not a `put` beside the command of
  that name in `containers`, which says how, not where.)
- **Links count where they lead:** a folder is allowed by where it is
  once links on its way are followed, as phase 3 follows them, so a
  link in the work folder to somewhere else is not a way out of it. A
  folder that can't be resolved is refused, saying why.
- **Asked before replacing:** the folder is listed again first; a name
  already there asks "Replace work/notes.md in the container?" with the
  window's question. A folder by the name is refused.
- **Written as the container's user:** the file goes in as a tar of the
  one file on the command's input, by `docker cp -a - {container}:{folder}`.
  `-a` gives it the container's configured user; without it the
  archive's owner is kept, the machine's user ID, which the container's
  user may not be, and then couldn't change the file. The tar is made
  in Go, the name its base name, its mode 0644, so nothing in the
  container is asked to unpack it.
- **A container with no user** (its image sets no `USER`) runs as
  root, and `-a` makes the file root's. The question before putting
  says so: "Put notes.md in /home/dev/work? It will belong to root:
  the container sets no user." With a user, no question is asked
  unless a file is replaced. The user is read from `inspect`
  (`Config.User`), with the mounts.
- **One file at a time:** the files dialog picks one.
- **A replaced link isn't written through:** Docker's unpacking is
  expected to remove a file in the way, a link among them, before it
  writes; to be confirmed by the test against a real engine, as the
  fake engine can't show it. If it writes through, putting refuses a
  name that is a link.
- **Then** the folder is read again and the cursor put on the file;
  a failure (a read-only mount, no room) says Docker's words.
- `put` is a command option like the others: `DefaultPut` is Docker's,
  `{container}` and `{folder}` replaced; Podman's `podman cp` takes the
  same form.

**One container.**
- `containers.open` names a container to open at the start, by name,
  as compose names it (`godev`), so the app needn't ask. A state of the
  last run still puts back the folders open; a state naming another
  container is ignored for this one.
- Not running: a notice says so ("godev isn't running"), and Read the
  folders again (F5) tries again. Open running container… is still
  offered, to pick another.

**Containers only.**
- `containersOnly: true` hides what is for images: Open image…, Open
  image folder…, Open from Docker…, the layers' views and their
  columns. Off by default, so recipes that say nothing don't change.

**Options, together:**
```json
{"start": "/home/dev/work", "containersOnly": true,
 "engine": {"containers": {"enabled": true, "open": "godev",
   "put": "docker cp -a - {container}:{folder}"}},
 "putInto": ["/home/dev/work"]}
```

**Tests:** the fake engine takes `cp -a -` and writes the tar's file
into its folder, so putting is tested from the action to the listing
read again: allowed and refused folders, a link out of the allowed
folder, the question before replacing, a folder in the way. One test
runs against the real engine when it can be reached, and is skipped
otherwise: the owner the file gets, and a link in the way replaced.

## Phases
- [x] **Phase 1 — The engine.** Listing containers, a folder (GNU find
  and busybox's ls, told apart on the first listing), reading a file,
  the mounts; a container as an `fs.FS`. Tested with a fake engine.
- [x] **Phase 2 — The browser.** Open running container…, folders
  read as they open, mounts shown and marked, F5, viewing and saving,
  state; the recipe's options; `recipes/images` turns it on; GUIDE.
- [x] **Phase 4 — Putting files in, one container, containers only.**
  Put a file here…, limited to `putInto`, links followed, asked
  before replacing, written as the container's user; `containers.open`;
  `containersOnly`. Tested with the fake engine, and against a real
  one where it can be reached; GUIDE.
- [x] **Phase 3 — Links to folders.** A link to a folder, in an image
  or a container, opens where it points: Enter or a double click moves
  the cursor to the target, opened, and back (Alt+←) returns. The
  Target column ends a folder's target with `/`.

### Phase 1, as done
- `Engine.ContainerCommands` (JSON `"containers"`) holds the commands:
  `Containers` is the method that lists them, and a field can't share
  its name.
- Busybox since 1.3x has no `ls -e`, but `--full-time`, which writes
  as GNU does without the fraction. The ways are tried in order: GNU
  `find`, `ls -lnA --full-time` (GNU and busybox), then `ls -lnAe` for
  an older busybox. A listing that fails as the way is missing or
  can't take its options tries the next; one that fails for the folder
  says so. Checked on this machine against real output: `/usr/bin`'s
  1728 entries read alike by `find`, GNU `ls` and busybox `ls`.
- `find` writes owners by name too (`%u`, `%g`), from the container's
  own users.
- The copy follows links (`docker cp -L`), so a link to a file reads
  as the file.
- `Live.FS` is an `fs.ReadDirFS` and `fs.StatFS`, checked by
  `fstest.TestFS` over the fake engine; it caches nothing, as the
  browser will keep what it read.
- Not run against a real Docker: its socket refuses this machine's
  user. The fake engine's scripts answer as Docker's commands do.

### Phase 2, as done
- The browser shows an image or a container, not both: opening one
  closes the other. The side's tree takes the container's columns
  (container, kind, from) and gives the layers' back when it closes.
- The container's files are `imagefs.Node`s, as an image's are, so the
  rows, the foot, viewing, saving and copying a path are the same
  code: `imagefs.LiveRoot()` and `Node.SetChildren(entries)` fill the
  tree as folders are read, a folder still a folder keeping what was
  read under it. Rows are made again from the nodes when a folder
  comes, what is open and the cursor kept; F5, a state from the last
  run and going to a mount all go that way. A state's folders open
  deeper than those read yet are kept until the reading settles.
- Viewing and saving read through an `opener`: an image's layers, or
  the container's copy, which says what a link came to.
- A mount is signed ↔ (Go Mono has no ⇄, which the spec drew; the
  fonts' test caught it) in the link colour, its kind as the row's note,
  not in the Target column, which says where a link points.
- A container reopened from a state is named only; opening it finds
  the rest (image, status, compose names) in the list.
- "Close image" became "Close", for either; a recipe's menu names it
  so (`recipes/images` changed).
- `imagetest` stands for docker now (`FakeContainers`,
  `WriteContainerFiles`), for the browser's tests and `imagefs`'s.
- Checked against a real container (a compose app's dev service, 11
  mounts) through `sg docker`, read only: `home/dev` revealed in 0.15
  seconds, its volumes and binds signed.

### Phase 3, as done
- Jumping, as planned; the open question went unanswered, and the plan
  was followed.
- One way to go to a path serves Reveal, links and Back: in an image
  the view's fs finds it; in a container a walk through the folders
  read, which says the next to read when one on the way isn't, so a
  jump reads `/usr`, then `/usr/bin`, then lands.
- Links on the way are followed as a container resolves them: a
  relative target from the link's folder, an absolute one from the
  root, 40 at most; a loop or a dangling link says where it pointed.
- In a layer's own files a link may point to what a lower layer has:
  it says the layer doesn't hold it, and the image up to the layer
  does.
- Checked on a real container: `bin`, `lib` and `sbin` jump to `/usr/…`
  in 50 to 110 milliseconds, opened, and back.

### Phase 4, as done
- Putting, as planned. Checked against Docker on this machine: a file
  put in a container run as 1234:1234 is 1234's, mode 644; a link by
  the name is replaced and what it pointed to is left as it was; a
  folder by the name is refused by Docker too ("cannot overwrite
  directory"). So putting needn't refuse a name that is a link.
- A container with no user: `-a` keeps the archive's owner then, not
  root by choice; the tar's owner is 0, so the file is root's, as the
  question says.
- Who the container runs as is read with its mounts. When `inspect`
  fails, the question says the file may be root's, as who it runs as
  wasn't read. `root` and `0`, with a group or not, count as root.
- The cursor on a folder puts in that folder; on a file or a link, in
  the folder it is in. The folder is checked as allowed before the
  files dialog opens, and again once a file is picked.
- A file that changes size between being picked and being put, or
  while it is put, fails, the engine stopped before the tar ends.
  When the engine stops reading (no such container), its words are
  said, not the closed pipe.
- A path is resolved without moving the cursor: going to a path takes
  `found` in place of going to its row.
- Containers only renames Image details to Container details, starts
  the side with a container's columns, ignores `source`, and leaves
  the layer key out of help.
- `containers.open`: a container named only is looked for among those
  running first, so one not running says "godev isn't running: start
  it, then Read the folders again (F5)" in place of Docker's words.
- Tests: the fake engine's put unpacks the tar into its folder; the
  browser is tested from `Put` to the folder read again and the cursor
  on the file, with allowed, refused and linked folders, both
  questions, a folder in the way. `TestAFilePutByDocker` runs against
  Docker where it can be reached (`PIXFRAME_TEST_IMAGE`, ubuntu:24.04
  by default), skipped otherwise; run under the docker group here.

## Decisions
- Putting files in, limited to folders the recipe names; one container
  opened at the start; images hidden (asked for 2026-12-21, for a dev
  container's documents).
- One file at a time, for a start; a container with no user is said so
  before putting (decided 2026-12-21).
- A second way in, not instead of `docker save`: listing by `exec`
  can't tell layers apart, which an image's view is for (asked for
  2026-12-21).
- Files are read with `docker cp`, not `exec cat`: it needs nothing in
  the container, and keeps the bytes as they are.

## Open questions
- **A container with no find or ls** (distroless, scratch). `docker cp
  {container}:{folder} -` lists any folder with nothing in the
  container, but sends everything under it: `/` would be the whole
  file system. Use it only as the last way, with a warning on large
  folders, or say the container can't be listed and only read by path?
- **Stopped containers.** `docker cp` works on them and `exec` doesn't;
  with the question above settled, the same way could list a stopped
  container. Wanted?

## Later
- Putting several files, or a folder, at once.
- Marking what the container changed over its image
  (`docker container diff`), signed as a layer's changes are.
- Opening a container's image from the container, to compare.

## Revision history
- v1 (2026-12-21): planned.
- v2 (2026-12-21): phase 1 done.
- v3 (2026-12-21): phase 2 done.
- v4 (2026-12-21): phase 3 done.
- v5 (2026-12-21): phase 4 planned: putting files in, one container,
  containers only.
- v6 (2026-12-21): one file at a time; a container with no user said
  so before putting.
- v7 (2026-12-21): phase 4 done.
