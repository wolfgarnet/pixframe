package chart

import (
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

// Sizes before scaling.
const (
	lineWidth     = 2
	dotRadius     = 3
	hoverRadius   = 4.5
	tooltipRadius = 6
	tooltipPad    = 8
	// dotSpacing is how far apart a line's points must be to show as
	// dots; closer, only the one hovered does.
	dotSpacing = 14
)

// Render is part of ebitenui's widget interface: the chart in the theme's
// colours, and the tooltip over what the mouse is on.
func (view *View) Render(screen *ebiten.Image) {
	view.widget.Render(screen)
	rect := view.widget.Rect
	if rect.Empty() {
		return
	}
	theme := view.kit.Theme
	canvas := screen.SubImage(rect).(*ebiten.Image)
	vector.FillRect(canvas, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), theme.Background, false)
	laid := view.layout()
	palette := view.palette()

	if laid.title != nil {
		view.drawText(canvas, *laid.title, theme.Text)
	}
	view.drawLegend(canvas, laid, palette)
	if laid.message != "" {
		middle := float64(rect.Min.X+rect.Max.X) / 2
		top := float64(rect.Min.Y+rect.Max.Y)/2 - view.lineHeight()/2
		view.drawText(canvas, label{text: laid.message, x: middle, y: top, align: alignCentre}, theme.Dim)
		return
	}
	view.drawGrid(canvas, laid)
	view.drawHoverBand(canvas, laid)
	view.drawBars(canvas, laid, palette)
	view.drawLines(canvas, laid, palette)
	for _, placed := range laid.valueLabels {
		view.drawText(canvas, placed, theme.Dim)
	}
	for _, placed := range laid.categoryLabels {
		view.drawText(canvas, placed, theme.Dim)
	}
	for _, placed := range []*label{laid.xLabel, laid.yLabel} {
		if placed != nil {
			view.drawText(canvas, *placed, theme.Dim)
		}
	}
	view.drawTooltip(canvas, laid, palette)
}

// drawLegend draws each series' swatch and name: a hidden series' swatch
// as an outline, its name dim.
func (view *View) drawLegend(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	theme := view.kit.Theme
	for _, entry := range laid.legend {
		colour := Colour(view.chart.Series[entry.series], entry.series, palette)
		radius := 2 * view.kit.Scale
		view.path.Reset()
		roundedBox(&view.path, entry.swatch, [4]float64{radius, radius, radius, radius})
		name := theme.Text
		if view.hidden[entry.series] {
			view.stroke(canvas, colour, max(1, view.kit.Scale))
			name = theme.Dim
		} else {
			view.fill(canvas, colour)
		}
		if entry.series == view.legendHovered {
			name = theme.Strong
		}
		view.drawText(canvas, label{text: view.chart.Series[entry.series].Name, x: entry.nameX, y: entry.nameTop}, name)
	}
}

// drawGrid draws faint lines across the plot at the value ticks, and
// zero's line stronger.
func (view *View) drawGrid(canvas *ebiten.Image, laid *layout) {
	theme := view.kit.Theme
	grid := tint(theme.Dim, theme.Background, 0.18)
	width := float32(max(1, math.Round(view.kit.Scale)))
	plot := laid.plot
	across := func(at float64, colour color.Color) {
		at = math.Round(at)
		if laid.along {
			vector.FillRect(canvas, float32(at), float32(plot.top), width, float32(plot.height()), colour, false)
			return
		}
		vector.FillRect(canvas, float32(plot.left), float32(at), float32(plot.width()), width, colour, false)
	}
	for _, at := range laid.valueTicks {
		across(at, grid)
	}
	if laid.hasZero {
		across(laid.zero, tint(theme.Dim, theme.Background, 0.55))
	}
}

// drawHoverBand shades the category under the mouse, or for lines draws a
// line down through it.
func (view *View) drawHoverBand(canvas *ebiten.Image, laid *layout) {
	index := view.hovered.index
	if index < 0 {
		return
	}
	theme := view.kit.Theme
	plot := laid.plot
	if view.chart.Kind == Lines {
		x := laid.crossAt(view.data, view.hovered)
		width := float32(max(1, math.Round(view.kit.Scale)))
		vector.FillRect(canvas, float32(math.Round(x)), float32(plot.top), width, float32(plot.height()), tint(theme.Dim, theme.Background, 0.5), false)
		return
	}
	if index >= len(laid.bands) {
		return
	}
	band := laid.bands[index]
	spread := band.Width / maxBandFill * (1 - maxBandFill) / 2
	shade := tint(theme.ListFocused, theme.Background, 0.6)
	if laid.along {
		vector.FillRect(canvas, float32(plot.left), float32(band.Start-spread), float32(plot.width()), float32(band.Width+2*spread), shade, false)
		return
	}
	vector.FillRect(canvas, float32(band.Start-spread), float32(plot.top), float32(band.Width+2*spread), float32(plot.height()), shade, false)
}

// crossAt is where the line down through a hovered place falls.
func (result *layout) crossAt(data frame, hovered hover) float64 {
	if result.x != nil && hovered.series >= 0 {
		return result.xAt(data.cells[hovered.series][hovered.index], hovered.index)
	}
	if hovered.index < len(result.bands) {
		return result.bands[hovered.index].Middle()
	}
	return result.plot.left
}

// markColour is a series' colour, faded when another series is hovered,
// so the one under the mouse stands out.
func (view *View) markColour(series int, palette []color.Color) color.Color {
	colour := Colour(view.chart.Series[series], series, palette)
	if view.hovered.series >= 0 && view.hovered.series != series {
		return tint(colour, view.kit.Theme.Background, 0.45)
	}
	return colour
}

func (view *View) drawBars(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	corner := cornerSize * view.kit.Scale
	for _, placed := range laid.bars {
		view.path.Reset()
		radius := 0.0
		if placed.rounded {
			length := placed.area.height()
			across := placed.area.width()
			if placed.end == endLeft || placed.end == endRight {
				length, across = across, length
			}
			radius = min(corner, across/2, length)
		}
		roundedBox(&view.path, placed.area, endCorners(placed.end, radius))
		view.fill(canvas, view.markColour(placed.series, palette))
	}
}

// endCorners are a box's corners' radii, top left, top right, bottom
// right, bottom left, with only those at a data end rounded.
func endCorners(end side, radius float64) [4]float64 {
	switch end {
	case endDown:
		return [4]float64{0, 0, radius, radius}
	case endRight:
		return [4]float64{0, radius, radius, 0}
	case endLeft:
		return [4]float64{radius, 0, 0, radius}
	}
	return [4]float64{radius, radius, 0, 0}
}

func (view *View) drawLines(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	scale := view.kit.Scale
	theme := view.kit.Theme
	for _, run := range laid.lines {
		colour := view.markColour(run[0].series, palette)
		view.path.Reset()
		view.path.MoveTo(float32(run[0].x), float32(run[0].y))
		if view.chart.Smooth {
			for index, control := range smoothControls(run) {
				next := run[index+1]
				view.path.CubicTo(float32(control[0]), float32(control[1]), float32(control[2]), float32(control[3]), float32(next.x), float32(next.y))
			}
		} else {
			for _, point := range run[1:] {
				view.path.LineTo(float32(point.x), float32(point.y))
			}
		}
		if len(run) > 1 {
			view.stroke(canvas, colour, lineWidth*scale)
		}
		sparse := len(run) == 1 || (run[len(run)-1].x-run[0].x)/float64(len(run)-1) >= dotSpacing*scale
		for _, point := range run {
			hovered := point.index == view.hovered.index && (laid.x == nil || point.series == view.hovered.series)
			switch {
			case hovered:
				// A ring of the background sets the dot off the line.
				vector.FillCircle(canvas, float32(point.x), float32(point.y), float32((hoverRadius+lineWidth)*scale), theme.Background, true)
				vector.FillCircle(canvas, float32(point.x), float32(point.y), float32(hoverRadius*scale), colour, true)
			case sparse:
				vector.FillCircle(canvas, float32(point.x), float32(point.y), float32(dotRadius*scale), colour, true)
			}
		}
	}
}

// tooltipRow is a line of the tooltip: a series' swatch, name and value.
type tooltipRow struct {
	colour      color.Color
	name, value string
	strong      bool
}

// tooltip is what the tooltip says about what is hovered: the place, and
// each series' value there. Nothing when nothing is hovered.
func (view *View) tooltip(laid *layout, palette []color.Color) (string, []tooltipRow) {
	hovered := view.hovered
	if hovered.index < 0 {
		return "", nil
	}
	if laid.x != nil {
		series := view.chart.Series[hovered.series]
		current := view.data.cells[hovered.series][hovered.index]
		return FormatValue(current.x), []tooltipRow{{
			colour: Colour(series, hovered.series, palette), name: series.Name, value: view.format(current.y), strong: true,
		}}
	}
	var rows []tooltipRow
	total, shown := 0.0, 0
	for index, series := range view.chart.Series {
		current := view.data.cells[index][hovered.index]
		if view.hidden[index] || !current.present {
			continue
		}
		total += current.y
		shown++
		rows = append(rows, tooltipRow{
			colour: Colour(series, index, palette), name: series.Name, value: view.format(current.y), strong: index == hovered.series,
		})
	}
	if view.chart.Kind == StackedBars && shown > 1 {
		rows = append(rows, tooltipRow{name: "Total", value: view.format(total), strong: hovered.series < 0})
	}
	return view.data.categories[hovered.index], rows
}

// drawTooltip draws the tooltip as a card beside the mouse, kept inside
// the chart.
func (view *View) drawTooltip(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	title, rows := view.tooltip(laid, palette)
	if title == "" && len(rows) == 0 {
		return
	}
	theme := view.kit.Theme
	scale := view.kit.Scale
	line := view.lineHeight()
	measure := func(value string) float64 { return text.Advance(value, *view.face) }
	swatch := math.Round(line * 0.45)
	nameWidth, valueWidth := 0.0, 0.0
	for _, row := range rows {
		nameWidth = max(nameWidth, measure(row.name))
		valueWidth = max(valueWidth, measure(row.value))
	}
	pad := tooltipPad * scale
	width := max(measure(title), swatch+6*scale+nameWidth+3*pad+valueWidth) + 2*pad
	height := float64(len(rows)+1)*line + 2*pad - line*0.25
	rect := view.widget.Rect
	x, y := float64(view.mouse.X)+16*scale, float64(view.mouse.Y)+16*scale
	if x+width > float64(rect.Max.X) {
		x = float64(view.mouse.X) - 16*scale - width
	}
	if y+height > float64(rect.Max.Y) {
		y = float64(rect.Max.Y) - height
	}
	x, y = max(x, float64(rect.Min.X)), max(y, float64(rect.Min.Y))
	card := box{x, y, x + width, y + height}
	radius := tooltipRadius * scale
	corners := [4]float64{radius, radius, radius, radius}
	view.path.Reset()
	roundedBox(&view.path, card, corners)
	view.fill(canvas, theme.Border)
	view.path.Reset()
	border := max(1, math.Round(scale))
	roundedBox(&view.path, card.grown(-border), [4]float64{radius - border, radius - border, radius - border, radius - border})
	view.fill(canvas, theme.TooltipBackground)

	top := y + pad - line*0.25
	view.drawText(canvas, label{text: title, x: x + pad, y: top}, theme.Strong)
	for _, row := range rows {
		top += line
		nameX := x + pad
		if row.colour != nil {
			middle := top + line/2
			view.path.Reset()
			small := 2 * scale
			roundedBox(&view.path, box{nameX, middle - swatch/2, nameX + swatch, middle + swatch/2}, [4]float64{small, small, small, small})
			view.fill(canvas, row.colour)
		}
		nameX += swatch + 6*scale
		ink := theme.Dim
		if row.strong {
			ink = theme.Text
		}
		view.drawText(canvas, label{text: row.name, x: nameX, y: top}, ink)
		view.drawText(canvas, label{text: row.value, x: x + width - pad, y: top, align: alignEnd}, ink)
	}
}

// roundedBox adds a box to a path, each corner rounded by its radius: top
// left, top right, bottom right, bottom left.
func roundedBox(path *vector.Path, area box, radii [4]float64) {
	topLeft, topRight, bottomRight, bottomLeft := float32(radii[0]), float32(radii[1]), float32(radii[2]), float32(radii[3])
	left, top, right, bottom := float32(area.left), float32(area.top), float32(area.right), float32(area.bottom)
	corner := func(cornerX float32, cornerY float32, toX float32, toY float32, radius float32) {
		if radius <= 0 {
			path.LineTo(cornerX, cornerY)
			return
		}
		path.ArcTo(cornerX, cornerY, toX, toY, radius)
	}
	path.MoveTo(left+topLeft, top)
	path.LineTo(right-topRight, top)
	corner(right, top, right, top+topRight, topRight)
	path.LineTo(right, bottom-bottomRight)
	corner(right, bottom, right-bottomRight, bottom, bottomRight)
	path.LineTo(left+bottomLeft, bottom)
	corner(left, bottom, left, bottom-bottomLeft, bottomLeft)
	path.LineTo(left, top+topLeft)
	corner(left, top, left+topLeft, top, topLeft)
	path.Close()
}

func (view *View) fill(canvas *ebiten.Image, colour color.Color) {
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(colour)
	vector.FillPath(canvas, &view.path, nil, options)
}

func (view *View) stroke(canvas *ebiten.Image, colour color.Color, width float64) {
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(colour)
	vector.StrokePath(canvas, &view.path, &vector.StrokeOptions{
		Width: float32(width), LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound,
	}, options)
}

// drawText draws a label, its text centred in its line.
func (view *View) drawText(canvas *ebiten.Image, placed label, colour color.Color) {
	metrics := (*view.face).Metrics()
	textHeight := math.Ceil(metrics.HAscent + metrics.HDescent)
	options := &view.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(placed.x), math.Round(placed.y+(view.lineHeight()-textHeight)/2))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	options.PrimaryAlign = map[alignment]text.Align{alignStart: text.AlignStart, alignCentre: text.AlignCenter, alignEnd: text.AlignEnd}[placed.align]
	text.Draw(canvas, placed.text, *view.face, options)
}

// tint is colour laid amount (0 to 1) of the way over background.
func tint(colour color.Color, background color.Color, amount float64) color.Color {
	top := color.NRGBAModel.Convert(colour).(color.NRGBA)
	top.A = uint8(math.Round(float64(top.A) * amount))
	return look.Over(top, background)
}
