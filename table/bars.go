package table

import (
	stdimage "image"
	"math"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe/widgets"
)

// barSize is a scrollbar's thickness on the screen.
func (table *Table) barSize() int { return max(2, int(math.Round(widgets.BarSize*table.kit.Factor()))) }

// viewWidth is the room the columns have: the table less its gutter and,
// while it shows, the bar at its right.
func (table *Table) viewWidth() float64 {
	width := float64(table.widget.Rect.Dx()) - table.gutter()
	if table.downShown {
		width -= float64(table.barSize())
	}
	return width
}

// fitBars settles which bars show: the one at the right when there are
// more lines than fit, the one under the rows when the columns are wider
// than their room. Each takes room the other may then need.
func (table *Table) fitBars() {
	if table.downBar == nil {
		table.downBar, table.acrossBar = table.kit.Bar(true), table.kit.Bar(false)
	}
	table.downShown, table.acrossShown = false, false
	table.downShown = len(table.lines) > table.pageRows()
	table.acrossShown = !table.wrap && table.contentWidth() > table.viewWidth()
	if table.acrossShown && !table.downShown {
		table.downShown = len(table.lines) > table.pageRows()
	}
	table.keepLeftInRange()
	table.keepTopInRange()
}

// footerTop is where the footer starts.
func (table *Table) footerTop() int {
	return table.widget.Rect.Max.Y - int(table.lineHeight())
}

// downSpan is the bar at the right: the lines, a page of them shown.
func (table *Table) downSpan() widgets.Span {
	if !table.downShown {
		return widgets.Span{}
	}
	rect := table.widget.Rect
	bottom := table.footerTop()
	if table.acrossShown {
		bottom -= table.barSize()
	}
	track := stdimage.Rect(rect.Max.X-table.barSize(), rect.Min.Y+int(table.slotHeight()), rect.Max.X, bottom)
	return widgets.Span{Track: track, Total: float64(len(table.lines)), Shown: float64(table.pageRows()), At: float64(table.top)}
}

// acrossSpan is the bar under the rows: the columns' width, the room
// they have shown.
func (table *Table) acrossSpan() widgets.Span {
	if !table.acrossShown {
		return widgets.Span{}
	}
	rect := table.widget.Rect
	right := rect.Max.X
	if table.downShown {
		right -= table.barSize()
	}
	bottom := table.footerTop()
	track := stdimage.Rect(rect.Min.X+int(table.gutter()), bottom-table.barSize(), right, bottom)
	return widgets.Span{Track: track, Total: table.contentWidth(), Shown: table.viewWidth(), At: table.left}
}

// onBar says whether a point is on either bar.
func (table *Table) onBar(point stdimage.Point) bool {
	down, across := table.downSpan(), table.acrossSpan()
	return down.Needed() && point.In(down.Track) || across.Needed() && point.In(across.Track)
}

// barPress acts on a press on a bar, saying whether it was one's.
func (table *Table) barPress(point stdimage.Point) bool {
	if at, ok := table.downBar.Press(point, table.downSpan()); ok {
		table.top = int(math.Round(at))
		table.keepTopInRange()
		return true
	}
	if at, ok := table.acrossBar.Press(point, table.acrossSpan()); ok {
		table.left = at
		table.keepLeftInRange()
		return true
	}
	return false
}

// barDrag moves the thumb held, and lets it go when released; it says
// whether one was held.
func (table *Table) barDrag(point stdimage.Point, released bool) bool {
	switch {
	case table.downBar.Dragging():
		table.top = int(math.Round(table.downBar.Drag(point, table.downSpan())))
		table.keepTopInRange()
		if released {
			table.downBar.Release()
		}
	case table.acrossBar.Dragging():
		table.left = table.acrossBar.Drag(point, table.acrossSpan())
		table.keepLeftInRange()
		if released {
			table.acrossBar.Release()
		}
	default:
		return false
	}
	return true
}

// drawBars draws the bars that show.
func (table *Table) drawBars(screen *ebiten.Image) {
	table.downBar.Draw(screen, table.downSpan())
	table.acrossBar.Draw(screen, table.acrossSpan())
}
