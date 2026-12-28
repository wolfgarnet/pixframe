package chart

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/look"
)

// sales are two years' sales by quarter, as bars, and the target as a
// line over them.
func sales(kind Kind) Chart {
	quarter := func(values ...float64) []Point {
		var points []Point
		for index, value := range values {
			points = append(points, Point{Label: []string{"Q1", "Q2", "Q3"}[index], Y: value})
		}
		return points
	}
	return Chart{Kind: kind, Series: []Series{
		{Name: "2025", Points: quarter(10, 20, 30)},
		{Name: "2026", Points: quarter(15, 25, 35)},
		{Name: "Target", Points: quarter(40, 45, 50), Line: true},
	}}
}

func TestLinesOverBars(t *testing.T) {
	chart := sales(Bars)
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	require.Empty(t, laid.message)
	require.Len(t, laid.bars, 6, "the bars of the two years only")
	for _, placed := range laid.bars {
		assert.NotEqual(t, 2, placed.series)
	}
	require.Len(t, laid.lines, 1)
	line := laid.lines[0]
	require.Len(t, line, 3)
	for index, point := range line {
		assert.Equal(t, 2, point.series)
		assert.InDelta(t, laid.bands[index].Middle(), point.x, 1e-9, "through the category's middle")
		assert.InDelta(t, laid.valueAt(frameOf(chart).cells[2][index].y), point.y, 1e-9)
	}
	assert.GreaterOrEqual(t, laid.value.High, 50.0, "the scale takes the line in")
	assert.Len(t, laid.legend, 3)

	hovered := laid.hoverAt(frameOf(chart), line[1].x, line[1].y, 6)
	assert.Equal(t, hover{index: 1, series: 2}, hovered, "the line's point under the mouse")

	chart.Horizontal = true
	along := lay(chart, frameOf(chart), nil, area, fixed)
	require.True(t, along.along)
	require.Len(t, along.lines, 1)
	for index, point := range along.lines[0] {
		assert.InDelta(t, along.bands[index].Middle(), point.y, 1e-9, "down the categories")
		assert.InDelta(t, along.valueAt(frameOf(chart).cells[2][index].y), point.x, 1e-9)
	}
	point := along.lines[0][0]
	assert.Equal(t, hover{index: 0, series: 2}, along.hoverAt(frameOf(chart), point.x, point.y, 6))
	grown := along.grownTo(0)
	assert.InDelta(t, along.base, grown.lines[0][0].x, 1e-9, "growing in from zero, across")
}

func TestLineOverStacks(t *testing.T) {
	chart := sales(StackedBars)
	chart.Series[2].Points[0].Y = 100 // above every stack
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	require.Len(t, laid.bars, 6, "the two years stacked; the target not in the stacks")
	assert.GreaterOrEqual(t, laid.value.High, 100.0, "the line's value in the scale")
	assert.Less(t, laid.value.High, 150.0, "not added to the stacks")

	view := newView(t, &look.Dark)
	view.Still = true
	view.SetChart(chart)
	view.hovered = hover{index: 0, series: 0}
	title, rows := view.tooltip(view.layout(), view.palette())
	assert.Equal(t, "Q1", title)
	require.Len(t, rows, 4, "each series, and the total")
	assert.Equal(t, "Total", rows[3].name)
	assert.Equal(t, view.format(25), rows[3].value, "the stacks' total, without the line")

	columns, _ := gridOf(chart, frameOf(chart), FormatValue)
	assert.Len(t, columns, 4, "the line in the table too")
}

func TestFixedRange(t *testing.T) {
	chart := sales(Bars)
	chart.YRange = &Range{Least: 5, Most: 42}
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	assert.Equal(t, 5.0, laid.value.Low, "the range's own ends, not round")
	assert.Equal(t, 42.0, laid.value.High)
	for _, tick := range laid.value.Ticks() {
		assert.True(t, tick >= 5 && tick <= 42, "ticks within it: %v", tick)
	}
	assert.False(t, laid.hasZero, "zero is out of it")
	top := laid.valueAt(42)
	target := laid.lines[0]
	assert.Greater(t, target[0].y, top, "40 within the range")
	for _, point := range target[1:] {
		assert.InDelta(t, top, point.y, 1e-9, "45 and 50 past the range, at its edge")
	}
	for _, placed := range laid.bars {
		assert.GreaterOrEqual(t, placed.area.top, top-1e-9, "bars within the plot")
		assert.LessOrEqual(t, placed.area.bottom, laid.plot.bottom+1e-9)
	}

	chart.YRange = &Range{Least: 3, Most: 3}
	laid = lay(chart, frameOf(chart), nil, area, fixed)
	assert.False(t, laid.fixed, "an empty range: worked out from the values")
}

func TestDrawsLinesOverBars(t *testing.T) {
	screen := ebiten.NewImage(640, 400)
	for _, kind := range []Kind{Bars, StackedBars} {
		for _, horizontal := range []bool{false, true} {
			chart := sales(kind)
			chart.Horizontal = horizontal
			chart.YRange = &Range{Least: 0, Most: 45}
			view := newView(t, &look.Dark)
			view.SetChart(chart)
			view.Render(screen)
			view.hovered = hover{index: 1, series: 2}
			view.legendHovered = 2
			view.Render(screen)
			view.SetHidden(2, true)
			view.Render(screen)
		}
	}
	view := newView(t, &look.Dark)
	view.SetChart(sales(Lines))
	assert.False(t, view.lineOverBars(2), "a lines chart draws every series as a line anyway")
	view.SetLocation(stdimage.Rect(0, 0, 300, 200))
	view.Render(screen)
}
