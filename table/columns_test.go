package table

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

func TestColumnsAsJSON(t *testing.T) {
	var columns []Column
	require.NoError(t, json.Unmarshal([]byte(`[{"name": "fruit"}, {"name": "kilos", "kind": "decimal", "sum": true}]`), &columns))
	assert.Equal(t, []Column{{Name: "fruit"}, {Name: "kilos", Kind: Decimal, Sum: true}}, columns)
	data, err := json.Marshal(Column{Name: "day", Kind: Date, Link: "day"})
	require.NoError(t, err)
	assert.JSONEq(t, `{"name": "day", "kind": "date", "link": "day"}`, string(data))
	assert.Error(t, json.Unmarshal([]byte(`[{"name": "x", "kind": "money"}]`), &columns))
	assert.Equal(t, "id", ID.String())
}

func TestSetColumnsKeepsWhatIsByName(t *testing.T) {
	table := New(widgets.Kit{Theme: &look.Dark, Scale: 1, Clipboard: &recorder{}}, []Column{{Name: "fruit"}, {Name: "market"}, {Name: "kilos", Kind: Decimal}})
	table.SetRows([]Row{{Cells: []Cell{TextCell("apple"), TextCell("North"), DecimalCell("2.5", 2.5)}}})
	table.SortBy(2, true)
	table.GroupBy(1)
	table.SetColumnWidth(0, 20)
	table.SetFilter("app")

	table.SetColumns([]Column{{Name: "kilos", Kind: Decimal}, {Name: "fruit"}, {Name: "price", Kind: Decimal}})
	assert.Empty(t, table.Rows(), "the rows go")
	column, descending := table.Sorting()
	assert.Equal(t, 0, column, "the sort follows its column")
	assert.True(t, descending)
	assert.Equal(t, -1, table.Grouping(), "the group's column is gone")
	width, ok := table.ColumnWidth(1)
	assert.True(t, ok)
	assert.Equal(t, 20, width)
	assert.Equal(t, "app", table.Filter())
	assert.Len(t, table.Columns(), 3)
}
