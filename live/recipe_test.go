package live

import (
	"encoding/json"
	"testing"
	"testing/fstest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
)

func buildLive(t *testing.T, options string) (*recipe.App, error) {
	t.Helper()
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Load", "parts": [
		{"id": "events", "kind": "`+source.Kind+`", "options": {"file": "events"}},
		{"id": "vmstat", "kind": "`+source.Kind+`", "options": {"file": "vmstat", "format": "fields", "skip": 1}},
		{"id": "graph", "kind": "`+RecipeKind+`", "options": `+options+`}
	]}`), fstest.MapFS{
		"events": {Data: []byte("{\"kind\": \"start\"}\n{\"kind\": \"stop\"}\n{\"kind\": \"start\"}\n")},
		"vmstat": {Data: []byte("procs ---cpu---\n r us sy\n 1 12 3\n 0 20 5\n")},
	})
	require.NoError(t, err)
	return recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{source.Recipe(), Recipe()}, Folder: t.TempDir()})
}

func TestALiveGraphOfASource(t *testing.T) {
	app, err := buildLive(t, `{"source": "events", "series": "kind", "kind": "bars", "span": "5m", "title": "Events"}`)
	require.NoError(t, err)
	shown, ok := SourcedOf(app.Part("graph"))
	require.True(t, ok)
	assert.Equal(t, Bars, shown.View.Kind())
	assert.Equal(t, 5*time.Minute, shown.View.Span())
	now := shown.Counts.Now()
	assert.Equal(t, map[string]float64{"start": 2, "stop": 1}, shown.Counts.Totals(now.Add(-time.Minute), now.Add(time.Second)))

	app, err = buildLive(t, `{"source": "vmstat", "values": ["us", "sy"], "kind": "area"}`)
	require.NoError(t, err)
	shown, _ = SourcedOf(app.Part("graph"))
	now = shown.Counts.Now()
	assert.Equal(t, map[string]float64{"us": 32, "sy": 8}, shown.Counts.Totals(now.Add(-time.Minute), now.Add(time.Second)))
	assert.Equal(t, []string{"us", "sy"}, shown.Counts.Names())
}

func TestLiveOptionsChecked(t *testing.T) {
	_, err := buildLive(t, `{"source": "events", "span": "soon"}`)
	assert.ErrorContains(t, err, "span")
	_, err = buildLive(t, `{"source": "events", "keep": "-1h"}`)
	assert.ErrorContains(t, err, "keep: not more than zero")
	_, err = buildLive(t, `{"source": "events", "kind": "pie"}`)
	assert.ErrorContains(t, err, `"pie" is no kind of graph`)
	data, err := json.Marshal(Area)
	require.NoError(t, err)
	assert.Equal(t, `"area"`, string(data))
}
