package browser

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/recipe"
)

func browserAt(line int) code.State { return code.State{Line: line} }

func partOf(t *testing.T, options string) (*part, error) {
	t.Helper()
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Code", "parts": [
		{"id": "code", "kind": "`+Kind+`", "options": `+options+`}]}`), fstest.MapFS{})
	require.NoError(t, err)
	app, err := recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{Recipe()}, Folder: t.TempDir()})
	if err != nil {
		return nil, err
	}
	made, ok := app.Part("code").(*part)
	require.True(t, ok)
	if made.Browser.source != nil {
		wait(t, made.Browser)
	}
	return made, nil
}

func TestTheKind(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	write := func(name string, text string) {
		full := filepath.Join(home, name)
		require.NoError(t, os.MkdirAll(filepath.Dir(full), 0o700))
		require.NoError(t, os.WriteFile(full, []byte(text), 0o600))
	}
	write("app/a.go", farm)
	write("app/b/c.go", farm)
	write("other/README.md", "# Other\n")
	write("work.diff", "diff --git a/x/a.txt b/x/a.txt\n--- a/x/a.txt\n+++ b/x/a.txt\n@@ -1 +1 @@\n-one\n+two\n")

	tests := []struct {
		name    string
		options string
		summary string
		problem string
	}{
		{name: "a folder", options: `{"folder": "~/app"}`, summary: "a.go — 7 lines · 2 files"},
		{name: "some left out", options: `{"folder": "~/app", "ignore": ["b"], "width": 200}`, summary: "a.go — 7 lines · 1 file"},
		{name: "nothing yet", options: `{}`, summary: "0 files"},
		{name: "a diff", options: `{"diff": "~/work.diff", "split": true}`, summary: "1 file"},
		{name: "a folder there isn't", options: `{"folder": "~/none"}`, summary: "Listing the files: "},
		{name: "a diff there isn't", options: `{"diff": "~/none"}`, problem: "none"},
		{name: "both", options: `{"diff": "~/work.diff", "folder": "~/app"}`, problem: "not with"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			made, err := partOf(t, test.options)
			if test.problem != "" {
				require.ErrorContains(t, err, test.problem)
				return
			}
			require.NoError(t, err)
			assert.Contains(t, made.Summary(), test.summary)
		})
	}

	made, err := partOf(t, `{"folder": "~/app"}`)
	require.NoError(t, err)
	made.chosen = true
	made.open(filepath.Join(home, "other"))
	wait(t, made.Browser)
	assert.Equal(t, "README.md", made.Shown())
	data, err := json.Marshal(made.State())
	require.NoError(t, err)
	again, err := partOf(t, `{"folder": "~/app"}`)
	require.NoError(t, err)
	require.NoError(t, again.SetState(data))
	wait(t, again.Browser)
	assert.Equal(t, "README.md", again.Shown(), "the folder the user opened")
	assert.Error(t, again.SetState([]byte(`[]`)))
	assert.Equal(t, "Open a folder…", again.Actions()[0].Name)

	changed, err := partOf(t, `{"diff": "~/work.diff"}`)
	require.NoError(t, err)
	assert.True(t, changed.Show("x/a.txt"))
	assert.Equal(t, "Read again", changed.Actions()[0].Name)
	require.NoError(t, os.Remove(filepath.Join(home, "work.diff")))
	assert.NotPanics(t, func() { changed.Actions()[0].Run() }, "what is shown stays")
	assert.Equal(t, 1, changed.View.Changes())
	shown, ok := Of(changed)
	assert.True(t, ok)
	assert.Same(t, changed.Browser, shown)
}
