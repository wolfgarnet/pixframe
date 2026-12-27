package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/graph"
	"github.com/wolfgarnet/pixframe/recipe"
)

// The app is made from its recipe alone, and shows the plan's steps as a
// graph, each after what it waits for.
func TestTheAppIsMadeFromItsRecipe(t *testing.T) {
	made, err := recipe.FromFiles(files)
	require.NoError(t, err)
	app, err := recipe.Build(made, recipe.Options{Kinds: kinds(), Folder: t.TempDir()})
	require.NoError(t, err)
	defer func() { require.NoError(t, app.Close()) }()
	assert.Equal(t, []string{"steps", "plan"}, app.Parts())

	plan, ok := graph.SourcedOf(app.Part("plan"))
	require.True(t, ok)
	require.Empty(t, plan.View.Problem())
	shown := plan.View.Graph()
	assert.Len(t, shown.Nodes, 12)
	assert.Len(t, shown.Edges, 13, "the first step waits for nothing")
	assert.NotEqual(t, shown.Nodes[0].Group, shown.Nodes[1].Group, "the surveyor's step and the architect's")
	laid := plan.View.Layout()
	layer := map[string]int{}
	for _, placed := range laid.Nodes {
		layer[placed.ID] = placed.Layer
	}
	assert.Equal(t, 0, layer["Survey the site"])
	assert.Less(t, layer["Lay foundations"], layer["Build walls"])
	assert.Less(t, layer["Plaster"], layer["Move in"])

	require.NoError(t, app.Window.Update())
	assert.Contains(t, app.Status.Left, "12 nodes, 13 edges")
}
