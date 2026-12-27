# Graphs

Status: **phase 2 done**. All phases done.

## Goal
A widget that draws a directed graph, nodes and the edges between them,
laid out by the framework, in the theme's colours: for call graphs,
imports, types, dependencies, flows. The app gives nodes and edges; the
widget lays them out, draws them, follows the mouse and the keys, and
says which node was hovered, clicked or double-clicked. A graph of tens
of nodes reads at a glance; one of a few hundred still lays out quickly
and can be panned and zoomed.

First user: goreview's codebase browser (its `docs/codebase/spec.md`,
phase 5): a function's callers and callees, a module's package imports,
a package's types. Later, its Mermaid flowcharts (its phase 6).

## Non-goals
- Undirected or force-directed layouts. Layered is what code and flows
  read best as; one layout, done well.
- Editing a graph by hand: dragging nodes to new places, drawing edges.
  The layout is the widget's; the app changes the data.
- Clusters drawn as boxes around nodes (Mermaid subgraphs). Later:
  built in `docs/markdown/spec.md`, phase 1.
- Rendering to files (PNG, SVG).
- Thousands of nodes. The app cuts a graph to a size that reads (see the
  cut count below).

## Roll our own, or use a library?
The layered (Sugiyama) layout is well known and short to write for the
sizes here; Graphviz is a C program, and the Go ports of dagre are
unmaintained. Drawing is the chart's: `vector.Path` and `text/v2` in the
app's face. **Proposed: roll our own**, as `pixframe/graph`, no new
dependency.

## Design notes

### Package
`pixframe/graph`, split as the chart is:
- `model.go`: the data types.
- `layout.go`: layers, order, coordinates. Pure: it takes the node sizes
  and gives positions and edge routes, so it is tested without a window.
- `view.go`, `draw.go`, `input.go`: the widget, drawing, mouse and keys.
- `recipe.go`: its kind.

### Model
```go
type Graph struct {
	Nodes     []Node
	Edges     []Edge
	Direction Direction // LeftToRight (default) or TopToBottom
	// Centre is the node the graph is about, drawn marked and shown
	// first: "" for none.
	Centre string
}

type Node struct {
	ID     string
	Label  string
	// Detail shows under the label, dimmer: a package, a file and line.
	Detail string
	// Group picks the node's colour from the palette: nodes alike, alike.
	Group  int
	// Cut counts nodes left out beyond this one, drawn as a badge, "+12".
	Cut    int
}

type Edge struct {
	From, To string
	Label    string
	// Dashed is an edge of another sort: an interface's implementation,
	// a call through an interface.
	Dashed   bool
}
```

### Layout
1. Cycles: edges found going back in a depth-first walk from the centre
   (then from each node not reached) are reversed for the layout, and
   drawn the right way.
2. Layers: each node's layer is its longest path from a source. The
   centre's callers then sit before it, its callees after.
3. Long edges pass through a dummy point in each layer they cross, so
   they bend around nodes rather than through them.
4. Order within a layer: a few sweeps down and up, each node placed at
   the barycentre of its neighbours in the layer before, which keeps
   crossings few.
5. Coordinates: layers apart by the widest node in them plus a gap;
   nodes in a layer stacked by their size, then pulled toward their
   neighbours where there is room (one pass each way, then averaged).
6. Edges: straight runs through their dummy points, smoothed into
   quadratic curves, ending in an arrow on the node's side.

Node sizes come from a measuring function the widget gives (label and
detail in the app's face), so the layout knows nothing of fonts.

### Drawing
- Nodes: rounded boxes, the group's colour as a left band and a faint
  fill, label in the text colour, detail dimmed. The centre has the
  accent's border. A cut count is a small chip at the node's edge.
- Edges: the dim colour, dashed where asked; the label at the middle.
- Hover: the node under the mouse and its edges in the accent colour,
  the rest dimmed; an edge hovered shows its label in a tooltip.
- Keys move between nodes along edges (arrows), and Enter is a click.
  The node in focus is marked as the hovered one is.

### Pan and zoom
- Drag the background to pan; the wheel scrolls, Ctrl+wheel zooms around
  the mouse, as the chart's zoom does.
- Fit, Zoom in and Zoom out are actions, for the app's keys and menus.
- A new graph fits the view, the centre kept in it; a graph laid out
  again (another depth) keeps the centre where it was on screen.

### The app's hooks
- `OnClick(node string)`, `OnDoubleClick(node string)`,
  `OnHover(node string)` ("" when it leaves).
- `SetGraph(Graph)` lays out again; `Focus(node string)` moves to one.

### Recipe
Kind `github.com/wolfgarnet/pixframe/graph`, options:
```json
{ "source": "deps", "from": "from", "to": "to", "label": "label",
  "direction": "left-to-right", "centre": "" }
```
Each record of the source is an edge, its nodes the values of `from` and
`to`. A recipe in `recipes/` shows a small graph from a JSON file.

## Phases

### Phase 1: layout
- The model, and the layout: cycles, layers, dummy points, ordering,
  coordinates, edge routes, as above. Pure functions.
- Tests: a chain, a diamond, a cycle (drawn the right way, laid out
  as if broken), a long edge (bends through dummies, crosses no node),
  crossings fewer than the order given for a known case, centre's
  callers before it and callees after, top to bottom the same graph
  turned, 300 nodes laid out in well under a frame's time budget.

### Phase 2: the widget
- `View` draws a laid-out graph in the theme's colours; hover, focus,
  click, double click, pan, zoom, fit; tooltips on edge labels.
- Its recipe kind, its `GUIDE.md` section, a place in the example, and
  a recipe in `recipes/`.
- Tests: hit testing a node and an edge; keys moving along edges; fit
  keeping the centre; the recipe made from JSON.

Then goreview's phase 5 uses it, pinned at the commit after phase 2.

## Built (phase 1)
- `graph/model.go`: `Graph`, `Node`, `Edge`, `Direction`, and what the
  layout gives: `Layout` of `Placed` nodes (box, layer, order) and
  `Route`s (points, reversed, self), in the graph's order; `Spacing`
  with `DefaultSpacing` (56 between layers, 18 between nodes) for its
  zero fields.
- `graph/layout.go`: `Lay(graph, measure, spacing)`, as the design
  notes say:
  - Cycles: a depth-first walk from the centre, then each node not
    reached in the graph's order; an edge back to a node on the walk is
    reversed, and its route turned back, so it is drawn from its From.
  - Layers: the longest path; then a node nothing points to moves to
    just before the nearest node it points to.
  - Long edges: a dummy in each layer they cross; the route bends
    through them.
  - Order: first as the walk found the nodes, then eight sweeps by
    barycentre, down and up, keeping the order with fewest crossings.
  - Places: stacked, then eight rounds pulled toward the neighbours'
    average, each the average of the nearest feasible places from
    either end; a dummy takes half the gap.
  - Across: each layer as deep as its deepest node, nodes centred in it;
    routes leave and enter the sides facing the layers.
  - The layout moved to start at 0, 0, sized to hold everything.
- Errors: two nodes with one ID; an edge naming no node.
- Tests: chain, diamond, cycle, long edge, crossings, centre, top to
  bottom, sizes, self edges and a lone node, errors, 300 nodes.

Differed from the plan:
- 300 nodes lay out in about 8 ms here, half a frame, not "well under";
  a graph is laid out once, not each frame, so it is left at that. The
  test allows 200 ms, so a slow machine doesn't fail it.
- Smoothing the routes into curves is drawing: phase 2.
- `graph/` is in `CLAUDE.md`'s layout now; its `GUIDE.md` section, recipe
  kind and example place come with the widget in phase 2.

## Built (phase 2)
- `graph/view.go`: `View`, made with `New(kit)`, given a graph with
  `SetGraph`. It lays the graph out with the kit's face and scale, and
  fits it in once it has a size: whole, at its size or smaller, or, if
  it would be smaller than 0.6, at 0.6 about its centre. A new graph
  with the same centre keeps that centre where it was on the screen.
  - Mouse: a drag pans (past 3 pixels; a press let go in place is a
    click), the wheel scrolls, Ctrl+wheel zooms about the mouse, 0.2 to
    3. A click picks a node and calls `OnClick`; another within half a
    second, `OnDoubleClick`. `OnHover` as the mouse comes onto a node
    and leaves.
  - Keys: along the layers to the nearest node the picked one points
    to, or back; across to the nearest node that way in its layer.
    With none picked, the centre first. Enter clicks; Escape lets go of
    a pick made by keys. `IgnoreKeys` leaves them to others.
  - `Actions()`: Fit the graph in, Zoom in, Zoom out, with no keys;
    the recipe part gives them Ctrl+0, Ctrl+= and Ctrl+-.
  - `NodeAt`, `EdgeAt` (within 5 pixels of a route), `Pick`, `Picked`,
    `Hovered`, `Fit`, `ZoomAt`, `Pan`, `Mouse` and `Key` for tests.
- `graph/draw.go`: nodes as rounded boxes over the header background,
  tinted by the group's colour, with a band of it on the left; label,
  then detail dimmed; a chip at the top right with "+N" for `Cut`. The
  centre's border is the accent; the hovered or picked node's too,
  thicker. Edges are curves through their points (a quadratic curve at
  each bend), arrows at the end; dashed edges are dashed along their
  straight stretches; labels sit on a patch of the background at the
  middle, once zoomed to 0.6 or more. A self edge is a loop over the
  node. While a node is hovered or picked by keys, it, its edges and
  its neighbours stand out and the rest fade. Text is drawn with the
  face resized to the zoom, so it stays sharp. Group colours are the
  chart's palette, or `Colours`.
- `graph/recipe.go`: the kind, its options as the design notes say
  plus `group`; `GraphOf(records, options)`; listed in
  `recipe/builtin`.
- `recipes/plan/`: a job's steps from a CSV file, each after what it
  waits for, coloured by who does it.
- The example: a Trade tab in the garden's group, where the fruit
  goes from the garden to the buyers.
- `GUIDE.md`: a Graphs section, and a graph of a source.
- Tests: hit testing nodes and edges; fitting, and a large graph shown
  about its centre; a new graph keeping its centre in place; zoom
  keeping the point under the mouse; click, double click, drag, hover;
  keys both ways; drawing every kind of graph; the actions; the
  recipe; the plan app; the example's tab.

Differed from the plan:
- The recipe's `group` option is new: a source's records colour the
  node each leads to (the step a plan's row is about), by the first
  that does. A record with one end only names a node alone.
- Edge tooltips show an edge's label; the label is drawn on the edge
  too, so the tooltip is for when zoomed out.
- No icon for the plan recipe; it is optional.

## Open questions
- Edge routes: smoothed polylines (proposed) or orthogonal elbows?
  Smoothed reads better for call graphs; elbows suit flowcharts. One
  now, the other later if Mermaid wants it.
- Should a graph larger than the view show a small overview (minimap)?
  Proposed: later, if pan and fit are not enough.

## Revision history
- v1 (2026-12-27): spec written, for goreview's codebase browser.
- v2 (2026-12-27): phase 1 built: the layout.
- v3 (2026-12-27): phase 2 built: the widget, its recipe kind, the plan
  recipe, and its place in the example.
- v4 (2026-12-27): the shapes question settled: in the graph, built with
  the Mermaid flowcharts (docs/markdown/spec.md).
