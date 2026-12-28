package chart

import (
	"fmt"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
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
	dotSpacing    = 14
	scatterRadius = 4
)

// Render is part of ebitenui's widget interface: the chart in the theme's
// colours, and the tooltip over what the mouse is on.
func (view *View) Render(screen *ebiten.Image) {
	view.widget.Render(screen)
	rect := view.widget.Rect
	if rect.Empty() {
		return
	}
	if view.tableShown {
		grid := view.Table()
		grid.SetLocation(rect)
		grid.Render(screen)
		return
	}
	theme := view.kit.Theme
	canvas := screen.SubImage(rect).(*ebiten.Image)
	// The canvas is new each frame and nothing uses it after, so what is
	// filled on it last must be made to land.
	defer widgets.Settle(canvas)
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
	if laid.kind.Slices() {
		view.drawSlices(canvas, laid.grownTo(view.growth()), palette)
		view.drawTooltip(canvas, laid, palette)
		return
	}
	view.drawGrid(canvas, laid)
	view.drawHoverBand(canvas, laid)
	marks := laid.grownTo(view.growth())
	view.drawBars(canvas, marks, palette)
	view.drawBoxes(canvas, marks, palette)
	if laid.kind == Area {
		view.drawAreas(canvas, marks, palette)
	}
	view.drawLines(canvas, marks, palette)
	for _, placed := range laid.valueLabels {
		view.drawText(canvas, placed, theme.Dim)
	}
	for _, placed := range laid.categoryLabels {
		view.drawText(canvas, placed, theme.Dim)
	}
	for _, placed := range laid.barNames {
		view.drawUpward(canvas, placed, theme.Dim)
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
		colour := view.seriesColour(entry.series, palette)
		radius := 2 * view.kit.Factor()
		view.path.Reset()
		name := theme.Text
		if view.lineOverBars(entry.series) {
			// A line's swatch is a stroke with its dot, as it is drawn.
			swatch := entry.swatch
			middle := float32((swatch.top + swatch.bottom) / 2)
			view.path.MoveTo(float32(swatch.left), middle)
			view.path.LineTo(float32(swatch.right), middle)
			view.stroke(canvas, colour, lineWidth*view.kit.Factor())
			if !view.hidden[entry.series] {
				vector.FillCircle(canvas, float32((swatch.left+swatch.right)/2), middle, float32(dotRadius*view.kit.Factor()), colour, true)
			} else {
				name = theme.Dim
			}
			if entry.series == view.legendHovered {
				name = theme.Strong
			}
			view.drawText(canvas, label{text: entry.name, x: entry.nameX, y: entry.nameTop}, name)
			continue
		}
		roundedBox(&view.path, entry.swatch, [4]float64{radius, radius, radius, radius})
		if view.hidden[entry.series] {
			view.stroke(canvas, colour, max(1, view.kit.Factor()))
			name = theme.Dim
		} else {
			view.fill(canvas, colour)
		}
		if entry.series == view.legendHovered {
			name = theme.Strong
		}
		view.drawText(canvas, label{text: entry.name, x: entry.nameX, y: entry.nameTop}, name)
	}
}

// lineOverBars says a series is drawn as a line over a bars chart's bars.
func (view *View) lineOverBars(series int) bool {
	kind := view.chart.Kind
	return (kind == Bars || kind == StackedBars) && series < len(view.chart.Series) && view.chart.Series[series].Line
}

// drawGrid draws faint lines across the plot at the value ticks, and
// zero's line stronger.
func (view *View) drawGrid(canvas *ebiten.Image, laid *layout) {
	theme := view.kit.Theme
	grid := tint(theme.Dim, theme.Background, 0.18)
	width := float32(max(1, math.Round(view.kit.Factor())))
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

// drawHoverBand shades the category under the mouse, or for lines and
// areas draws a line down through it. A scatter plot's point needs
// neither.
func (view *View) drawHoverBand(canvas *ebiten.Image, laid *layout) {
	index := view.hovered.index
	if index < 0 || laid.kind == Scatter {
		return
	}
	theme := view.kit.Theme
	plot := laid.plot
	if laid.kind == Lines || laid.kind == Area {
		x := laid.crossAt(view.data, view.hovered)
		width := float32(max(1, math.Round(view.kit.Factor())))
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
	colour := view.seriesColour(series, palette)
	if view.hovered.series >= 0 && view.hovered.series != series {
		return tint(colour, view.kit.Theme.Background, 0.45)
	}
	return colour
}

func (view *View) drawBars(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	corner := cornerSize * view.kit.Factor()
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

// pointHover says whether the mouse finds single points rather than
// places: on numbers, and on a scatter plot.
func (result *layout) pointHover() bool { return result.x != nil || result.kind == Scatter }

func (view *View) drawLines(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	scale := view.kit.Factor()
	theme := view.kit.Theme
	for _, run := range laid.lines {
		colour := view.markColour(run[0].series, palette)
		if laid.kind == Scatter {
			view.drawPoints(canvas, laid, run, colour)
			continue
		}
		view.path.Reset()
		linePath(&view.path, run, view.chart.Smooth)
		if len(run) > 1 {
			view.stroke(canvas, colour, lineWidth*scale)
		}
		sparse := len(run) == 1 || (run[len(run)-1].x-run[0].x)/float64(len(run)-1) >= dotSpacing*scale
		if laid.along {
			sparse = len(run) == 1 || math.Abs(run[len(run)-1].y-run[0].y)/float64(len(run)-1) >= dotSpacing*scale
		}
		for _, point := range run {
			hovered := point.index == view.hovered.index && (!laid.pointHover() || point.series == view.hovered.series)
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

// linePath adds a line through a run's points to a path, each segment
// a sub-path of its own, their round caps joining them. As one sub-path,
// a long line that wiggles leaves holes: ebiten fills a stroke's outline
// as a fan of triangles from its first point, counting them in 4 bits a
// pixel, and past 15 over one pixel the count wraps and the pixel is
// left empty.
func linePath(path *vector.Path, run []linePoint, smooth bool) {
	if len(run) == 1 {
		path.MoveTo(float32(run[0].x), float32(run[0].y))
		return
	}
	var controls [][4]float64
	if smooth {
		controls = smoothControls(run)
	}
	for index, point := range run[1:] {
		from := run[index]
		path.MoveTo(float32(from.x), float32(from.y))
		if smooth {
			control := controls[index]
			path.CubicTo(float32(control[0]), float32(control[1]), float32(control[2]), float32(control[3]), float32(point.x), float32(point.y))
			continue
		}
		path.LineTo(float32(point.x), float32(point.y))
	}
}

// drawPoints draws a scatter plot's points: dots ringed in the
// background, so those that overlap stay apart; the one hovered larger.
func (view *View) drawPoints(canvas *ebiten.Image, laid *layout, run []linePoint, colour color.Color) {
	scale := view.kit.Factor()
	background := view.kit.Theme.Background
	for _, point := range run {
		radius := float64(scatterRadius)
		if point.index == view.hovered.index && point.series == view.hovered.series {
			radius = hoverRadius + 1
		}
		vector.FillCircle(canvas, float32(point.x), float32(point.y), float32((radius+1.5)*scale), background, true)
		vector.FillCircle(canvas, float32(point.x), float32(point.y), float32(radius*scale), colour, true)
	}
}

// drawAreas fills under each line, its colour fading towards zero, so
// the shape reads at a glance and lines over one another still show. The
// lines are drawn over the fills.
func (view *View) drawAreas(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	reach := max(math.Abs(laid.plot.top-laid.base), math.Abs(laid.plot.bottom-laid.base), 1)
	for _, run := range laid.lines {
		colour := color.NRGBAModel.Convert(view.seriesColour(run[0].series, palette)).(color.NRGBA)
		strength := areaStrength
		if view.hovered.series >= 0 && view.hovered.series != run[0].series {
			strength *= 0.4
		}
		view.vertices, view.indices = areaTriangles(view.vertices[:0], view.indices[:0], curve(run, view.chart.Smooth), laid.base, reach, colour, strength)
		canvas.DrawTriangles(view.vertices, view.indices, view.white(), &ebiten.DrawTrianglesOptions{AntiAlias: true})
	}
}

// areaStrength is how opaque an area is where it is furthest from zero.
const areaStrength = 0.4

// curve is a line's run as points close enough together to fill under:
// its points, or with smooth lines, steps along each curve between them.
func curve(run []linePoint, smooth bool) [][2]float64 {
	points := make([][2]float64, 0, len(run))
	points = append(points, [2]float64{run[0].x, run[0].y})
	if !smooth {
		for _, point := range run[1:] {
			points = append(points, [2]float64{point.x, point.y})
		}
		return points
	}
	const steps = 12
	for index, control := range smoothControls(run) {
		from, to := run[index], run[index+1]
		for step := 1; step <= steps; step++ {
			at := float64(step) / steps
			rest := 1 - at
			points = append(points, [2]float64{
				rest*rest*rest*from.x + 3*rest*rest*at*control[0] + 3*rest*at*at*control[2] + at*at*at*to.x,
				rest*rest*rest*from.y + 3*rest*rest*at*control[1] + 3*rest*at*at*control[3] + at*at*at*to.y,
			})
		}
	}
	return points
}

// areaTriangles are the triangles under a curve down to base: a strip a
// step, cut where the curve crosses base so no strip twists. Each corner
// is the colour at a strength by how far it is from base, so the fill
// fades towards it.
func areaTriangles(vertices []ebiten.Vertex, indices []uint16, points [][2]float64, base float64, reach float64, colour color.NRGBA, strength float64) ([]ebiten.Vertex, []uint16) {
	corner := func(x float64, y float64) ebiten.Vertex {
		alpha := float32(strength * math.Abs(y-base) / reach)
		return ebiten.Vertex{
			DstX: float32(x), DstY: float32(y), SrcX: 0, SrcY: 0,
			ColorR: float32(colour.R) / 255, ColorG: float32(colour.G) / 255, ColorB: float32(colour.B) / 255, ColorA: alpha,
		}
	}
	triangle := func(corners ...ebiten.Vertex) {
		first := uint16(len(vertices))
		vertices = append(vertices, corners...)
		indices = append(indices, first, first+1, first+2)
	}
	for index := 1; index < len(points) && len(vertices) < 65530; index++ {
		from, to := points[index-1], points[index]
		above, below := from[1]-base, to[1]-base
		if above*below < 0 {
			cross := from[0] + (to[0]-from[0])*above/(above-below)
			triangle(corner(from[0], from[1]), corner(cross, base), corner(from[0], base))
			triangle(corner(cross, base), corner(to[0], to[1]), corner(to[0], base))
			continue
		}
		triangle(corner(from[0], from[1]), corner(to[0], to[1]), corner(to[0], base))
		triangle(corner(from[0], from[1]), corner(to[0], base), corner(from[0], base))
	}
	return vertices, indices
}

// drawBoxes draws box plots: the middle half as a box in the series'
// colour, lightened, edged in it; the median across it, strong;
// whiskers out to the furthest values within reach, with caps; and the
// values past them as dots ringed in the background.
func (view *View) drawBoxes(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	scale := view.kit.Factor()
	background := view.kit.Theme.Background
	thin := float32(max(1, 1.5*scale))
	for _, mark := range laid.boxes {
		colour := view.markColour(mark.series, palette)
		middle := mark.across.Middle()
		capHalf := mark.across.Width / 4
		line := func(fromAlong float64, fromAcross float64, toAlong float64, toAcross float64, width float32) {
			if laid.along {
				vector.StrokeLine(canvas, float32(fromAlong), float32(fromAcross), float32(toAlong), float32(toAcross), width, colour, true)
				return
			}
			vector.StrokeLine(canvas, float32(fromAcross), float32(fromAlong), float32(toAcross), float32(toAlong), width, colour, true)
		}
		// Whiskers, from the box out, and their caps.
		line(mark.low, middle, mark.q1, middle, thin)
		line(mark.q3, middle, mark.high, middle, thin)
		line(mark.low, middle-capHalf, mark.low, middle+capHalf, thin)
		line(mark.high, middle-capHalf, mark.high, middle+capHalf, thin)

		area := mark.area(laid.along)
		radius := min(3*scale, area.width()/2, area.height()/2)
		corners := [4]float64{radius, radius, radius, radius}
		view.path.Reset()
		roundedBox(&view.path, area, corners)
		view.fill(canvas, tint(colour, background, 0.4))
		view.stroke(canvas, colour, float64(thin))
		line(mark.median, mark.across.Start, mark.median, mark.across.Start+mark.across.Width, float32(2.5*scale))

		for _, outlier := range mark.outliers {
			x, y := middle, outlier
			if laid.along {
				x, y = outlier, middle
			}
			vector.FillCircle(canvas, float32(x), float32(y), float32((dotRadius+1.5)*scale), background, true)
			vector.FillCircle(canvas, float32(x), float32(y), float32(dotRadius*scale), colour, true)
		}
	}
}

// boxTooltip says a box's numbers: of the box hovered, or with none, each
// series' median at the place.
func (view *View) boxTooltip(palette []color.Color) (string, []tooltipRow) {
	hovered := view.hovered
	title := view.data.categories[hovered.index]
	if hovered.series >= 0 {
		summary := view.data.cells[hovered.series][hovered.index].summary
		series := view.chart.Series[hovered.series]
		if summary == nil {
			return title, nil
		}
		rows := []tooltipRow{
			{colour: view.seriesColour(hovered.series, palette), name: series.Name, value: fmt.Sprintf("%d values", summary.Count), strong: true},
			{name: "Median", value: view.format(summary.Median), strong: true},
			{name: "Middle half", value: view.format(summary.Q1) + " – " + view.format(summary.Q3)},
			{name: "Whiskers", value: view.format(summary.Low) + " – " + view.format(summary.High)},
			{name: "Mean", value: view.format(summary.Mean)},
		}
		if count := len(summary.Outliers); count > 0 {
			rows = append(rows, tooltipRow{name: "Outliers", value: fmt.Sprint(count)})
		}
		return title, rows
	}
	var rows []tooltipRow
	for index, series := range view.chart.Series {
		summary := view.data.cells[index][hovered.index].summary
		if view.hidden[index] || summary == nil {
			continue
		}
		rows = append(rows, tooltipRow{
			colour: view.seriesColour(index, palette), name: series.Name, value: "median " + view.format(summary.Median),
		})
	}
	return title, rows
}

// sliceLift is how far the slice under the mouse slides out.
const sliceLift = 6

// drawSlices draws a donut's or pie's slices, a gap of the background
// between them, the one under the mouse slid out; and in a donut's hole,
// the total, or the slice under the mouse.
func (view *View) drawSlices(canvas *ebiten.Image, laid *layout, palette []color.Color) {
	scale := view.kit.Factor()
	theme := view.kit.Theme
	gap := float32(barGap * scale)
	hovered := -1
	for index, mark := range laid.slices {
		if mark.series == view.hovered.series {
			hovered = index
			continue
		}
		view.drawSlice(canvas, laid, mark, 0, view.markColour(mark.series, palette))
	}
	if len(laid.slices) > 1 {
		for _, mark := range laid.slices {
			fromX, fromY := laid.pointAt(mark.start, laid.hole-1)
			toX, toY := laid.pointAt(mark.start, laid.radius+1)
			vector.StrokeLine(canvas, float32(fromX), float32(fromY), float32(toX), float32(toY), gap, theme.Background, true)
		}
	}
	if hovered >= 0 {
		mark := laid.slices[hovered]
		view.drawSlice(canvas, laid, mark, sliceLift*scale, view.markColour(mark.series, palette))
	}
	if laid.hole <= 0 {
		return
	}
	top := laid.centreY - view.lineHeight()
	value, name := view.format(laid.total), "Total"
	if hovered >= 0 {
		mark := laid.slices[hovered]
		value, name = view.format(mark.value), view.chart.Series[mark.series].Name+" · "+formatShare(mark.share)
	}
	room := laid.hole * 1.7
	measure := func(value string) float64 { return text.Advance(value, *view.face) }
	view.drawText(canvas, label{text: shorten(value, room, measure), x: laid.centreX, y: top, align: alignCentre}, theme.Strong)
	view.drawText(canvas, label{text: shorten(name, room, measure), x: laid.centreX, y: top + view.lineHeight(), align: alignCentre}, theme.Dim)
}

// drawSlice draws a slice, moved out along its middle by lift.
func (view *View) drawSlice(canvas *ebiten.Image, laid *layout, mark sliceMark, lift float64, colour color.Color) {
	if mark.end-mark.start <= 0 {
		return
	}
	shiftX, shiftY := laid.pointAt(mark.middle(), lift)
	shiftX, shiftY = shiftX-laid.centreX, shiftY-laid.centreY
	centreX, centreY := float32(laid.centreX+shiftX), float32(laid.centreY+shiftY)
	if mark.end-mark.start >= 2*math.Pi-1e-9 {
		// The whole: a ring or a disc.
		vector.FillCircle(canvas, centreX, centreY, float32(laid.radius), colour, true)
		if laid.hole > 0 {
			vector.FillCircle(canvas, centreX, centreY, float32(laid.hole), view.kit.Theme.Background, true)
		}
		return
	}
	// Screen angles run clockwise from three o'clock; slices from twelve.
	start, end := float32(mark.start-math.Pi/2), float32(mark.end-math.Pi/2)
	view.path.Reset()
	outerX, outerY := laid.pointAt(mark.start, laid.radius)
	view.path.MoveTo(float32(outerX+shiftX), float32(outerY+shiftY))
	view.path.Arc(centreX, centreY, float32(laid.radius), start, end, vector.Clockwise)
	if laid.hole > 0 {
		innerX, innerY := laid.pointAt(mark.end, laid.hole)
		view.path.LineTo(float32(innerX+shiftX), float32(innerY+shiftY))
		view.path.Arc(centreX, centreY, float32(laid.hole), end, start, vector.CounterClockwise)
	} else {
		view.path.LineTo(centreX, centreY)
	}
	view.path.Close()
	view.fill(canvas, colour)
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
	if laid.pointHover() {
		series := view.chart.Series[hovered.series]
		current := view.data.cells[hovered.series][hovered.index]
		place := FormatValue(current.x)
		if laid.x == nil {
			place = view.data.categories[hovered.index]
		}
		return place, []tooltipRow{{
			colour: view.seriesColour(hovered.series, palette), name: series.Name, value: view.format(current.y), strong: true,
		}}
	}
	if laid.kind == Box {
		return view.boxTooltip(palette)
	}
	if laid.kind.Slices() {
		for _, mark := range laid.slices {
			if mark.series == hovered.series {
				return view.chart.Series[mark.series].Name, []tooltipRow{{
					colour: view.seriesColour(mark.series, palette), name: formatShare(mark.share), value: view.format(mark.value), strong: true,
				}}
			}
		}
		return "", nil
	}
	var rows []tooltipRow
	total, shown := 0.0, 0
	for index, series := range view.chart.Series {
		current := view.data.cells[index][hovered.index]
		if view.hidden[index] || !current.present {
			continue
		}
		if !series.Line {
			total += current.y
			shown++
		}
		rows = append(rows, tooltipRow{
			colour: view.seriesColour(index, palette), name: series.Name, value: view.format(current.y), strong: index == hovered.series,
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
	fromX, fromY := float64(view.mouse.X), float64(view.mouse.Y)
	if view.keyed {
		fromX, fromY = laid.anchor(view.data, view.hovered)
	}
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

// drawUpward draws a text reading upward, ending at the label's y and
// centred on its x: a bar's name under it.
func (view *View) drawUpward(canvas *ebiten.Image, placed label, colour color.Color) {
	metrics := (*view.face).Metrics()
	textHeight := math.Ceil(metrics.HAscent + metrics.HDescent)
	options := &view.options
	options.GeoM.Reset()
	options.GeoM.Rotate(-math.Pi / 2)
	options.GeoM.Translate(math.Round(placed.x-textHeight/2), math.Round(placed.y))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	options.PrimaryAlign = text.AlignEnd
	text.Draw(canvas, placed.text, *view.face, options)
}

// tint is colour laid amount (0 to 1) of the way over background.
func tint(colour color.Color, background color.Color, amount float64) color.Color {
	top := color.NRGBAModel.Convert(colour).(color.NRGBA)
	top.A = uint8(math.Round(float64(top.A) * amount))
	return look.Over(top, background)
}
