package sheet

import (
	stdimage "image"
	"image/color"
	"slices"
	"strconv"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// resettable says whether a row's value can be emptied for what it
// inherits or falls back on: Delete or Reset does it.
func (each *entry) resettable() bool {
	return !each.ReadOnly && !each.Required && each.Value != "" && !each.folds() && !each.adder &&
		(each.Inherits != nil || each.Fallback != "")
}

// Override makes a row that inherits its value hold its own, the value
// inherited to start from, and edits it.
func (sheet *Sheet) Override(path string) {
	found := sheet.lookup(path)
	if found == nil || found.Inherits == nil || found.Value != "" || found.ReadOnly {
		return
	}
	sheet.Mark(path)
	if found.typed() {
		sheet.Activate()
		return
	}
	sheet.setValue(sheet.marked, found.Inherits.Value)
	if found.Kind == Colour || found.Kind == Choice || found.Kind == Checklist {
		sheet.Activate()
	}
}

// Reset empties a row that inherits its value or falls back on one, so it
// does again.
func (sheet *Sheet) Reset(path string) {
	found := sheet.lookup(path)
	if found == nil || !found.resettable() || !sheet.commitOpen() {
		return
	}
	sheet.Mark(path)
	sheet.setValue(sheet.marked, "")
}

// makePicker makes the colour picker and the modal it is shown in.
func (sheet *Sheet) makePicker() {
	theme := sheet.kit.Theme
	if theme == nil {
		return
	}
	kit := sheet.kit
	sheet.picker = kit.ColourPicker(func() {})
	panel := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(kit.GridLayout(0, 8,
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, nil),
			widget.GridLayoutOpts.Padding(kit.InsetsSimple(16)),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(int(560*sheet.scale()), 0)),
	)
	widgets.Keep(kit, panel.GetWidget(), func(target *widget.Widget, scale float64) { target.MinWidth = int(560 * max(scale, 1)) })
	panel.AddChild(sheet.picker, widget.NewText(widget.TextOpts.Text("Enter keeps it · Esc puts back what was there", sheet.face, theme.Dim)))
	sheet.pickerUI = sheet.kit.WindowModal(panel)
}

// Picking is the path of the colour row whose picker is open, or "".
func (sheet *Sheet) Picking() string {
	if sheet.picking < 0 {
		return ""
	}
	return sheet.entries[sheet.picking].path
}

// Picker is the colour picker, open while Picking says so.
func (sheet *Sheet) Picker() *widgets.ColourPicker { return sheet.picker }

// openColour opens the picker over the window on a colour row's colour,
// the sheet's other colours offered to start from.
func (sheet *Sheet) openColour(index int) {
	if sheet.picker == nil || !sheet.commitOpen() {
		return
	}
	sheet.markRow(index)
	start, err := look.ParseColour(sheet.entries[index].effective())
	if err != nil {
		start = color.NRGBA{0x80, 0x80, 0x80, 0xff}
	}
	var inUse []color.Color
	walk(sheet.roots, func(each *entry) {
		if each.Kind != Colour || each == sheet.entries[index] {
			return
		}
		if colour, err := look.ParseColour(each.effective()); err == nil && !slices.Contains(inUse, color.Color(colour)) {
			inUse = append(inUse, colour)
		}
	})
	sheet.picker.Begin(start, "", nil, inUse)
	sheet.picker.Focus(true)
	sheet.picking = index
}

// KeepColour makes the colour picked the row's, and closes the picker.
func (sheet *Sheet) KeepColour() {
	if sheet.picking < 0 {
		return
	}
	index := sheet.picking
	sheet.picking = -1
	sheet.setValue(index, look.Format(sheet.picker.Picked().Colour()))
}

// cancelColour closes the picker, the row as it was.
func (sheet *Sheet) cancelColour() { sheet.picking = -1 }

// colourOverlay is the picker over the window, the top overlay while it
// is open: Enter keeps the colour, Escape puts back what was there.
func (sheet *Sheet) colourOverlay() pixframe.Overlay {
	return pixframe.Overlay{
		Open: func() bool { return sheet.picking >= 0 },
		Update: func() {
			switch {
			case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
				sheet.cancelColour()
			case inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
				sheet.KeepColour()
			default:
				sheet.pickerUI.Update()
			}
		},
		Draw: func(screen *ebiten.Image) { sheet.pickerUI.Draw(screen) },
	}
}

// stepSlider moves a slider a step, or ten with Shift, and keeps it.
func (sheet *Sheet) stepSlider(index int, up bool, big bool) {
	row := sheet.entries[index].Row
	number := row.sliderValue()
	step := row.step()
	if big {
		step *= 10
	}
	if !up {
		step = -step
	}
	sheet.setValue(index, row.formatNumber(row.snap(number+step)))
}

// sliderValue is a slider's number, or its Min when it has none.
func (row Row) sliderValue() float64 {
	if value, problem := row.checkOwn(row.effective()); problem == "" && value != "" {
		number, _ := strconv.ParseFloat(value, 64)
		return number
	}
	return row.Min
}

// sliderTrack is the track a slider's knob runs on, in its value cell,
// left of its number.
func (sheet *Sheet) sliderTrack(index int) stdimage.Rectangle {
	cell := sheet.valueBox(index)
	row := sheet.entries[index].Row
	number := float64(max(len(row.formatNumber(row.Max)), len(row.formatNumber(row.Min)))) * sheet.character()
	knob := int(sheet.textHeight() / 2)
	left := cell.Min.X + int(sheet.inset()) + knob
	right := max(left+1, cell.Max.X-int(number+2*sheet.inset())-knob)
	middle := cell.Min.Y + cell.Dy()/2
	return stdimage.Rect(left, middle-knob, right, middle+knob)
}

// sliderAt is a slider's value at a point along its track.
func (sheet *Sheet) sliderAt(index int, point stdimage.Point) string {
	track := sheet.sliderTrack(index)
	row := sheet.entries[index].Row
	along := min(max(float64(point.X-track.Min.X)/float64(max(1, track.Dx())), 0), 1)
	return row.formatNumber(row.snap(row.Min + along*(row.Max-row.Min)))
}

// Slide drags the slider being dragged to a point; Release keeps where
// it is.
func (sheet *Sheet) Slide(point stdimage.Point) {
	if sheet.sliding >= 0 {
		sheet.slid = sheet.sliderAt(sheet.sliding, point)
	}
}

// Release lets go of the slider being dragged, keeping its value.
func (sheet *Sheet) Release() {
	if sheet.sliding < 0 {
		return
	}
	index := sheet.sliding
	sheet.sliding = -1
	sheet.setValue(index, sheet.slid)
}

// Sliding is the path of the slider being dragged, or "".
func (sheet *Sheet) Sliding() string {
	if sheet.sliding < 0 {
		return ""
	}
	return sheet.entries[sheet.sliding].path
}

// buttonBox is a row's Override or Reset, at its value cell's right, or
// empty when it has none.
func (sheet *Sheet) buttonBox(index int) stdimage.Rectangle {
	if index < 0 || index >= len(sheet.entries) {
		return stdimage.Rectangle{}
	}
	each := sheet.entries[index]
	label := each.buttonLabel()
	if label == "" {
		return stdimage.Rectangle{}
	}
	cell := sheet.valueBox(index)
	width := int(text.Advance(label, *sheet.face) + 2*sheet.inset())
	return stdimage.Rect(cell.Max.X-width, cell.Min.Y, cell.Max.X, cell.Max.Y).Inset(int(3 * sheet.scale()))
}

// buttonLabel is what a row's button says: Override while it inherits,
// Reset while it holds its own; "" for none.
func (each *entry) buttonLabel() string {
	if each.Inherits == nil || each.ReadOnly || each.folds() || each.adder {
		return ""
	}
	if each.Value == "" {
		return "Override"
	}
	if each.resettable() {
		return "Reset"
	}
	return ""
}

// pressButton acts on a row's Override or Reset.
func (sheet *Sheet) pressButton(index int) {
	each := sheet.entries[index]
	if each.Value == "" {
		sheet.Override(each.path)
	} else {
		sheet.Reset(each.path)
	}
}
