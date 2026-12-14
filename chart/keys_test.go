package chart

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/table"
)

func picked(view *View) []int {
	index, series := view.Hovered()
	return []int{index, series}
}

func TestKeysAlongCategories(t *testing.T) {
	view := newView(t, &look.Dark)
	view.SetChart(accounts(Bars))
	view.Key(ebiten.KeyArrowRight)
	assert.Equal(t, []int{0, -1}, picked(view), "the first month, every series")
	view.Key(ebiten.KeyArrowRight)
	view.Key(ebiten.KeyArrowDown)
	assert.Equal(t, []int{1, 0}, picked(view), "↓ picks the first series")
	view.Key(ebiten.KeyArrowDown)
	assert.Equal(t, []int{1, 1}, picked(view))
	view.Key(ebiten.KeyArrowDown)
	assert.Equal(t, []int{1, 0}, picked(view), "and round")
	for range 10 {
		view.Key(ebiten.KeyArrowRight)
	}
	assert.Equal(t, []int{4, 0}, picked(view), "stops at the last month")

	view.SetHidden(0, true)
	view.Key(ebiten.KeyArrowDown)
	assert.Equal(t, []int{4, 1}, picked(view), "a hidden series is passed by")

	single := newView(t, &look.Dark)
	single.SetChart(Chart{Kind: Bars, Series: []Series{{Name: "Amount", Points: []Point{{Label: "a", Y: 1}, {Label: "b", Y: 2}}}}})
	single.Key(ebiten.KeyArrowLeft)
	assert.Equal(t, []int{1, 0}, picked(single), "← starts from the last; one series is picked with its place")
}

func TestKeysAlongPointsAndSlices(t *testing.T) {
	view := newView(t, &look.Dark)
	view.SetChart(Chart{Kind: Scatter, X: Numbers, Series: []Series{
		{Name: "A", Points: []Point{{X: 1, Y: 1}, {X: 2, Y: 2}, {X: 3, Y: 3}}},
		{Name: "B", Points: []Point{{X: 5, Y: 1}}},
	}})
	view.Key(ebiten.KeyArrowRight)
	view.Key(ebiten.KeyArrowRight)
	assert.Equal(t, []int{1, 0}, picked(view))
	view.Key(ebiten.KeyArrowDown)
	assert.Equal(t, []int{0, 1}, picked(view), "the nearest point B has")
	view.Key(ebiten.KeyArrowRight)
	assert.Equal(t, []int{0, 1}, picked(view), "B has no more")

	donut := newView(t, &look.Dark)
	donut.SetChart(costs(Donut))
	donut.Key(ebiten.KeyArrowRight)
	assert.Equal(t, []int{0, 0}, picked(donut))
	donut.Key(ebiten.KeyArrowLeft)
	assert.Equal(t, []int{0, 3}, picked(donut), "round the slices")
}

func TestLinks(t *testing.T) {
	columns := []table.Column{{Name: "Employee", Kind: table.ID, Link: "employee"}, {Name: "Amount", Kind: table.Integer}}
	rows := []table.Row{
		{Cells: []table.Cell{{Text: "Ada H.", LinkID: "17"}, table.IntegerCell(100)}},
		{Cells: []table.Cell{{Text: "Bo L.", LinkID: "23"}, table.IntegerCell(50)}},
	}
	chart, err := FromTable(columns, rows, every(rows), Setup{Kind: Bars, X: "Employee", Values: []string{"Amount"}})
	require.NoError(t, err)
	view := newView(t, &look.Dark)
	var opened []detail.Link
	view.OnLink = func(link detail.Link) { opened = append(opened, link) }
	view.Still = true
	view.SetChart(chart)

	view.Key(ebiten.KeyArrowRight)
	view.Key(ebiten.KeyArrowRight)
	view.Key(ebiten.KeyEnter)
	assert.Equal(t, []detail.Link{{Kind: "employee", ID: "23"}}, opened, "Enter opens the picked bar's employee")

	bar := view.layout().bars[0]
	at := stdimage.Pt(int((bar.area.left+bar.area.right)/2), int(bar.area.bottom)-3)
	assert.Equal(t, 2, int(view.CursorAt(at)), "the hand over a bar with a link")
	view.Pointer(at, true)
	assert.Equal(t, detail.Link{Kind: "employee", ID: "17"}, opened[1], "a click opens it")

	// The chart's own table leaves to the window what floats over it.
	window := &pixframe.Window{}
	window.AddCover(pixframe.Cover{At: func(point stdimage.Point) bool { return point == at }})
	view.Register(window)
	view.version++
	assert.True(t, view.Table().Covered(at))
	assert.False(t, view.Table().Covered(stdimage.Pt(0, 0)))
}

func TestGrid(t *testing.T) {
	format := FormatValue
	t.Run("a row a place, a column a series", func(t *testing.T) {
		chart := accounts(Bars)
		chart.XLabel = "Month"
		columns, rows := gridOf(chart, frameOf(chart), format)
		require.Len(t, columns, 3)
		assert.Equal(t, "Month", columns[0].Name)
		assert.True(t, columns[1].Sum)
		require.Len(t, rows, 5)
		assert.Equal(t, "2026-02", rows[1].Cells[0].Text)
		assert.Equal(t, "-50", rows[1].Cells[2].Text)
		assert.Equal(t, "", rows[3].Cells[1].Text, "no value in April")
	})
	t.Run("numbers", func(t *testing.T) {
		chart := Chart{Kind: Lines, X: Numbers, Series: []Series{{Name: "A", Points: []Point{{X: 2, Y: 1}}}, {Name: "B", Points: []Point{{X: 1, Y: 5}}}}}
		_, rows := gridOf(chart, frameOf(chart), format)
		require.Len(t, rows, 2)
		assert.Equal(t, []string{"1", "", "5"}, []string{rows[0].Cells[0].Text, rows[0].Cells[1].Text, rows[0].Cells[2].Text})
	})
	t.Run("boxes", func(t *testing.T) {
		chart := spreads()
		columns, rows := gridOf(chart, frameOf(chart), format)
		assert.Equal(t, "Median", columns[5].Name)
		require.Len(t, rows, 4)
		assert.Equal(t, "Engineering", rows[0].Cells[1].Text)
		assert.Equal(t, "1", rows[0].Cells[9].Text, "one outlier")
	})
	t.Run("slices", func(t *testing.T) {
		chart := slicesOf(costs(Pie))
		_, rows := gridOf(chart, frameOf(chart), format)
		require.Len(t, rows, 4)
		assert.Equal(t, []string{"Salary", "600", "60%"}, []string{rows[0].Cells[0].Text, rows[0].Cells[1].Text, rows[0].Cells[2].Text})
	})
}

func TestTableAndEscape(t *testing.T) {
	view := newView(t, &look.Dark)
	view.SetChart(accounts(Bars))
	assert.False(t, view.Escape(), "nothing to go back from")

	view.Key(ebiten.KeyArrowRight)
	assert.True(t, view.Escape(), "a pick made by keys goes")
	assert.Equal(t, []int{-1, -1}, picked(view))

	view.Typed('t')
	require.True(t, view.TableShown())
	grid := view.Table()
	assert.Len(t, grid.Rows(), 5)
	screen := ebiten.NewImage(640, 400)
	view.Render(screen)
	assert.False(t, view.Typing())
	grid.StartFilter()
	assert.True(t, view.Typing(), "a filter typed takes the keys from the window's shortcuts")
	grid.SetFilter("2026-0")
	assert.True(t, view.Escape(), "the table's filter goes first")
	assert.True(t, view.TableShown())
	assert.True(t, view.Escape(), "then the table")
	assert.False(t, view.TableShown())
	assert.True(t, grid.GetWidget().Rect.Empty(), "out of the layout, it takes nothing")

	view.SetChart(accounts(Lines))
	assert.NotSame(t, grid, view.Table(), "a new chart, new numbers")
}

func TestKeyedTooltipByItsMark(t *testing.T) {
	view := newView(t, &look.Dark)
	view.SetChart(accounts(Lines))
	view.Key(ebiten.KeyArrowRight)
	view.Key(ebiten.KeyArrowDown)
	laid := view.layout()
	x, y := laid.anchor(view.data, view.hovered)
	point := laid.lines[0][0]
	assert.Equal(t, []float64{point.x, point.y}, []float64{x, y})
	title, rows := view.tooltip(laid, view.palette())
	assert.Equal(t, "2026-01", title)
	assert.True(t, rows[0].strong)
}
