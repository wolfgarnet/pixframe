package widgets

import "github.com/ebitenui/ebitenui/widget"

// The framework needs goreview's fork of ebitenui: backgrounds that follow
// a theme switch, lists that tell their entry under the mouse, and more.
// A module built on coreframe must copy goreview's replace line for it, as
// a replace doesn't carry over to modules that depend on goreview. Without
// it, the build would go through against upstream ebitenui and misbehave
// quietly; this name only the fork has stops it with an error instead.
var _ = (*widget.List).EntryAt
