package undock

import (
	"errors"
	"fmt"
	stdimage "image"
	"image/color"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/table"
)

var peopleColumns = []table.Column{
	{Name: "Name", Kind: table.Text},
	{Name: "Team", Kind: table.Text, Link: "team"},
	{Name: "Hours", Kind: table.Decimal, Sum: true},
	{Name: "Started", Kind: table.Date},
}

// sourceTable is a table in the app, as a test's.
func sourceTable(test *app) *table.Table {
	source := table.New(test.kit(), peopleColumns)
	var rows []table.Row
	for index, name := range []string{"Ada", "Bo", "Cai", "Dan"} {
		row := table.Row{Cells: []table.Cell{
			table.TextCell(name),
			table.TextCell([]string{"Red", "Blue"}[index%2]),
			table.DecimalCell(fmt.Sprintf("%d.50", index), float64(index)+0.5),
			table.DateCell(time.Date(2026, 1, index+1, 0, 0, 0, 0, time.UTC)),
		}}
		if index < 3 {
			row.Detail = func() []detail.Field { return []detail.Field{{Label: "Name", Value: name}} }
		}
		rows = append(rows, row)
	}
	source.SetRows(rows)
	source.SortBy(0, true)
	source.SetFilter("a")
	source.Mark(1, true)
	source.SetLocation(stdimage.Rect(0, 0, 800, 400))
	return source
}

func TestATableSnapshot(t *testing.T) {
	test := newApp(t)
	source := sourceTable(test)
	require.NoError(t, test.host.OpenTable(source, TableOptions{Options: Options{Title: "People"}}))
	viewer, err := test.loop.Next()
	require.NoError(t, err)

	shown, ok := viewer.Content().(*table.Table)
	require.True(t, ok)
	assert.Equal(t, source.Columns(), shown.Columns())
	require.Len(t, shown.Rows(), 4)
	for index, row := range shown.Rows() {
		for column, cell := range row.Cells {
			assert.Equal(t, source.Rows()[index].Cells[column].Text, cell.Text)
			assert.True(t, source.Rows()[index].Cells[column].Time.Equal(cell.Time))
		}
	}
	assert.Equal(t, source.State(), shown.State(), "as the user had it")
	assert.Equal(t, source.Shown(), shown.Shown())
	assert.Nil(t, shown.OnLink, "the app opens no links")
	assert.Equal(t, "4 rows, as they were when undocked", viewer.Status.Left)
}

func TestARowsDetailIsAskedOfTheApp(t *testing.T) {
	test := newApp(t)
	source := sourceTable(test)
	require.NoError(t, test.host.OpenTable(source, TableOptions{}))
	viewer, err := test.loop.Next()
	require.NoError(t, err)
	shown := viewer.Content().(*table.Table)

	assert.Nil(t, shown.Rows()[3].Detail, "a row with no detail opens to nothing")
	shown.Expand(2, true)
	assert.Equal(t, []detail.Field{{Label: "Detail", Value: "asking the app…"}}, shown.Rows()[2].Detail())
	settle(t, test, viewer, func() bool { return shown.Rows()[2].Detail()[0].Label == "Name" })
	assert.Equal(t, []detail.Field{{Label: "Name", Value: "Cai"}}, shown.Rows()[2].Detail())
	assert.True(t, shown.Expanded(2), "the row opens again with the answer")
}

func TestLinksAreTheApps(t *testing.T) {
	test := newApp(t)
	HandleLinks(test.host, func(link detail.Link) (detail.Detail, error) {
		if link.ID == "Green" {
			return detail.Detail{}, errors.New("no team Green")
		}
		return detail.Detail{Title: "Team " + link.ID}, nil
	})
	require.NoError(t, test.host.OpenTable(sourceTable(test), TableOptions{}))
	viewer, err := test.loop.Next()
	require.NoError(t, err)
	shown := viewer.Content().(*table.Table)
	require.NotNil(t, shown.OnLink)

	shown.OnLink(detail.Link{Kind: "team", ID: "Red"})
	settle(t, test, viewer, viewer.details.IsOpen)
	assert.Equal(t, "Team Red", viewer.details.Title())

	shown.OnLink(detail.Link{Kind: "team", ID: "Green"})
	settle(t, test, viewer, func() bool { return viewer.Window.Notices.Notice() != "" })
	assert.Equal(t, "Not opened: no team Green", viewer.Window.Notices.Notice())
}

func TestATableSnapshotAsAChart(t *testing.T) {
	test := newApp(t)
	setup := chart.Setup{Kind: chart.Bars, X: "Team", Values: []string{"Hours"}}
	require.NoError(t, test.host.OpenTable(sourceTable(test), TableOptions{Chart: &setup}))
	viewer, err := test.loop.Next()
	require.NoError(t, err)
	assert.NotNil(t, viewer.Window.TopOverlay(), "the chart is over the table")
}

func TestAChartSnapshot(t *testing.T) {
	test := newApp(t)
	red := color.NRGBA{R: 0xff, A: 0xff}
	source := chart.New(test.kit())
	source.SetChart(chart.Chart{Kind: chart.Bars, Title: "Hours", Series: []chart.Series{
		{Name: "Red", Colour: red, Points: []chart.Point{{Label: "Mon", Y: 3, Link: &detail.Link{Kind: "day", ID: "Mon"}}}},
		{Name: "Blue", Points: []chart.Point{{Label: "Mon", Y: 2}}},
	}, Format: func(value float64) string { return "never sent" }})
	source.SetHidden(1, true)
	test.formats["hours"] = func(value float64) string { return fmt.Sprintf("%gh", value) }

	require.NoError(t, test.host.OpenChart(source, ChartOptions{Format: "hours"}))
	viewer, err := test.loop.Next()
	require.NoError(t, err)
	view, ok := viewer.Content().(*chart.View)
	require.True(t, ok)
	got := view.Chart()
	assert.Equal(t, "Hours", got.Title)
	require.Len(t, got.Series, 2)
	assert.Equal(t, red, got.Series[0].Colour)
	assert.Nil(t, got.Series[1].Colour, "a series with no colour takes its slot's")
	assert.Equal(t, &detail.Link{Kind: "day", ID: "Mon"}, got.Series[0].Points[0].Link)
	assert.True(t, view.Hidden(1))
	require.NotNil(t, got.Format)
	assert.Equal(t, "3h", got.Format(3), "the named format, not the function")
	assert.NotNil(t, source.Chart().Series[0].Colour, "the app's chart keeps its colours")

	require.NoError(t, test.host.OpenChart(source, ChartOptions{Format: "days"}))
	_, err = test.loop.Next()
	assert.EqualError(t, err, `making the pixframe.chart window: no format is named "days": give it in ServeOptions.Formats`)
}
