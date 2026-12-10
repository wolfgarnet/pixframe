package coreframe

import (
	"image"
	"image/color"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

// effects draws a theme's effect over the finished frame. The window is
// drawn into frame first, then onto the screen through the effect, so no
// widget knows of it. Nothing moves: a click lands where it points.
type effects struct {
	// shaders are compiled when first used, by effect name; the blur's
	// under "blur".
	shaders map[string]*ebiten.Shader
	// broken are shaders that failed to compile, not tried again.
	broken map[string]bool
	// frame is the window drawn off screen; half and spread the glow's
	// images at half size.
	frame, half, spread *ebiten.Image
}

// effectShaders are the effects' shaders in Kage, the blur the glow's.
// Each works in pixels, its source's origin taken off.
var effectShaders = map[string]string{
	// Every other band of Spacing pixels goes towards Tint.
	"scanlines": `//kage:unit pixels
package main

var Strength float
var Tint vec3
var Spacing float

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	colour := imageSrc0At(src)
	y := src.y - imageSrc0Origin().y
	dark := step(0.5, fract(y/(2*Spacing)))
	colour.rgb = mix(colour.rgb, Tint*colour.a, Strength*dark)
	return colour
}
`,
	// The corners go towards Tint, the middle untouched.
	"vignette": `//kage:unit pixels
package main

var Strength float
var Tint vec3

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	colour := imageSrc0At(src)
	place := (src - imageSrc0Origin()) / imageSrc0Size()
	distance := length(place-vec2(0.5)) * 1.4142
	amount := smoothstep(0.4, 1.0, distance) * Strength
	colour.rgb = mix(colour.rgb, Tint*colour.a, amount)
	return colour
}
`,
	// A hash of the pixel's place: still, so the screen doesn't crawl.
	"grain": `//kage:unit pixels
package main

var Strength float
var Size float

func hash(point vec2) float {
	mixed := fract(vec3(point.x, point.y, point.x) * 0.1031)
	mixed += dot(mixed, mixed.yzx+33.33)
	return fract((mixed.x + mixed.y) * mixed.z)
}

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	colour := imageSrc0At(src)
	cell := floor((src - imageSrc0Origin()) / Size)
	noise := (hash(cell) - 0.5) * Strength * 0.3
	colour.rgb = clamp(colour.rgb+noise*colour.a, 0, colour.a)
	return colour
}
`,
	// Nine taps along Step, sideways or up and down. Bright keeps only
	// what is bright, so backgrounds don't bloom.
	"blur": `//kage:unit pixels
package main

var Step vec2
var Bright float

func tap(src vec2, offset float) vec4 {
	origin := imageSrc0Origin()
	place := clamp(src+Step*offset, origin, origin+imageSrc0Size()-1)
	colour := imageSrc0At(place)
	if Bright > 0 {
		light := max(colour.r, max(colour.g, colour.b))
		colour.rgb *= smoothstep(0.45, 0.95, light)
	}
	return colour
}

func Fragment(dst vec4, src vec2, color vec4) vec4 {
	sum := tap(src, 0) * 0.2270
	sum += (tap(src, 1) + tap(src, -1)) * 0.1945
	sum += (tap(src, 2) + tap(src, -2)) * 0.1216
	sum += (tap(src, 3) + tap(src, -3)) * 0.0540
	sum += (tap(src, 4) + tap(src, -4)) * 0.0162
	return sum
}
`,
}

// shader is an effect's compiled shader, nil if it doesn't compile.
func (drawer *effects) shader(name string) *ebiten.Shader {
	if shader, ok := drawer.shaders[name]; ok {
		return shader
	}
	if drawer.broken[name] {
		return nil
	}
	shader, err := ebiten.NewShader([]byte(effectShaders[name]))
	if err != nil {
		if drawer.broken == nil {
			drawer.broken = map[string]bool{}
		}
		drawer.broken[name] = true
		return nil
	}
	if drawer.shaders == nil {
		drawer.shaders = map[string]*ebiten.Shader{}
	}
	drawer.shaders[name] = shader
	return shader
}

// target is where the window draws this frame: the screen, or the frame
// off screen when an effect is drawn over it.
func (drawer *effects) target(screen *ebiten.Image, effect look.Effect) *ebiten.Image {
	if effect.Name == "" || effect.Strength == 0 || drawer.shader(shaderOf(effect.Name)) == nil {
		return screen
	}
	size := screen.Bounds().Size()
	drawer.frame = sized(drawer.frame, size)
	drawer.frame.Clear()
	return drawer.frame
}

// shaderOf is the shader an effect draws with.
func shaderOf(name string) string {
	if name == "glow" {
		return "blur"
	}
	return name
}

// sized is image, or a new one when it is missing or another size.
func sized(existing *ebiten.Image, size image.Point) *ebiten.Image {
	if existing != nil && existing.Bounds().Size() == size {
		return existing
	}
	if existing != nil {
		existing.Deallocate()
	}
	return ebiten.NewImage(max(size.X, 1), max(size.Y, 1))
}

// finish draws the frame onto the screen through the effect. scale is the
// window's HiDPI scale, so lines and grain keep their size on screen.
func (drawer *effects) finish(screen *ebiten.Image, frame *ebiten.Image, effect look.Effect, scale float64) {
	if frame == screen {
		return
	}
	if effect.Name == "glow" {
		drawer.glow(screen, frame, effect)
		return
	}
	tint := tintOf(effect.Colour())
	uniforms := map[string]any{"Strength": float32(effect.Strength), "Tint": tint}
	switch effect.Name {
	case "scanlines":
		uniforms["Spacing"] = float32(max(1, scale))
	case "grain":
		uniforms["Size"] = float32(max(1, scale))
	}
	options := &ebiten.DrawRectShaderOptions{Uniforms: uniforms}
	options.Images[0] = frame
	bounds := frame.Bounds()
	screen.DrawRectShader(bounds.Dx(), bounds.Dy(), drawer.shader(effect.Name), options)
}

// glow keeps the frame's bright parts at half size, blurs them sideways
// then up and down, and adds them back over the frame, tinted.
func (drawer *effects) glow(screen *ebiten.Image, frame *ebiten.Image, effect look.Effect) {
	screen.DrawImage(frame, nil)
	size := frame.Bounds().Size()
	halfSize := image.Pt(max(size.X/2, 1), max(size.Y/2, 1))
	drawer.half = sized(drawer.half, halfSize)
	drawer.spread = sized(drawer.spread, halfSize)

	shrink := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear}
	shrink.GeoM.Scale(0.5, 0.5)
	drawer.half.Clear()
	drawer.half.DrawImage(frame, shrink)

	blur := drawer.shader("blur")
	pass := func(from *ebiten.Image, to *ebiten.Image, step [2]float32, bright float32) {
		options := &ebiten.DrawRectShaderOptions{Uniforms: map[string]any{"Step": step[:], "Bright": bright}}
		options.Images[0] = from
		to.Clear()
		to.DrawRectShader(halfSize.X, halfSize.Y, blur, options)
	}
	pass(drawer.half, drawer.spread, [2]float32{1.5, 0}, 1)
	pass(drawer.spread, drawer.half, [2]float32{0, 1.5}, 0)

	grow := &ebiten.DrawImageOptions{Filter: ebiten.FilterLinear, Blend: ebiten.BlendLighter}
	grow.GeoM.Scale(float64(size.X)/float64(halfSize.X), float64(size.Y)/float64(halfSize.Y))
	tint := tintOf(effect.Colour())
	strength := float32(effect.Strength) * 2
	grow.ColorScale.Scale(tint[0]*strength, tint[1]*strength, tint[2]*strength, strength)
	screen.DrawImage(drawer.half, grow)
}

// tintOf is a tint as the shaders take it.
func tintOf(tint color.Color) []float32 {
	red, green, blue, _ := tint.RGBA()
	return []float32{float32(red) / 0xffff, float32(green) / 0xffff, float32(blue) / 0xffff}
}
