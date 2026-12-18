package widgets

import "github.com/hajimehoshi/ebiten/v2/text/v2"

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

	scale    float64
	faces    func(scale float64) (textFace text.Face, mono text.Face)
	rescales map[int]func()
	next     int
}

// NewScaling is a scale that can change, and the app's faces at it: faces
// makes them at a scale, the text face and the monospaced one, which may
// be nil for Go Mono at the text face's size. faces may be nil too, for
// Go Mono at the scale.
func NewScaling(scale float64, faces func(scale float64) (textFace text.Face, mono text.Face)) *Scaling {
	scaling := &Scaling{scale: scale, faces: faces, rescales: map[int]func(){}}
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
	for index := range scaling.next {
		if rescale, ok := scaling.rescales[index]; ok {
			rescale()
		}
	}
}

// OnRescale asks to be told when the scale changes, after the faces are
// made again; in the order asked. It gives what stops it, for a part that
// goes.
func (scaling *Scaling) OnRescale(rescale func()) (stop func()) {
	index := scaling.next
	scaling.next++
	scaling.rescales[index] = rescale
	return func() { delete(scaling.rescales, index) }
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
