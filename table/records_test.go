package table

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

func TestGuessKind(t *testing.T) {
	tests := []struct {
		name   string
		values []any
		kind   Kind
	}{
		{"whole numbers", []any{"1", json.Number("20"), nil, ""}, Integer},
		{"numbers", []any{"1", "2.5", float64(3)}, Decimal},
		{"days", []any{"2026-12-20", "2027-01-01"}, Date},
		{"moments", []any{"2026-12-20T09:00:00Z", "2026-12-20 10:00:00"}, Time},
		{"text among numbers", []any{"1", "many"}, Text},
		{"truths", []any{true, false}, Text},
		{"nothing", []any{nil, ""}, Text},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var records []map[string]any
			for _, value := range test.values {
				records = append(records, map[string]any{"value": value})
			}
			assert.Equal(t, test.kind, GuessKind(records, "value"))
		})
	}
}

func TestColumnsAndRowsOfRecords(t *testing.T) {
	records := []map[string]any{
		{"fruit": "apple", "kilos": json.Number("2.50"), "day": "2026-12-20", "tags": []any{"red"}},
		{"fruit": "pear", "kilos": "1"},
	}
	columns, fields, err := ColumnsOf(nil, []string{"fruit", "kilos", "day", "tags"}, records)
	require.NoError(t, err)
	assert.Equal(t, []Column{{Name: "fruit"}, {Name: "kilos", Kind: Decimal}, {Name: "day", Kind: Date}, {Name: "tags"}}, columns)
	rows := RowsOf(columns, fields, records)
	assert.Equal(t, Cell{Text: "2.50", Number: 2.5}, rows[0].Cells[1], "written as it was")
	assert.Equal(t, time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC), rows[0].Cells[2].Time)
	assert.Equal(t, `["red"]`, rows[0].Cells[3].Text)
	assert.Equal(t, Cell{}, rows[1].Cells[2], "missing is empty")

	columns, fields, err = ColumnsOf([]Field{{Field: "kilos", Name: "Kilos", Kind: "float", Sum: true}, {Field: "fruit"}}, nil, records)
	require.NoError(t, err)
	assert.Equal(t, []Column{{Name: "Kilos", Kind: Float, Sum: true}, {Name: "fruit"}}, columns)
	assert.Equal(t, []string{"kilos", "fruit"}, fields)
	_, _, err = ColumnsOf([]Field{{Field: "a", Kind: "money"}}, nil, records)
	assert.ErrorContains(t, err, "columns[0]")
	_, _, err = ColumnsOf([]Field{{Name: "A"}}, nil, records)
	assert.ErrorContains(t, err, "field missing")
}

func TestReplaceRowsKeepsThePlace(t *testing.T) {
	shown := New(widgets.Kit{Theme: &look.Dark, Scale: 1, Clipboard: &recorder{}}, []Column{{Name: "pid"}, {Name: "cpu", Kind: Decimal}})
	rows := func(cpu string) []Row {
		var made []Row
		for _, pid := range []string{"1", "2", "3", "4"} {
			made = append(made, Row{Cells: []Cell{TextCell(pid), DecimalCell(cpu, 0)}})
		}
		return made
	}
	shown.SetRows(rows("0.1"))
	shown.Mark(2, true)
	shown.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	shown.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	before := shown.Cursor()
	shown.ReplaceRows(rows("0.2"))
	assert.Equal(t, before, shown.Cursor(), "the cursor stays")
	assert.Equal(t, []int{2}, shown.Marked(), "the mark stays with its row")
	assert.Equal(t, "0.2", shown.Rows()[0].Cells[1].Text)
}
