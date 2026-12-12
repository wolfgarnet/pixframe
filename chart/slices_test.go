package chart

import (
	"fmt"
	stdimage "image"
	"math"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

// costs are a month's costs by account: one series, sliced by place.
func costs(kind Kind) Chart {
	return Chart{Kind: kind, Title: "Costs", Series: []Series{{Name: "Amount", Points: []Point{
		{Label: "Salary", Y: 600}, {Label: "Pension", Y: 200}, {Label: "Bonus", Y: 150}, {Label: "Salary", Y: 0}, {Label: "Holiday", Y: 50},
		{Label: "Refund", Y: -40},
	}}}}
}

func TestSlicesOf(t *testing.T) {
	sliced := slicesOf(costs(Donut))
	var names []string
	for _, series := range sliced.Series {
		names = append(names, series.Name)
		require.Len(t, series.Points, 1)
	}
	assert.Equal(t, []string{"Salary", "Pension", "Bonus", "Holiday"}, names, "a slice a place; below zero left out")
	assert.Equal(t, 600.0, sliced.Series[0].Points[0].Y)

	several := slicesOf(Chart{Kind: Pie, Series: []Series{
		{Name: "Salary", Points: []Point{{Label: "Jan", Y: 100}, {Label: "Feb", Y: 200}}},
		{Name: "Pension", Values: []float64{30, 20}},
	}})
	require.Len(t, several.Series, 2, "several series are a slice each")
	assert.Equal(t, 300.0, several.Series[0].Points[0].Y)
	assert.Equal(t, 50.0, several.Series[1].Points[0].Y)

	var points []Point
	for index := range 10 {
		points = append(points, Point{Label: fmt.Sprint("S", index), Y: float64(index + 1)})
	}
	folded := slicesOf(Chart{Kind: Pie, Series: []Series{{Name: "Amount", Points: points}}})
	require.Len(t, folded.Series, sliceLimit, "five and the rest")
	assert.Equal(t, "Other", folded.Series[sliceLimit-1].Name)
	assert.True(t, folded.Series[sliceLimit-1].Rest)
	assert.Equal(t, 15.0, sliceValue(frameOf(folded), sliceLimit-1), "the five least, 1 to 5, together")
}

func TestLaySlices(t *testing.T) {
	chart := slicesOf(costs(Donut))
	data := frameOf(chart)
	laid := lay(chart, data, nil, area, fixed)
	require.Empty(t, laid.message)
	require.Len(t, laid.slices, 4)
	assert.Equal(t, 0.0, laid.slices[0].start, "from twelve o'clock")
	assert.InDelta(t, 2*math.Pi, laid.slices[3].end, 1e-9, "round the whole")
	assert.InDelta(t, 0.6, laid.slices[0].share, 1e-9)
	assert.Equal(t, 1000.0, laid.total)
	assert.InDelta(t, laid.radius*holeShare, laid.hole, 1e-9)
	assert.Equal(t, "Salary  60%", laid.legend[0].name)
	assert.Empty(t, laid.valueLabels, "no axes")

	pie := slicesOf(costs(Pie))
	laid = lay(pie, frameOf(pie), map[int]bool{0: true}, area, fixed)
	assert.Zero(t, laid.hole)
	require.Len(t, laid.slices, 3, "a hidden slice leaves the whole")
	assert.InDelta(t, 0.5, laid.slices[0].share, 1e-9, "pension is half of what is left")
	assert.Equal(t, "Salary", laid.legend[0].name, "a hidden slice has no share")
}

func TestSliceAt(t *testing.T) {
	chart := slicesOf(costs(Donut))
	data := frameOf(chart)
	laid := lay(chart, data, nil, area, fixed)
	for _, mark := range laid.slices {
		x, y := laid.pointAt(mark.middle(), laid.radius*0.8)
		assert.Equal(t, hover{index: 0, series: mark.series}, laid.hoverAt(data, x, y, 8))
	}
	assert.Equal(t, noHover, laid.hoverAt(data, laid.centreX, laid.centreY, 8), "the hole is no slice")
	x, y := laid.pointAt(1, laid.radius+20)
	assert.Equal(t, noHover, laid.hoverAt(data, x, y, 8))

	tests := []struct {
		name         string
		across, down float64
		want         float64
	}{
		{"twelve", 0, -1, 0},
		{"three", 1, 0, math.Pi / 2},
		{"six", 0, 1, math.Pi},
		{"nine", -1, 0, 3 * math.Pi / 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.InDelta(t, test.want, clockAngle(test.across, test.down), 1e-9)
		})
	}
}

func TestFormatShare(t *testing.T) {
	for share, want := range map[float64]string{0.6: "60%", 0.125: "13%", 0.045: "4.5%", 0.05: "5%", 1: "100%"} {
		assert.Equal(t, want, formatShare(share))
	}
}

func TestGrowth(t *testing.T) {
	view := newView(t, &look.Dark)
	moment := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	view.now = func() time.Time { return moment }
	view.SetChart(accounts(Bars))
	assert.Zero(t, view.growth(), "a new chart starts from nothing")
	moment = moment.Add(growTime / 2)
	halfway := view.growth()
	assert.Greater(t, halfway, 0.5, "quick at first")
	assert.Less(t, halfway, 1.0)
	moment = moment.Add(growTime)
	assert.Equal(t, 1.0, view.growth())

	view.Still = true
	view.SetChart(accounts(Bars))
	assert.Equal(t, 1.0, view.growth(), "still: at once")
}

func TestGrownTo(t *testing.T) {
	chart := accounts(Bars)
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	assert.Same(t, &laid, (&laid).grownTo(1), "grown, the layout itself")
	half := (&laid).grownTo(0.5)
	whole, part := laid.bars[0].area, half.bars[0].area
	assert.InDelta(t, whole.bottom, part.bottom, 1e-9, "bars stand on zero as they grow")
	assert.InDelta(t, whole.height()/2, part.height(), 1e-9)
	assert.Equal(t, whole, laid.bars[0].area, "the layout itself is left whole")

	donut := slicesOf(costs(Donut))
	laid = lay(donut, frameOf(donut), nil, area, fixed)
	swept := (&laid).grownTo(0.5)
	assert.InDelta(t, math.Pi, swept.slices[3].end, 1e-9, "slices sweep round")

	lines := accounts(Lines)
	laid = lay(lines, frameOf(lines), nil, area, fixed)
	risen := (&laid).grownTo(0)
	assert.InDelta(t, laid.base, risen.lines[0][0].y, 1e-9, "lines rise from zero")
}

func TestSlicesFromTable(t *testing.T) {
	rows := ledgerRows()
	chart, err := FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Donut, X: "Account", Values: []string{"Amount"}})
	require.NoError(t, err)
	view := newView(t, &look.Dark)
	view.SetChart(chart)
	require.Len(t, view.Chart().Series, 3, "a slice an account")
	assert.Equal(t, "Salary", view.Chart().Series[0].Name)

	laid := view.layout()
	x, y := laid.pointAt(laid.slices[0].middle(), laid.radius*0.8)
	view.Pointer(stdimage.Pt(int(x), int(y)), false)
	title, rows2 := view.tooltip(view.layout(), view.palette())
	assert.Equal(t, "Salary", title)
	require.Len(t, rows2, 1)
	assert.Equal(t, "87%", rows2[0].name, "2700 of 3100")
	assert.Equal(t, "2 700", rows2[0].value)
}

func TestSlicesRender(t *testing.T) {
	screen := ebiten.NewImage(640, 400)
	whole := Chart{Kind: Donut, Series: []Series{{Name: "Amount", Points: []Point{{Label: "All", Y: 1}}}}}
	for name, chart := range map[string]Chart{"donut": costs(Donut), "pie": costs(Pie), "whole": whole} {
		for themeName, theme := range map[string]*look.Theme{"dark": &look.Dark, "light": &look.Light} {
			t.Run(name+" "+themeName, func(t *testing.T) {
				view := newView(t, theme)
				moment := time.Now()
				view.now = func() time.Time { return moment }
				view.SetChart(chart)
				view.Render(screen) // growing
				moment = moment.Add(time.Second)
				laid := view.layout()
				if len(laid.slices) > 0 {
					x, y := laid.pointAt(laid.slices[0].middle(), laid.radius*0.8)
					view.Pointer(stdimage.Pt(int(x), int(y)), false)
				}
				view.Render(screen)
			})
		}
	}
}
