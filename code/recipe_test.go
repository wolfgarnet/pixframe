package code

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/recipe"
)

const twoFiles = `diff --git a/a.txt b/a.txt
--- a/a.txt
+++ b/a.txt
@@ -1,2 +1,2 @@
 same
-one
+two
diff --git a/b.txt b/b.txt
--- a/b.txt
+++ b/b.txt
@@ -1 +1,2 @@
 b
+more
`

// partOf makes the view from its options, as JSON, with a home folder of
// files.
func partOf(t *testing.T, options string) (recipe.Part, error) {
	t.Helper()
	parsed, err := recipe.Parse([]byte(`{"recipe": 1, "id": "a.b", "name": "Code", "parts": [
		{"id": "code", "kind": "`+Kind+`", "options": `+options+`}]}`), fstest.MapFS{})
	require.NoError(t, err)
	app, err := recipe.Build(parsed, recipe.Options{Kinds: []recipe.Kind{Recipe()}, Folder: t.TempDir()})
	if err != nil {
		return nil, err
	}
	return app.Part("code"), nil
}

func TestTheKind(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	write := func(name string, text string) {
		require.NoError(t, os.WriteFile(filepath.Join(home, name), []byte(text), 0o600))
	}
	write("a.go", "package a\n\nvar a = 1\n")
	write("was.go", "package a\n\nvar b = 1\n")
	write("two.diff", twoFiles)
	write("short.diff", "--- a/x\n+++ b/x\n@@ -9 +9 @@\n-a\n+b\n")
	write("empty.diff", "")

	tests := []struct {
		name    string
		options string
		summary string
		problem string
	}{
		{name: "a file", options: `{"file": "~/a.go"}`, summary: "a.go — 3 lines"},
		{name: "a file and what it was", options: `{"file": "~/a.go", "before": "~/was.go"}`, summary: "a.go — 1 change"},
		{name: "a diff, its first file", options: `{"diff": "~/two.diff"}`, summary: "a.txt — 1 change"},
		{name: "a diff, a file named", options: `{"diff": "~/two.diff", "show": "b.txt"}`, summary: "b.txt — 1 change"},
		{name: "a file the diff hasn't", options: `{"diff": "~/two.diff", "show": "c.txt"}`, problem: "doesn't change"},
		{name: "a diff that is short", options: `{"diff": "~/short.diff"}`, problem: "whole file"},
		{name: "a diff of nothing", options: `{"diff": "~/empty.diff"}`, problem: "changes no file"},
		{name: "nothing", options: `{}`, problem: "missing"},
		{name: "both", options: `{"file": "~/a.go", "diff": "~/two.diff"}`, problem: "not with"},
		{name: "a name of no diff", options: `{"file": "~/a.go", "show": "a"}`, problem: "show"},
		{name: "a file there isn't", options: `{"file": "~/no.go"}`, problem: "no.go"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			made, err := partOf(t, test.options)
			if test.problem != "" {
				require.ErrorContains(t, err, test.problem)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, test.summary, made.(*part).Summary())
		})
	}

	made, err := partOf(t, `{"file": "~/a.go", "before": "~/was.go", "split": true}`)
	require.NoError(t, err)
	shown := made.(*part)
	assert.True(t, shown.Split())
	shown.PickOn(1, 2, 2)
	assert.Equal(t, "a.go — lines 3 to 3 as it was", shown.Summary())
	data, err := json.Marshal(shown.State())
	require.NoError(t, err)
	assert.NoError(t, shown.SetState(data))
	assert.Error(t, shown.SetState([]byte(`[]`)))
	write("a.go", "package a\n\nvar b = 1\n")
	shown.Actions()[0].Run()
	assert.Zero(t, shown.Changes(), "read again")
	require.NoError(t, os.Remove(filepath.Join(home, "a.go")))
	assert.NotPanics(t, func() { shown.Actions()[0].Run() }, "what is shown stays")
	assert.Equal(t, 3, shown.Lines())
}

func writeFile(path string, text string) error { return os.WriteFile(path, []byte(text), 0o600) }
