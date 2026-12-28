# Code view

Source code to read, in any app: coloured, numbered, lines picked, text
found, and the function or type around a line named.

**Status:** done.

## Why
Two apps on the framework show code. The colouring and the finding of units
were written in one of them; the other needs them too.

## Decisions
- `syntax` and `syntax/units` come from that app, without what was about
  changes and reviews. They know nothing of any widget.
- `code` is new and small. The first app's own view is tied to diffs,
  comments and marks, so it was not moved; it can take over `syntax` and
  `units` when it suits it.
- **Read only.** A text is written in `textedit/editor`.
- **Lines, not letters, are picked.** What is asked about code is about
  lines; Ctrl+C copies them.
- **Colours** are chosen here, a set for light pages and one for dark, each
  checked to be readable on the themes. An app can give its own.
- **chroma** colours what isn't Go or JSON. It is pure Go.

## Limits
- A file over 256 KB is shown plain.
- A letter is drawn as wide as `x`: double-width letters overlap.
- Lines aren't wrapped; the view scrolls across.

## Phases
- [x] **Phase 1:** `syntax`, `syntax/units`, `code`, its recipe kind and
  `recipes/code`, a tab in the example, the guide.
