package filter

import (
	"fmt"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/datepicker"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/widgets"
)

var columns = []table.Column{
	{Name: "Name", Kind: table.Text},
	{Name: "Team", Kind: table.Text},
	{Name: "Hours", Kind: table.Decimal},
	{Name: "Started", Kind: table.Date},
	{Name: "Employee", Kind: table.ID},
}

func day(value int) time.Time { return time.Date(2026, 1, value, 0, 0, 0, 0, time.UTC) }

// testDialog is a dialog over a table of four people in two teams, one in none.
func testDialog(t *testing.T) (*Dialog, *form.Modal, *table.Table) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	kit := widgets.Kit{Theme: &theme, Scale: 1, Text: &face}
	source := table.New(kit, columns)
	row := func(name string, team string, hours float64, started int, id string) table.Row {
		return table.Row{Cells: []table.Cell{table.TextCell(name), table.TextCell(team),
			table.DecimalCell(fmt.Sprintf("%.2f", hours), hours), table.DateCell(day(started)), table.TextCell(id)}}
	}
	source.SetRows([]table.Row{
		row("carl", "Blue", 7.5, 3, "e3"),
		row("Ada", "Red", 10, 1, "e1"),
		row("bea", "", 2.25, 2, "e2"),
		row("Dan", "Red", 12, 4, "e4"),
	})
	modal := form.New(kit)
	return NewDialog(modal, source), modal, source
}

func typeIn(modal *form.Modal, typed string) {
	for _, character := range typed {
		modal.Typed(character)
	}
}

func shownNames(source *table.Table) []string {
	var names []string
	for _, row := range source.Shown() {
		names = append(names, source.Rows()[row].Cells[0].Text)
	}
	return names
}

// The form has a field per column, by its kind and values: a checklist for a text column with few
// values, a range for numbers and dates, text to look for in the rest. It sets the table's column
// filters, and opens again from them.
func TestDialog(t *testing.T) {
	dialog, modal, source := testDialog(t)
	dialog.Open()
	assert.Equal(t, form.JoinPicked("Ada", "bea", "carl", "Dan"), modal.Text(0), "every value kept")
	assert.Equal(t, form.JoinPicked("(empty)", "Blue", "Red"), modal.Text(1))
	assert.Empty(t, modal.Text(2))

	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(modal, " ") // opens Team's list
	modal.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	typeIn(modal, " ") // leaves Blue out
	modal.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(modal, "..12")
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(modal, "2026-01-02..")
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(modal, "E")
	require.True(t, modal.Submit())
	assert.Equal(t, []string{"bea", "Dan"}, shownNames(source))
	assert.Equal(t, table.ColumnFilter{Exclude: []string{"Blue"}}, source.ColumnFilter(1))
	assert.Equal(t, table.ColumnFilter{}, source.ColumnFilter(0), "every value kept is no filter")

	dialog.Open()
	assert.Equal(t, form.JoinPicked("(empty)", "Red"), modal.Text(1))
	assert.Equal(t, "..12", modal.Text(2))
	assert.Equal(t, "2026-01-02..", modal.Text(3))
	assert.Equal(t, "E", modal.Text(4))
}

// An extra field of the app's own comes after the columns', from the filter as it is, and is given what
// was typed when the form is submitted.
func TestDialogExtras(t *testing.T) {
	dialog, modal, source := testDialog(t)
	near := "the office"
	var applied []string
	dialog.Extras = []Extra{{
		Field: func() form.Field { return form.Field{Name: "ignored", Label: "Near", Kind: form.Text, Value: near} },
		Apply: func(value string) {
			applied = append(applied, value)
			source.SetRowFilter(table.RowFilter{Name: "Near " + value, Keep: func(row int) bool { return row != 0 }})
		},
	}}
	dialog.Open()
	assert.Equal(t, "the office", modal.Text(5))
	for range 5 {
		modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	}
	typeIn(modal, " too")
	require.True(t, modal.Submit())
	assert.Equal(t, []string{"the office too"}, applied)
	assert.Equal(t, []string{"Ada", "bea", "Dan"}, shownNames(source))
}

// A range that can't be read is a problem on its field, and nothing is filtered.
func TestDialogChecksRanges(t *testing.T) {
	tests := []struct {
		name    string
		field   int
		typed   string
		problem string
	}{
		{"not a number", 2, "ten", "Numbers as 100..500"},
		{"most below least", 2, "10..2", "The most is less than the least"},
		{"not a day", 3, "2026-13-01", "Days as 2026-01-01..2026-03-31"},
		{"last before first", 3, "2026-01-03..2026-01-02", "The last day is before the first"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dialog, modal, source := testDialog(t)
			dialog.Open()
			for range test.field {
				modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
			}
			typeIn(modal, test.typed)
			assert.False(t, modal.Submit())
			assert.Equal(t, test.problem, modal.Problem(test.field))
			assert.Len(t, source.Shown(), 4)
		})
	}
}

// A single value is both ends of a range.
func TestDialogTakesASingleValue(t *testing.T) {
	dialog, modal, source := testDialog(t)
	dialog.Open()
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(modal, "10,00")
	require.True(t, modal.Submit())
	assert.Equal(t, []string{"Ada"}, shownNames(source))
}

// A value left out that the rows no longer have stays left out, so it stays hidden when it comes back.
func TestDialogKeepsValuesLeftOutThatAreGone(t *testing.T) {
	dialog, modal, source := testDialog(t)
	source.SetColumnFilter(1, table.ColumnFilter{Exclude: []string{"Green", "Blue"}})
	dialog.Open()
	require.True(t, modal.Submit())
	assert.Equal(t, []string{"Green", "Blue"}, source.ColumnFilter(1).Exclude)
}

// A text column with more values than MostChoices is filtered by text it contains.
func TestDialogManyValues(t *testing.T) {
	dialog, modal, source := testDialog(t)
	var rows []table.Row
	for index := range MostChoices + 1 {
		rows = append(rows, table.Row{Cells: []table.Cell{table.TextCell(fmt.Sprint("person ", index))}})
	}
	source.SetRows(rows)
	dialog.Open()
	typeIn(modal, "1")
	require.True(t, modal.Submit())
	assert.Equal(t, []string{"person 1", "person 10", "person 11", "person 12"}, shownNames(source))
}

// A date column's field opens a range calendar; the range picked filters
// the rows, and an open end is still typed.
func TestADateColumnsCalendar(t *testing.T) {
	dialog, modal, source := testDialog(t)
	dialog.Open()
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	require.Equal(t, 3, modal.Focused(), "on Started")
	modal.Key(ebiten.KeyArrowDown, pixframe.Modifiers{Alt: true})
	picker := modal.DatePicker()
	require.True(t, picker.IsOpen())
	assert.Equal(t, datepicker.Range, picker.Options().Mode)
	picker.Pick(datepicker.On(2026, time.January, 2))
	picker.Pick(datepicker.On(2026, time.January, 3))
	picker.Confirm()
	assert.Equal(t, "2026-01-02..2026-01-03", modal.Text(3))
	modal.Submit()
	assert.ElementsMatch(t, []string{"bea", "carl"}, shownNames(source))

	dialog.Open()
	for range 3 {
		modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	}
	modal.OpenCalendar(3)
	first, last := picker.Range()
	assert.Equal(t, datepicker.On(2026, time.January, 2), first, "on the range the filter has")
	assert.Equal(t, datepicker.On(2026, time.January, 3), last)
	picker.Close()
}
