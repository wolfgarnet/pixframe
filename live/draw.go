package live

import (
	stdimage "image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Sizes before scaling, and strengths, as chart's.
const (
	lineWidth     = 2
	hoverRadius   = 4.5
	tooltipRadius = 6
	tooltipPad    = 8
	// areaStrength is how strongly an area is filled; the stretch still
	// counting is drawn at fillingStrength of its colour.
	areaStrength    = 0.35
	fillingStrength = 0.45
)

// Render is part of ebitenui's widget interface: the graph as it is at
// this moment, sliding with the clock between readings unless Still.
func (view *View) Render(screen *ebiten.Image) {
	view.widget.Render(screen)
	rect := view.widget.Rect
	if rect.Empty() {
		return
	}
	theme := view.kit.Theme
	canvas := screen.SubImage(rect).(*ebiten.Image)
	// The canvas is new each frame and nothing uses it after, so what is
	// filled on it last must be made to land.
	defer widgets.Settle(canvas)
	vector.FillRect(canvas, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), theme.Background, false)
	laid := view.layout(view.counts.Now())

	if laid.title != nil {
		view.drawText(canvas, *laid.title, theme.Text)
	}
	if laid.status != nil {
		view.drawText(canvas, *laid.status, theme.Accent)
	}
	view.drawLegend(canvas, &laid)
	if laid.yLabel != nil {
		view.drawText(canvas, *laid.yLabel, theme.Dim)
	}
	plot := laid.plot
	if plot.width() <= 0 {
		if laid.message != "" {
			view.drawMessage(canvas, rect, laid.message)
		}
		return
	}
	view.drawGrid(canvas, &laid)
	view.drawHoverBand(canvas, &laid)
	// Marks are kept to the plot, as the oldest stretch slides out past
	// its left edge; a line's width above it, so a line at the top shows
	// whole.
	room := lineWidth * view.kit.Factor()
	marks := canvas.SubImage(stdimage.Rect(int(math.Floor(plot.left)), int(math.Floor(plot.top-room)), int(math.Ceil(plot.right+room)), int(math.Ceil(plot.bottom)))).(*ebiten.Image)
	for _, placed := range laid.bars {
		colour := view.seriesColour(placed.series)
		if placed.filling {
			colour = tint(colour, theme.Background, fillingStrength)
		}
		vector.FillRect(marks, float32(placed.area.left), float32(placed.area.top), float32(placed.area.width()), float32(placed.area.height()), colour, true)
	}
	for _, placed := range laid.lines {
		if placed.lower != nil {
			view.drawArea(marks, placed)
		}
	}
	for _, placed := range laid.lines {
		view.drawLine(marks, placed)
	}
	// Smooth fills wait for the very image they were drawn on to be
	// used again, and this one never is: without this, no mark shows.
	widgets.Settle(marks)
	for _, placed := range laid.valueLabels {
		view.drawText(canvas, placed, theme.Dim)
	}
	for _, placed := range laid.timeLabels {
		view.drawText(canvas, placed, theme.Dim)
	}
	if laid.message != "" {
		view.drawMessage(canvas, stdimage.Rect(int(plot.left), int(plot.top), int(plot.right), int(plot.bottom)), laid.message)
	}
	view.drawHoverPoints(canvas, &laid)
	view.drawTooltip(canvas, &laid)
}

// drawLegend draws each series' swatch and name: a hidden series' swatch
// as an outline and its name dim, the one under the mouse strong.
func (view *View) drawLegend(canvas *ebiten.Image, laid *layout) {
	theme := view.kit.Theme
	for _, entry := range laid.legend {
		colour := view.seriesColour(entry.series)
		view.path.Reset()
		roundedBox(&view.path, entry.swatch, 2*view.kit.Factor())
		name := theme.Text
		if entry.hidden {
			view.strokeWidth(canvas, colour, max(1, view.kit.Factor()))
			name = theme.Dim
		} else {
			view.fill(canvas, colour)
		}
		if view.pointer.inside && entry.area.contains(float64(view.pointer.at.X), float64(view.pointer.at.Y)) {
			name = theme.Strong
		}
		view.drawText(canvas, entry.name, name)
	}
}

// drawHoverBand shades the stretch under the mouse behind bars, or draws
// a line down through it for lines and areas.
func (view *View) drawHoverBand(canvas *ebiten.Image, laid *layout) {
	if laid.hovered < 0 {
		return
	}
	theme := view.kit.Theme
	plot := laid.plot
	if view.options.Kind == Bars {
		data := view.data
		width := plot.width() * float64(data.Step) / float64(view.options.Span)
		left := max(plot.left, laid.cross-width/2)
		right := min(plot.right, laid.cross+width/2)
		vector.FillRect(canvas, float32(left), float32(plot.top), float32(right-left), float32(plot.height()), tint(theme.ListFocused, theme.Background, 0.6), false)
		return
	}
	width := float32(max(1, math.Round(view.kit.Factor())))
	vector.FillRect(canvas, float32(math.Round(laid.cross)), float32(plot.top), width, float32(plot.height()), tint(theme.Dim, theme.Background, 0.5), false)
}

// drawHoverPoints marks each line's point at the stretch under the mouse,
// a ring of the background setting it off the line.
func (view *View) drawHoverPoints(canvas *ebiten.Image, laid *layout) {
	if laid.hovered < 0 {
		return
	}
	scale := view.kit.Factor()
	for _, placed := range laid.lines {
		if laid.hovered >= len(placed.points) {
			continue
		}
		at := placed.points[laid.hovered]
		vector.FillCircle(canvas, float32(at.x), float32(at.y), float32((hoverRadius+lineWidth)*scale), view.kit.Theme.Background, true)
		vector.FillCircle(canvas, float32(at.x), float32(at.y), float32(hoverRadius*scale), view.seriesColour(placed.series), true)
	}
}

// tooltipRow is a line of the tooltip: a series' colour, name and count.
type tooltipRow struct {
	colour color.Color
	name   string
	value  string
}

// tooltip is what the tooltip says about the stretch under the mouse:
// when it was, and each series' count then, with their total when they
// stack.
func (view *View) tooltip(laid *layout) (string, []tooltipRow) {
	index := laid.hovered
	data := view.data
	if index < 0 || index >= data.Count {
		return "", nil
	}
	from := data.StretchStart(index)
	layout := "15:04:05"
	if from.Format("2006-01-02") != view.end(view.counts.Now()).Format("2006-01-02") {
		layout = "Jan 2 15:04:05"
	}
	title := from.Format(layout) + " – " + from.Add(data.Step).Format("15:04:05")
	if index == data.Count-1 && data.Filling {
		title += ", still counting"
	}
	var rows []tooltipRow
	total, shown := 0.0, 0
	for series, each := range data.Series {
		if view.hidden[each.Name] {
			continue
		}
		total += each.Values[index]
		shown++
		rows = append(rows, tooltipRow{colour: view.seriesColour(series), name: each.Name, value: chart.FormatValue(each.Values[index])})
	}
	if view.options.Kind != Lines && shown > 1 {
		rows = append(rows, tooltipRow{name: "Total", value: chart.FormatValue(total)})
	}
	return title, rows
}

// drawTooltip draws the tooltip as a card beside the mouse, kept inside
// the graph.
func (view *View) drawTooltip(canvas *ebiten.Image, laid *layout) {
	title, rows := view.tooltip(laid)
	if title == "" {
		return
	}
	theme := view.kit.Theme
	scale := view.kit.Factor()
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
	fromX, fromY := float64(view.pointer.at.X), float64(view.pointer.at.Y)
	x, y := fromX+16*scale, fromY+16*scale
	if x+width > float64(rect.Max.X) {
		x = fromX - 16*scale - width
	}
	if y+height > float64(rect.Max.Y) {
		y = float64(rect.Max.Y) - height
	}
	x, y = max(x, float64(rect.Min.X)), max(y, float64(rect.Min.Y))
	card := box{x, y, x + width, y + height}
	radius := tooltipRadius * scale
	view.path.Reset()
	roundedBox(&view.path, card, radius)
	view.fill(canvas, theme.Border)
	border := max(1, math.Round(scale))
	view.path.Reset()
	roundedBox(&view.path, card.grown(-border), radius-border)
	view.fill(canvas, theme.TooltipBackground)

	top := y + pad - line*0.25
	view.drawText(canvas, label{text: title, x: x + pad, y: top}, theme.Strong)
	for _, row := range rows {
		top += line
		nameX := x + pad
		ink := theme.Text
		if row.colour != nil {
			middle := top + line/2
			view.path.Reset()
			roundedBox(&view.path, box{nameX, middle - swatch/2, nameX + swatch, middle + swatch/2}, 2*scale)
			view.fill(canvas, row.colour)
		} else {
			ink = theme.Strong
		}
		nameX += swatch + 6*scale
		view.drawText(canvas, label{text: row.name, x: nameX, y: top}, ink)
		view.drawText(canvas, label{text: row.value, x: x + width - pad, y: top, align: text.AlignEnd}, ink)
	}
}

// drawGrid draws faint lines across the plot at the values' ticks and
// down it at the times', and the base line stronger.
func (view *View) drawGrid(canvas *ebiten.Image, laid *layout) {
	theme := view.kit.Theme
	width := float32(max(1, math.Round(view.kit.Factor())))
	plot := laid.plot
	across := tint(theme.Dim, theme.Background, 0.18)
	for _, y := range laid.valueTicks {
		vector.FillRect(canvas, float32(plot.left), float32(math.Round(y)), float32(plot.width()), width, across, false)
	}
	down := tint(theme.Dim, theme.Background, 0.1)
	for _, x := range laid.timeTicks {
		vector.FillRect(canvas, float32(math.Round(x)), float32(plot.top), width, float32(plot.height()), down, false)
	}
	vector.FillRect(canvas, float32(plot.left), float32(math.Round(plot.bottom)), float32(plot.width()), width, tint(theme.Dim, theme.Background, 0.55), false)
}

// drawLine draws a line, the stretch still counting faint, so the line
// doesn't seem to dive at its end while that stretch fills.
func (view *View) drawLine(canvas *ebiten.Image, placed line) {
	colour := view.seriesColour(placed.series)
	points := placed.points
	solid := points
	if placed.filling && len(points) > 1 {
		solid = points[:len(points)-1]
		view.path.Reset()
		view.path.MoveTo(float32(solid[len(solid)-1].x), float32(solid[len(solid)-1].y))
		view.path.LineTo(float32(points[len(points)-1].x), float32(points[len(points)-1].y))
		view.stroke(canvas, tint(colour, view.kit.Theme.Background, fillingStrength))
	}
	if len(solid) < 2 {
		return
	}
	view.path.Reset()
	view.path.MoveTo(float32(solid[0].x), float32(solid[0].y))
	for _, next := range solid[1:] {
		view.path.LineTo(float32(next.x), float32(next.y))
	}
	view.stroke(canvas, colour)
}

// drawArea fills between an area's top and bottom edges: the stretch
// still counting fainter.
func (view *View) drawArea(canvas *ebiten.Image, placed line) {
	background := view.kit.Theme.Background
	colour := view.seriesColour(placed.series)
	upper, lower := placed.points, placed.lower
	end := len(upper)
	if placed.filling && end > 1 {
		view.fillBetween(canvas, upper[end-2:], lower[end-2:], tint(colour, background, areaStrength*fillingStrength))
		end--
	}
	view.fillBetween(canvas, upper[:end], lower[:end], tint(colour, background, areaStrength))
}

// fillBetween fills from a top edge to a bottom edge under it.
func (view *View) fillBetween(canvas *ebiten.Image, upper []point, lower []point, colour color.Color) {
	if len(upper) < 2 {
		return
	}
	view.path.Reset()
	view.path.MoveTo(float32(upper[0].x), float32(upper[0].y))
	for _, next := range upper[1:] {
		view.path.LineTo(float32(next.x), float32(next.y))
	}
	for index := len(lower) - 1; index >= 0; index-- {
		view.path.LineTo(float32(lower[index].x), float32(lower[index].y))
	}
	view.path.Close()
	view.fill(canvas, colour)
}

// drawMessage says something in the middle of an area, as "No events
// yet".
func (view *View) drawMessage(canvas *ebiten.Image, area stdimage.Rectangle, message string) {
	middle := float64(area.Min.X+area.Max.X) / 2
	top := float64(area.Min.Y+area.Max.Y)/2 - view.lineHeight()/2
	view.drawText(canvas, label{text: message, x: middle, y: top, align: text.AlignCenter}, view.kit.Theme.Dim)
}

// roundedBox adds a box with rounded corners to a path.
func roundedBox(path *vector.Path, area box, radius float64) {
	radius = min(radius, area.width()/2, area.height()/2)
	left, top, right, bottom, round := float32(area.left), float32(area.top), float32(area.right), float32(area.bottom), float32(radius)
	path.MoveTo(left+round, top)
	path.LineTo(right-round, top)
	path.ArcTo(right, top, right, top+round, round)
	path.LineTo(right, bottom-round)
	path.ArcTo(right, bottom, right-round, bottom, round)
	path.LineTo(left+round, bottom)
	path.ArcTo(left, bottom, left, bottom-round, round)
	path.LineTo(left, top+round)
	path.ArcTo(left, top, left+round, top, round)
	path.Close()
}

func (view *View) fill(canvas *ebiten.Image, colour color.Color) {
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(colour)
	vector.FillPath(canvas, &view.path, nil, options)
}

func (view *View) stroke(canvas *ebiten.Image, colour color.Color) {
	view.strokeWidth(canvas, colour, lineWidth*view.kit.Factor())
}

func (view *View) strokeWidth(canvas *ebiten.Image, colour color.Color, width float64) {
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
	options := &view.drawing
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(placed.x), math.Round(placed.y+(view.lineHeight()-textHeight)/2))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	options.PrimaryAlign = placed.align
	text.Draw(canvas, placed.text, *view.face, options)
}

// tint is colour laid amount (0 to 1) of the way over background.
func tint(colour color.Color, background color.Color, amount float64) color.Color {
	top := color.NRGBAModel.Convert(colour).(color.NRGBA)
	top.A = uint8(math.Round(float64(top.A) * amount))
	return look.Over(top, background)
}
