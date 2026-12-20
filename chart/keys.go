package chart

import (
	stdimage "image"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/table"
)

// watchKeys reads this tick's keys: the arrows move through the chart,
// Enter opens what is picked, t shows the numbers.
func (view *View) watchKeys() {
	for _, character := range ebiten.AppendInputChars(nil) {
		view.Typed(character)
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowLeft, ebiten.KeyArrowRight, ebiten.KeyArrowUp, ebiten.KeyArrowDown} {
		if repeated(key) {
			view.Key(key)
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyEnter, ebiten.KeyNumpadEnter} {
		if inpututil.IsKeyJustPressed(key) {
			view.Key(key)
		}
	}
}

// repeated says whether a key was pressed this tick, or is held long
// enough to repeat.
func repeated(key ebiten.Key) bool {
	duration := inpututil.KeyPressDuration(key)
	if duration == 1 {
		return true
	}
	delay, interval := ebiten.TPS()*2/5, max(1, ebiten.TPS()/25)
	return duration > delay && (duration-delay)%interval == 0
}

// Key acts on a key: ← → move to the place, point or slice before or
// after; ↑ ↓ to the series above or below; Enter opens the picked
// point's link.
func (view *View) Key(key ebiten.Key) {
	laid := view.layout()
	if laid.message != "" {
		return
	}
	switch key {
	case ebiten.KeyArrowLeft:
		view.step(laid, -1)
	case ebiten.KeyArrowRight:
		view.step(laid, 1)
	case ebiten.KeyArrowUp:
		view.changeSeries(laid, -1)
	case ebiten.KeyArrowDown:
		view.changeSeries(laid, 1)
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		view.open(view.hovered)
	}
}

// Typed acts on a character typed: t shows the chart's numbers as a
// table, or the chart again.
func (view *View) Typed(character rune) {
	if character == 't' || character == 'T' {
		view.ShowTable(!view.tableShown)
	}
}

// shownSeries are the series that can be picked, in their order: those
// not hidden, and for a donut or pie, those with a slice.
func (view *View) shownSeries(laid *layout) []int {
	var shown []int
	if laid.kind.Slices() {
		for _, mark := range laid.slices {
			shown = append(shown, mark.series)
		}
		return shown
	}
	for series := range view.chart.Series {
		if !view.hidden[series] {
			shown = append(shown, series)
		}
	}
	return shown
}

// step moves the pick by places: along the categories, along a series'
// points, or round the slices.
func (view *View) step(laid *layout, by int) {
	shown := view.shownSeries(laid)
	if len(shown) == 0 {
		return
	}
	current := view.hovered
	view.keyed = true
	switch {
	case laid.kind.Slices():
		at := slices.Index(shown, current.series)
		next := shown[0]
		if at >= 0 {
			next = shown[(at+by+len(shown))%len(shown)]
		}
		view.hovered = hover{index: 0, series: next}
	case laid.pointHover():
		series := current.series
		if !slices.Contains(shown, series) {
			series, current.index = shown[0], -1
		}
		cells := view.data.cells[series]
		index := current.index
		for {
			if index < 0 && by < 0 {
				index = len(cells)
			}
			index += by
			if index < 0 || index >= len(cells) {
				return
			}
			if cells[index].present {
				break
			}
		}
		view.hovered = hover{index: index, series: series}
	default:
		count := len(view.data.categories)
		if count == 0 {
			return
		}
		index := current.index + by
		if current.index < 0 {
			index = 0
			if by < 0 {
				index = count - 1
			}
		}
		series := current.series
		if series < 0 && len(shown) == 1 {
			series = shown[0]
		}
		view.hovered = hover{index: max(0, min(count-1, index)), series: series}
	}
}

// changeSeries moves the pick to the series above or below, at the same
// place; for points, the nearest place the series has.
func (view *View) changeSeries(laid *layout, by int) {
	if laid.kind.Slices() {
		view.step(laid, by)
		return
	}
	shown := view.shownSeries(laid)
	if len(shown) == 0 {
		return
	}
	at := slices.Index(shown, view.hovered.series)
	next := shown[0]
	if by < 0 {
		next = shown[len(shown)-1]
	}
	if at >= 0 {
		next = shown[(at+by+len(shown))%len(shown)]
	}
	index := max(0, view.hovered.index)
	if laid.pointHover() {
		cells := view.data.cells[next]
		index = min(index, len(cells)-1)
		for index > 0 && !cells[index].present {
			index--
		}
	}
	view.keyed = true
	view.hovered = hover{index: index, series: next}
}

// linkOf is the link of the point picked, if it has one.
func (view *View) linkOf(picked hover) *detail.Link {
	if picked.series < 0 || picked.series >= len(view.data.cells) {
		return nil
	}
	cells := view.data.cells[picked.series]
	if view.chart.Kind.Slices() {
		for _, current := range cells {
			if current.link != nil {
				return current.link
			}
		}
		return nil
	}
	if picked.index < 0 || picked.index >= len(cells) {
		return nil
	}
	return cells[picked.index].link
}

// open opens the picked point's link.
func (view *View) open(picked hover) {
	if link := view.linkOf(picked); link != nil && view.OnLink != nil {
		view.OnLink(*link)
	}
}

// ShowTable shows the chart's numbers as a table in its place, or the
// chart again. The table sorts, filters, marks and copies as any does;
// Table gives it, to export.
func (view *View) ShowTable(shown bool) {
	view.tableShown = shown
	if shown {
		view.Table()
		return
	}
	if view.grid != nil {
		// Out of the layout, it takes no Escape and no mouse.
		view.grid.SetLocation(stdimage.Rectangle{})
	}
}

// TableShown says whether the numbers show in the chart's place.
func (view *View) TableShown() bool { return view.tableShown }

// Table is the chart's numbers as a table, made again when the chart
// changes.
func (view *View) Table() *table.Table {
	if view.grid == nil || view.gridVersion != view.version {
		columns, rows := gridOf(view.chart, view.data, view.format)
		view.grid = table.New(view.kit, columns)
		view.grid.SetRows(rows)
		view.grid.Covered = view.window.Covered
		view.grid.OnLink = func(link detail.Link) {
			if view.OnLink != nil {
				view.OnLink(link)
			}
		}
		view.gridVersion = view.version
	}
	return view.grid
}

// Escape goes back a step: from the table to the chart, its filter and
// marks first; from a pick made by keys to none. It says whether it did.
func (view *View) Escape() bool {
	if view.widget.Rect.Empty() {
		return false
	}
	if view.tableShown {
		if view.grid != nil && view.grid.Escape() {
			return true
		}
		view.ShowTable(false)
		return true
	}
	if view.keyed && view.hovered.index >= 0 {
		view.hovered, view.keyed = noHover, false
		return true
	}
	if view.zoomed {
		view.ResetZoom()
		return true
	}
	return false
}

// anchor is where the tooltip of a pick made by keys goes: by its mark.
func (result *layout) anchor(data frame, picked hover) (float64, float64) {
	switch {
	case result.kind.Slices():
		for _, mark := range result.slices {
			if mark.series == picked.series {
				return result.pointAt(mark.middle(), result.radius*0.75)
			}
		}
	case picked.series >= 0:
		for _, placed := range result.bars {
			if placed.series == picked.series && placed.index == picked.index {
				return (placed.area.left + placed.area.right) / 2, (placed.area.top + placed.area.bottom) / 2
			}
		}
		for _, mark := range result.boxes {
			if mark.series == picked.series && mark.index == picked.index {
				if result.along {
					return mark.median, mark.across.Middle()
				}
				return mark.across.Middle(), mark.median
			}
		}
		for _, run := range result.lines {
			for _, point := range run {
				if point.series == picked.series && point.index == picked.index {
					return point.x, point.y
				}
			}
		}
	}
	if picked.index >= 0 && picked.index < len(result.bands) {
		band := result.bands[picked.index]
		if result.along {
			return (result.plot.left + result.plot.right) / 2, band.Middle()
		}
		return band.Middle(), (result.plot.top + result.plot.bottom) / 2
	}
	return result.plot.left, result.plot.top
}
