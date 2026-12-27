# Markdown with diagrams

Status: **phase 2 done**. All phases done.

## Goal
Markdown shown as a document of blocks, so a diagram can stand between
paragraphs: text as the renderer draws it now, code, and Mermaid
flowcharts drawn by the graph widget. Links in the text can be clicked,
and the app says what a link opens. The Markdown page, and so the notes
recipe, shows diagrams too.

First user: goreview's codebase browser (its `docs/codebase/spec.md`,
phase 6): Markdown files of a repository, and an AI's answers, which
often hold a flowchart.

## Non-goals
- All of Mermaid. Flowcharts only; sequence diagrams need a layout of
  their own, and pie and xy charts would be the chart's. Later, if
  asked for.
- Mermaid's styling: `classDef`, `class`, `style`, `linkStyle` and
  `click` are read and ignored, so a diagram that has them still draws,
  in the theme's colours.
- Proportional fonts, sizes and weights in text. Text stays the one
  monospaced face the renderer is made for.
- Images. An image's alt text shows, as now.
- Editing. The document shows; the app edits elsewhere.

## Phases

### Phase 1: flowcharts in the graph
- `graph`:
  - Node shapes: `Shape` on a node: rounded (the default, as now), box,
    stadium, circle, diamond. A diamond and a circle are sized to hold
    the label.
  - Directions: `RightToLeft` and `BottomToTop`, beside the two there
    are: the layout of the other way, mirrored.
  - Clusters: `Graph.Clusters`, each an ID, a label and its nodes,
    drawn as a box with its label around them. Ordering keeps a
    cluster's nodes beside each other in each layer, so the box holds
    only its own as far as the layers allow; a node in two clusters
    belongs to the first. Clusters in clusters: the inner one's box
    inside.
- `graph/mermaid`: `Parse(source) (graph.Graph, error)` for a
  flowchart:
  - The header: `graph` or `flowchart`, and `TD`, `TB`, `LR`, `RL`,
    `BT` (top to bottom when left out).
  - Nodes: `id`, `id[text]`, `id(text)`, `id([text])`, `id((text))`,
    `id{text}`, quoted text (`id["a (b)"]`), and `<br>` in text as a
    line break. A node's first text is its label; text given again
    later replaces it, as Mermaid does.
  - Edges: `-->`, `---` (no arrow, drawn as one), `-.->` (dashed),
    `==>` (thick: drawn as a plain edge), labels as `-->|text|` and
    `-- text -->`, chains (`a --> b --> c`) and `&` (`a & b --> c`).
  - `subgraph id [title]` … `end`, nested; `direction` inside one is
    read and ignored.
  - `%%` comments, `;` between statements, blank lines.
  - An error names its line and what was expected: "line 3: an edge or
    a node, found `--x`".
- Tests: the layout with each direction and with clusters (boxes hold
  their nodes; no node of another cluster inside where the layers
  allow); the parser on each construct, on the ignored ones, and on
  errors; drawing each shape.
- A GUIDE.md note in the graph section; the plan recipe or the example
  gains a cluster.

### Phase 2: Markdown as blocks
- `markdown.Blocks(source) []Block`: the source cut into blocks, each a
  kind (text, code, diagram), its source, its first line, and for code
  its language. A fenced block whose language is `mermaid` is a
  diagram.
- Links: the renderer writes `[text](target)` as a link the text area
  can click (its BBCode `link`), with `Style.Link` its colour. Render
  without links is as now, for the places that show Markdown in a list.
- `markdown/document`: a widget of blocks in a column, scrolled as one:
  - Text and code blocks rendered as the page renders them now.
  - A diagram parsed by `graph/mermaid` and shown by a graph view as
    tall as its layout needs, at most a share of the document's height
    (a setting); larger ones fit inside and can be panned and zoomed.
    The wheel scrolls the document; Ctrl+wheel zooms the diagram under
    the mouse, and a drag pans it.
  - A diagram that can't be parsed shows as code, with the reason above
    it, dimmed.
  - `OnLink(target)`: the app opens what a link names. Without it,
    links show and do nothing.
  - `SetText(source)` keeps the scroll where it was when the new text
    starts as the old did, as an answer streaming in does.
- `markdown/page` shows a document, so the page kind and the notes
  recipe draw diagrams. Its options are unchanged.
- Tests: blocks from a source with each kind; links rendered and
  clicked; a document with text, a diagram and a broken diagram laid
  out in order; the page and the notes recipe still built from JSON.
- GUIDE.md: Markdown documents; the example's notes or a tab gains a
  diagram.

## Built (phase 1)
- `graph/model.go`: `Shape` (`Rounded`, `Square`, `Stadium`, `Circle`,
  `Diamond`); `RightToLeft` and `BottomToTop`; `Cluster` and
  `Graph.Clusters`, `Layout.Clusters`; `Edge.Thick` and `Edge.Bare`;
  `Spacing.Cluster` (12).
- `graph/layout.go`:
  - Mirrored directions: the layers' places negated, then moved to 0.
  - Clusters: each node's clusters, outermost first; a long edge's
    points take the clusters both its ends share. After each sort of a
    layer, a second sort keeps each cluster's vertices together, the
    cluster where its vertices are on average. Clusters side by side
    keep one order in every layer (as the walk first found their
    nodes), taking the averages among them in that order, so their
    boxes don't cross.
  - The gap between vertices of different clusters takes each box's
    room; left to right, also the label's, above the cluster's first
    node.
  - After placing, each cluster is pushed clear of the whole of the
    sibling before it, in every layer, with what follows it in each
    layer: a box spans its layers, and the pull toward neighbours can
    bring one layer's edge past the next cluster's start. Inner
    clusters first.
  - Boxes: around the nodes and inner boxes, with room, and the label's
    height on top. Errors: a cluster naming a node or a parent not
    there, two with one ID, one inside itself.
- `graph/draw.go`: each shape, labels of several lines centred in any
  shape but the rounded box, which keeps its band; other shapes are
  tinted whole by their group and bordered in its colour. Clusters
  drawn first, the outer under the inner, faint, with their label at
  the top left. Thick edges twice as wide, bare ones with no arrow.
- `graph/view.go`: keys for the mirrored directions; clusters drawn in
  order of depth.
- `graph/mermaid`: `Parse`, as the phase says, plus `[[ ]]`, `[( )]`,
  `{{ }}` and `> ]` (drawn as boxes, hexagons as diamonds), `:::class`
  after a node, `--o` and `--x` (drawn as arrows), `<-->` (one arrow),
  and `ErrNotFlowchart` for another kind of diagram. A bare ID is a
  box, as in Mermaid.
- The recipe's `direction` takes the two new ones; the example's Trade
  graph has the garden and the markets in boxes; GUIDE.md says it all.
- Tests: every direction; clusters holding their nodes and the inner
  box, apart from each other and from nodes outside, both ways; cluster
  errors; shapes holding their text; mirrored keys; drawing a flowchart
  with every shape, clusters and edge kind; the parser on each
  construct, styling left out, and its errors.

Differed from the plan:
- Thick and bare edges are drawn, not plain: one field each was all it
  took.
- The push apart after placing is new: ordering alone kept clusters
  apart within a layer, but not their boxes, which span layers.

## Built (phase 2)
- `markdown/blocks.go`: `Blocks(source)`: text, code and diagram
  blocks with their first line and language; an unclosed fence runs to
  the end, as `Render` shows it.
- `markdown.Style.Targets`: links written as the text area's
  `[link=N]`, N the target's place; their addresses no longer follow
  them. Without it, `Render` is as before.
- `graph.View.Embedded`: the wheel alone left to the page; a new size
  fits the graph again.
- `markdown/document`: the column in the kit's `Scroll`, which already
  left Ctrl+wheel to what is under the mouse. Text in `widget.Text`
  wrapped to the column's width, set as the room changes. Diagrams in a
  box of their height: the layout's, between 120 pixels and 60% of the
  document. `SetText` keeps the scroll and the diagrams' views when the
  text grows; `Restyle` makes the text again, links' colours too.
  `Shown`, `Links`, `Click`, `Diagrams` for tests.
- `markdown/page` shows a document; `Document()` gives it, for links.
- The notes recipe's Markdown help has a link and a flowchart.
- GUIDE.md: a Markdown document; the page's section.
- Tests: blocks of each kind; clickable links, and plain ones as
  before; a document with text, a diagram, code and a broken diagram,
  laid out in order, a link clicked, a long line wrapped; text growing
  keeping the scroll and the diagram's view; restyling; a page and the
  notes recipe with a diagram.

Differed from the plan:
- Links are numbered, not named by their target: the text area's link
  tag can't hold spaces or a closing bracket.
- A diagram's view is kept while its source is unchanged, panned and
  zoomed as it was, beyond the scroll the plan kept.
- The example gained no diagram; the notes recipe has one, and the
  example's Trade tab its clusters from phase 1.

## Design notes
- The parser is in pixframe, beside the graph, not in the app: the
  document draws diagram blocks itself, and every app that shows
  Markdown gets them.
- A cluster is laid out by ordering, not by a layout of its own: the
  barycentre sweeps sort by cluster first within a layer. It keeps the
  layout one algorithm; what it can't keep apart, a node of another
  cluster crossing a box, is rare in hand-written flowcharts.
- Thick edges (`==>`) and edges with circles or crosses at their end
  (`--o`, `--x`) draw as plain edges; the parser reads them so a
  diagram that has them still draws.
- Diagram heights: as tall as the layout at its size, up to 60% of the
  document's height by default, never less than 120 pixels at scale 1.

## Open questions
- Should a diagram open larger, as a graph page over the document, on a
  double click on its background? Proposed: later, if the inline view
  is too small to read.
- Edge routes for flowcharts: the smooth curves the graph draws now,
  or elbows? Proposed: curves, as now.

## Revision history
- v1 (2026-12-27): spec written, for goreview's codebase browser.
- v2 (2026-12-27): phase 1 built: shapes, directions, clusters, the
  Mermaid flowchart parser.
- v3 (2026-12-27): phase 2 built: blocks, links, the document, the page
  on it.
- v4 (2026-12-27): after use by the first app: `Document.Style` for the
  app's own colours; an unclosed Mermaid fence is code, so a diagram
  still arriving doesn't flicker as a broken one.
- v5 (2026-12-27): edge labels placed by the layout, in the first gap
  their edge crosses, made deep enough for them; drawn after the nodes.
  A long label was hidden behind them.
- v6 (2026-12-27): all phases confirmed.
