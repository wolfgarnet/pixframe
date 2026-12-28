package widgets

import (
	"math"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/keys"
)

// The zoom's bounds and step, as factors of the kit's scale.
const (
	LeastZoom = 0.5
	MostZoom  = 3.0
	ZoomStep  = 0.1
)

// Zoom is a part's own scale over a kit's: the kit's times a factor, so
// the part's text, rows and padding grow or shrink while the rest of the
// window stays. Parts built with its Kit follow it as they follow a
// window's scale; the parts given to Part are laid out again at each
// change. It follows the kit's scale too, so a zoomed part stays zoomed
// on a monitor of another density.
type Zoom struct {
	over    Kit
	scaling *Scaling
	factor  float64
	parts   []widget.PreferredSizeLocateableWidget
	// turned is the wheel turned with Ctrl short of a notch, as a
	// touchpad gives it, kept for the next.
	turned float64
	// OnChange, when set, is told of each change of the factor, after
	// the parts are laid out again: to say the size, or keep it.
	OnChange func(factor float64)
}

// NewZoom is a zoom over a kit, at a factor of 1.
func NewZoom(kit Kit) *Zoom {
	zoom := &Zoom{over: kit, factor: 1}
	zoom.scaling = NewScaling(kit.Factor(), zoom.faces)
	kit.OnRescale(func() { zoom.apply() })
	return zoom
}

// faces are the kit's faces at a scale of the zoom's: Go faces resized by
// the factor that scale is of the kit's, any other face falling back to
// Go Mono at the size.
func (zoom *Zoom) faces(scale float64) (text.Face, text.Face) {
	factor := scale / max(zoom.over.Factor(), 1e-9)
	resized := func(face *text.Face) text.Face {
		if goFace, ok := (*face).(*text.GoTextFace); ok {
			grown := *goFace
			grown.Size = goFace.Size * factor
			return &grown
		}
		return *goMono(TextSize * scale)
	}
	return resized(zoom.over.TextFace()), resized(zoom.over.MonoFace())
}

// Kit is the kit to build the part with: the kit zoomed over, its scale
// and faces the zoom's.
func (zoom *Zoom) Kit() Kit {
	kit := zoom.over
	kit.Scaling, kit.Text, kit.Mono = zoom.scaling, nil, nil
	kit.Scale = zoom.scaling.Scale()
	return kit
}

// Part is a part built with the zoom's kit, to lay out again when the
// factor changes; several may share one zoom.
func (zoom *Zoom) Part(part widget.PreferredSizeLocateableWidget) {
	zoom.parts = append(zoom.parts, part)
}

// Factor is the zoom now: 1 is the kit's own size.
func (zoom *Zoom) Factor() float64 { return zoom.factor }

// Set changes the factor, kept within LeastZoom and MostZoom. Setting
// the factor it has does nothing.
func (zoom *Zoom) Set(factor float64) {
	factor = max(LeastZoom, min(MostZoom, factor))
	if factor == zoom.factor {
		return
	}
	zoom.factor = factor
	zoom.apply()
	if zoom.OnChange != nil {
		zoom.OnChange(factor)
	}
}

// Step zooms by steps of ZoomStep, in or out, as a key or a notch of the
// wheel does: rounded to the steps, so 1.25 steps in to 1.3.
func (zoom *Zoom) Step(steps int) {
	at := math.Round(zoom.factor/ZoomStep) + float64(steps)
	zoom.Set(math.Round(at) * ZoomStep)
}

// Reset goes back to the kit's own size.
func (zoom *Zoom) Reset() { zoom.Set(1) }

// apply puts the zoom's scale right, from the kit's and the factor, and
// lays the parts out again.
func (zoom *Zoom) apply() {
	scale := zoom.over.Factor() * zoom.factor
	if scale == zoom.scaling.Scale() {
		return
	}
	zoom.scaling.Set(scale)
	for _, part := range zoom.parts {
		Relayout(part)
	}
}

// Keys zooms by the keys, just pressed: Ctrl+= or Ctrl++ on the number
// pad in, Ctrl+− out, Ctrl+0 back to 1. It says whether one was. Matched
// by physical key, as Control turns off typed characters: on layouts
// with + elsewhere, the number pad's and Ctrl+wheel still work.
func (zoom *Zoom) Keys() bool {
	switch {
	case keys.ControlPressed(ebiten.KeyEqual), keys.ControlPressed(ebiten.KeyNumpadAdd):
		zoom.Step(1)
	case keys.ControlPressed(ebiten.KeyMinus), keys.ControlPressed(ebiten.KeyNumpadSubtract):
		zoom.Step(-1)
	case keys.ControlPressed(ebiten.KeyDigit0), keys.ControlPressed(ebiten.KeyNumpad0):
		zoom.Reset()
	default:
		return false
	}
	return true
}

// Wheel zooms by the wheel turned with Ctrl held, a step a notch, and
// says whether it was. The app asks it of the zoom of the part under the
// mouse.
func (zoom *Zoom) Wheel() bool {
	if !ebiten.IsKeyPressed(ebiten.KeyControl) && !ebiten.IsKeyPressed(ebiten.KeyMeta) {
		zoom.turned = 0
		return false
	}
	_, wheel := ebiten.Wheel()
	if wheel == 0 {
		return false
	}
	zoom.turned += wheel
	steps := int(zoom.turned)
	zoom.turned -= float64(steps)
	if steps != 0 {
		zoom.Step(steps)
	}
	return true
}
