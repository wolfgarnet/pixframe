# Mermaid charts

Status: **phase 3 done**. All phases done. Phases wait for confirmation.

## Goal
Mermaid's `pie` and `xychart` drawn where flowcharts and sequence
diagrams are drawn now: in a Markdown document, between paragraphs, by
the chart widget, in the theme's colours, with its tooltips. A number
in a doc or an AI's answer ("time by stage", "requests per month")
shows as a chart, not as code.

First user: goreview, whose Markdown files and answers show these
blocks as code with the reason ("a pie: not a flowchart").

## Non-goals
- Mermaid's other diagrams: class, state, entity, Gantt, mind maps,
  quadrant, Sankey, timelines.
- Mermaid's styling and config: themes, `%%{init}%%` blocks, colours
  per series. Read and left out, so a chart that has them still draws.
- Charts the widget can't draw: a chart is what `chart.Chart` holds,
  plus the two additions phase 1 makes.
- Editing. The chart shows; the app edits elsewhere.

## Phases

### Phase 1: what the chart needs
- Lines over bars: `Series.Line` in a bars chart draws that series as
  a line through its categories' middles, over the bars, in its own
  colour, with its points; the legend marks it as a line. Stacked
  bars stack only the series that aren't lines. Other kinds ignore
  it.
- A fixed range: `Chart.YRange`, a least and a most, when given, is
  the Y axis' extent, its ticks within it; values outside it are
  clipped at its edge. Not given, the axis is worked out as now.
- Both in the chart form and its settings only if cheap; otherwise
  they are for code and parsers, said in GUIDE.md.
- **Built:**
  - `Series.Line` and `Chart.YRange` (a `Range{Least, Most}`) in
    `chart`.
  - A line's points are out of the bars and the stacks. Its values
    widen the scale, but a stack's total and its tooltip's "Total"
    leave them out.
  - Over horizontal bars, a line runs down the categories. It grows in
    from zero across, and the mouse finds its points across.
  - A line's legend entry is a stroke with a dot.
  - A fixed range keeps its own ends and is ticked at round steps
    inside them. An empty range (most not above least) falls back to
    the values.
  - Code only: the chart's setup has no `Horizontal` or `Smooth`
    either, so the form doesn't offer these.
  - The example's bar charts gain "Average per market" as a line.
- Tests: lines over bars laid out and drawn, hovered and in the table
  view; stacked bars with a line; a fixed range's ticks, a value past
  it clipped; every existing chart test still passing.

### Phase 2: the parser
- `chart/mermaid`: `Parse(source) (chart.Chart, error)`:
  - `pie`, with `showData` and `title` on its line or its own:
    `"label" : value` a slice each, in order. `showData` writes each
    slice's value after its name. A value not a number, or below zero,
    is an error naming its line; zero is a slice of nothing, kept.
  - `xychart` or `xychart-beta`, with `horizontal` after it:
    - `title "…"` or `title …`.
    - `x-axis "title" [a, b, "c d"]` (categories), or `x-axis "title"
      1 --> 10` (numbers: the series' values spread evenly across), the
      title optional.
    - `y-axis "title"`, and `y-axis "title" 0 --> 100`: the fixed
      range.
    - `bar [values]` and `line [values]`, each a series, with an
      optional name in quotes before the list: `bar "2025" [1, 2, 3]`;
      unnamed, they are "Bar 1", "Line 2", in order. All bars and no
      lines is a bars chart; all lines, a lines chart; both, bars with
      lines over them.
    - Values of different lengths are an error naming the series; no
      x-axis takes the categories 1, 2, 3 as many as the longest series.
  - `%%` comments, blank lines, and `accTitle` / `accDescr` read and
    left out. Another kind of diagram is `ErrNotChart`.
- Tests: each statement and its forms, the left-out ones, the errors;
  a parsed chart laid out by the widget without a problem.
- **Built:**
  - `chart/mermaid.Parse`, as planned. It also skips front matter
    (`---` … `---`) and `accDescr { … }` over several lines.
  - Unnamed series are "Bar" and "Line", numbered among their kind
    only when there are several ("Bar 1", "Bar 2", "Line"), counting
    the named ones too.
  - `showData` writes the value as Mermaid does: "Dogs [386]".
  - A range that runs backwards (`10 --> 1`) is an error. So is an
    unknown statement; nothing past the header is silently dropped
    except what is listed as left out.
  - A horizontal chart of lines alone draws upright: the chart lays
    only bars and boxes along.
  - Bars on a number axis show their places as categories, labelled by
    the numbers, as the chart does with bars on numbers.

### Phase 3: in Markdown documents
- `markdown/document`: a `mermaid` block that is neither a flowchart
  nor a sequence diagram is tried as a chart; one of none of the kinds
  still shows as code, with the reason.
- A chart's box: a fixed height, a share of the document's height
  between the least a diagram is given and a most (proposed: 280 pixels
  at scale 1). Its marks grow in once, when first drawn; a chart kept
  while its source is unchanged doesn't grow in again as text arrives.
  The wheel stays the page's (the chart's zoom is off).
- `Shown()` reads "[chart: pie, 4 slices]" or "[chart: bars, 3 series,
  12 categories]"; `Charts()` gives the chart views.
- The notes recipe's Markdown help gains a pie.
- Tests: a document with a flowchart, a sequence diagram, a pie, an
  xychart and a block of another kind, each as it should show; a chart
  arriving shows as code until its fence closes, then is drawn and
  kept.
- goreview needs nothing but the pin.
- **Built:**
  - Charts in documents, as planned. A chart's box is its share of the
    document's height, from 120 to 280 pixels at scale 1. Its marks
    grow in when the chart is made, and a block kept because its source
    is unchanged isn't made again.
  - `Shown()` writes "places" instead of "categories" for a number
    axis.
  - Not planned: a block of no known kind now gives a reason naming
    every kind ("a gantt: not a flowchart, sequence diagram, pie or
    xychart"). The flowchart's word alone misled once there were three
    kinds.
  - The notes recipe's help gains a pie and an xychart.
  - Also not planned, asked for: the example's "Harvest" tab in the
    Garden group, a Markdown report with a pie, bars with a line over
    a fixed range, horizontal bars, and a gantt block shown as code.

## Design notes
- The parser lives beside the chart, as `graph/mermaid` and
  `sequence/mermaid` do beside theirs; the document picks by trying
  each, the flowchart's reason kept for a block of no kind.
- A pie past six slices folds the smallest into Other, as the chart
  does for any pie; Mermaid draws them all.
- `x-axis` numbers (`1 --> 10`) make X a number axis: a series' n
  values at n places spread evenly from the least to the most.
- `horizontal` lays bars along, as `Chart.Horizontal` does; lines over
  horizontal bars follow them.

## Open questions
None.

## Settled questions
- A chart's height in a document is fixed: its share of the height, up
  to 280 pixels at scale 1. Seeing it in use may change that.
- `showData` puts the values after the names in the legend, as Mermaid
  does.
- Lines over bars are a change to the chart, not two charts drawn over
  each other: the table view, the tooltip and the legend want one
  chart.

## Revision history
- v1 (2026-12-28): spec written, for goreview's Markdown files and
  answers.
- v2 (2026-12-28): phase 1 built. Lines over bars settled as a chart
  change.
- v3 (2026-12-28): phase 2 built. `showData` settled: in the legend.
- v4 (2026-12-28): phase 3 built; all phases done. The example's
  Harvest tab added. A chart's height settled.
