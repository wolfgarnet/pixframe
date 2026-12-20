package chart

import (
	stdimage "image"
	"strconv"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/look"
)

// along is a line along 0 to 100, a point at each whole number, y = x.
func along() Chart {
	series := Series{Name: "Line"}
	for x := 0; x <= 100; x++ {
		series.Points = append(series.Points, Point{X: float64(x), Y: float64(x)})
	}
	return Chart{Kind: Lines, X: Numbers, Title: "Along", Series: []Series{series}}
}

// plotPoint is the point a share of the way along the plot, at its middle.
func plotPoint(view *View, share float64) stdimage.Point {
	plot := view.layout().plot
	return stdimage.Pt(int(plot.left+share*plot.width()), int((plot.top+plot.bottom)/2))
}

func TestZoomNumbers(t *testing.T) {
	theme := look.Dark
	view := newView(t, &theme)
	view.SetLocation(stdimage.Rect(0, 0, 600, 400))
	view.SetChart(along())
	require.False(t, view.Zoomed())

	// In about the middle: the middle stays put, the axis is the stretch.
	view.ZoomAt(plotPoint(view, 0.5), 0.5)
	require.True(t, view.Zoomed())
	assert.InDelta(t, 25, view.from, 1)
	assert.InDelta(t, 75, view.to, 1)
	laid := view.layout()
	assert.Equal(t, view.from, laid.x.Low, "the axis ends where zoomed, not at round numbers")
	assert.Equal(t, view.to, laid.x.High)
	for _, tick := range laid.x.Ticks() {
		assert.GreaterOrEqual(t, tick, laid.x.Low)
		assert.LessOrEqual(t, tick, laid.x.High)
	}
	assert.Less(t, len(view.data.cells[0]), 60, "only what is shown")
	assert.InDelta(t, 25, laid.value.Low, 10, "the values fit what is shown")
	assert.Contains(t, laid.title.text, "zoomed")

	// Panned right by the plot's width: what is right of it, kept within
	// the whole.
	view.Pan(-view.layout().plot.width())
	assert.InDelta(t, 50, view.to-view.from, 1)
	assert.InDelta(t, 100, view.to, 0.01, "no further than the end")

	// Out past the whole: all of it again.
	view.ZoomAt(plotPoint(view, 0.5), 3)
	assert.False(t, view.Zoomed())
	assert.Len(t, view.data.cells[0], 101)

	// Esc shows all.
	view.ZoomAt(plotPoint(view, 0.2), 0.5)
	require.True(t, view.Zoomed())
	assert.True(t, view.Escape())
	assert.False(t, view.Zoomed())
	assert.False(t, view.Escape(), "nothing left to clear")

	// A new chart shows whole.
	view.ZoomAt(plotPoint(view, 0.5), 0.5)
	view.SetChart(along())
	assert.False(t, view.Zoomed())

	// Off the plot: nothing.
	view.ZoomAt(stdimage.Pt(1, 1), 0.5)
	assert.False(t, view.Zoomed())
}

func TestZoomCategories(t *testing.T) {
	theme := look.Dark
	view := newView(t, &theme)
	view.SetLocation(stdimage.Rect(0, 0, 600, 400))
	boxes := Chart{Kind: Box, X: Categories, Title: "Boxes"}
	for _, name := range []string{"one", "two"} {
		series := Series{Name: name}
		for category := range 10 {
			for value := range 5 {
				series.Points = append(series.Points, Point{Label: strconv.Itoa(category), Y: float64(category + value)})
			}
		}
		boxes.Series = append(boxes.Series, series)
	}
	view.SetChart(boxes)
	view.ZoomAt(plotPoint(view, 0.75), 0.5)
	require.True(t, view.Zoomed())
	// The mouse on category 7, three quarters along: five, 7 still about
	// three quarters along them.
	assert.Equal(t, []string{"4", "5", "6", "7", "8"}, view.data.categories)
	assert.Len(t, view.layout().bands, 5)
	require.NotNil(t, view.data.cells[1][0].summary, "every series' boxes")

	// A drag of a category's width to the right shows the one before.
	view.Pan(view.layout().plot.width() / 5)
	assert.Equal(t, []string{"3", "4", "5", "6", "7"}, view.data.categories)
	// Half a category's drag moves nothing yet; the other half does.
	view.Pan(view.layout().plot.width() / 10)
	assert.Equal(t, "3", view.data.categories[0])
	view.Pan(view.layout().plot.width() / 10)
	assert.Equal(t, "2", view.data.categories[0])

	// Not past the first.
	view.Pan(view.layout().plot.width())
	assert.Equal(t, "0", view.data.categories[0])

	// In as far as two; then out, a category at least each notch.
	for range 10 {
		view.ZoomAt(plotPoint(view, 0.5), zoomStep)
	}
	assert.Len(t, view.data.categories, 2)
	view.ZoomAt(plotPoint(view, 0.5), 1/zoomStep)
	assert.Len(t, view.data.categories, 3)

	// Drawn zoomed, without a fuss.
	view.Render(ebiten.NewImage(600, 400))
}

// A drag pans a zoomed chart, and its release is no click; a plain
// click still is one.
func TestDragPans(t *testing.T) {
	theme := look.Dark
	view := newView(t, &theme)
	view.SetLocation(stdimage.Rect(0, 0, 600, 400))
	view.SetChart(along())
	clicks := 0
	view.OnDoubleClick = func() { clicks++ }

	start := plotPoint(view, 0.5)
	assert.False(t, view.watchZoom(start, true, true, 0))
	assert.False(t, view.watchZoom(start.Add(stdimage.Pt(50, 0)), false, true, 0), "not zoomed: no drag")
	view.watchZoom(start, false, false, 0)

	view.watchZoom(start, false, false, 1) // a notch of the wheel: in
	require.True(t, view.Zoomed())
	from := view.from
	view.watchZoom(start, true, true, 0)
	assert.True(t, view.watchZoom(start.Add(stdimage.Pt(-60, 0)), false, true, 0), "dragging")
	assert.Greater(t, view.from, from, "dragged left: what is to the right")
	assert.True(t, view.watchZoom(start.Add(stdimage.Pt(-60, 0)), false, false, 0), "the release ends a drag")
	assert.False(t, view.watchZoom(start, false, false, 0))
}
