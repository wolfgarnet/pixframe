package sourced

import (
	"encoding/json"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
	"github.com/wolfgarnet/pixframe/table"
)

const sales = "day,market,sold\n2026-12-01,North,4\n2026-12-02,South,6\n2026-12-03,North,5\n"

func build(t *testing.T, folder string, parts string) (*recipe.App, error) {
	t.Helper()
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Shop", "parts": `+parts+`}`),
		fstest.MapFS{"sales.csv": {Data: []byte(sales)}})
	require.NoError(t, err)
	return recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{source.Recipe(), Recipe()}, Folder: folder})
}

const parts = `[
	{"id": "sales", "kind": "github.com/wolfgarnet/pixframe/source", "options": {"file": "sales.csv"}},
	{"id": "table", "kind": "github.com/wolfgarnet/pixframe/table/sourced",
	 "options": {"source": "sales", "sort": "-sold", "columns": [{"field": "market", "name": "Market"}, {"field": "sold", "sum": true}]}}
]`

func TestATableOfASource(t *testing.T) {
	folder := t.TempDir()
	app, err := build(t, folder, parts)
	require.NoError(t, err)
	shown, ok := Of(app.Part("table"))
	require.True(t, ok)
	assert.Equal(t, []table.Column{{Name: "Market"}, {Name: "sold", Kind: table.Integer, Sum: true}}, shown.Table.Columns())
	require.Len(t, shown.Table.Rows(), 3)
	column, descending := shown.Table.Sorting()
	assert.Equal(t, 1, column, "sorted as the options say")
	assert.True(t, descending)
	assert.Contains(t, shown.Summary(), "sales.csv · 3 rows · ")
	assert.Equal(t, "Export…", shown.Actions()[0].Name)

	shown.Table.SortBy(0, false)
	shown.Table.SetFilter("North")
	assert.Contains(t, shown.Summary(), "2 of 3 rows")
	require.NoError(t, app.Save())

	again, err := build(t, folder, parts)
	require.NoError(t, err)
	shown, _ = Of(again.Part("table"))
	column, descending = shown.Table.Sorting()
	assert.Equal(t, 0, column, "the user's sort kept, over the options'")
	assert.False(t, descending)
	assert.Equal(t, "North", shown.Table.Filter())
}

func TestAStateKeptUntilThereAreRows(t *testing.T) {
	from, err := source.New(source.Options{File: "sales.csv"}, fstest.MapFS{"sales.csv": {Data: []byte(sales)}})
	require.NoError(t, err)
	shown := &Sourced{Table: table.New(testKit(), nil), source: from}
	from.Watch(shown.show)
	state, err := json.Marshal(table.State{Sorts: []table.Sort{{Column: 2, Descending: true}}, Group: 1})
	require.NoError(t, err)
	require.NoError(t, shown.SetState(state))
	assert.Equal(t, table.State{Sorts: []table.Sort{{Column: 2, Descending: true}}, Group: 1}, shown.State(), "given back as it was")
	require.NoError(t, from.Read())
	assert.Equal(t, 1, shown.Table.Grouping())
	column, _ := shown.Table.Sorting()
	assert.Equal(t, 2, column)
}

func TestMistakesSaySo(t *testing.T) {
	tests := []struct {
		parts   string
		problem string
	}{
		{`[{"id": "t", "kind": "` + Kind + `", "options": {}}]`, "source: missing"},
		{`[{"id": "t", "kind": "` + Kind + `", "options": {"source": "s"}}]`, `no part "s"`},
		{`[{"id": "t", "kind": "` + Kind + `", "options": {"source": "s"}}, {"id": "s", "kind": "` + source.Kind + `", "options": {"file": "sales.csv"}}]`, "comes after this part"},
		{`[{"id": "s", "kind": "` + source.Kind + `", "options": {"file": "sales.csv"}}, {"id": "t", "kind": "` + Kind + `", "options": {"source": "s", "columns": [{"field": "a", "kind": "money"}]}}]`, `"money" is no kind`},
	}
	for _, test := range tests {
		t.Run(test.problem, func(t *testing.T) {
			_, err := build(t, t.TempDir(), test.parts)
			assert.ErrorContains(t, err, test.problem)
		})
	}
}
