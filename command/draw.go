package command

import (
	stdimage "image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// geometry is where the box and its parts are on the screen.
type geometry struct {
	box       stdimage.Rectangle
	input     stdimage.Rectangle
	list      stdimage.Rectangle
	rowHeight int
	// detail is the row under the list for the selected entry's detail,
	// empty when no entry has one.
	detail stdimage.Rectangle
}

// rowAt is the row index at a point in the list, -1 outside it.
func (geometry geometry) rowAt(point stdimage.Point, top int) int {
	if !point.In(geometry.list) || geometry.rowHeight <= 0 {
		return -1
	}
	return top + (point.Y-geometry.list.Min.Y)/geometry.rowHeight
}

// lineHeight is the height of a line in the list's face.
func (line *Line) lineHeight() float64 {
	metrics := (*line.kit.MonoFace()).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

// geometry places the box: half the window wide (within limits),
// centred, an eighth of the way down; as tall as its rows.
func (line *Line) geometry() geometry {
	bounds := line.window.Bounds()
	scale := line.kit.Factor()
	padding := int(8 * scale)
	width := min(max(bounds.Dx()/2, int(520*scale)), bounds.Dx()-int(40*scale))
	x := bounds.Min.X + (bounds.Dx()-width)/2
	y := bounds.Min.Y + bounds.Dy()/8
	_, inputHeight := line.input.PreferredSize()
	rowHeight := int(math.Ceil(line.lineHeight() * 1.5))
	rows := max(1, min(len(line.rows), shownRows))
	input := stdimage.Rect(x+padding, y+padding, x+width-padding, y+padding+inputHeight)
	list := stdimage.Rect(x+padding, input.Max.Y+padding, x+width-padding, input.Max.Y+padding+rows*rowHeight)
	placed := geometry{input: input, list: list, rowHeight: rowHeight}
	bottom := list.Max.Y
	for _, row := range line.rows {
		if row.Detail != "" {
			// Kept while any entry has one, so the box doesn't jump.
			placed.detail = stdimage.Rect(list.Min.X, list.Max.Y, list.Max.X, list.Max.Y+rowHeight)
			bottom = placed.detail.Max.Y
			break
		}
	}
	placed.box = stdimage.Rect(x, y, x+width, bottom+padding)
	return placed
}

// Draw draws the box over everything, the window shaded under it.
func (line *Line) Draw(screen *ebiten.Image) {
	if !line.open {
		return
	}
	theme := line.kit.Theme
	scale := line.kit.Factor()
	bounds := screen.Bounds()
	vector.FillRect(screen, 0, 0, float32(bounds.Dx()), float32(bounds.Dy()), theme.Shade, false)
	geometry := line.geometry()
	line.input.SetLocation(geometry.input)
	border := float32(max(1, scale))
	box := geometry.box
	vector.FillRect(screen, float32(box.Min.X), float32(box.Min.Y), float32(box.Dx()), float32(box.Dy()), theme.Border, false)
	vector.FillRect(screen, float32(box.Min.X)+border, float32(box.Min.Y)+border, float32(box.Dx())-2*border, float32(box.Dy())-2*border, theme.HeaderBackground, false)
	line.input.Render(screen)

	face := *line.kit.MonoFace()
	characterWidth := text.Advance("x", face)
	line.drawDetail(screen, geometry, face, characterWidth)
	list := geometry.list
	// Rows are drawn clipped to the list, whatever their text.
	clipped := screen.SubImage(list.Inset(-1)).(*ebiten.Image)
	textTop := (float64(geometry.rowHeight) - line.lineHeight()) / 2
	padding := 8 * scale
	if len(line.rows) == 0 {
		drawText(clipped, "Nothing matches", face, float64(list.Min.X)+padding, float64(list.Min.Y)+textTop, theme.Dim)
		return
	}
	for shown := 0; shown < shownRows && line.top+shown < len(line.rows); shown++ {
		index := line.top + shown
		row := line.rows[index]
		top := list.Min.Y + shown*geometry.rowHeight
		if index == line.selected {
			vector.FillRect(clipped, float32(list.Min.X), float32(top), float32(list.Dx()), float32(geometry.rowHeight), theme.ListSelected, false)
		}
		y := float64(top) + textTop
		if row.heading {
			drawText(clipped, row.Label, face, float64(list.Min.X)+padding/2, y, theme.Dim)
			continue
		}
		x := float64(list.Min.X) + padding*2
		room := float64(list.Max.X) - padding - x
		if row.Hint != "" {
			room -= text.Advance(row.Hint, face) + 2*padding
		}
		label, positions := fitLabel(row.Label, row.Positions, int(room/characterWidth), row.Fit, row.Prefix)
		ink := theme.Text
		if row.more > 0 {
			ink = theme.Dim
		}
		bright := map[int]bool{}
		for _, position := range positions {
			bright[position] = true
		}
		for at, character := range []rune(label) {
			colour := ink
			if bright[at] {
				colour = theme.MatchText
			}
			drawText(clipped, string(character), face, x+float64(at)*characterWidth, y, colour)
		}
		if row.Hint != "" {
			options := &text.DrawOptions{}
			options.GeoM.Translate(float64(list.Max.X)-padding, y)
			options.ColorScale.ScaleWithColor(theme.Dim)
			options.PrimaryAlign = text.AlignEnd
			text.Draw(clipped, row.Hint, face, options)
		}
	}
	if len(line.rows) > shownRows {
		// A thumb at the right shows where the rows shown sit in the list.
		height := float64(list.Dy()) * float64(shownRows) / float64(len(line.rows))
		offset := float64(list.Dy()) * float64(line.top) / float64(len(line.rows))
		vector.FillRect(screen, float32(list.Max.X)+border, float32(float64(list.Min.Y)+offset), 2*border, float32(height), theme.ScrollThumb, false)
	}
}

// drawDetail draws the selected entry's detail under the list, dim, cut
// to fit.
func (line *Line) drawDetail(screen *ebiten.Image, geometry geometry, face text.Face, characterWidth float64) {
	if geometry.detail.Empty() || line.selected < 0 || line.selected >= len(line.rows) {
		return
	}
	detail := line.rows[line.selected].Detail
	if detail == "" {
		return
	}
	padding := 8 * line.kit.Factor()
	columns := int((float64(geometry.detail.Dx()) - 2*padding) / characterWidth)
	shown, _ := fitLabel(detail, nil, columns, FitEnd, 0)
	top := float64(geometry.detail.Min.Y) + (float64(geometry.rowHeight)-line.lineHeight())/2
	drawText(screen, shown, face, float64(geometry.detail.Min.X)+padding/2, top, line.kit.Theme.Dim)
}

func drawText(screen *ebiten.Image, value string, face text.Face, x float64, y float64, colour color.Color) {
	options := &text.DrawOptions{}
	options.GeoM.Translate(x, y)
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, face, options)
}
