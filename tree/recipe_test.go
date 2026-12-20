package tree

import (
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
	"github.com/wolfgarnet/pixframe/table"
)

const disks = `{"blockdevices": [
	{"name": "sda", "size": 500, "children": [{"name": "sda1", "size": 100, "mountpoint": "/boot"}, {"name": "sda2", "size": 400, "mountpoint": "/"}]},
	{"name": "sdb", "size": 1000}
]}`

func TestATreeOfASource(t *testing.T) {
	folder := fstest.MapFS{"disks.json": {Data: []byte(disks)}}
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Disks", "parts": [
		{"id": "disks", "kind": "`+source.Kind+`", "options": {"file": "disks.json", "rows": "blockdevices"}},
		{"id": "tree", "kind": "`+RecipeKind+`", "options": {"source": "disks", "foldersFirst": true}}
	]}`), folder)
	require.NoError(t, err)
	app, err := recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{source.Recipe(), Recipe()}, Folder: t.TempDir()})
	require.NoError(t, err)
	shown, ok := SourcedOf(app.Part("tree"))
	require.True(t, ok)
	assert.Equal(t, []table.Column{{Name: "name"}, {Name: "size", Kind: table.Integer}, {Name: "mountpoint"}}, shown.Tree.Columns())
	require.Len(t, shown.Tree.Rows(), 2)
	first := shown.Tree.Rows()[0]
	assert.True(t, first.Folder)
	assert.Equal(t, "sda", first.Key)
	assert.Len(t, first.Children, 2)
	assert.Contains(t, shown.Summary(), "disks.json · 2 rows")

	shown.Tree.Open(first, true)
	shown.Tree.SortBy(1, true)
	from, _ := source.Of(app.Part("disks"))
	require.NoError(t, from.Read())
	again := shown.Tree.Rows()[0]
	assert.NotSame(t, first, again, "rows read again")
	assert.True(t, shown.Tree.Opened(shown.Tree.Find([]string{"sda"})), "kept open, by its key")
	column, descending := shown.Tree.Sorting()
	assert.Equal(t, 1, column)
	assert.True(t, descending)

	shown.Actions()[1].Run()
	assert.False(t, shown.Tree.Opened(shown.Tree.Find([]string{"sda"})))
}
