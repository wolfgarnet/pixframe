package widgets

import (
	stdimage "image"
	"image/color"
	"math"
	"strconv"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/look"
)

// ColourPicker picks a colour by eye, in OKLCH: a strip per slider showing
// the colours along it, the colour picked beside the one it started from,
// a palette's named colours to start from, and the colours already in use,
// so matching one is a click rather than a value copied. It tells of each
// change.
//
// While focused, ← → move the slider picked (Shift for big steps) and ↑ ↓
// pick a slider; the mouse drags a slider, and a click on a swatch starts
// again from its colour.
type ColourPicker struct {
	widget *widget.Widget
	kit    Kit
	face   text.Face

	pick, start look.Pick
	// from is the palette entry it started from, "" for none.
	from    string
	palette []Swatch
	inUse   []color.Color
	// slider is the slider the keys move, 0 to 3.
	slider int
	// dragging is the slider the mouse holds, -1 for none.
	dragging int
	focused  bool
	changed  func()

	options                    text.DrawOptions
	lineHeight, characterWidth float64
}

// Swatch is a palette entry the picker can start from.
type Swatch struct {
	Name   string
	Colour color.Color
}

// pickerSliders name the sliders, in their rows, written out: single
// letters are cryptic to whoever doesn't know OKLCH.
var pickerSliders = []string{"Lightness", "Chroma", "Hue", "Alpha"}

// pickerLabelColumns is the width of the sliders' names, and a space.
var pickerLabelColumns = func() int {
	longest := 0
	for _, name := range pickerSliders {
		longest = max(longest, len(name))
	}
	return longest + 1
}()

// ColourPicker makes a picker, calling changed on each change. It draws
// with the kit's monospaced face: its figures line up in columns.
func (kit Kit) ColourPicker(changed func()) *ColourPicker {
	face := *kit.MonoFace()
	metrics := face.Metrics()
	return &ColourPicker{
		widget: widget.NewWidget(), kit: kit, face: face, changed: changed, dragging: -1,
		lineHeight:     math.Ceil(metrics.HAscent + metrics.HDescent),
		characterWidth: text.Advance("x", face),
	}
}

// Begin starts the picker at a colour, from a palette entry or none, with
// the palette and the colours in use to start from instead. A colour in
// use that a palette entry has is left to the entry, and each shows once.
func (picker *ColourPicker) Begin(colour color.Color, from string, palette []Swatch, inUse []color.Color) {
	picker.start = look.PickOf(colour)
	picker.pick, picker.from, picker.palette = picker.start, from, palette
	picker.slider, picker.dragging, picker.focused = 0, -1, true
	seen := map[color.NRGBA]bool{}
	for _, entry := range palette {
		seen[color.NRGBAModel.Convert(entry.Colour).(color.NRGBA)] = true
	}
	picker.inUse = nil
	for _, used := range inUse {
		key := color.NRGBAModel.Convert(used).(color.NRGBA)
		if !seen[key] {
			seen[key] = true
			picker.inUse = append(picker.inUse, used)
		}
	}
}

// Expression is the colour picked as a theme writes it.
func (picker *ColourPicker) Expression() string {
	return picker.pick.Expression(picker.from, picker.start)
}

// Picked is the colour picked.
func (picker *ColourPicker) Picked() look.Pick { return picker.pick }

// Palette is the palette entries offered to start from.
func (picker *ColourPicker) Palette() []Swatch { return picker.palette }

// InUse is the colours in use offered to start from, each once and none a
// palette entry has.
func (picker *ColourPicker) InUse() []color.Color { return picker.inUse }

// Restart starts again from a colour, from a palette entry or none, as a
// click on its swatch does, and tells of it.
func (picker *ColourPicker) Restart(from string, colour color.Color) {
	picker.restart(from, look.PickOf(colour))
}

// From is the palette entry the colour started from, "" for none.
func (picker *ColourPicker) From() string { return picker.from }

// Focus gives the picker the keys, or takes them away.
func (picker *ColourPicker) Focus(focused bool) { picker.focused = focused }

// Focused says whether the picker has the keys.
func (picker *ColourPicker) Focused() bool { return picker.focused }

// Slider is the slider the keys move, 0 to 3: lightness, chroma, hue,
// alpha.
func (picker *ColourPicker) Slider() int { return picker.slider }

// value is a slider's value from 0 to 1.
func (picker *ColourPicker) value(slider int) float64 {
	switch slider {
	case 0:
		return picker.pick.Lightness
	case 1:
		return picker.pick.Chroma / look.MaxChroma
	case 2:
		return picker.pick.Hue / 360
	}
	return picker.pick.Alpha
}

// with is a pick with a slider at a value from 0 to 1.
func with(pick look.Pick, slider int, value float64) look.Pick {
	value = max(0, min(1, value))
	switch slider {
	case 0:
		pick.Lightness = value
	case 1:
		pick.Chroma = value * look.MaxChroma
	case 2:
		pick.Hue = value * 360
	default:
		pick.Alpha = value
	}
	return pick
}

// Set moves a slider to a value from 0 to 1, and tells of it.
func (picker *ColourPicker) Set(slider int, value float64) {
	moved := with(picker.pick, slider, value)
	if moved == picker.pick {
		return
	}
	picker.pick = moved
	if picker.changed != nil {
		picker.changed()
	}
}

// pickerGeometry is where the picker's parts are.
type pickerGeometry struct {
	strips []stdimage.Rectangle
	labels []float64 // the y of each slider's text
	// valueX is where the values start, right of the strips.
	valueX   float64
	start    stdimage.Rectangle
	picked   stdimage.Rectangle
	hexX     float64
	chips    []stdimage.Rectangle
	rowsText float64 // the y of the swatch row's text
	// inUse are the swatches of the colours in use, on a row of their own
	// after inUseX; inUseText the y of its label.
	inUse     []stdimage.Rectangle
	inUseText float64
}

func (picker *ColourPicker) rowHeight() float64 { return math.Round(picker.lineHeight * 1.5) }

func (picker *ColourPicker) padding() float64 { return math.Round(6 * picker.kit.Factor()) }

// inUseLabel heads the row of colours in use.
const inUseLabel = "In use"

func (picker *ColourPicker) geometry() pickerGeometry {
	rect := picker.widget.Rect
	padding, row := picker.padding(), picker.rowHeight()
	left := float64(rect.Min.X) + padding + float64(pickerLabelColumns)*picker.characterWidth
	valueX := float64(rect.Max.X) - padding - 7*picker.characterWidth
	var geometry pickerGeometry
	geometry.valueX = valueX + picker.characterWidth
	for index := range pickerSliders {
		top := float64(rect.Min.Y) + padding + float64(index)*row
		geometry.strips = append(geometry.strips, stdimage.Rect(int(left), int(top+row*0.15), int(valueX), int(top+row*0.85)))
		geometry.labels = append(geometry.labels, top+(row-picker.lineHeight)/2)
	}
	top := float64(rect.Min.Y) + padding + float64(len(pickerSliders))*row
	side := int(row * 0.8)
	y := int(top + row*0.1)
	x := int(float64(rect.Min.X) + padding)
	geometry.start = stdimage.Rect(x, y, x+side, y+side)
	geometry.picked = stdimage.Rect(x+side, y, x+3*side, y+side)
	geometry.hexX = float64(x+3*side) + picker.characterWidth
	geometry.rowsText = top + (row-picker.lineHeight)/2
	chipX := geometry.hexX + 28*picker.characterWidth
	for _, chip := range picker.palette {
		width := side + int(float64(len([]rune(chip.Name))+2)*picker.characterWidth)
		geometry.chips = append(geometry.chips, stdimage.Rect(int(chipX), y, int(chipX)+width, y+side))
		chipX += float64(width)
	}
	if len(picker.inUse) > 0 {
		top += row
		y = int(top + row*0.1)
		geometry.inUseText = top + (row-picker.lineHeight)/2
		swatchX := geometry.hexX
		for range picker.inUse {
			geometry.inUse = append(geometry.inUse, stdimage.Rect(int(swatchX), y, int(swatchX)+side, y+side))
			swatchX += float64(side) + picker.characterWidth/2
		}
	}
	return geometry
}

// GetWidget is the ebitenui widget.
func (picker *ColourPicker) GetWidget() *widget.Widget { return picker.widget }

// Validate is for ebitenui; there is nothing to check.
func (picker *ColourPicker) Validate() {}

// SetLocation places the picker.
func (picker *ColourPicker) SetLocation(rect stdimage.Rectangle) { picker.widget.Rect = rect }

// PreferredSize is a row per slider, one for the palette, and one for the
// colours in use when there are any.
func (picker *ColourPicker) PreferredSize() (int, int) {
	rows := len(pickerSliders) + 1
	if len(picker.inUse) > 0 {
		rows++
	}
	return 50, int(float64(rows)*picker.rowHeight() + 2*picker.padding())
}

// Update takes the mouse, and the keys while focused.
func (picker *ColourPicker) Update(update *widget.UpdateObject) {
	picker.widget.Update(update)
	cursor := stdimage.Pt(ebiten.CursorPosition())
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		picker.Press(cursor)
	}
	if picker.dragging >= 0 {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			picker.dragging = -1
		} else {
			strip := picker.geometry().strips[picker.dragging]
			picker.Set(picker.dragging, float64(cursor.X-strip.Min.X)/float64(max(1, strip.Dx())))
		}
	}
	if !picker.focused {
		return
	}
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	for _, key := range []ebiten.Key{ebiten.KeyArrowRight, ebiten.KeyArrowLeft, ebiten.KeyArrowDown, ebiten.KeyArrowUp} {
		if pickerRepeats(key) {
			picker.Key(key, shift)
			return
		}
	}
}

// Press acts on a press of the mouse at a point: on a strip it takes the
// slider, on the colour it started from it starts again, and on a swatch
// it starts again from its colour.
func (picker *ColourPicker) Press(point stdimage.Point) {
	geometry := picker.geometry()
	for index, strip := range geometry.strips {
		if point.In(strip.Inset(-int(picker.characterWidth))) {
			picker.dragging, picker.slider = index, index
		}
	}
	if point.In(geometry.start) {
		picker.restart(picker.from, picker.start)
	}
	for index, chip := range geometry.chips {
		if point.In(chip) {
			entry := picker.palette[index]
			picker.restart(entry.Name, look.PickOf(entry.Colour))
		}
	}
	for index, swatch := range geometry.inUse {
		if point.In(swatch) {
			picker.restart("", look.PickOf(picker.inUse[index]))
		}
	}
}

// Key acts on a key while focused: ← → move the slider picked, by a big
// step with Shift; ↑ ↓ pick a slider.
func (picker *ColourPicker) Key(key ebiten.Key, shift bool) {
	step := 0.01
	if shift {
		step = 0.1
	}
	switch key {
	case ebiten.KeyArrowRight:
		picker.Set(picker.slider, picker.value(picker.slider)+step)
	case ebiten.KeyArrowLeft:
		picker.Set(picker.slider, picker.value(picker.slider)-step)
	case ebiten.KeyArrowDown:
		picker.slider = (picker.slider + 1) % len(pickerSliders)
	case ebiten.KeyArrowUp:
		picker.slider = (picker.slider + len(pickerSliders) - 1) % len(pickerSliders)
	}
}

// restart starts again from a colour, as from a palette entry.
func (picker *ColourPicker) restart(from string, start look.Pick) {
	picker.from, picker.start, picker.pick = from, start, start
	if picker.changed != nil {
		picker.changed()
	}
}

// pickerRepeats is a key just pressed, then repeating while held.
func pickerRepeats(key ebiten.Key) bool {
	const delay, interval = 18, 3
	duration := inpututil.KeyPressDuration(key)
	return duration == 1 || (duration >= delay && (duration-delay)%interval == 0)
}

// Render draws the strips, their marks and values, the colours started
// from and picked, the palette, and the colours in use.
func (picker *ColourPicker) Render(screen *ebiten.Image) {
	rect := picker.widget.Rect
	if rect.Empty() {
		return
	}
	picker.widget.Render(screen)
	theme := picker.kit.Theme
	area := screen.SubImage(rect).(*ebiten.Image)
	area.Fill(theme.Background)
	geometry := picker.geometry()
	panel := theme.HeaderBackground
	padding := picker.padding()
	values := []string{
		look.FormatPercent(picker.pick.Lightness),
		strconv.FormatFloat(picker.pick.Chroma, 'f', 3, 64),
		strconv.FormatFloat(picker.pick.Hue, 'f', 0, 64) + "°",
		look.FormatPercent(picker.pick.Alpha),
	}
	for index, strip := range geometry.strips {
		labelColour := theme.Dim
		if index == picker.slider && picker.focused {
			labelColour = theme.Text
		}
		picker.drawText(area, pickerSliders[index], float64(rect.Min.X)+padding, geometry.labels[index], labelColour)
		picker.drawText(area, values[index], geometry.valueX, geometry.labels[index], labelColour)
		const slice = 2
		for x := strip.Min.X; x < strip.Max.X; x += slice {
			at := with(picker.pick, index, float64(x-strip.Min.X)/float64(max(1, strip.Dx())))
			if index != 3 {
				at.Alpha = 1
			}
			if !at.Shows() {
				// Past what a screen shows: a thin line marks where chroma
				// runs out.
				vector.FillRect(area, float32(x), float32(strip.Min.Y+strip.Dy()/2), slice, 1, theme.Dim, false)
				continue
			}
			vector.FillRect(area, float32(x), float32(strip.Min.Y), slice, float32(strip.Dy()), look.Over(at.Colour(), panel), false)
		}
		mark := float32(float64(strip.Min.X) + picker.value(index)*float64(strip.Dx()))
		width := float32(max(2, 2*picker.kit.Factor()))
		vector.StrokeRect(area, mark-width, float32(strip.Min.Y)-1, 2*width, float32(strip.Dy())+2, 1, theme.Background, false)
		vector.FillRect(area, mark-width/2, float32(strip.Min.Y)-1, width, float32(strip.Dy())+2, theme.Text, false)
		if index == picker.slider && picker.focused {
			vector.StrokeRect(area, float32(strip.Min.X)-2, float32(strip.Min.Y)-2, float32(strip.Dx())+4, float32(strip.Dy())+4, 1, theme.Accent, false)
		}
	}
	fillRect(area, geometry.start, look.Over(picker.start.Colour(), panel))
	fillRect(area, geometry.picked, look.Over(picker.pick.Colour(), panel))
	described := look.Format(picker.pick.Colour())
	if picker.from != "" {
		described += " from " + picker.from
	}
	picker.drawText(area, described, geometry.hexX, geometry.rowsText, theme.Text)
	for index, chip := range geometry.chips {
		entry := picker.palette[index]
		swatch := stdimage.Rect(chip.Min.X, chip.Min.Y, chip.Min.X+chip.Dy(), chip.Max.Y)
		fillRect(area, swatch, look.Over(entry.Colour, panel))
		nameColour := theme.Dim
		if entry.Name == picker.from {
			nameColour = theme.Text
		}
		picker.drawText(area, entry.Name, float64(swatch.Max.X)+picker.characterWidth/2, geometry.rowsText, nameColour)
	}
	if len(geometry.inUse) > 0 {
		picker.drawText(area, inUseLabel, float64(rect.Min.X)+padding, geometry.inUseText, theme.Dim)
		for index, swatch := range geometry.inUse {
			fillRect(area, swatch, look.Over(picker.inUse[index], panel))
		}
	}
}

func (picker *ColourPicker) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	options := &picker.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, picker.face, options)
}

func fillRect(target *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(target, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
