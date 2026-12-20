package chart

import (
	stdimage "image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// fixed measures text as a monospaced face would, 7 pixels a character,
// on lines 20 high.
var fixed = metrics{
	width: func(value string) float64 { return 7 * float64(len([]rune(value))) },
	line:  20,
	scale: 1,
}

var area = box{0, 0, 600, 400}

func month(number int) time.Time {
	return time.Date(2026, time.Month(number), 10, 0, 0, 0, 0, time.UTC)
}

// accounts are two accounts' totals by month, March missing from one and
// April from both.
func accounts(kind Kind) Chart {
	return Chart{
		Kind: kind, Title: "Totals per account", X: Times, Period: Month,
		Series: []Series{
			{Name: "Salary", Points: []Point{{Time: month(1), Y: 1000}, {Time: month(2), Y: 1200}, {Time: month(3), Y: 900}, {Time: month(5), Y: 1100}}},
			{Name: "Pension", Points: []Point{{Time: month(1), Y: 300}, {Time: month(2), Y: -50}, {Time: month(5), Y: 250}}},
		},
	}
}

func TestFrame(t *testing.T) {
	t.Run("times by period, a period with no data kept", func(t *testing.T) {
		data := frameOf(accounts(Bars))
		assert.Equal(t, []string{"2026-01", "2026-02", "2026-03", "2026-04", "2026-05"}, data.categories)
		require.Len(t, data.cells, 2)
		assert.True(t, data.cells[0][2].present)
		assert.False(t, data.cells[1][2].present)
		assert.False(t, data.cells[0][3].present)
	})
	t.Run("categories in the order they come, a place's points added up", func(t *testing.T) {
		link := &detail.Link{Kind: "account", ID: "7"}
		data := frameOf(Chart{Series: []Series{
			{Points: []Point{{Label: "b", Y: 1, Link: link}, {Label: "a", Y: 2}, {Label: "b", Y: 3}}},
			{Points: []Point{{Label: "c", Y: 4}}},
		}})
		assert.Equal(t, []string{"b", "a", "c"}, data.categories)
		assert.Equal(t, 4.0, data.cells[0][0].y)
		assert.Equal(t, link, data.cells[0][0].link)
		assert.False(t, data.cells[0][2].present)
	})
	t.Run("bars' numbers as categories, least first", func(t *testing.T) {
		data := frameOf(Chart{Kind: Bars, X: Numbers, Series: []Series{{Points: []Point{{X: 2025, Y: 1}, {X: 2023, Y: 2}}}}})
		assert.Equal(t, []string{"2023", "2025"}, data.categories)
	})
	t.Run("a line's numbers sorted, no categories", func(t *testing.T) {
		data := frameOf(Chart{Kind: Lines, X: Numbers, Series: []Series{{Points: []Point{{X: 3, Y: 1}, {X: 1, Y: 2}}}}})
		assert.Nil(t, data.categories)
		assert.Equal(t, []float64{1, 3}, []float64{data.cells[0][0].x, data.cells[0][1].x})
	})
}

func TestLayBars(t *testing.T) {
	chart := accounts(Bars)
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	require.Empty(t, laid.message)
	assert.True(t, laid.plot.left > area.left && laid.plot.right < area.right)
	assert.True(t, laid.plot.top > area.top && laid.plot.bottom < area.bottom)
	require.NotNil(t, laid.title)
	require.Len(t, laid.legend, 2)
	assert.True(t, laid.hasZero)
	assert.LessOrEqual(t, laid.value.Low, -50.0)
	assert.GreaterOrEqual(t, laid.value.High, 1200.0)
	assert.Len(t, laid.valueLabels, len(laid.valueTicks))
	assert.Len(t, laid.categoryLabels, 5)

	// Seven values, none at April.
	require.Len(t, laid.bars, 7)
	for _, placed := range laid.bars {
		assert.NotEqual(t, 3, placed.index)
		assert.True(t, placed.rounded)
	}
	salary, pension := laid.bars[0], laid.bars[1]
	assert.Equal(t, 0, salary.series)
	assert.Equal(t, 1, pension.series)
	assert.InDelta(t, salary.area.width(), pension.area.width(), 1e-9, "grouped bars share a band")
	assert.InDelta(t, barGap, pension.area.left-salary.area.right, 1e-9)
	assert.InDelta(t, laid.zero, salary.area.bottom, 1e-9, "bars stand on zero")

	negative := laid.bars[3] // pension in February
	assert.Equal(t, 1, negative.index)
	assert.Equal(t, endDown, negative.end)
	assert.InDelta(t, laid.zero, negative.area.top, 1e-9)
}

func TestLayHidden(t *testing.T) {
	chart := accounts(Bars)
	laid := lay(chart, frameOf(chart), map[int]bool{1: true}, area, fixed)
	require.Len(t, laid.bars, 4)
	for _, placed := range laid.bars {
		assert.Equal(t, 0, placed.series)
	}
	assert.Equal(t, 0.0, laid.value.Low, "the hidden series' values leave the scale")
	assert.Len(t, laid.legend, 2, "a hidden series stays in the legend, to show it again")
}

func TestLayStacks(t *testing.T) {
	chart := accounts(StackedBars)
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	assert.GreaterOrEqual(t, laid.value.High, 1350.0, "the scale reaches the stack's sum")
	var january []bar
	for _, placed := range laid.bars {
		if placed.index == 0 {
			january = append(january, placed)
		}
	}
	require.Len(t, january, 2)
	assert.False(t, january[0].rounded, "only the stack's last segment is rounded")
	assert.True(t, january[1].rounded)
	assert.InDelta(t, barGap, january[0].area.top-january[1].area.bottom, 1e-9)
	assert.InDelta(t, january[0].area.left, january[1].area.left, 1e-9, "a stack is one bar wide")

	var february []bar
	for _, placed := range laid.bars {
		if placed.index == 1 {
			february = append(february, placed)
		}
	}
	require.Len(t, february, 2)
	assert.True(t, february[0].rounded && february[1].rounded, "a stack's last segment either way from zero")
	assert.Equal(t, endDown, february[1].end)
}

func TestLayAlong(t *testing.T) {
	chart := accounts(Bars)
	chart.Horizontal = true
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	require.True(t, laid.along)
	for _, placed := range laid.bars {
		if placed.series == 1 && placed.index == 1 {
			assert.Equal(t, endLeft, placed.end)
			assert.InDelta(t, laid.zero, placed.area.right, 1e-9)
			continue
		}
		assert.Equal(t, endRight, placed.end)
		assert.InDelta(t, laid.zero, placed.area.left, 1e-9)
	}
	for _, placed := range laid.categoryLabels {
		assert.Equal(t, alignEnd, placed.align)
		assert.Less(t, placed.x, laid.plot.left)
	}
}

func TestLayLines(t *testing.T) {
	chart := accounts(Lines)
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	assert.Empty(t, laid.bars)
	// Salary breaks at April, Pension at March: two runs each.
	require.Len(t, laid.lines, 4)
	assert.Len(t, laid.lines[0], 3)
	assert.Len(t, laid.lines[1], 1)
	assert.InDelta(t, laid.bands[0].Middle(), laid.lines[0][0].x, 1e-9)
	assert.Greater(t, laid.lines[0][0].y, laid.lines[0][1].y, "1200 is higher up than 1000")

	numbers := Chart{Kind: Lines, X: Numbers, Series: []Series{{Points: []Point{{X: 0, Y: 1}, {X: 10, Y: 2}}}}}
	laid = lay(numbers, frameOf(numbers), nil, area, fixed)
	require.NotNil(t, laid.x)
	require.Len(t, laid.lines, 1)
	assert.InDelta(t, laid.plot.left, laid.lines[0][0].x, 1e-9)
	assert.InDelta(t, laid.plot.right, laid.lines[0][1].x, 1e-9)
}

func TestLayMessages(t *testing.T) {
	tests := []struct {
		name  string
		chart Chart
		area  box
		want  string
	}{
		{"a donut of nothing above zero", slicesOf(Chart{Kind: Donut, Series: []Series{{Points: []Point{{Label: "a", Y: -1}}}}}), area, "Nothing to show"},
		{"no values", Chart{Kind: Bars}, area, "Nothing to show"},
		{"too small", accounts(Bars), box{0, 0, 80, 60}, "Too small to show"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			laid := lay(test.chart, frameOf(test.chart), nil, test.area, fixed)
			assert.Equal(t, test.want, laid.message)
			assert.Empty(t, laid.bars)
		})
	}
}

func TestLegendWraps(t *testing.T) {
	chart := Chart{Kind: Bars}
	for _, name := range []string{"Salary and overtime", "Pension contributions", "Holiday allowance"} {
		chart.Series = append(chart.Series, Series{Name: name, Points: []Point{{Label: "a", Y: 1}}})
	}
	laid := lay(chart, frameOf(chart), nil, box{0, 0, 360, 400}, fixed)
	require.Len(t, laid.legend, 3)
	assert.Equal(t, laid.legend[0].area.top, laid.legend[1].area.top)
	assert.Greater(t, laid.legend[2].area.top, laid.legend[0].area.top, "the third goes on to a second line")
	assert.GreaterOrEqual(t, laid.plot.top, laid.legend[2].area.bottom)
	middle := laid.legend[2].area
	assert.Equal(t, 2, laid.legendAt((middle.left+middle.right)/2, (middle.top+middle.bottom)/2))
	assert.Equal(t, -1, laid.legendAt(-5, -5))
}

func TestCategoryLabelsThin(t *testing.T) {
	chart := Chart{Kind: Bars, X: Times, Period: Month}
	var points []Point
	for index := range 36 {
		points = append(points, Point{Time: time.Date(2024, time.Month(index+1), 1, 0, 0, 0, 0, time.UTC), Y: float64(index)})
	}
	chart.Series = []Series{{Name: "Salary", Points: points}}
	laid := lay(chart, frameOf(chart), nil, area, fixed)
	assert.Less(t, len(laid.categoryLabels), 36)
	for index := 1; index < len(laid.categoryLabels); index++ {
		previous, current := laid.categoryLabels[index-1], laid.categoryLabels[index]
		assert.Greater(t, current.x-previous.x, fixed.width(previous.text), "labels don't overlap")
	}
}

func TestHoverAt(t *testing.T) {
	chart := accounts(Bars)
	data := frameOf(chart)
	laid := lay(chart, data, nil, area, fixed)
	salary := laid.bars[0]
	middle := (salary.area.left + salary.area.right) / 2
	assert.Equal(t, hover{index: 0, series: 0}, laid.hoverAt(data, middle, salary.area.bottom-2, 8))

	// Above the bars, the category without a series.
	assert.Equal(t, hover{index: 0, series: -1}, laid.hoverAt(data, middle, laid.plot.top+1, 8))
	assert.Equal(t, noHover, laid.hoverAt(data, -50, -50, 8))

	lines := accounts(Lines)
	data = frameOf(lines)
	laid = lay(lines, data, nil, area, fixed)
	point := laid.lines[0][1]
	assert.Equal(t, hover{index: 1, series: 0}, laid.hoverAt(data, point.x+3, point.y+4, 8))
	assert.Equal(t, hover{index: 1, series: -1}, laid.hoverAt(data, point.x, laid.plot.top, 8), "away from the lines, the month alone")
}

func TestSmoothNeverOvershoots(t *testing.T) {
	points := []linePoint{{x: 0, y: 100}, {x: 10, y: 50}, {x: 20, y: 48}, {x: 30, y: 90}, {x: 40, y: 90}}
	controls := smoothControls(points)
	require.Len(t, controls, 4)
	for index, control := range controls {
		low, high := min(points[index].y, points[index+1].y), max(points[index].y, points[index+1].y)
		for _, y := range []float64{control[1], control[3]} {
			assert.GreaterOrEqual(t, y, low-1e-9, "segment %d", index)
			assert.LessOrEqual(t, y, high+1e-9, "segment %d", index)
		}
	}
	assert.Equal(t, 90.0, controls[3][1], "a flat stretch stays flat")
	assert.Nil(t, smoothControls(points[:1]))
}

func newView(t *testing.T, theme *look.Theme) *View {
	t.Helper()
	plain, err := fonts.Face(0, 14)
	require.NoError(t, err)
	face := text.Face(plain)
	view := New(widgets.Kit{Theme: theme, Scale: 1, Text: &face})
	view.SetLocation(stdimage.Rect(0, 0, 640, 400))
	return view
}

func TestViewHoverAndLegend(t *testing.T) {
	view := newView(t, &look.Dark)
	view.SetChart(accounts(Bars))
	laid := view.layout()
	salary := laid.bars[0]
	view.Pointer(stdimage.Pt(int((salary.area.left+salary.area.right)/2), int(salary.area.bottom)-2), false)
	index, series := view.Hovered()
	assert.Equal(t, []int{0, 0}, []int{index, series})

	title, rows := view.tooltip(view.layout(), view.palette())
	assert.Equal(t, "2026-01", title)
	require.Len(t, rows, 2)
	assert.Equal(t, "1 000", rows[0].value)
	assert.True(t, rows[0].strong)

	entry := laid.legend[1].area
	view.Pointer(stdimage.Pt(int(entry.left)+2, int(entry.top)+2), true)
	assert.True(t, view.Hidden(1), "a click on Pension's entry hides it")
	assert.Len(t, view.layout().bars, 4)
	view.Pointer(stdimage.Pt(int(entry.left)+2, int(entry.top)+2), true)
	assert.False(t, view.Hidden(1), "and again shows it")

	view.Pointer(stdimage.Pt(1000, 1000), false)
	index, _ = view.Hovered()
	assert.Equal(t, -1, index, "the mouse outside hovers nothing")
}

func TestViewFormatsAndTotals(t *testing.T) {
	view := newView(t, &look.Light)
	chart := accounts(StackedBars)
	chart.Format = func(value float64) string { return FormatValue(value) + " kr" }
	view.SetChart(chart)
	laid := view.layout()
	view.Pointer(stdimage.Pt(int(laid.bands[0].Middle()), int(laid.plot.top)+1), false)
	_, rows := view.tooltip(view.layout(), view.palette())
	require.Len(t, rows, 3)
	assert.Equal(t, "Total", rows[2].name)
	assert.Equal(t, "1 300 kr", rows[2].value)
	assert.True(t, rows[2].strong, "with no series hovered, the total stands out")
}

func TestViewRenders(t *testing.T) {
	smooth := accounts(Lines)
	smooth.Smooth = true
	along := accounts(StackedBars)
	along.Horizontal = true
	charts := map[string]Chart{
		"bars": accounts(Bars), "stacked": accounts(StackedBars), "along": along,
		"lines": accounts(Lines), "smooth": smooth, "not drawn yet": accounts(Pie), "empty": {Kind: Bars},
	}
	screen := ebiten.NewImage(640, 400)
	for name, chart := range charts {
		for themeName, theme := range map[string]*look.Theme{"dark": &look.Dark, "light": &look.Light} {
			t.Run(name+" "+themeName, func(t *testing.T) {
				view := newView(t, theme)
				view.SetChart(chart)
				view.Render(screen)
				// And with the mouse on the middle, a tooltip.
				view.Pointer(stdimage.Pt(320, 300), false)
				view.Render(screen)
			})
		}
	}
}

func TestDoubleClick(t *testing.T) {
	view := newView(t, &look.Dark)
	view.SetChart(accounts(Lines))
	now := time.Date(2026, 12, 19, 10, 0, 0, 0, time.UTC)
	view.now = func() time.Time { return now }
	doubled := 0
	view.OnDoubleClick = func() { doubled++ }
	inside := stdimage.Pt(300, 200)
	click := func(point stdimage.Point, after time.Duration) {
		now = now.Add(after)
		view.Pointer(point, true)
	}

	click(inside, 0)
	click(inside.Add(stdimage.Pt(2, 1)), 200*time.Millisecond)
	assert.Equal(t, 1, doubled, "two clicks close together")
	click(inside, 100*time.Millisecond)
	assert.Equal(t, 1, doubled, "a third starts again")

	click(inside, time.Second)
	click(inside, 600*time.Millisecond)
	assert.Equal(t, 1, doubled, "too slow")
	click(inside.Add(stdimage.Pt(40, 0)), 100*time.Millisecond)
	assert.Equal(t, 1, doubled, "too far apart")

	entry := view.layout().legend[0].area
	legend := stdimage.Pt(int(entry.left)+2, int(entry.top)+2)
	click(legend, time.Second)
	click(legend, 100*time.Millisecond)
	assert.Equal(t, 1, doubled, "the legend's clicks hide and show")
	view.SetHidden(0, false)

	view.Pointer(inside, false)
	assert.Equal(t, 1, doubled, "moving isn't clicking")
}

func TestLegendHovered(t *testing.T) {
	view := newView(t, &look.Dark)
	chart := Chart{Kind: Bars}
	for _, name := range []string{"Ada", "Bob"} {
		chart.Series = append(chart.Series, Series{Name: name, Points: []Point{{Label: "a", Y: 1}}})
	}
	view.SetChart(chart)
	entry := view.layout().legend[1].area
	view.Pointer(stdimage.Pt(int((entry.left+entry.right)/2), int((entry.top+entry.bottom)/2)), false)
	assert.Equal(t, 1, view.LegendHovered())
	view.Pointer(stdimage.Pt(-5, -5), false)
	assert.Equal(t, -1, view.LegendHovered())
}

func TestBarNames(t *testing.T) {
	named := func(kind Kind, names bool, categories int) Chart {
		chart := Chart{Kind: kind, BarNames: names}
		for _, name := range []string{"Ada", "Bob Lovelace"} {
			series := Series{Name: name}
			for index := range categories {
				series.Points = append(series.Points, Point{Label: string(rune('a' + index)), Y: float64(index + 1)})
			}
			chart.Series = append(chart.Series, series)
		}
		return chart
	}
	plain := lay(named(Bars, false, 3), frameOf(named(Bars, false, 3)), nil, area, fixed)
	tests := []struct {
		name  string
		chart Chart
		area  box
		want  int
	}{
		{name: "a name under each bar", chart: named(Bars, true, 3), area: area, want: 6},
		{name: "not asked for", chart: named(Bars, false, 3), area: area},
		{name: "stacked bars have none", chart: named(StackedBars, true, 3), area: area},
		{name: "too narrow for a line", chart: named(Bars, true, 40), area: area},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			laid := lay(test.chart, frameOf(test.chart), nil, test.area, fixed)
			assert.Len(t, laid.barNames, test.want)
			if test.want == 0 {
				assert.Zero(t, laid.nameRoom)
				return
			}
			assert.Equal(t, "Ada", laid.barNames[0].text)
			assert.Equal(t, "Bob Lovelace", laid.barNames[1].text)
			assert.InDelta(t, laid.bars[0].area.left+laid.bars[0].area.width()/2, laid.barNames[0].x, 0.01, "under its bar")
			assert.InDelta(t, plain.plot.bottom-laid.nameRoom, laid.plot.bottom, 0.01, "the plot moves up for the room")
			assert.InDelta(t, laid.plot.bottom+tickGap+laid.nameRoom, laid.categoryLabels[0].y, 0.01, "the category's label under the names")
		})
	}

	hidden := named(Bars, true, 3)
	laid := lay(hidden, frameOf(hidden), map[int]bool{1: true}, area, fixed)
	assert.Len(t, laid.barNames, 3, "the hidden series named nowhere")

	view := newView(t, &look.Dark)
	view.SetChart(named(Bars, true, 3))
	view.SetLocation(stdimage.Rect(0, 0, 600, 400))
	view.Render(ebiten.NewImage(600, 400))
}
