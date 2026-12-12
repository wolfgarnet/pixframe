package chart

import (
	stdimage "image"
	"image/color"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

// spreads are two series of salaries by department, one with an
// outlier, and a third given only as numbers.
func spreads() Chart {
	var engineering, sales []Point
	for _, value := range []float64{31000, 32500, 33000, 34000, 35500, 36000, 38000, 95000} {
		engineering = append(engineering, Point{Label: "Copenhagen", Y: value})
		sales = append(sales, Point{Label: "Copenhagen", Y: value * 0.9})
	}
	for _, value := range []float64{28000, 29000, 30500} {
		engineering = append(engineering, Point{Label: "Aarhus", Y: value})
	}
	return Chart{Kind: Box, Title: "Salaries", Series: []Series{
		{Name: "Engineering", Points: engineering},
		{Name: "Sales", Points: sales},
		{Name: "Board", Summary: &Summary{Count: 5, Low: 40000, Q1: 45000, Median: 50000, Q3: 60000, High: 70000}},
	}}
}

func TestBoxFrame(t *testing.T) {
	data := frameOf(spreads())
	assert.Equal(t, []string{"Copenhagen", "Aarhus", "Board"}, data.categories)
	copenhagen := data.cells[0][0].summary
	require.NotNil(t, copenhagen)
	assert.Equal(t, 8, copenhagen.Count)
	assert.Equal(t, []float64{95000}, copenhagen.Outliers)
	assert.Equal(t, copenhagen.Median, data.cells[0][0].y)
	assert.False(t, data.cells[1][1].present, "sales has nobody in Aarhus")
	board := data.cells[2][2].summary
	require.NotNil(t, board, "a summary given is a box named for its series")
	assert.Equal(t, 50000.0, board.Median)

	values := frameOf(Chart{Kind: Box, Series: []Series{{Name: "Hours", Values: []float64{1, 2, 3}}}})
	assert.Equal(t, []string{"Hours"}, values.categories, "values with no place are a box named for the series")
	assert.Equal(t, 2.0, values.cells[0][0].summary.Median)

	numbers := frameOf(Chart{Kind: Box, X: Numbers, Series: []Series{{Points: []Point{{X: 2026, Y: 1}, {X: 2025, Y: 2}}}}})
	assert.Equal(t, []string{"2026", "2025"}, numbers.categories, "a box plot's numbers are places")
}

func TestLayBoxes(t *testing.T) {
	chart := spreads()
	data := frameOf(chart)
	laid := lay(chart, data, nil, area, fixed)
	require.Empty(t, laid.message)
	require.Len(t, laid.boxes, 4, "Engineering twice, Sales once, Board once")
	first := laid.boxes[0]
	assert.Less(t, first.high, first.q3, "higher values sit higher up")
	assert.Less(t, first.q3, first.median)
	assert.Less(t, first.median, first.q1)
	assert.Less(t, first.q1, first.low)
	require.Len(t, first.outliers, 1)
	assert.Less(t, first.outliers[0], first.high)
	assert.GreaterOrEqual(t, laid.value.High, 95000.0, "the scale takes the outlier in")
	assert.Greater(t, laid.value.Low, 0.0, "a box plot's scale needn't start at zero")
	assert.Less(t, laid.boxes[0].across.Start+laid.boxes[0].across.Width, laid.boxes[1].across.Start, "side by side in a category")

	middle := first.area(false)
	assert.Equal(t, hover{index: 0, series: 0}, laid.hoverAt(data, (middle.left+middle.right)/2, (middle.top+middle.bottom)/2, 8))

	chart.Horizontal = true
	laid = lay(chart, data, nil, area, fixed)
	require.True(t, laid.along)
	along := laid.boxes[0]
	assert.Less(t, along.low, along.q1, "laid along, higher values sit further right")
}

func TestLayAreaAndScatter(t *testing.T) {
	positive := Chart{Kind: Area, Series: []Series{{Name: "Salary", Points: []Point{{Label: "a", Y: 100}, {Label: "b", Y: 120}}}}}
	laid := lay(positive, frameOf(positive), nil, area, fixed)
	assert.Equal(t, 0.0, laid.value.Low, "an area starts at zero")
	assert.InDelta(t, laid.zero, laid.base, 1e-9)
	require.Len(t, laid.lines, 1)

	scatter := Chart{Kind: Scatter, X: Numbers, Series: []Series{
		{Name: "Hours", Points: []Point{{X: 10, Y: 100}, {X: 20, Y: 180}, {X: 30, Y: 260}}},
	}}
	data := frameOf(scatter)
	laid = lay(scatter, data, nil, area, fixed)
	require.NotNil(t, laid.x)
	assert.Greater(t, laid.value.Low, 0.0, "points needn't start at zero")
	point := laid.lines[0][1]
	assert.Equal(t, hover{index: 1, series: 0}, laid.hoverAt(data, point.x+5, point.y-5, 8))

	byName := Chart{Kind: Scatter, Series: []Series{{Name: "Hours", Points: []Point{{Label: "a", Y: 1}, {Label: "b", Y: 2}}}}}
	data = frameOf(byName)
	laid = lay(byName, data, nil, area, fixed)
	point = laid.lines[0][0]
	assert.Equal(t, hover{index: 0, series: 0}, laid.hoverAt(data, point.x+2, point.y, 8), "a scatter plot finds points, on categories too")
	assert.Equal(t, noHover, laid.hoverAt(data, point.x+2, laid.plot.top, 8), "and nothing away from them")
}

func TestAreaTriangles(t *testing.T) {
	colour := color.NRGBA{R: 255, A: 255}
	points := [][2]float64{{0, 50}, {10, 150}, {20, 80}}
	vertices, indices := areaTriangles(nil, nil, points, 100, 100, colour, 0.4)
	assert.Len(t, indices, 12, "two triangles a step, the crossing step split in two")
	assert.Len(t, vertices, 12)
	for _, vertex := range vertices {
		if vertex.DstY == 100 {
			assert.Zero(t, vertex.ColorA, "the fill fades out at zero")
		}
	}
	assert.InDelta(t, 0.2, vertices[0].ColorA, 1e-6, "half the reach from zero, half the strength")

	smooth := curve([]linePoint{{x: 0, y: 0}, {x: 10, y: 10}, {x: 20, y: 0}}, true)
	assert.Len(t, smooth, 25, "twelve steps a segment")
	assert.Equal(t, [2]float64{20, 0}, smooth[24])
	assert.Len(t, curve([]linePoint{{x: 0, y: 0}, {x: 10, y: 10}}, false), 2)
}

func TestFromTableBoxes(t *testing.T) {
	rows := ledgerRows()
	chart, err := FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Box, X: "Account", Values: []string{"Amount"}, Combine: Average})
	require.NoError(t, err)
	require.Len(t, chart.Series, 1)
	assert.Len(t, chart.Series[0].Points, 5, "every row a point: the box sums them up")
	assert.Equal(t, "Amount", chart.YLabel, "combining doesn't apply")
	data := frameOf(chart)
	assert.Equal(t, 1000.0, data.cells[0][0].summary.Median, "salary: 500, 1000, 1200")

	err = Setup{Kind: Box, X: "Account", Combine: Count}.Check(ledgerColumns)
	assert.ErrorContains(t, err, "needs a column to measure")

	chart, err = FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Scatter, X: "Hours", Values: []string{"Amount"}})
	require.NoError(t, err)
	assert.Equal(t, Numbers, chart.X)
	assert.Len(t, chart.Series[0].Points, 4, "a point a row; the one with no hours has no place")
}

func TestBoxTooltip(t *testing.T) {
	view := newView(t, &look.Dark)
	view.SetChart(spreads())
	laid := view.layout()
	middle := laid.boxes[0].area(false)
	view.Pointer(stdimage.Pt(int((middle.left+middle.right)/2), int((middle.top+middle.bottom)/2)), false)
	title, rows := view.tooltip(view.layout(), view.palette())
	assert.Equal(t, "Copenhagen", title)
	require.Len(t, rows, 6)
	assert.Equal(t, "8 values", rows[0].value)
	assert.Equal(t, "Median", rows[1].name)
	assert.Equal(t, "Outliers", rows[5].name)

	view.Pointer(stdimage.Pt(int((middle.left+middle.right)/2), int(laid.plot.top)+1), false)
	_, rows = view.tooltip(view.layout(), view.palette())
	require.Len(t, rows, 2, "above the boxes: each series' median")
	assert.Contains(t, rows[0].value, "median")
}

func TestNewKindsRender(t *testing.T) {
	area := accounts(Area)
	smoothArea := accounts(Area)
	smoothArea.Smooth = true
	scatter := Chart{Kind: Scatter, X: Numbers, Series: []Series{{Name: "Hours", Points: []Point{{X: 10, Y: 100}, {X: 20, Y: -80}}}}}
	along := spreads()
	along.Horizontal = true
	screen := ebiten.NewImage(640, 400)
	for name, chart := range map[string]Chart{"area": area, "smooth area": smoothArea, "scatter": scatter, "box": spreads(), "box along": along} {
		for themeName, theme := range map[string]*look.Theme{"dark": &look.Dark, "light": &look.Light} {
			t.Run(name+" "+themeName, func(t *testing.T) {
				view := newView(t, theme)
				view.SetChart(chart)
				view.Render(screen)
				view.Pointer(stdimage.Pt(200, 250), false)
				view.Render(screen)
			})
		}
	}
}
