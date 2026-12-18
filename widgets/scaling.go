package widgets

import (
	"weak"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Scaling is a scale that can change while the app runs, as when its
// window moves to a monitor of another density: shared by pointer through
// every copy of a kit, so what the parts draw by hand follows at once.
// The faces it makes are made again at the new scale, in place, so a
// part holding one draws with the new. Parts that fix sizes when built
// (paddings, button images) or keep what they measured are told of a
// change (OnRescale) and put themselves right.
//
// A kit without a Scaling has the fixed Scale it was given.
type Scaling struct {
	// Text and Mono are the faces at the scale: what kits with this
	// Scaling draw with, unless given their own. Nil when made without
	// faces, so the kit falls back to Go Mono at the scale.
	Text *text.Face
	Mono *text.Face

	scale float64
	faces func(scale float64) (textFace text.Face, mono text.Face)
	// rescales are told of a change in the order added; one that says it
	// is gone is let go.
	rescales []*rescale
}

// rescale is what a change of scale runs: it says whether it is still
// wanted.
type rescale struct {
	run     func(scale float64) bool
	stopped bool
}

// NewScaling is a scale that can change, and the app's faces at it: faces
// makes them at a scale, the text face and the monospaced one, which may
// be nil for Go Mono at the text face's size. faces may be nil too, for
// Go Mono at the scale.
func NewScaling(scale float64, faces func(scale float64) (textFace text.Face, mono text.Face)) *Scaling {
	scaling := &Scaling{scale: scale, faces: faces}
	if faces != nil {
		textFace, mono := faces(scale)
		scaling.Text = &textFace
		if mono != nil {
			scaling.Mono = &mono
		}
	}
	return scaling
}

// Scale is the scale now.
func (scaling *Scaling) Scale() float64 {
	return scaling.scale
}

// Set changes the scale: the faces are made again at it, then every part
// that asked is told. Setting the scale it has does nothing.
func (scaling *Scaling) Set(scale float64) {
	if scale <= 0 || scale == scaling.scale {
		return
	}
	scaling.scale = scale
	if scaling.faces != nil {
		textFace, mono := scaling.faces(scale)
		*scaling.Text = textFace
		if scaling.Mono != nil && mono != nil {
			*scaling.Mono = mono
		}
	}
	kept := scaling.rescales[:0]
	for _, told := range append([]*rescale(nil), scaling.rescales...) {
		if !told.stopped && told.run(scale) {
			kept = append(kept, told)
		}
	}
	scaling.rescales = kept
}

// OnRescale asks to be told when the scale changes, after the faces are
// made again; in the order asked. It gives what stops it, for a part that
// goes.
func (scaling *Scaling) OnRescale(told func()) (stop func()) {
	entry := &rescale{run: func(float64) bool { told(); return true }}
	scaling.rescales = append(scaling.rescales, entry)
	return func() { entry.stopped = true }
}

// keep runs rescale on target at each change while target lives: it is
// held weakly, so a widget let go is not kept for this.
func keep[T any](scaling *Scaling, target *T, rescale func(target *T, scale float64)) {
	held := weak.Make(target)
	entry := rescaleOf(func(scale float64) bool {
		live := held.Value()
		if live == nil {
			return false
		}
		rescale(live, scale)
		return true
	})
	scaling.rescales = append(scaling.rescales, &entry)
}

// rescaleOf is a rescale from what it runs.
func rescaleOf(run func(scale float64) bool) rescale {
	return rescale{run: run}
}

// Factor is the scale parts draw at: the Scaling's when the kit has one,
// else Scale.
func (kit Kit) Factor() float64 {
	if kit.Scaling != nil {
		return kit.Scaling.Scale()
	}
	return kit.Scale
}

// OnRescale asks the kit's Scaling, if it has one, to tell of a change,
// and gives what stops it; without a Scaling the scale never changes.
func (kit Kit) OnRescale(rescale func()) (stop func()) {
	if kit.Scaling == nil {
		return func() {}
	}
	return kit.Scaling.OnRescale(rescale)
}

// Keep has rescale put target right at each change of the kit's scale,
// for as long as target lives: it is held weakly, so rescale must not
// hold it, and gets it back to work on. Without a Scaling it does nothing.
// Parts of the app's that fix sizes when built use it, as the kit's own
// helpers do.
func Keep[T any](kit Kit, target *T, rescale func(target *T, scale float64)) {
	if kit.Scaling != nil && target != nil {
		keep(kit.Scaling, target, rescale)
	}
}

// Insets are insets given in points, before the scale: they are put
// right, in place, when it changes, so a widget given them follows.
func (kit Kit) Insets(left float64, right float64, top float64, bottom float64) *widget.Insets {
	at := func(scale float64) widget.Insets {
		return widget.Insets{Left: int(left * scale), Right: int(right * scale), Top: int(top * scale), Bottom: int(bottom * scale)}
	}
	insets := at(kit.Factor())
	Keep(kit, &insets, func(target *widget.Insets, scale float64) { *target = at(scale) })
	return &insets
}

// InsetsSimple are the same insets on every side, in points.
func (kit Kit) InsetsSimple(size float64) *widget.Insets {
	return kit.Insets(size, size, size, size)
}

// Pixels is a size in points as pixels, put right in place when the
// scale changes: for what ebitenui keeps by pointer, as a handle's least
// size.
func (kit Kit) Pixels(points float64) *int {
	pixels := int(points * kit.Factor())
	Keep(kit, &pixels, func(target *int, scale float64) { *target = int(points * scale) })
	return &pixels
}

// RowLayout is a row layout whose spacing, in points, follows the scale;
// give it padding from Insets.
func (kit Kit) RowLayout(spacing float64, options ...widget.RowLayoutOpt) *widget.RowLayout {
	layout := widget.NewRowLayout(append(options, widget.RowLayoutOpts.Spacing(int(spacing*kit.Factor())))...)
	Keep(kit, layout, func(target *widget.RowLayout, scale float64) {
		widget.RowLayoutOpts.Spacing(int(spacing * scale))(target)
	})
	return layout
}

// GridLayout is a grid layout whose spacing, in points, follows the
// scale; give it padding from Insets.
func (kit Kit) GridLayout(columnSpacing float64, rowSpacing float64, options ...widget.GridLayoutOpt) *widget.GridLayout {
	layout := widget.NewGridLayout(append(options, widget.GridLayoutOpts.Spacing(int(columnSpacing*kit.Factor()), int(rowSpacing*kit.Factor())))...)
	Keep(kit, layout, func(target *widget.GridLayout, scale float64) {
		widget.GridLayoutOpts.Spacing(int(columnSpacing*scale), int(rowSpacing*scale))(target)
	})
	return layout
}

// Background gives container the background made at the scale, and
// makes it again when the scale changes: for images with corners or
// borders sized by it.
func (kit Kit) Background(container *widget.Container, make func(scale float64) *image.NineSlice) {
	container.SetBackgroundImage(make(kit.Factor()))
	Keep(kit, container, func(target *widget.Container, scale float64) { target.SetBackgroundImage(make(scale)) })
}

// ButtonLook gives button the look made at the scale, and makes it again
// when the scale changes.
func (kit Kit) ButtonLook(button *widget.Button, make func(scale float64) *widget.ButtonImage) {
	button.SetImage(make(kit.Factor()))
	Keep(kit, button, func(target *widget.Button, scale float64) { target.SetImage(make(scale)) })
}

// Relayout has a tree of widgets lay out again, as after a change of
// scale: every container in it, and every list's entries, made again at
// their new sizes.
func Relayout(root widget.PreferredSizeLocateableWidget) {
	switch node := root.(type) {
	case holder:
		for _, child := range node.Children() {
			Relayout(child)
		}
		node.RequestRelayout()
	case *widget.ScrollContainer:
		Relayout(node.Content())
	case *widget.List:
		node.SetEntries(node.Entries())
	case *widget.Button:
		if node.Text() != nil {
			remeasure(node.Text())
		}
	case *widget.Text:
		remeasure(node)
	}
}

// holder is a container, or a widget made around one (a pane that
// keeps its size, a scroll), which Relayout reaches through.
type holder interface {
	Children() []widget.PreferredSizeLocateableWidget
	RequestRelayout()
}

// remeasure has a text measure itself again. ebitenui keeps a text's
// measure while its label and its face's pointer stay, and a face made
// again in place keeps its pointer: so it is measured once with another
// label, which the next measure, with its own, can't take for its own.
//
// A text not yet in a UI (a modal never opened) has no face to measure
// with, and nothing kept: ebitenui doesn't say so, and fails on its nil
// face, so that is let pass.
func remeasure(text *widget.Text) {
	label := text.Label
	defer func() {
		text.Label = label
		_ = recover()
	}()
	text.Label = label + " "
	text.PreferredSize()
}

// RelayoutUI is Relayout for a whole UI, as a modal's.
func RelayoutUI(ui *ebitenui.UI) {
	if ui != nil && ui.Container != nil {
		Relayout(ui.Container)
	}
}
