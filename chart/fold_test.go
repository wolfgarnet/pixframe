package chart

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/table"
)

// many is a chart of count series, series n worth n+1 at one place.
func many(count int) Chart {
	chart := Chart{Kind: Bars}
	for index := range count {
		chart.Series = append(chart.Series, Series{Name: fmt.Sprint("S", index), Points: []Point{{Label: "a", Y: float64(index + 1)}}})
	}
	return chart
}

func TestFold(t *testing.T) {
	assert.Len(t, Fold(many(Slots)).Series, Slots, "as many as there are colours: nothing folds")

	folded := Fold(many(12))
	require.Len(t, folded.Series, Slots)
	var names []string
	for _, series := range folded.Series[:Slots-1] {
		names = append(names, series.Name)
		assert.False(t, series.Rest)
	}
	assert.Equal(t, []string{"S5", "S6", "S7", "S8", "S9", "S10", "S11"}, names, "the largest keep their own, in their order")
	rest := folded.Series[Slots-1]
	assert.Equal(t, "Other", rest.Name)
	assert.True(t, rest.Rest)
	assert.Len(t, rest.Points, 5)

	data := frameOf(folded)
	assert.Equal(t, 15.0, data.cells[Slots-1][0].y, "the rest add up: 1+2+3+4+5")
}

func TestFromTableFolds(t *testing.T) {
	columns := []table.Column{{Name: "Month", Kind: table.Text}, {Name: "Sale", Kind: table.ID}, {Name: "Amount", Kind: table.Integer}}
	var rows []table.Row
	for index := range 20 {
		rows = append(rows, table.Row{Cells: []table.Cell{
			table.TextCell("Jan"), table.TextCell(fmt.Sprintf("S-%02d", index)), table.IntegerCell(int64(index + 1)),
		}})
	}
	places := every(rows)

	chart, err := FromTable(columns, rows, places, Setup{Kind: Bars, X: "Month", Values: []string{"Amount"}, Split: "Sale"})
	require.NoError(t, err)
	require.Len(t, chart.Series, Slots, "twenty sales split are seven and the rest")
	assert.Equal(t, "S-13", chart.Series[0].Name, "the largest seven, in name order")
	assert.Equal(t, "Other", chart.Series[Slots-1].Name)
	assert.True(t, chart.Series[Slots-1].Rest)
	assert.Equal(t, 91.0, chart.Series[Slots-1].Points[0].Y, "the thirteen least, 1 to 13, summed")

	chart, err = FromTable(columns, rows, places, Setup{Kind: Bars, X: "Month", Values: []string{"Amount"}, Split: "Sale", Combine: Average})
	require.NoError(t, err)
	assert.Equal(t, 7.0, chart.Series[Slots-1].Points[0].Y, "the rest averaged over their rows, not their averages")

	chart, err = FromTable(columns, rows, places, Setup{Kind: Box, X: "Month", Values: []string{"Amount"}, Split: "Sale"})
	require.NoError(t, err)
	assert.Len(t, chart.Series[Slots-1].Points, 13, "a box of the rest takes all their values")
}

func TestRestIsQuiet(t *testing.T) {
	view := newView(t, &look.Dark)
	view.SetChart(many(20))
	require.Len(t, view.Chart().Series, Slots, "the view folds what it is given")
	assert.Equal(t, look.Dark.Dim, view.seriesColour(Slots-1, view.palette()))
	assert.NotEqual(t, look.Dark.Dim, view.seriesColour(0, view.palette()))
	assert.Len(t, view.layout().legend, Slots)
	assert.Empty(t, view.layout().message, "the plot keeps its room")
}
