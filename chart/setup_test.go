package chart

import (
	"encoding/json"
	stdimage "image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/table"
)

// ledger is a table of postings: a date, an account, a company, an amount
// and hours, the last posting with no hours.
var ledgerColumns = []table.Column{
	{Name: "Date", Kind: table.Date},
	{Name: "Account", Kind: table.Text},
	{Name: "Company", Kind: table.ID},
	{Name: "Amount", Kind: table.Decimal, Sum: true},
	{Name: "Hours", Kind: table.Integer},
}

func ledgerRows() []table.Row {
	day := func(month int, date int) table.Cell {
		return table.DateCell(time.Date(2026, time.Month(month), date, 0, 0, 0, 0, time.UTC))
	}
	amount := func(value float64) table.Cell { return table.DecimalCell(FormatValue(value), value) }
	return []table.Row{
		{Cells: []table.Cell{day(1, 5), table.TextCell("Salary"), table.TextCell("C1"), amount(1000), table.IntegerCell(8)}},
		{Cells: []table.Cell{day(1, 20), table.TextCell("Salary"), table.TextCell("C2"), amount(500), table.IntegerCell(4)}},
		{Cells: []table.Cell{day(1, 20), table.TextCell("Pension"), table.TextCell("C1"), amount(100), table.IntegerCell(2)}},
		{Cells: []table.Cell{day(3, 1), table.TextCell("Salary"), table.TextCell("C1"), amount(1200), table.IntegerCell(10)}},
		{Cells: []table.Cell{day(3, 2), table.TextCell("Bonus"), table.TextCell("C2"), amount(300), table.TextCell("")}},
	}
}

func every(rows []table.Row) []int {
	places := make([]int, len(rows))
	for index := range places {
		places[index] = index
	}
	return places
}

func pointsOf(series Series) map[string]float64 {
	values := map[string]float64{}
	for _, point := range series.Points {
		key := point.Label
		if !point.Time.IsZero() {
			key = point.Time.Format("2006-01")
		}
		values[key] = point.Y
	}
	return values
}

func TestFromTable(t *testing.T) {
	rows := ledgerRows()
	t.Run("by month, split by account in name order", func(t *testing.T) {
		chart, err := FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Bars, X: "Date", Period: Month, Values: []string{"Amount"}, Split: "Account"})
		require.NoError(t, err)
		assert.Equal(t, Times, chart.X)
		assert.Equal(t, "Amount per Account by month", chart.Title)
		assert.Equal(t, "Amount", chart.YLabel)
		assert.Equal(t, "Date", chart.XLabel)
		require.Len(t, chart.Series, 3)
		assert.Equal(t, []string{"Bonus", "Pension", "Salary"}, []string{chart.Series[0].Name, chart.Series[1].Name, chart.Series[2].Name})
		assert.Equal(t, map[string]float64{"2026-01": 1500, "2026-03": 1200}, pointsOf(chart.Series[2]))
	})
	t.Run("several columns, no split", func(t *testing.T) {
		chart, err := FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Lines, X: "Account", Values: []string{"Hours", "Amount"}})
		require.NoError(t, err)
		assert.Equal(t, Categories, chart.X)
		require.Len(t, chart.Series, 2)
		assert.Equal(t, "Hours", chart.Series[0].Name, "the columns in the setup's order")
		assert.Equal(t, map[string]float64{"Salary": 22, "Pension": 2}, pointsOf(chart.Series[0]), "the posting with no hours is left out")
		assert.Equal(t, "Hours, Amount by Account", chart.Title)
	})
	t.Run("several columns split", func(t *testing.T) {
		chart, err := FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Bars, X: "Account", Values: []string{"Hours", "Amount"}, Split: "Company"})
		require.NoError(t, err)
		var names []string
		for _, series := range chart.Series {
			names = append(names, series.Name)
		}
		assert.Equal(t, []string{"Amount, C1", "Amount, C2", "Hours, C1", "Hours, C2"}, names)
	})
	t.Run("counted", func(t *testing.T) {
		chart, err := FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Bars, X: "Account", Combine: Count})
		require.NoError(t, err)
		require.Len(t, chart.Series, 1)
		assert.Equal(t, map[string]float64{"Salary": 3, "Pension": 1, "Bonus": 1}, pointsOf(chart.Series[0]))
		assert.Equal(t, "Count rows", chart.YLabel)
	})
	t.Run("averaged, least, most", func(t *testing.T) {
		for combine, want := range map[Combine]float64{Average: 900, Least: 500, Most: 1200} {
			chart, err := FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Bars, X: "Account", Values: []string{"Amount"}, Combine: combine})
			require.NoError(t, err)
			assert.Equal(t, want, pointsOf(chart.Series[0])["Salary"], combine.String())
		}
	})
	t.Run("only the places given", func(t *testing.T) {
		chart, err := FromTable(ledgerColumns, rows, []int{0, 3, 99}, Setup{Kind: Bars, X: "Account", Values: []string{"Amount"}})
		require.NoError(t, err)
		assert.Equal(t, map[string]float64{"Salary": 2200}, pointsOf(chart.Series[0]))
	})
	t.Run("a setup that doesn't fit", func(t *testing.T) {
		_, err := FromTable(ledgerColumns, rows, every(rows), Setup{Kind: Bars, X: "Gone", Values: []string{"Amount"}})
		assert.ErrorContains(t, err, `no column "Gone"`)
	})
}

func TestSetupCheck(t *testing.T) {
	tests := []struct {
		name  string
		setup Setup
		want  string
	}{
		{"fits", Setup{Kind: Bars, X: "Date", Values: []string{"Amount"}, Split: "Company"}, ""},
		{"counting needs no values", Setup{Kind: Lines, X: "Account", Combine: Count}, ""},
		{"a pie of one measure", Setup{Kind: Pie, X: "Account", Values: []string{"Amount"}}, ""},
		{"a pie of two measures", Setup{Kind: Pie, X: "Account", Values: []string{"Amount", "Hours"}}, "one measure's parts"},
		{"a donut split", Setup{Kind: Donut, X: "Account", Values: []string{"Amount"}, Split: "Company"}, "one measure's parts"},
		{"nothing along the bottom", Setup{Kind: Bars, Values: []string{"Amount"}}, "no column along the bottom"},
		{"x gone", Setup{Kind: Bars, X: "Gone", Values: []string{"Amount"}}, `no column "Gone"`},
		{"nothing measured", Setup{Kind: Bars, X: "Date"}, "no column to measure"},
		{"text measured", Setup{Kind: Bars, X: "Date", Values: []string{"Account"}}, "isn't a number column"},
		{"x measured", Setup{Kind: Bars, X: "Hours", Values: []string{"Hours"}}, "both run along the bottom and be measured"},
		{"split by a number", Setup{Kind: Bars, X: "Date", Values: []string{"Amount"}, Split: "Hours"}, "isn't a text or ID column"},
		{"split by x", Setup{Kind: Bars, X: "Account", Values: []string{"Amount"}, Split: "Account"}, "both run along the bottom and split"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.setup.Check(ledgerColumns)
			if test.want == "" {
				assert.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, test.want)
		})
	}
}

func TestGuess(t *testing.T) {
	assert.Equal(t, Setup{Kind: Bars, X: "Date", Period: Month, Values: []string{"Amount"}}, Guess(ledgerColumns), "a date, and the summed column")
	assert.Equal(t, Setup{Kind: Bars, X: "Name", Period: Month, Values: []string{"Age"}},
		Guess([]table.Column{{Name: "Name", Kind: table.Text}, {Name: "Age", Kind: table.Integer}}))
	assert.Equal(t, Setup{Kind: Bars, X: "Name", Period: Month, Combine: Count},
		Guess([]table.Column{{Name: "Name", Kind: table.Text}}), "nothing to measure: count")
}

func TestSetupJSON(t *testing.T) {
	setup := Setup{Kind: StackedBars, X: "Date", Period: Quarter, Values: []string{"Amount"}, Split: "Account", Combine: Average}
	data, err := json.Marshal(setup)
	require.NoError(t, err)
	assert.JSONEq(t, `{"kind":"stacked bars","x":"Date","period":"quarter","values":["Amount"],"split":"Account","combine":"average"}`, string(data))
	var read Setup
	require.NoError(t, json.Unmarshal(data, &read))
	assert.Equal(t, setup, read)
	assert.Error(t, json.Unmarshal([]byte(`{"kind":"radar"}`), &read))
	assert.Error(t, json.Unmarshal([]byte(`{"combine":"median"}`), &read))
	assert.Error(t, json.Unmarshal([]byte(`{"period":"fortnight"}`), &read))
	require.NoError(t, json.Unmarshal([]byte(`{"period":"week"}`), &read))
	assert.Equal(t, Week, read.Period)
}

func newDialog(t *testing.T) (*Dialog, *table.Table, *[]string) {
	t.Helper()
	view := newView(t, &look.Dark)
	source := table.New(view.kit, ledgerColumns)
	source.SetRows(ledgerRows())
	var said []string
	dialog := NewDialog(view.kit, source, DialogOptions{
		Done: func(message string, err error) {
			if err != nil {
				message = err.Error()
			}
			said = append(said, message)
		},
	})
	return dialog, source, &said
}

func TestDialogAsksFirst(t *testing.T) {
	dialog, _, _ := newDialog(t)
	var answered []Setup
	dialog.Options.Answered = func(setup Setup) { answered = append(answered, setup) }
	dialog.Open()
	require.True(t, dialog.Form().IsOpen(), "nobody has charted the table: ask")
	assert.False(t, dialog.IsOpen())
	assert.Equal(t, "Date", dialog.Form().Text(1), "the guess is filled in")
	require.True(t, dialog.Form().Submit())

	require.True(t, dialog.IsOpen())
	assert.Equal(t, "Amount by month", dialog.View().Chart().Title)
	require.NotNil(t, dialog.Last())
	assert.Equal(t, []Setup{*dialog.Last()}, answered)

	dialog.Close()
	dialog.Open()
	assert.True(t, dialog.IsOpen(), "answered once, it opens straight to the chart")
	assert.False(t, dialog.Form().IsOpen())

	dialog.OpenForm()
	assert.True(t, dialog.Form().IsOpen())
	assert.True(t, dialog.IsOpen(), "the chart stays under the form")
	dialog.Form().Close()
	assert.True(t, dialog.IsOpen(), "so cancelling goes back to it")
}

func TestDialogStartsFromTheDataSource(t *testing.T) {
	dialog, source, said := newDialog(t)
	initial := Setup{Kind: StackedBars, X: "Date", Values: []string{"Amount"}, Split: "Account"}
	dialog.SetInitial(&initial)
	source.Mark(0, true)
	source.Mark(1, true)
	dialog.Open()
	require.True(t, dialog.IsOpen())
	chart := dialog.View().Chart()
	assert.Equal(t, StackedBars, chart.Kind)
	require.Len(t, chart.Series, 1, "only the marked rows: two salary postings")
	assert.Equal(t, map[string]float64{"2026-01": 1500}, pointsOf(chart.Series[0]))

	last := Setup{Kind: Lines, X: "Account", Values: []string{"Amount"}}
	dialog.SetLast(&last)
	dialog.Open()
	assert.Equal(t, Lines, dialog.View().Chart().Kind, "the last answer goes before the data source's")

	gone := Setup{Kind: Lines, X: "Employee", Values: []string{"Amount"}}
	dialog.SetLast(&gone)
	dialog.Close()
	dialog.Open()
	assert.False(t, dialog.IsOpen())
	assert.True(t, dialog.Form().IsOpen(), "an answer that no longer fits asks again")
	require.Len(t, *said, 1)
	assert.Contains(t, (*said)[0], `no column "Employee"`)
	assert.Equal(t, "Amount", dialog.Form().Text(3), "what still fits is kept")
}

func TestDialogFormChecks(t *testing.T) {
	dialog, _, _ := newDialog(t)
	same := Setup{Kind: Bars, X: "Account", Values: []string{"Amount"}, Split: "Account"}
	dialog.SetLast(&same)
	dialog.OpenForm()
	assert.False(t, dialog.Form().Submit())
	assert.Equal(t, "It runs along the bottom already", dialog.Form().Problem(4))
}

func TestDialogRenders(t *testing.T) {
	dialog, _, _ := newDialog(t)
	dialog.Open()
	require.True(t, dialog.Form().Submit())
	dialog.ui.Container.SetLocation(stdimage.Rect(0, 0, 800, 500))
	screen := ebiten.NewImage(800, 500)
	dialog.ui.Draw(screen)
}
