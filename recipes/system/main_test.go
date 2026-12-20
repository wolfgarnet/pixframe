package main

import (
	"os/exec"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/live"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
	"github.com/wolfgarnet/pixframe/table/sourced"
	"github.com/wolfgarnet/pixframe/tree"
)

// The app is made from its recipe alone, and shows what the machine's
// commands say.
func TestTheAppIsMadeFromItsRecipe(t *testing.T) {
	for _, command := range []string{"ps", "df", "lsblk", "vmstat"} {
		if _, err := exec.LookPath(command); err != nil {
			t.Skip("no " + command + ": the app's commands are Linux's")
		}
	}
	made, err := recipe.FromFiles(files)
	require.NoError(t, err)
	app, err := recipe.Build(made, recipe.Options{Kinds: kinds(), Folder: t.TempDir()})
	require.NoError(t, err)
	defer func() { require.NoError(t, app.Close()) }()

	var sources []*source.Source
	for _, id := range []string{"processes", "filesystems", "devices", "vmstat"} {
		from, ok := source.Of(app.Part(id))
		require.True(t, ok, id)
		sources = append(sources, from)
	}
	processes, _ := sourced.Of(app.Part("table"))
	space, _ := sourced.Of(app.Part("space"))
	disks, _ := tree.SourcedOf(app.Part("disks"))
	memory, _ := chart.SourcedOf(app.Part("memory"))
	load, _ := live.SourcedOf(app.Part("cpu"))
	read := func() bool {
		return len(processes.Table.Rows()) > 0 && len(space.Table.Rows()) > 0 && len(disks.Tree.Rows()) > 0 &&
			len(sources[3].Data().Records) > 0
	}
	for deadline := time.Now().Add(10 * time.Second); !read() && time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		for _, from := range sources {
			from.Poll()
		}
	}
	require.True(t, read(), "every source read")
	for _, from := range sources {
		assert.Empty(t, from.Problem(), from.Name())
	}
	assert.Equal(t, "CPU %", processes.Table.Columns()[2].Name)
	column, descending := processes.Table.Sorting()
	assert.Equal(t, 2, column, "the busiest first")
	assert.True(t, descending)
	assert.Equal(t, "Memory by user", memory.View.Chart().Title)
	assert.Equal(t, []string{"us", "sy", "wa"}, load.Counts.Names())
	assert.Contains(t, processes.Summary(), "ps · ")
}
