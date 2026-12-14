# Live graphs

Status: **phase 3 done**. All phases done. Phases wait for confirmation.

## Goal
A panel that graphs events as they happen: time along the bottom, moving
with the clock, and how many events fell in each stretch of time up the
side, the scale growing and shrinking with the counts. The app records
events as they come, from any goroutine; the framework counts them,
keeps their history, and redraws at an interval. The span shown is set by
the app (one hour, say), and the user can zoom it, pause the graph and
look back through the history kept.

## Non-goals
- Measured values (a queue's length, memory in use): a graph of what
  something was at each moment. Counting events is asked for; values can
  come later on the same axis (see Later).
- Storing history between runs. The history is in memory, as long as
  the app keeps it; an app that has its events stored elsewhere records
  them again, with their own times, when it starts.
- Every chart kind. Lines and stacked areas; bars perhaps later.
- Replacing `chart`. A `chart.Chart` is given whole and stays so; this is
  a widget of its own that borrows `chart`'s scales and colours.

## Design notes

### Package
`live`, beside `chart`, importing `chart` for `Nice`, `FormatValue` and
the palette, and `look`, `widgets`. Two parts, as the table and its rows
are two:
- `Counts`, the model: the events counted, safe from any goroutine.
- `View`, the widget: draws a `Counts`, on the UI goroutine.

An app keeps the `Counts` and hands it to background work; the work
never sees the widget. This keeps the house rule that only the UI
goroutine touches widgets, with one exception named in `GUIDE.md`:
recording into a `Counts`.

### Counts
```go
counts := live.NewCounts(live.CountsOptions{
	Bucket: time.Second,    // the finest stretch counted
	Keep:   24 * time.Hour, // how far back history goes
})
counts.Record("errors", time.Now())              // one event
counts.RecordN("bytes", time.Now(), 1500)         // an amount
counts.Declare("errors", colour)                  // optional: order, colour
```
- Buckets are aligned to the wall clock (14:05:00, 14:05:01, …), kept in
  a ring per series, so recording is a lock, an index and an add.
  Memory is `Keep / Bucket` numbers a series: 24 hours by the second is
  86,400, about 700 KB.
- An event older than `Keep` is dropped; one in the future (another
  machine's clock) counts in the current bucket.
- Series show in the order declared, then the order first recorded.
  Past eight, they fold into Other, as charts do.
- `Now func() time.Time` in the options, for tests.

### The view
```go
graph := live.New(kit, counts, live.Options{
	Span:     time.Hour,                 // what shows at first
	Spans:    []time.Duration{5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour},
	Interval: time.Second,               // how often it moves on
	Kind:     live.Lines,                // or live.Area, stacked
	Title:    "Events",
})
graph.Register(window)
```
- **Time axis:** a continuous clock, not `chart`'s periods: ticks at
  round times that suit the span (every 10 minutes for an hour, every
  minute for 5 minutes), written 14:10, with the date when the span
  passes midnight. The right edge is now.
- **Points:** the span is shown in about 120 stretches, each a whole
  number of buckets rounded to a nice length (10 s, 30 s, 1 m, 5 m).
  The y axis says what one is: "per 30 s". Re-binning is done from the
  fine buckets, so zooming needs no new data.
- **The stretch still filling** at the right edge is drawn faint and
  dashed, so a line doesn't seem to dive at the end of every interval.
- **Y axis:** `chart.Nice` from zero to the largest count shown. It
  grows at once when a count passes the top, and shrinks only when the
  counts have stayed under half the top for a while, easing down; so a
  quiet minute doesn't make the scale jump.
- **Moving on:** the layout is worked out again each `Interval`, not
  each frame, so an hour of thousands of events a second costs as much as
  a quiet one. Drawing slides smoothly between intervals when `Still` is
  off.
- Colours, legend, hover and hidden series as `chart.View` has them.

### Zoom and look back (phase 3)
- `+` and `-`, and Ctrl+wheel, step through `Spans`.
- `←` and `→`, the wheel and a drag move back and forth in history. Off
  now, the graph is **paused**: it stops moving, says so in its corner
  ("Paused · End follows"), and counting goes on behind.
  `End` (or Escape) follows now again.
- `IgnoreKeys`, as `chart.View`'s, for a graph beside a table.
- The tooltip gives the stretch's times and each series' count.

### Testing
`Counts` without a window, with a fake clock: buckets, wrap-around,
dropping old events, re-binning, and `go test -race` with many
goroutines recording. The view's layout is pure, as `chart`'s is:
ticks for each span, the scale's growing and shrinking, the faint last
stretch, pausing and following.

### Example
A tab or panel in `example/` with a goroutine that makes events in three
series at a rate that drifts, so the scale moves both ways.

## Phases
1. **Counts.** The model in `live/`: buckets, recording from any
   goroutine, `Keep`, series order, re-binning a range into stretches.
   Tests, `-race`. No widget.
2. **The view.** Clock axis and ticks, y scale that grows and shrinks,
   lines and stacked areas, legend, the faint last stretch, moving on
   each `Interval`, the span set by the app. Its place in the example,
   and a section in `GUIDE.md`.
3. **Zoom and look back.** Spans by keys and wheel, pausing, moving
   through history by keys, wheel and drag, following again, tooltips,
   hiding series from the legend.

## Decisions
- Y is a count a stretch, labelled with the stretch: "per 30 s". Its
  size changes as the user zooms, which the label says.
- Bars are a third kind, in phase 2.
- The title gives the total in the span: "1,204 events in the last
  hour".

## Open questions
- None yet.

## Later
- Measured values on the same clock axis.
- A threshold line the app sets, with the counts over it in the
  warning colour.

## Revision history
- 2026-12-14: Proposed. Choices made: events counted, not values;
  several series by name; recorded from any goroutine; the span set by
  the app, zoomed by the user, who can pause and look back. `chart`'s
  non-goal "live streaming data" stands for `chart.View`; this is its
  own widget.
- 2026-12-14: Open questions settled (see Decisions): a count a
  stretch, bars in phase 2, the total in the title.
- 2026-12-14: Phase 1 done. `Counts` with `Record`, `RecordN`,
  `Declare`, `Names`, `Bucket`, `Keep`, `Now`, and `Stretches(end,
  span, step)`, which regroups the buckets into stretches that line up
  with the wall clock and says whether the last is still `Filling`.
  `StepFor(span, bucket, stretches)` picks a round stretch length. Each
  ring place remembers which bucket it holds, so nothing is cleared as
  time goes on, and a count past `Keep` reads as zero even before its
  place is reused. `Keep` defaults to an hour, not a day: a day by the
  second is 1.4 MB a series (counts and bucket numbers), so an app asks
  for it. Folding past eight series is left to the view.
- 2026-12-14: Phase 2 done. `View` with `Options{Span, Interval, Kind,
  Title}`, `SetSpan`, `SetKind`, `Still`, `Colours`; kinds `Lines`,
  `Area` and `Bars`, the last two stacked. The layout is pure and laid
  each frame from the stretches last read, so the graph slides with the
  clock between readings; the counts are read each `Interval`, a
  stretch more than the span so the left edge is drawn as it slides.
  Ticks fall on round times from local midnight, a day's ticks are
  written as the date. `Counts.Totals` added, for the title. Differed
  from the plan: the y label is in words ("per 30 seconds", "per
  minute"), as the title's "in the last hour" is; the stretch still
  counting is faint, not dashed; past eight series fold by order, not
  by size as charts do, so a series keeps its colour as its counts
  change; the scale's top is five at least, so a quiet graph counts
  whole events. No `Register` yet: the graph takes no keys or mouse
  until phase 3. In the example, a third choice, Live, on the switch
  shows made-up shop visits in place of the table.
- 2026-12-14: Phase 2, found in the window: no marks showed. They were
  filled on a sub-image, to clip them to the plot, and ebiten draws a
  smooth fill only when that very image is used again; it settles now.
  Tests can't read pixels without a running game, so the guide's
  pitfalls say so.
- 2026-12-14: Phase 3 done. `+`/`-` and Ctrl+wheel step through
  `Options.Spans` (by default a minute to a day, those `Keep` holds,
  and `Span`), keeping the right edge; between two spans, a step goes
  to the nearer one that way. `←`/`→` move a tenth of the span, a
  wheel notch a twentieth, a drag as far as it went; a click without
  moving three pixels doesn't pause. Home goes to the oldest kept,
  End and Escape follow, and reaching now follows by itself. Paused,
  the title gives the times ("from 11:49 to 11:59", with the day for
  six hours and more, with seconds under five minutes) and "Paused ·
  End follows" shows at the right in the accent colour; it is read
  each Interval at its own end and moves up as history goes past
  `Keep`. The tooltip gives the stretch's times, "still counting" for
  the last, each series' count and, stacked, their total; lines get a
  dot at the stretch, bars a shaded band. A legend click hides a
  series by name, so it stays hidden as series come and fold. Differed
  from the plan: a change the user makes (span, kind, series hidden)
  moves the scale at once, as waiting ten seconds after hiding the
  largest series looked broken; `Counts.Totals` gives totals by name,
  not a slice in `Names`' order, which a series recorded between two
  calls could have put out of step.
- 2026-12-14: Phase 3, after a look: zoom keeps the time under the
  mouse where it is, not the right edge, while the mouse is on the
  plot (`ZoomAt`); off it, the right edge stays. Zooming in left of
  now so pauses the graph, and zooming out to now follows again.
- 2026-12-14: Zoom, after another look: it didn't feel as if it zoomed
  about the mouse. Two reasons: a live graph zoomed out can't keep the
  mouse's time without its right edge passing now, and the spans are
  three to five times apart, so the graph is drawn anew rather than
  growing about a point. Ctrl+wheel now zooms smoothly (`ZoomBy`), a
  factor of 1.2 a notch, a touchpad's fraction of a notch by as much,
  to whole seconds, from the shortest span to the longest; `+` and `-`
  still step through the spans. Past now, zoom stops at now and
  follows (chosen over showing the empty future, or pausing). The
  title says a span zoomed to rounded: seconds under two minutes,
  minutes under two hours, hours under two days.
- 2026-12-14: Zoom checked in the window with a log of each step: the
  time under the mouse held to the second. What looked like zooming at
  the left was the wheel without Control, which moves through time.
