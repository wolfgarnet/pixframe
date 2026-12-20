package chart

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
)

const sold = "day,market,sold\n2026-11-01,North,4\n2026-12-02,South,6\n2026-12-03,North,5\n"

func buildChart(t *testing.T, options string) (*recipe.App, error) {
	t.Helper()
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Shop", "parts": [
		{"id": "sales", "kind": "`+source.Kind+`", "options": {"file": "sales.csv"}},
		{"id": "chart", "kind": "`+RecipeKind+`", "options": `+options+`}
	]}`), fstest.MapFS{"sales.csv": {Data: []byte(sold)}})
	require.NoError(t, err)
	return recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{source.Recipe(), Recipe()}, Folder: t.TempDir()})
}

func TestAChartOfASource(t *testing.T) {
	app, err := buildChart(t, `{"source": "sales", "kind": "stacked bars", "x": "day", "period": "month", "values": ["sold"], "split": "market", "title": "Sold"}`)
	require.NoError(t, err)
	shown, ok := SourcedOf(app.Part("chart"))
	require.True(t, ok)
	made := shown.View.Chart()
	assert.Equal(t, StackedBars, made.Kind)
	assert.Equal(t, "Sold", made.Title)
	assert.Len(t, made.Series, 2, "a series a market")
	assert.Contains(t, shown.Summary(), "Sold · ")

	shown.View.SetHidden(1, true)
	from, _ := source.Of(app.Part("sales"))
	require.NoError(t, from.Read())
	assert.True(t, shown.View.Hidden(1), "hidden still, when read again")

	guessed, err := buildChart(t, `{"source": "sales", "kind": "lines"}`)
	require.NoError(t, err)
	shown, _ = SourcedOf(guessed.Part("chart"))
	assert.Equal(t, Lines, shown.View.Chart().Kind, "the kind given, the rest chosen")
	assert.NotEmpty(t, shown.View.Chart().Series)

	wrong, err := buildChart(t, `{"source": "sales", "x": "week"}`)
	require.NoError(t, err)
	shown, _ = SourcedOf(wrong.Part("chart"))
	assert.Contains(t, shown.Summary(), "week")

	_, err = buildChart(t, `{"source": "sales", "kind": "radar"}`)
	assert.ErrorContains(t, err, "radar")
}
