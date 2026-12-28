# Text zoom

Status: **spec**, waiting for confirmation. Phases wait for
confirmation.

## Goal
A part of a window can be zoomed on its own: its text larger or
smaller, its rows and padding with it, while the rest of the window
stays as it is. An app zooms the pane under the mouse, as a reader
leans in to one page of several.

## Non-goals
- Keys or the mouse: which part zooms, and when, is the app's. The
  framework gives the zoom, not the binding.
- Zooming what parts draw as pictures: a graph's or a sequence
  diagram's camera zoom stays its own.
- Remembering a zoom across starts: the app keeps what it wants to.

## Phases

### Phase 1: a part's own zoom, and documents that follow it
- `widgets.NewZoom(kit) *Zoom`: a zoom over a kit. `Kit()` is a kit
  for the part: its `Scaling` the kit's scale times the zoom's factor,
  its faces made at that scale, its theme and clipboard the kit's.
  - `Set(factor)` changes the factor (clamped to 0.5 to 3); `Factor()`
    reads it; `Step(steps)` moves by steps of 10%, rounded to them, as
    a key or a wheel notch does; `Reset()` sets 1.
  - It follows the kit it was made over: a window's scale changing,
    on a move to another monitor, changes the part's too.
  - Parts built with the zoom's kit follow it as they follow a window's
    scale now (see Scale in GUIDE.md): faces, insets, layouts, `Keep`.
- `markdown/document`: a document follows its kit's scale. Built with a
  zoom's kit, its text wraps again at the new size and its diagrams'
  boxes are sized again; the scroll keeps the block at the top in
  view. Today it is sized once for its kit; this makes it follow
  `OnRescale`.
- Tests: a part built with a zoom's kit grows to about twice its size
  at factor 2 while one built with the kit doesn't; steps and clamping;
  the window's scale and the zoom together; a document's text wrapping
  again and its scroll kept.
- GUIDE.md: a Zoom section under Scale. The example: its Notes and
  Harvest tabs zoom with Ctrl+wheel, Ctrl+= and Ctrl+−, Ctrl+0 resets.

## Design notes
- A zoom is a `Scaling` of the part's own, so everything that follows a
  window's scale follows a zoom with no more code: one way to change
  sizes, not two.
- Sizes are in points before the scale, so a zoom of 2 doubles a
  part's padding too. Text alone growing in fixed padding reads
  cramped; as one, the part looks as it would on a larger screen.
- The factor multiplies the window's scale rather than replacing it,
  so a part zoomed to 120% stays 120% on a HiDPI monitor.

## Open questions
- Steps of 10%, or the steps browsers use (67, 75, 80, 90, 100, 110,
  125, 150, 175, 200, 250, 300)? Proposed: 10%, as text sizes in points
  then step by about one point.

## Revision history
- v1 (2026-12-28): spec written, for an app zooming the pane under the
  mouse.
