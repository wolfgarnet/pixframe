package columns

import (
	stdimage "image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// layout is where the parts of the dialog are.
type layout struct {
	box      stdimage.Rectangle
	left     float64
	titleTop float64
	hintTop  float64
	// list holds the entries, rows how many fit; nameLeft is where the
	// names start, right of the boxes.
	list       stdimage.Rectangle
	rows       int
	nameLeft   float64
	problemTop float64
	apply      stdimage.Rectangle
	cancel     stdimage.Rectangle
	reset      stdimage.Rectangle
}

func (dialog *Dialog) scale() float64 { return dialog.kit.Factor() }

func (dialog *Dialog) lineHeight() float64 {
	metrics := (*dialog.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
}

func (dialog *Dialog) textHeight() float64 {
	metrics := (*dialog.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

func (dialog *Dialog) padding() float64 { return 16 * dialog.scale() }

func (dialog *Dialog) inset() float64 { return 6 * dialog.scale() }

// layOut places the dialog in the middle of the bounds: as tall as its
// entries need, up to the bounds. From the top: the title, the hint, the
// list, a line for a problem, and the buttons.
func (dialog *Dialog) layOut() layout {
	bounds := stdimage.Rect(0, 0, int(1024*dialog.scale()), int(768*dialog.scale()))
	if dialog.Bounds != nil {
		if given := dialog.Bounds(); !given.Empty() {
			bounds = given
		}
	}
	face := *dialog.face
	line := dialog.lineHeight()
	gap := 8 * dialog.scale()
	margin := 40 * dialog.scale()
	widest := text.Advance(hint, face)
	for _, entry := range dialog.entries {
		widest = max(widest, 3*line+text.Advance(entry.Name, face))
	}
	width := min(float64(bounds.Dx())-2*margin, max(360*dialog.scale(), widest+2*dialog.padding()))
	// Title, hint, problem and buttons, with their gaps, around the list.
	fixed := 2*dialog.padding() + 4*line + 3*gap + line
	room := float64(bounds.Dy()) - 2*margin - fixed
	rows := max(1, min(len(dialog.entries), int(room/line)))
	height := fixed + float64(rows)*line
	left := float64(bounds.Min.X) + (float64(bounds.Dx())-width)/2
	top := float64(bounds.Min.Y) + (float64(bounds.Dy())-height)/2
	inner := left + dialog.padding()
	right := left + width - dialog.padding()

	result := layout{
		box:      stdimage.Rect(int(left), int(top), int(left+width), int(top+height)),
		left:     inner,
		titleTop: top + dialog.padding(),
		rows:     rows,
	}
	result.hintTop = result.titleTop + line + gap
	listTop := result.hintTop + line + gap
	result.list = stdimage.Rect(int(inner), int(listTop), int(right), int(listTop+float64(rows)*line))
	result.nameLeft = inner + dialog.inset() + line + dialog.inset()
	result.problemTop = float64(result.list.Max.Y) + gap
	buttonTop := result.problemTop + line
	button := func(name string, right float64) stdimage.Rectangle {
		width := text.Advance(name, face) + 4*dialog.inset()
		return stdimage.Rect(int(right-width), int(buttonTop), int(right), int(buttonTop+line))
	}
	result.apply = button("Apply", right)
	result.cancel = button("Cancel", float64(result.apply.Min.X)-gap)
	resetWidth := text.Advance("Reset", face) + 4*dialog.inset()
	result.reset = stdimage.Rect(int(inner), int(buttonTop), int(inner+resetWidth), int(buttonTop+line))
	return result
}

func (dialog *Dialog) draw(screen *ebiten.Image) {
	theme := dialog.kit.Theme
	layout := dialog.layOut()
	line := dialog.lineHeight()
	border := int(max(1, math.Round(dialog.scale())))
	fill(screen, screen.Bounds(), theme.Overlay)
	fill(screen, layout.box.Inset(-border), theme.Border)
	fill(screen, layout.box, theme.HeaderBackground)
	dialog.drawText(screen, dialog.title(), layout.left, layout.titleTop, theme.Text)
	dialog.drawText(screen, hint, layout.left, layout.hintTop, theme.Dim)

	list := layout.list
	fill(screen, list.Inset(-border), theme.Border)
	fill(screen, list, theme.Background)
	canvas := screen.SubImage(list).(*ebiten.Image)
	side := line - 2*dialog.inset()
	for row := dialog.top; row < len(dialog.entries) && row < dialog.top+layout.rows; row++ {
		entry := dialog.entries[row]
		top := float64(list.Min.Y) + float64(row-dialog.top)*line
		band := stdimage.Rect(list.Min.X, int(top), list.Max.X, int(top+line))
		if row == dialog.cursor {
			colour := theme.ListSelected
			if dialog.dragging {
				colour = theme.ListFocused
			}
			fill(canvas, band, colour)
		}
		box := stdimage.Rect(int(float64(list.Min.X)+dialog.inset()), int(top+dialog.inset()),
			int(float64(list.Min.X)+dialog.inset()+side), int(top+dialog.inset()+side))
		if entry.Shown {
			fill(canvas, box, theme.Accent)
			dialog.drawTick(canvas, box, theme.CheckMark)
		} else {
			fill(canvas, box, theme.Border)
			fill(canvas, box.Inset(border), theme.Background)
		}
		colour := theme.Text
		if !entry.Shown {
			colour = theme.Dim
		}
		dialog.drawText(canvas, entry.Name, layout.nameLeft, top, colour)
		dialog.drawGrip(canvas, float64(list.Max.X)-dialog.inset(), top, theme.Dim)
	}
	if count := len(dialog.entries); count > layout.rows {
		bar := float64(list.Dy()) * float64(layout.rows) / float64(count)
		at := float64(list.Dy()) * float64(dialog.top) / float64(count)
		thumb := 4 * dialog.scale()
		fill(screen, stdimage.Rect(list.Max.X-int(thumb), list.Min.Y+int(at), list.Max.X, list.Min.Y+int(at+bar)), theme.Border)
	}

	if dialog.problem != "" {
		dialog.drawText(screen, dialog.problem, layout.left, layout.problemTop, theme.Problem)
	}
	buttons := []struct {
		box  stdimage.Rectangle
		name string
		main bool
	}{{layout.apply, "Apply", true}, {layout.cancel, "Cancel", false}}
	if dialog.CanReset() {
		buttons = append(buttons, struct {
			box  stdimage.Rectangle
			name string
			main bool
		}{layout.reset, "Reset", false})
	}
	for _, button := range buttons {
		edge := theme.Border
		if button.main {
			edge = theme.Accent
		}
		fill(screen, button.box.Inset(-border), edge)
		fill(screen, button.box, theme.Raised)
		width := text.Advance(button.name, *dialog.face)
		dialog.drawText(screen, button.name, float64(button.box.Min.X)+(float64(button.box.Dx())-width)/2, float64(button.box.Min.Y), theme.Text)
	}
}

// drawGrip draws two columns of three dots ending at right, on a row's
// line: a grip, which says the row is dragged. Drawn, as the font has no
// such character.
func (dialog *Dialog) drawGrip(screen *ebiten.Image, right float64, top float64, colour color.Color) {
	dot := max(2, math.Round(2*dialog.scale()))
	step := 2 * dot
	line := dialog.lineHeight()
	for column := range 2 {
		left := right - dot - float64(1-column)*step
		for row := range 3 {
			y := top + line/2 + float64(row-1)*step - dot/2
			fill(screen, stdimage.Rect(int(left), int(y), int(left+dot), int(y+dot)), colour)
		}
	}
}

// drawTick draws a tick in a box.
func (dialog *Dialog) drawTick(screen *ebiten.Image, box stdimage.Rectangle, colour color.Color) {
	width := float32(max(1.5, 2*dialog.scale()))
	left, top := float32(box.Min.X), float32(box.Min.Y)
	side := float32(box.Dx())
	vector.StrokeLine(screen, left+side*0.22, top+side*0.52, left+side*0.42, top+side*0.72, width, colour, true)
	vector.StrokeLine(screen, left+side*0.42, top+side*0.72, left+side*0.78, top+side*0.3, width, colour, true)
}

func (dialog *Dialog) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	options := &dialog.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top+(dialog.lineHeight()-dialog.textHeight())/2))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *dialog.face, options)
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
