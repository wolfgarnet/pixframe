package live

import (
	stdimage "image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Sizes before scaling, and strengths, as chart's.
const (
	lineWidth = 2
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
	for _, entry := range laid.legend {
		radius := 2 * view.kit.Scale
		view.path.Reset()
		roundedBox(&view.path, entry.swatch, radius)
		view.fill(canvas, view.seriesColour(entry.series))
		view.drawText(canvas, entry.name, theme.Text)
	}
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
	// Marks are kept to the plot, as the oldest stretch slides out past
	// its left edge; a line's width above it, so a line at the top shows
	// whole.
	room := lineWidth * view.kit.Scale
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
}

// drawGrid draws faint lines across the plot at the values' ticks and
// down it at the times', and the base line stronger.
func (view *View) drawGrid(canvas *ebiten.Image, laid *layout) {
	theme := view.kit.Theme
	width := float32(max(1, math.Round(view.kit.Scale)))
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
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(colour)
	vector.StrokePath(canvas, &view.path, &vector.StrokeOptions{
		Width: float32(lineWidth * view.kit.Scale), LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound,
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
