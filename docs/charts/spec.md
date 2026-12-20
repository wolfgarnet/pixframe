# Charts

Status: **phase 6 done**. All phases done. Phases wait for confirmation.

## Goal
Charts in `coreframe`, drawn by the framework in the theme's colours:
line and area graphs, scatter plots, bars, pies and donuts, and box plots.
Colourful and pleasant to look at, and still read right: the colours are
chosen and checked, not picked by eye. A chart is a widget like the table:
it takes typed data, follows the mouse and the keys, and its points can be
links that open a detail modal.

## Non-goals
- A plotting library for every case. No maps, 3D, polar or radar charts,
  log scales or two y-axes. Two measures of different scale are two
  charts.
- Live streaming data. A chart is given its data, as a table is given
  rows; the app gives it new data to refresh.
- Rendering to files (PNG, SVG). Export gives the data, not the picture.
- Charts in goreview itself. The payroll app is the first user.

## Roll our own, or use a library?
Looked at:

| Library | What it is | Fit |
|---|---|---|
| gonum/plot | Scientific plots; draws onto a vg canvas, which can be an `image.Image` | Solid, but academic in look. No pie without a third-party package (last released 2023). |
| wcharczuk/go-chart | Line, bar, pie; draws to PNG or SVG with its own fonts | Made for servers. Its main branch moved to an incompatible v3. |
| go-analyze/charts | Fork of go-chart: line, bar, pie, radar, funnel | Same model: a picture rendered whole. |

All three render a still picture with fonts and colours of their own. In
the window that means: render to an image, upload it, again on every
resize, theme change and hover. No tooltips, no highlighting, no keys, no
links, no animation, and text in a face that isn't the app's. Making one
fit the theme costs about what drawing it ourselves does.

Ebiten already has what drawing needs: `vector.Path` with `Arc`,
`ArcTo`, `QuadTo` and `CubicTo`, `FillPath` and `StrokePath` with
anti-aliasing, and `text/v2` with the app's face. The table and detail
stack draw by hand the same way.

**Decision (proposed): roll our own**, as `coreframe/chart`. No new
dependency.

## Design notes

### Package
`coreframe/chart`, imports `look`, `widgets`, `detail` (for links) and
nothing of goreview's. Split as the table is:
- `model.go`: the data types.
- `scale.go`: linear and time scales, nice ticks, labels.
- `stats.go`: quartiles and whiskers for box plots.
- `layout.go`: plot area, axes, legend, from the widget's rectangle. Pure,
  so tested without a window.
- `draw.go`, `input.go`: drawing; mouse, keys, hit testing.
- `palette.go`: series colours (below).

### Model
```go
type Kind int // Line, Area, Scatter, Bar, StackedBar, Pie, Donut, Box

type Chart struct {
	Kind   Kind
	Title  string   // what it shows, not what to conclude
	XLabel string
	YLabel string
	Series []Series
	Format func(value float64) string // values in tooltips and on axes
}

type Series struct {
	Name   string
	Points []Point     // line, area, scatter, bar: X a number, a time or a category
	Values []float64   // box: raw values; quartiles are worked out
	Colour color.Color // nil: the next palette slot
}

type Point struct {
	X     float64
	Time  time.Time
	Label string        // a category, a slice's name
	Y     float64
	Link  *detail.Link  // opens a modal, as a table cell's link does
}
```
X is a number, a time or a category, as the table's cells are typed. A box
plot takes raw values and works out median, quartiles and whiskers (1.5
IQR), with outliers as dots; summary numbers can be given instead.

### Colour
- **Series palette.** Eight categorical colours in a fixed order, chosen
  so neighbours stay apart under colour blindness. Two sets, one for
  light and one for dark backgrounds; the chart picks by the theme
  background's OKLab lightness (`look` has the conversions). Starting
  point, light then dark:
  blue `#257de0`/`#338ced`, orange `#f47230`/`#e76624`,
  aqua `#00b894`/`#00a888`, yellow `#f2a600`/`#d28e05`,
  magenta `#ee7fac`/`#e24d8b`, green `#008a17`/`#0aac23`,
  violet `#6a4ce2`/`#9887ef`, red `#ec4647`/`#eb6263`.
- **Themeable by the app.** The framework's theme stays as it is. An app
  theme that has `SeriesColours() []color.Color` gives the slots; one
  that doesn't gets the defaults for its background. The app can make
  them settings colours of its own (`series.1` …) through `look`'s extra
  colours. goreview, which has no charts, is untouched. A test checks the
  defaults' neighbours stay apart, as seen and under protanopia and
  deuteranopia (OKLab ΔE ×100: 15 and 8 at least).
- **Contrast.** Four light slots are under 3:1 on white, so a chart's
  values are always readable another way: tooltips, and the table view.
- **Rules.** A colour follows its series, never its rank: hiding a series
  doesn't repaint the others. A ninth series folds into "Other". Text is
  in the theme's text colours, never a series colour. Scatter plots, where
  every pair can touch, use at most three series.
- **Grid and axes** in `Dim`, faint; the data is the colourful part.

### Marks: what makes it pleasant
- Lines 2 px, rounded joins; optional smooth curves (Catmull-Rom through
  the points as cubics), never overshooting the data's range.
- Areas filled with a vertical gradient of the series colour, fading to
  the background.
- Bars with 4 px rounded data ends, square at the baseline, a 2 px gap in
  the background colour between neighbours and stacked segments.
- Pie and donut slices separated by a 2 px gap; the donut's hole shows
  the total or the hovered slice. More than six slices fold into "Other".
- Box plots: the box in the series colour, lightened; median as a strong
  line; whiskers thin; outliers as dots ringed in the background.
- **Hover:** the mark under the mouse lifts (a slice slides out, a bar
  brightens), the rest dim slightly, and a tooltip in the detail card's
  look gives name and value. Lines and areas get a crosshair snapping to
  the nearest X, with every series' value in one tooltip.
- **Motion:** on new data, marks grow in from the baseline (bars, areas)
  or sweep round (pie) over ~300 ms, eased. Off with the window's
  effects off.
- **Scale:** sizes in pixels times `kit.Scale`, as everywhere.

### Legend and keys
- A legend for two series or more, its entries clickable to hide a
  series. Up to four lines are named at their ends instead, when the ends
  sit apart.
- Keys: ← → move along points, ↑ ↓ between series, Enter opens a point's
  link, Escape leaves. `t` shows the data as a table (the accessible view,
  and the way to export).

### Export
The chart's data, not its picture: `t` opens it as a `table.Table`, which
already exports as JSON, CSV, Markdown or text. No new export code.

### Testing
No window. Tested: ticks and labels, scales, quartiles, layout
rectangles, slice angles, hit testing (which mark is at a point),
folding into "Other", palette slots apart in OKLab. The example app gets
a chart, built by its test. The user checks the visuals.

### Where it lives
Both, as decided:
- **In a panel.** `chart.Chart` is a widget, placed as a table is.
- **From a table.** "Show as chart" on a table opens a modal with the
  table's shown rows (filter applied; marked rows only, when any are
  marked). Escape goes back to the table.

### The form
"Show as chart" asks which columns to plot, once:

| Field | Asks | Choices |
|---|---|---|
| Kind | Which chart | Bars, stacked bars, lines, area, scatter, box plot, donut, pie |
| X | What runs along the bottom; for a donut the slices, for box plots the boxes | Date, text or number columns; a date by day, week, month, quarter or year |
| Values | What is measured, a series each | Number columns, one or more; one for a donut or pie |
| Split by | Optional: a column whose values become series | Text columns, or none |
| Combine | How rows on the same spot add up | Sum (default), count, average, min, max |

Only columns that fit are offered. The answers name columns, not their
places, so they survive a query that adds a column.

### Defaults from data sources
The answers are a `chart.Setup`. Where they come from, first found wins:
1. **The answers kept** from the last time this table was charted, as
   the export dialog keeps its answers (`SetLast`, `Last`).
2. **The data source's default.** A query that knows how it is best seen
   gives a `Setup` with its table: "totals per account" says bars, date
   by month, amount, split by account. The app passes it on; the
   framework doesn't know the app's data sources.
3. **The form**, when neither is there, or a column a setup names is
   gone.

With answers from 1 or 2, "Show as chart" opens straight to the chart; a
key opens the form to change them. A setup that names a column the table
lacks is dropped, with a notice, and the form opens.

### First user
The payroll app: totals per account over periods, amounts per payroll or
employee, spreads of amounts. So bars and lines come first; time on X
by period (month) matters more than numeric X; money values need the
app's own `Format`.

## Phases
1. **Model, scales, stats, palette.** Types; linear scales with nice
   ticks and labels; periods; bands for categories; box statistics; the
   default palette, the app's own, and the OKLab test. No drawing.
   *Done:* `model.go` (Kind, Axis, Chart, Series, Point), `scale.go`
   (`Nice`, `Labels`, `FormatValue`, `Bands`, `Split`, `Every`),
   `period.go` (day, month, quarter, year), `stats.go` (`Summarize`),
   `palette.go` (`Palette`, `SeriesColoured`); `look.Lightness` and
   `look.Difference`.
2. **The widget; bars and lines.** Layout, axes, grid, legend; grouped,
   stacked and horizontal bars; lines; hover with tooltip, crosshair on
   lines.
   *Done:* `frame.go` (series lined up on X; points at one place add
   up), `layout.go` (title, legend, axes, bars, stacks, lines; pure),
   `hover.go` (what the mouse is on; smooth curves), `view.go` and
   `draw.go` (the widget). The example app's Chart menu charts its
   sales in place of the table. `GUIDE.md` has a Charts part.
3. **"Show as chart" from a table.** `Setup`; turning a table's rows
   into series by it; the form; answers kept; a data source's default.
   The payroll app can use charts from here on.
   *Done:* `setup.go` (`Setup`, `Combine`, `Check`, `Guess`,
   `FromTable`; names in JSON and YAML), `dialog.go` (`Dialog`: the
   chart over the window, its own form over it). The example's Sales
   menu has "Show as chart" (Ctrl+G), starting from a setup as a data
   source would give.
4. **Area, scatter, box plots.** Gradient areas; scatter (three series
   at most); box plots from raw values or summaries.
   *Done:* areas fade from the line to zero, the lines drawn over
   them; scatter points ringed in the background; box plots side by
   side per category, up or along, from points, raw values or a
   summary. Tooltips for a box give its numbers. The example's Chart
   menu has an area, a scatter of kilos against sales, and prices per
   fruit as box plots.
5. **Donut and pie; motion.** Slices with gaps, six at most and the rest
   as "Other", the hole's total; grow-in and sweep animations; hiding
   series from the legend.
   *Done:* `slices.go` (slices as series; layout; finding a slice),
   `grow.go` (marks part grown). Hiding from the legend came in phase
   2. The example's Chart menu has a donut of sales per fruit and a pie
   per market.
6. **Keys, links, table view; guide.** Keyboard movement, links to
   detail modals, `t` for the table; `GUIDE.md` section; the example
   app's chart.
   *Done:* `keys.go` (keys, links, the table view, Escape), `grid.go`
   (the chart's numbers as a table). `Table.Escape` is exported, so the
   chart's table view goes back a step at a time. The example's charts
   open their fruit.

## Decisions
- **Box plots** are the box diagrams: median, quartiles, whiskers at
  1.5 IQR, outliers as dots.
- **The payroll app** is the first user; it sets the order of the phases.
- **A donut by default**, a pie on request, at most six slices.
- **Both** a widget in a panel and "show as chart" from a table.
- **Data sources give defaults** for "show as chart"; kept answers win
  over them.
- **Series colours** are the app theme's when it has them; the
  framework's theme gains no colours (goreview has no charts).

## Later
- **Lines named at their ends** instead of a legend, for up to four
  lines whose ends sit apart.
- **Settings for series colours**, when the payroll app wants users to
  set them: its theme's `SeriesColours`.

## Open questions
1. **Week as a period?** Payroll runs monthly; is a week ever wanted?

## Revision history
- 2026-12-12: Draft. Libraries compared; rolling our own proposed.
- 2026-12-12: Box plots, payroll app first, donut default, panel and
  table modal decided. Phases reordered: bars and lines first, "show as
  chart" third.
- 2026-12-12: The form and data sources' defaults described. Series
  colours left to the app's theme, not the framework's.
- 2026-12-12: Phase 1 done. Ticks step by 1, 2, 2.5 or 5, picked by how
  near they come to the count asked and how little of the axis they
  leave empty; 2.5 only where it puts no fraction on whole numbers.
  Axis labels count in k, M and G from 10 000, 10 million and 10
  billion, but only as far as the step stays whole (2500, not 2.5k;
  250k, not 0.25M); tooltips write values in full, thousands set apart by a
  space. Quarter added as a period.
- 2026-12-12: Phase 2 done. `Chart.Smooth` added (monotone curves, so a
  line never swings past its values), brought forward from "marks".
  Numbers as categories, as years, are written plainly. Lines' dots
  show only where points are at least 14 px apart; the one hovered
  always, ringed in the background. The hovered category is shaded
  for bars and gets a line down through it for lines; with a series
  hovered, the others fade. Stacked bars' tooltips add a total. A
  widget swapped out of a layout keeps its place, so the example
  clears it; the guide's pitfalls say so.
- 2026-12-12: Phase 3 done. The data source's default is
  `Dialog.SetInitial`. The form offers only the kinds drawn so far,
  and grows as phases add kinds. "Least" and "most" name min and max.
  Split series go in their values' order, not the rows', so a filter
  doesn't recolour them. Counting needs no measured column. With no
  answer yet, the form starts from a guess: the first date column, the
  columns summed in groups. The chart stays open under the form, so
  cancelling the form goes back to it; `c` or "Change…" opens it.
- 2026-12-12: Phase 4 done. A box plot's points at one place are its
  values, so a table's rows chart as boxes per category and series;
  `Series.Values` and `Series.Summary` are a box of the series' own.
  From a table, scatter and box plots take each row's value rather
  than combining them, and counting is refused for them. A row with
  nothing along the bottom is left out (it was placed at zero). Areas
  are filled by triangles a step, coloured by corner, so they fade
  towards zero; a step that crosses zero is cut there. Scatter plots'
  three-series limit is advice in the guide, not enforced.
- 2026-12-12: Folding, from phase 1's rules, done now: splitting by a
  column of many values (every sale) filled the chart with its legend.
  Past eight series, the seven largest by total keep their colours and
  the rest fold into Other, drawn in the quiet text colour. From a
  table they fold from their rows, so an average of the rest is right;
  `Fold` does it for a chart given whole, and the view always folds.
- 2026-12-12: Phase 5 done. A donut's or pie's slices are made series
  (one series sliced by place, or several a slice each), so the
  legend, hiding, colours and folding needed nothing new; the legend
  adds each slice's share. Values below zero are left out of a whole.
  Gaps are lines of the background over the seams, so they are even
  from the hole out. Motion is not tied to the window's effects, which
  are a finish over the window, not motion: `View.Still` turns it off.
  Marks grow in over 350 ms, eased out; the mouse is matched against
  the whole layout meanwhile. From a table, a donut or pie measures
  one column and splits by none.
- 2026-12-12: Phase 6 done. A pick made by keys keeps until the mouse
  moves, and its tooltip sits by its mark. Links come from points; from
  a table, from the column along the bottom when it has `Link`. The
  table view is a `table.Table` in the chart's place: a row a place
  and a column a series, a row a box, or a row a slice with its share;
  hidden series are in it. `View.IgnoreKeys` for a chart beside a
  table. Not done: naming up to four lines at their ends instead of a
  legend; the legend stays (see Later).
- 2026-12-18: Week added as a period, asked for by a running log: from
  Monday, as ISO 8601, labelled "2026 W53" by the ISO year and week.
  Added after Year so the others keep their numbers; the form offers
  the periods shortest first.
- 2026-12-18: Periods are matched by the calendar day they start on, not
  by `time.Time`: points in another zone than the first (summer and
  winter time, as a running log's runs are) matched no period and were
  dropped. "Show as chart" groups rows by the same day.
- 2026-12-18: Lines are drawn a segment a sub-path: as one, a long
  wiggly line had holes, as ebiten counts a stroke's fan of triangles in
  4 bits a pixel and wraps past 15.
- 2026-12-19: `View.OnDoubleClick`: a double click off the legend, for
  the app to open the chart in a window of its own.
- 2026-12-19: `View.LegendHovered`: the series whose legend entry the
  mouse is on, for the app to say more of it than its name.
- 2026-12-20: `Chart.BarNames`: bars side by side, each series' name
  written upward under its bar, between it and the category's label,
  the plot raised for the longest (a third of the chart at most). Laid
  twice: names go only where the bars are as wide as a line of text.
