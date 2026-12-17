# Undocked windows

Status: **phase 6 done**, waiting for confirmation. Phases wait for
confirmation., waiting for confirmation. Phases wait for
confirmation.

## Goal
The user takes what a view shows out of the app into a window of its own
on the desktop: a query's result, a table, a chart, or in an editor an
animation, a video, or a preview. The app's view is then free for the
next thing. Undocked windows are real OS windows: the user moves them to
another monitor, tiles them, and sets them side by side to compare.

## Non-goals
- Docking a window back into the app. Close it instead.
- Undocking a widget as it is, with its state in memory. A view is
  rebuilt in the other window, from what the app sends (see the
  alternatives below).
- More than one OS window in one process.
- Decoding video or animation formats. That is the app's code, run in
  the viewer; the framework carries the data and the frames.

## Why another process
Ebiten runs one game in one OS window per process, and `RunGame` runs
only once. Its author has declined to change this. A second window
therefore needs a second process: the app starts its own binary again
as a *viewer*.

## Alternatives weighed
- **Data only.** The viewer rebuilds a table or chart from a snapshot.
  It's exact, and it needs no app code, but only kinds the framework
  knows can be undocked.
- **Pixels for everything.** The app draws every view offscreen and
  streams frames to a thin window that sends input back. Any widget
  works and stays live. But every view costs a stream, input has to be
  injected into ebitenui per UI, every key takes a round trip, and every
  window dies with the app. Rejected as the mechanism. Frames are kept
  as one kind of content for the cases that need them (see "Heavy
  content").
- **Recipe.** The viewer runs the app's own code to build one view from
  a payload the app chose.
- **Chosen: recipes as the mechanism, asks back to the app, and
  snapshots as built-in kinds.** The framework starts viewers, carries
  a payload and messages both ways, and gives the window around the
  view. The app registers kinds that build views from payloads, and
  handlers that answer viewers' asks. The framework ships a table kind
  and a chart kind of its own, so an app that wants nothing more gets
  exact copies for free.

## Design notes

### Package
A new package `undock`.

- **Kinds.** A kind is a name and a builder, typed by its payload:
  ```go
  kinds := undock.NewKinds()
  undock.Register(kinds, "query", func(viewer *undock.Viewer, payload Query) error { ... })
  ```
  The same `kinds` value goes to `Serve` and to `Open`, so both
  processes know the same kinds. There is no package-level registry.
  The built-in kinds are in every `Kinds` and use reserved names
  (`pixframe.table`, `pixframe.chart`).
- **Asks.** The app registers handlers on its host, typed by the
  request and the answer. Only the app answers, so handlers aren't
  among the kinds, which both processes make:
  ```go
  undock.Handle(host, "detail", func(request DetailRequest) (Detail, error) { ... })
  ```
  A builder calls `viewer.Ask(request, done)`. The handler runs in the
  app, and `done` gets the answer in the viewer.
- **In the app:** `host := undock.NewHost(kinds, window, HostOptions{Class})`,
  then `host.Open("query", payload, undock.Options{Title})` starts the
  viewer and sends it the payload. `Open` checks that the kind
  is registered and that the payload is of its type before it starts
  anything.
- **At the top of `main`:** `undock.Serve(kinds, options) bool`. If this
  process is a viewer, it reads the header and the payload, makes the
  window, calls the kind's builder, runs the window, and returns true;
  `main` then returns. Otherwise it returns false at once.
- **`undock.Viewer`** is what a builder gets: the kit, the
  `pixframe.Window`, the content area to fill, the menu and status bar
  to add to, and `Ask`. It is the same set of parts the app uses in its
  own window, so a builder can share the app's code for the view.

### The rule: viewers ask, they don't open
A viewer runs the app's code, but it must not open what the app holds
exclusively: a database with one connection, a lock, a device. It asks
the app instead. The app answers from the connection it already has,
taking turns with its own work, so it needs no locking.
- Files that can be read by several processes at once (assets, images,
  videos) the viewer may read itself. This is the cheap way to heavy
  content.
- Settings and the recent files belong to the app. A viewer reads
  nothing from them and writes nothing to them.

### Viewer mode
- The viewer is marked by an environment variable
  (`PIXFRAME_UNDOCK=1`), not a flag. Apps parse their own flags, and a
  flag of ours would collide with them or be rejected.
- `os.Executable()` finds the binary. `exec.Command` starts it.
- `Serve` must come before the app's start-up has side effects: opening
  the database, a single-instance lock, settings written back, the
  recent files. This is the main thing the guide must teach.

### The channel
- One channel both ways: two pipes, given to the viewer as extra file
  descriptors (`cmd.ExtraFiles`, fd 3 and 4). Stdin, stdout and stderr
  stay the process's own. The viewer runs the app's code, and a stray
  print to stdout must not corrupt the stream.
- Windows has no `ExtraFiles`: there the viewer inherits handles of
  anonymous pipes, named in the environment (phase 6). macOS works as
  Linux does.
- **Messages are framed:** a length, a type, an ID (pairing an ask with
  its answer), and a body in `encoding/gob`. Gob, not JSON: JSON fails
  on NaN and ±Inf, drops `time.Time`'s zone name, and is larger and
  slower for big data.
- **Large messages are cut into chunks** (around 1 MiB), and small
  messages go between them. An ask is then never stuck behind a large
  payload or answer. Each side reads on its own goroutine and hands
  complete messages to the UI through a poll.
- **What it carries:**
  - from the app: the header (wire version, kind, title, theme, scale,
    icon as PNG, X11 class), the payload, answers, theme switches, and
    a close;
  - from the viewer: asks, and that it has closed.
- **The version** lets the viewer refuse cleanly when it doesn't match,
  as happens when the binary is upgraded while the app runs.
- **EOF** means the other side is gone.

### Asks
- They are asynchronous. The viewer stays responsive, and a builder
  shows its own "working" state while it waits.
- In the app, handlers run from a poll on the UI goroutine. Polls run
  under modals and blocks too, so an ask is answered while the app is
  busy, in turn with the app's own work. A handler with slow work starts
  it in the background and answers later (`undock.Handle` also takes a
  handler that answers through a callback).
- An error crosses as text. Error types and wrapping are lost across
  processes.
- When the app has quit, an ask fails at once with an "app is closed"
  error. What the viewer holds stays on screen.

### Built-in kinds: snapshots
- A snapshot crosses once, as the payload when the window opens. Then
  the viewer holds it, and it never changes. It stays readable after the
  app quits.
- **Table.** Columns (plain data), each row's cells, and the view's
  state, so the window opens as the user saw it: sorts, the filter,
  column filters, grouping, folded groups, wrap, column widths and
  marks. The table needs `State()` and `SetState()`; marks and column
  filters have no getter as a whole yet. Every row the table holds is
  sent, not only those that pass the filter, so the user can clear the
  filter in the viewer.
- **Chart.** `chart.Chart` without its functions. `Series.Colour` goes
  as RGBA. `Chart.Format` becomes a named format (see open questions).
- **Links and detail.** The functions a snapshot loses (`Row.Detail`,
  `OnLink`) turn into asks: the snapshot carries a row's key, and the
  viewer asks the app for its detail or a link's content. A snapshot
  with no handlers has no links.
- Snapshot windows have copy, export, and the table's and chart's own
  keys, as in the app.

### Heavy content: animations, video, previews
There are four ways to get heavy content into a viewer, from cheapest to
most costly. An app picks one per kind:
1. **By reference.** The payload names the content: an asset's path, a
   clip, a frame range. The viewer reads the files itself and decodes
   and plays them with the app's code. Nothing heavy crosses. This is
   the default for assets on disk.
2. **Run it in the viewer.** For a preview of something the app
   simulates (an animation with parameters, a particle system), the
   payload is the setup and the viewer runs it. It looks the same, as
   long as the setup is the whole input.
3. **By value.** The payload, or an ask's answer, carries the data
   itself: an image, a sound, a decoded clip that isn't on disk.
   Chunking keeps the channel responsive. It costs a copy and the memory
   on both sides, so it suits megabytes, not gigabytes.
4. **By stream: frames from the app** (phase 4). When only the app can
   make the pixels, such as the game's live viewport in the editor, the
   app sends frames:
   - The pixels go through shared memory (a `memfd` mapped on both
     sides, given as another extra file), not the channel. The channel
     says only "frame N is ready".
   - A small ring of buffers, latest wins. A slow viewer drops frames,
     and never makes the app wait.
   - The cost is in the GPU, not the pipe: the app reads pixels back
     from an offscreen image (`ReadPixels`) and the viewer uploads them
     (`WritePixels`). At 1920×1080 that is about 8 MB each way per
     frame. 30–60 fps at moderate sizes is realistic. Full-size 4K at 60
     fps is not.
   - Input can go back as asks (a click in the viewport), but each one
     takes a round trip. That's fine for picking, not for playing.

### The viewer window
- A `pixframe.Window` with a menu bar, a status bar and the help page,
  made by `Serve`, and filled by the builder.
- Its title is the one given to `Open` (for example `Query 3 · 14:05`).
- Its theme and scale are the app's, from the header. The icon is the
  image given to `pixframe.SetIcon`, kept and sent. The X11 class is the
  app's, so the taskbar groups viewers with the app.
- It never asks about unsaved work. A double Escape closes it, as in the
  app.
- Placement is a cascade from the app's window, through
  `ebiten.SetWindowPosition`. Wayland, and some compositors under
  XWayland, ignore it, so it is a wish, not a promise.

### Lifetime
- The app keeps a list of its viewers: `Windows()` to count them and
  `CloseAll()` to close them.
- By default viewers close when the app quits, since EOF on the channel
  makes them quit. That also leaves no orphans when the app crashes.
  An option keeps them open instead (phase 3).
- If a viewer cannot start (no display, binary gone), the app shows a
  problem in its notice. It is not a crash.
- The app waits on each viewer in a goroutine, so no zombies are left.

### Example
- A recipe kind that asks: a view of the example's data, built by the
  example's own code, that gets its rows by asking the app.
- "Undock" on its table and its chart, using the snapshots.
- A small animation undocked by reference or run in the viewer, and in
  phase 4 a stream of frames.
- `main` calls `Serve` first. Building the example shows that it all
  works alone.

### Tests
- No test starts a process or a window. `Open` goes through a starter
  that tests replace. Both ends of the channel are tested in-process,
  over `io.Pipe`s. The viewer is built from the stream, as the example's
  test builds the app.
- Messages: framing, chunking, small messages between a large one's
  chunks, EOF on either side.
- Asks: pairing by ID, answers out of order, errors, the app gone.
- Round trips: payloads, headers, and snapshots of every cell kind, NaN,
  zones and empty tables.
- Refusals: an unknown kind, a payload of the wrong type, a wrong
  version.

### Done in phase 1
- `look.SourceOf` and `look.EffectSourceOf` write a theme as a Source
  that `Make` lays over any base to give it back. The hello carries
  this as text. The viewer makes a `look.Theme` from the window's colours
  in it, and hands the whole source to the builder for an app's own
  colours. A live theme holds colours only, so the host takes the effect
  from `Window.Effect`.
- `pixframe.Icon()` is the image last given to `SetIcon`, so the host
  sends it without being told.
- `undock.Loop` opens viewers in the test's process: `host.UseLoop`,
  then `loop.Next()` builds the one opened, as `Serve` would. Apps test
  their kinds with it.
- `Host.Windows()` counts the open viewers. It came early, as tests
  wanted it.
- The viewer has a Window menu with Close, the status bar with the
  notices, and the app's face through `ServeOptions.Text`. It has no
  help page of its own yet: the builder registers one if it wants.
- When the app quits, viewers stay open with what they show, and their
  asks fail with `ErrAppClosed`. Closing them with the app is phase 3.
- On Windows, `Open` returns an error saying undocking works on Linux
  and macOS only.

### Done in phase 2
- `table.State` and `SetState`: sorts, the filter, column filters, the
  group and folded groups, wrap, widths dragged to, marks, only marked.
  `table.Expanded(row)` too.
- `host.OpenTable(table, TableOptions{Options, Chart})` and
  `host.OpenChart(view, ChartOptions{Options, Format})`, the kinds
  `pixframe.table` and `pixframe.chart`, in every `Kinds`.
- Row detail: rows that had a `Detail` are marked in the snapshot. In
  the viewer, opening one shows "asking the app…", asks, and opens the
  row again with the answer, once. The host keeps the rows for that, per
  viewer (asks a viewer alone may make), not by a handler of the app's.
  An app needn't write anything for detail.
- Links: `undock.HandleLinks(host, func(link) (detail.Detail, error))`.
  With it, a snapshot's table, chart dialog, chart and detail fields
  follow links by asking; the viewer shows the answer in its own detail
  stack. Without it, links are plain.
- Open question 1: **named formats** (`ServeOptions.Formats`). A name
  the viewer doesn't know fails the build, and the app says so.
- Open question 2: **yes**. `TableOptions.Chart` sends the table with a
  chart setup; the viewer opens the chart dialog over the table, so the
  user can change the chart or go back to the rows.
- A table snapshot's viewer has a Table menu: Export, Show as chart,
  Change the chart, Mark all shown, Clear marks, Wrap rows. Ctrl+E and
  Ctrl+G as in the example.
- Example: Sales → Undock a copy, Undock as a chart, Undock, asking the
  app; Chart → Undock the chart shown. Its sales chart is written with
  a "sold" format, named in `serveOptions`.

### Done in phase 3
- Open question 3: **viewers close with the app** by default.
  `HostOptions.Outlive` keeps them open. EOF on the channel closes a
  viewer, so a crash closes them too.
- `host.CloseAll()` sends each viewer a close and ends its channel; an
  outliving viewer closes too.
- Theme: the host writes the app's theme every 20 ticks while viewers
  are open, and sends it to each viewer whose last one differs. The
  viewer makes its colours again in place, so the kit's live theme
  follows, and calls `Viewer.OnTheme`.
- Cascade: viewers open 32 units down and right of the app's window,
  one step more for each, eight steps then back. `ebiten.WindowPosition`
  panics before the loop runs, so `UseLoop` gives the corner instead.
- Example: View → Switch theme (dark and light), and View → Close
  undocked windows.

### Done in phase 4
- `host.OpenStream(StreamOptions{Options, FrameWidth, FrameHeight})`
  gives a `Stream`: `Send(image)` (GPU read back, in the loop),
  `SendPixels(premultiplied RGBA)`, `OnClick`, `Open`, `Close`, `Size`.
  The kind `pixframe.stream` is in every `Kinds`.
- Memory: a memfd on Linux, a file made and removed at once elsewhere,
  mapped shared by both, given to the viewer as fd 5. A 64-byte header,
  then three frames. A triple buffer: one word holds which frame is
  between and whether it is fresh; the app swaps its written frame in,
  the viewer swaps its shown one out when fresh. Both by atomic swaps,
  so neither waits, and "frame N is ready" needs no message: the viewer
  looks each tick.
- Clicks cross as an ask only that viewer may make, answered by
  `OnClick` on the UI's goroutine.
- When the window closes, the host lets the memory go; `Send` then fails
  with `ErrStreamClosed`.
- The loop maps the same memory in the test's process, so tests run the
  real shared memory, not a stand-in. `Send` can't be tested: ebiten
  reads pixels back only while its loop runs.
- `golang.org/x/sys` became a direct dependency (memfd, mmap).
- Example: View → Stream a turning apple, drawn on the CPU each tick and
  sent with `SendPixels`; a click turns it the other way.

### Done in phase 5: frames in the app's own kinds
- `host.OpenStreaming(kind, payload, StreamOptions)` opens one of the
  app's kinds, with frames' memory, and gives the `Stream`.
  `OpenStream(options)` is it for the framework's window of frames
  alone.
- The frames' size goes in the hello, so any viewer knows it has frames.
  `viewer.Frames()` maps them once, and gives an `undock.FrameView`: a
  widget the builder lays out with its own. A viewer opened without
  frames gets an error.
- `FrameView.OnClick` sends a click to the app's `Stream.OnClick`, as
  now; a builder sets its own, or nil. `FrameView.OnFrame` is told of
  each frame taken, with its tag.
- A tag: `Stream.Tag`, a number the app sets, goes with each frame sent,
  8 bytes before each frame's pixels. `FrameView.Tag()` is the tag of the
  frame shown: a frame number, or a time, for a timeline to follow
  without asking each tick.
- Example: the turning apple became a kind of the example's own, with
  Pause (Play when paused) and Reverse buttons that ask the app, and a
  status line of the turn shown, from the tag. A click on the apple no
  longer reverses it: the button does, and the click says where it fell.
- `FrameView.PixelAt`, `Size` and `Frames` are exported too, for a
  builder's own input over the frames.

### Done in phase 6: Windows
- No named pipes: Windows has anonymous pipes (`os.Pipe`) and lets a
  child inherit chosen handles (`SysProcAttr.AdditionalInheritedHandles`,
  each marked inheritable first). Only those are inherited.
- A handle keeps its number in the child, so the app names them in
  `PIXFRAME_UNDOCK_HANDLES`: the viewer's reading end, its writing end,
  and the frames' memory when it has frames. The viewer reads them once
  and clears the variable.
- Frames' memory: `CreateFileMapping` on the paging file, mapped by
  `MapViewOfFile` on both sides. The triple buffer above is unchanged.
- `TestMemoryIsShared` maps the memory twice through a second handle,
  on every platform; `TestHandlesInTheEnvironment` writes and reads the
  handles' variable.
- Verified by vetting and building the package and its tests for Windows
  here; it runs only on a Windows machine, where the user runs the tests
  and the example. Not yet run there.

## Phases
1. **The mechanism.** `Kinds`, `Register`, `Handle`, `Open`, `Serve`,
   `Viewer`, `Ask`. The channel on extra file descriptors, with framed,
   chunked messages and a version. Viewer mode by environment. The
   viewer window with the app's theme, scale, icon, title and class.
   The example's recipe kind that asks. A GUIDE section, with the rule
   on where `Serve` goes, and that viewers ask rather than open.
2. **Snapshots.** `table.State()` and `SetState()`. The built-in table
   and chart kinds, with copy and export in the viewer, and links and
   detail as asks. "Undock" on the example's table and chart.
3. **Lifetime and look.** Viewers close with the app, or outlive it by
   an option. `Windows()` and `CloseAll()`. Theme switches reach open
   viewers. Cascade placement.
4. **Streams.** Frames from the app through shared memory, latest wins,
   and input back as asks. A stream in the example.
5. **Frames in the app's own kinds.** A window of one of the app's kinds
   can be opened with frames: its builder places them as a widget among
   its own controls, which ask the app. Each frame carries a tag the app
   gives, as its number, for the controls to follow.
6. **Windows.** The channel on anonymous pipes and the frames' memory on
   a file mapping, their handles inherited by the viewer, named in the
   environment.

## Pitfalls
- **The app's start-up in the viewer.** If `Serve` is not first, every
  viewer opens the database, takes the single-instance lock, writes
  settings, and adds to the recent files. Only the guide and the
  example can guard against this.
- **A recipe is not a snapshot.** A recipe that asks for its rows gets
  them as they are now, which may not be what the user saw. An app that
  wants an exact copy sends the rows.
- **Asks wait on the app.** A long query in the app holds up a viewer's
  ask, and a handler that does slow work on the UI goroutine freezes the
  app. Slow handlers answer from the background.
- **Payload types must match in both processes.** They do, because it is
  the same binary, unless it is upgraded while the app runs. Then the
  version catches it.
- **Streams are bound by the GPU readback,** not the pipe. Keep frames
  small, or send by reference.
- **`go test` binaries must never start a viewer**, hence the starter.
  `go run` works: its binary lives while the app does.
- **Platforms.** Windows passes handles, not file descriptors, and maps
  memory by a file mapping (phase 6). On macOS each viewer may get its
  own Dock icon. Linux comes first.
- **Cost.** Each viewer is a process with a GL context and fonts: a few
  hundred milliseconds to open, and memory for what it holds. `Open`
  should show a notice while the viewer starts.

## Open questions
1. ~~Chart formats~~: named formats (phase 2).
2. ~~A chart made from a table~~: yes, the table and its setup (phase 2).
3. ~~Close with the app~~: yes, unless `Outlive` (phase 3).
4. Keep a viewer's place and size between runs? Probably not.
5. Can the one-connection database be opened read-only by another
   process? It changes nothing in the design (viewers still ask), but it
   would let a heavy recipe read without going through the app.

## Later
- A help page in viewers, from the keys of what they show.
- Keys and drags back over a stream, not only clicks.

## Revision history
- 2026-12-16: first draft, snapshots only.
- 2026-12-17: rebuilt around app kinds with payloads (recipes); snapshots
  became built-in kinds. Pixels and multi-window weighed and rejected.
- 2026-12-17: asks back to the app in phase 1, and the rule that viewers
  ask rather than open, for an app with one database connection. One
  framed, chunked channel on extra file descriptors in place of stdin.
  Heavy content: by reference, run in the viewer, by value, or streamed
  frames through shared memory (phase 4).
- 2026-12-17: phase 1 done. Handlers moved from the kinds to the host;
  `Options` for a viewer's window; `Loop` for tests; `look.SourceOf`
  and `pixframe.Icon` added. No help page in viewers yet.
- 2026-12-17: phase 2 done. Named chart formats; a table snapshot can
  open as a chart; detail asked by the host's kept rows, links by
  `HandleLinks`.
- 2026-12-17: phase 3 done. Viewers close with the app unless
  `Outlive`; `CloseAll`; themes follow; windows cascade.
- 2026-12-17: phase 4 done. Streams of frames through shared memory, a
  triple buffer; clicks back as asks.
- 2026-12-17: phase 6 done, not yet run on Windows. Anonymous pipes and
  a file mapping, handles inherited and named in the environment.
- 2026-12-17: phase 5 done. Frames in the app's own kinds
  (`OpenStreaming`, `Viewer.Frames`, `FrameView`), and a tag with each
  frame.
