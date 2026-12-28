# Sequence diagrams

Status: **phase 3 done**, waiting for confirmation. All phases built. Phases wait for
confirmation.

## Goal
Mermaid sequence diagrams drawn where flowcharts are drawn now: in a
Markdown document, between paragraphs, and as a part of their own. Who
talks to whom, in order: participants side by side, their lifelines
down the page, messages as arrows between them, with notes,
activations and the blocks that say when (`loop`, `alt`, `opt`, `par`).

First user: goreview, whose Markdown files and AI answers draw
flowcharts (`docs/markdown/spec.md`) and show sequence diagrams as code
with the reason.

## Non-goals
- Mermaid's other diagrams: class, state, entity, Gantt, pie, charts.
- Styling: `rect`'s colour, `box`'s colour, themes and init blocks.
  Read and left out, so a diagram that has them still draws, in the
  theme's colours.
- `create` and `destroy` of participants, `links` and `link` menus,
  `properties`, `details`: read and left out where Mermaid allows it,
  an error naming its line otherwise.
- Editing. The diagram shows; the app edits elsewhere.
- Proportional fonts. Labels use the kit's faces, as the graph's do.

## Phases

### Phase 1: the diagram, its parser and its layout
- `sequence`: the model, plain data:
  - `Diagram`: `Participants`, `Steps`, `Numbered` (`autonumber`).
  - `Participant`: `ID`, `Label`, `Actor` (drawn as a figure, not a
    box).
  - `Step`, one of:
    - a message: `From`, `To`, `Label`, `Line` (solid, dotted), `Head`
      (none, arrow, cross, open for async); `Activate` and
      `Deactivate` for the `+` and `-` shorthand. From and to the same
      participant is a message to itself.
    - a note: `Side` (left of, right of, over), the one or two
      participants, `Label`.
    - an activation or a deactivation of a participant.
    - a block start: `Kind` (`loop`, `alt`, `opt`, `par`, `critical`,
      `break`, `rect`), `Label`; a section (`else`, `and`, `option`)
      with its label; a block end.
- `sequence/mermaid`: `Parse(source) (sequence.Diagram, error)`:
  - The header `sequenceDiagram`. Another kind is `ErrNotSequence`.
  - `participant A`, `participant A as Alice`, `actor A`, in the order
    first named, declared or in a message, as Mermaid does.
  - Messages: `->`, `-->`, `->>`, `-->>`, `-x`, `--x`, `-)`, `--)`,
    with `+` or `-` after the arrow, and `: text`.
  - `activate A`, `deactivate A`; `Note left of A: …`,
    `Note right of A: …`, `Note over A: …`, `Note over A,B: …`.
  - Blocks as above, nested, each closed by `end`.
  - `autonumber`, `%%` comments, blank lines, `<br>` in text as a line
    break, `;` between statements.
  - Left out: `box` … `end` (its participants kept), `rect`'s colour,
    `title`, `accTitle`, `accDescr`, `create`, `destroy`, `link`,
    `links`.
  - An error names its line and what was expected: "line 4: a message,
    a note or a block, found `A=>B`"; an `end` with no block and a
    block not closed are errors; deactivating one not active is one.
- `sequence.Lay(diagram, measure, spacing) (Layout, error)`, pure:
  - Columns: each participant as wide as its label's box; the gap
    between two as wide as the widest message label between them, and
    a message spanning several columns widens the gaps it spans
    evenly when they are too narrow together. Notes over two widen
    theirs the same way; a note left or right of the first or last
    takes room outside.
  - Rows, top down: the participants' boxes, then each step its own
    height (a label of several lines is taller; a message to itself
    takes a loop's height and room to the right), then, on a long
    diagram, the boxes again at the bottom (see the open questions).
  - Activations: bars on the lifeline from where they start to where
    they end; nested ones offset to the right. A message from or to an
    active participant starts or ends at the bar's side.
  - Blocks: frames around the columns their steps use, inset by their
    depth, a header row for their kind and label, a dashed line at each
    section with its label.
  - `Layout`: participants' boxes (top and bottom), lifelines, each
    step placed (messages' ends and label, notes' boxes, frames,
    sections, bars), the numbers when `Numbered`, `Width`, `Height`.
- Tests: the parser on each construct, the left-out ones and errors;
  the layout: labels fit between their columns, rows in order, frames
  holding their steps and nested inside each other, bars where
  activated, a message to itself, notes on every side.

### Phase 2: the view
- Pan and zoom shared: what the graph view does now (a drag pans, the
  wheel scrolls or, embedded, is left to the page, Ctrl+wheel zooms
  about the mouse, `Fit`, a new size refitting when embedded) moves to
  a part both views use. The graph view's behaviour and tests are
  unchanged.
- `sequence.View`: `New(kit)`, `SetDiagram(diagram)`; draws the layout
  in the theme's colours: boxes, an actor's figure, dashed lifelines,
  solid and dotted messages with their heads, numbers in a circle at a
  message's start, notes on the note colour, frames faint with their
  kind in a tab, bars.
  - Hovering a participant lights its lifeline and its messages, and
    dims the rest; hovering a message lights it and its two ends.
  - `OnClick(participant)`, `Embedded`, `IgnoreKeys`, `Problem()`, as
    the graph's view has them.
  - A diagram too wide to read whole fits its width and shows its top;
    the wheel (not embedded) scrolls it down.
- A recipe kind, `github.com/wolfgarnet/pixframe/sequence/page`, its
  options `{"text": "sequenceDiagram …"}` or `{"file": "~/flow.mmd"}`,
  listed in `recipe/builtin`.
- Tests: drawing a diagram with each step kind; hovering; fitting;
  the recipe kind from JSON; the graph view's tests still passing.
- GUIDE.md: a sequence diagram section; the example gains a tab with
  one.

### Phase 3: in Markdown documents
- `markdown/document` draws a `mermaid` block whose header is
  `sequenceDiagram` with a sequence view, as tall as its layout needs
  up to `DiagramShare` of the document's height, the same as a graph;
  `Diagrams()` gives the views of both kinds; `Shown()` reads
  "[sequence: N participants, M messages]".
- Another kind of diagram still shows as code with the reason.
- The notes recipe's Markdown help gains a sequence diagram.
- Tests: a document with a flowchart, a sequence diagram and a broken
  one, in order; a sequence diagram arriving (its fence not yet
  closed) shows as code.
- goreview needs nothing but the pin: its documents draw the new kind.

## Built (phase 1)
- `sequence/model.go`: `Diagram`, `Participant`, `Step` with its
  `StepKind`, `Line`, `Head`, `Side` and `BlockKind`, plain data.
- `sequence/mermaid`: `Parse` and `ErrNotSequence`, as the phase says;
  `create participant` reads as a participant, `destroy` is left out,
  `<<->>` and `<<-->>` give `Both`. A section must be in its block
  (`else` in `alt`, `and` in `par`, `option` in `critical`).
- `sequence/layout.go`: `Lay(diagram, measure, spacing)`:
  - Across: neighbours' lifelines the boxes' halves and `Column`
    apart; then each message, note and loop asks room over the gaps it
    spans, the nearest spans first, a wider one adding only what is
    still short, spread evenly. Notes left of the first and right of
    the last take room outside.
  - Down: the boxes, then each step; a message's label above its line;
    a message to itself goes right and comes back `18` below.
  - Bars start and end at the line of the message before (or the
    message itself, for `+` and `-`); nested ones step right by half a
    bar; a message meets the bar's side. Bars still open run to the end.
  - Frames hold what is in them across, plus a margin, and are at least
    as wide as their heading; inner ones inside. A section's line spans
    its frame, its label centred.
  - Boxes again at the bottom past ten steps; `Number` on messages when
    numbered. `fit` moves it all to start at 0, 0.
  - Errors: a participant unknown or named twice, blocks that don't
    match, a deactivation of one not active.
- Tests: the parser on each arrow, participants and their order, every
  note, block and section, left-out statements and errors; the layout:
  labels between their ends, rows in order, bars and their sides, a
  message to itself, notes on every side clear of the lifelines, frames
  nested and holding their steps, boxes at the bottom, numbers,
  errors; a parsed diagram laid out. A check that the columns' widening
  is what the label tests hang on: switched off, three fail.
- CLAUDE.md: the package in the layout.

Differed from the plan:
- Participants come in the order first named, declared or in a
  message, as Mermaid does; the plan put declared ones first.
- `measure(text)` gives the text's size only; the layout adds the
  padding (`Spacing.Pad`).
- The bottom boxes follow the open question's proposal (past ten
  steps) until it is settled.

## Built (phase 2)
- `camera`: `Camera` (zoom, offset, the widget's rectangle, bounds):
  `ToScreen`, `ToDrawing`, `ZoomAt`, `Pan`, `Look`, `Middle`, `Wheel`
  (Ctrl zooms; embedded, the wheel alone is the page's) and `Drag` (a
  move past a reach pans; let go where pressed, a click). `Faces`: a
  face scaled per zoom, and `LineHeight`.
- `graph.View` on the camera and the faces: its zoom, offset, wheel and
  drag moved there. Its tests pass unchanged.
- `sequence.View`: as the phase says. Frames under the rest, a tab with
  their kind and their text beside it, sections dashed with their text
  centred, `rect` tinted; lifelines dashed; bars; messages solid or
  dashed, heads filled, open or crossed, at both ends for `Both`, loops
  to the right; numbers in a circle at a message's start; notes in the
  match colour, faded; boxes raised, actors as figures, labels of
  several lines centred. Hover lights a participant (box or lifeline)
  and its messages, or a message and its ends; the rest fades.
- `Fit`: the whole, when it fits at 60% or more; else the width at its
  size or smaller, no smaller than 60%, from the top.
- `sequence.Spacing.Scale` sizes the bars, loops, frames' margins and
  figures with the kit's factor, as the spacing is.
- `sequence/page`: the recipe kind, `{"text"}` or `{"file"}`, the file
  read again when it changes and by F5; a summary of participants and
  messages, or the problem. Listed in `recipe/builtin`.
- The example's Garden group has a Market day tab: a sequence diagram
  written in Mermaid, a click on a participant in the status line.
- GUIDE.md: a sequence diagram; pan and zoom of your own. CLAUDE.md:
  the packages.
- Tests: the camera (there and back, zoom about the mouse, the wheel
  every way, a drag and a click); the view fitting a small, a long and
  a wide diagram, hovering a box, a lifeline, a message and a loop, a
  click, a drag; drawing each step kind, a long numbered one, nothing
  and a wrong one; embedded refitting; the recipe kind from JSON, its
  text, a file read again, and options missing; the example's tab.

Differed from the plan:
- The recipe kind is `sequence/page`, named
  `github.com/wolfgarnet/pixframe/sequence/page`, as Markdown's page is:
  in `sequence` it would import the parser, which imports `sequence`.
- A file of the kind holds the diagram alone (`~/flow.mmd`), not
  Markdown around it.
- The faces moved to the camera package too, with the pan and zoom.

## Built (phase 3)
- `markdown/document`: a diagram block is read as a flowchart; one of
  another kind as a sequence diagram; one of neither shows as code with
  the flowchart parser's reason ("a pie: not a flowchart"), and a
  sequence diagram's mistake with its line. Its view is embedded, keys
  left to the page, in a box as tall as its layout at the zoom its
  width allows, between the least and `DiagramShare`. Views are kept
  while their source is unchanged, as flowcharts' are.
- `Shown()` reads "[sequence: N participants, M messages]";
  `Sequences()` gives the sequence views.
- The notes recipe's Markdown help has a sequence diagram.
- GUIDE.md: the document's diagrams. CLAUDE.md: the document's line.
- Tests: a document with a flowchart, code, a sequence diagram, a pie
  chart and a sequence diagram with a mistake, in order, each as it
  should show; a sequence diagram arriving shows as code, then is
  drawn and kept; the notes recipe's help.

Differed from the plan:
- `Diagrams()` keeps giving the flowcharts' views, as before, and
  `Sequences()` the new kind's: one list of both would need a type for
  either, for tests only.

## Design notes
- A package of its own, not the graph's: nothing of the layered layout
  applies. Columns and rows are found in one pass over the steps, then
  widths in a second, as labels need.
- `measure(text) Size` is a label's size at zoom 1, as the graph's
  `measure` is a node's; the view gives the kit's face.
- The layout keeps steps in the order written. A block's frame spans
  the columns of what is inside it, so `alt` around one message
  between two participants is as narrow as that message.
- Async heads (`-)`) draw as an open arrow; a cross head ends the line
  with an X. Mermaid's bidirectional arrows (`<<->>`) are read as an
  arrow at both ends, if cheap, else an error naming them.
- Numbers (`autonumber`) count messages only, from 1.

## Open questions
- One `mermaid` package for both kinds (`mermaid.Flowchart`,
  `mermaid.Sequence`, `mermaid.KindOf`), or a parser beside each
  diagram as now? Proposed: beside each, as `graph/mermaid` is; the
  document picks by the header.
- A long diagram in a document: as tall as it needs, the document
  scrolling past it, or capped at a share of the height like a graph,
  zoomed out to fit? Proposed: capped, as graphs are, since its width
  is what has to fit; reconsider after use.
- Participants' boxes at the bottom too: Mermaid draws them; they help
  on long diagrams and cost height on short ones. Proposed: drawn when
  the diagram has more than ten steps.

## Revision history
- v1 (2026-12-27): spec written, for goreview's Markdown files and
  answers.
- v2 (2026-12-27): phase 1 built: the model, the parser, the layout.
- v3 (2026-12-27): phase 2 built: the camera, the view, its recipe
  kind, the example's tab.
- v4 (2026-12-28): phase 3 built: sequence diagrams in Markdown
  documents.
