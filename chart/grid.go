package chart

import (
	"slices"

	"github.com/wolfgarnet/goreview/coreframe/table"
)

// gridOf is a chart's numbers as a table, the way to read them exactly,
// copy them and export them: a row a place and a column a series; for a
// box plot, a row a box with its numbers; for a donut or pie, a row a
// slice with its share. Hidden series are in it: it is the data, not the
// view.
func gridOf(chart Chart, data frame, format func(float64) string) ([]table.Column, []table.Row) {
	number := func(value float64) table.Cell { return table.DecimalCell(format(value), value) }
	place := chart.XLabel
	if place == "" {
		place = "Place"
	}
	switch {
	case chart.Kind.Slices():
		columns := []table.Column{{Name: "Slice", Kind: table.Text}, {Name: "Value", Kind: table.Decimal, Sum: true}, {Name: "Share", Kind: table.Decimal}}
		total := sliceTotal(data, nil)
		var rows []table.Row
		for index, series := range chart.Series {
			value := sliceValue(data, index)
			share := 0.0
			if total > 0 {
				share = value / total
			}
			rows = append(rows, table.Row{Cells: []table.Cell{
				table.TextCell(series.Name), number(value), table.DecimalCell(formatShare(share), share*100),
			}})
		}
		return columns, rows

	case chart.Kind == Box:
		columns := []table.Column{{Name: place, Kind: table.Text}, {Name: "Series", Kind: table.Text}, {Name: "Values", Kind: table.Integer}}
		for _, name := range []string{"Low", "Q1", "Median", "Q3", "High", "Mean"} {
			columns = append(columns, table.Column{Name: name, Kind: table.Decimal})
		}
		columns = append(columns, table.Column{Name: "Outliers", Kind: table.Integer})
		var rows []table.Row
		for index, name := range data.categories {
			for series, cells := range data.cells {
				summary := cells[index].summary
				if summary == nil {
					continue
				}
				rows = append(rows, table.Row{Cells: []table.Cell{
					table.TextCell(name), table.TextCell(chart.Series[series].Name), table.IntegerCell(int64(summary.Count)),
					number(summary.Low), number(summary.Q1), number(summary.Median), number(summary.Q3), number(summary.High),
					number(summary.Mean), table.IntegerCell(int64(len(summary.Outliers))),
				}})
			}
		}
		return columns, rows
	}

	sum := chart.Kind == Bars || chart.Kind == StackedBars || chart.Kind == Area
	columns := []table.Column{{Name: place, Kind: table.Text}}
	if data.categories == nil {
		columns[0].Kind = table.Float
	}
	for _, series := range chart.Series {
		columns = append(columns, table.Column{Name: series.Name, Kind: table.Decimal, Sum: sum})
	}
	if data.categories == nil {
		// Numbers: a row each number any series has a point at.
		var xs []float64
		for _, cells := range data.cells {
			for _, current := range cells {
				xs = append(xs, current.x)
			}
		}
		slices.Sort(xs)
		xs = slices.Compact(xs)
		var rows []table.Row
		for _, x := range xs {
			cells := []table.Cell{table.FloatCell(x)}
			for _, seriesCells := range data.cells {
				cell := table.TextCell("")
				for _, current := range seriesCells {
					if current.x == x {
						cell = number(current.y)
						break
					}
				}
				cells = append(cells, cell)
			}
			rows = append(rows, table.Row{Cells: cells})
		}
		return columns, rows
	}
	var rows []table.Row
	for index, name := range data.categories {
		cells := []table.Cell{table.TextCell(name)}
		for _, seriesCells := range data.cells {
			if seriesCells[index].present {
				cells = append(cells, number(seriesCells[index].y))
			} else {
				cells = append(cells, table.TextCell(""))
			}
		}
		rows = append(rows, table.Row{Cells: cells})
	}
	return columns, rows
}
