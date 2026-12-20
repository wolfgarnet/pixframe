package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/recipe"
)

// root is pixframe's source: this test's module.
func root(t *testing.T) string {
	t.Helper()
	folder, err := filepath.Abs("../..")
	require.NoError(t, err)
	return folder
}

func TestParseGoMod(t *testing.T) {
	goVersion, replaces := parseGoMod(`module github.com/wolfgarnet/pixframe

go 1.26.0 // the version

require example.com/other v1.0.0

replace github.com/ebitenui/ebitenui => github.com/wolfgarnet/ebitenui v0.7.3-fork

replace (
	example.com/local => ../local
	example.com/here => ./here
	// a comment
)
`, "/src/pixframe")
	assert.Equal(t, "1.26.0", goVersion)
	assert.Equal(t, []string{
		"github.com/ebitenui/ebitenui => github.com/wolfgarnet/ebitenui v0.7.3-fork",
		"example.com/local => " + filepath.Join("/src/pixframe", "../local"),
		"example.com/here => " + filepath.Join("/src/pixframe", "./here"),
	}, replaces)
}

func TestKindFunction(t *testing.T) {
	cases := map[string][2]string{
		"github.com/wolfgarnet/pixframe/imagefs/browser": {"github.com/wolfgarnet/pixframe/imagefs/browser", "Recipe"},
		"example.com/parts/hello#loud":                   {"example.com/parts/hello", "RecipeLoud"},
	}
	for kind, want := range cases {
		pkg, function := kindFunction(kind)
		assert.Equal(t, want, [2]string{pkg, function}, kind)
	}
}

func TestTheModuleWritten(t *testing.T) {
	made := recipe.Recipe{ID: "com.example.hello", Name: "Hello there!", Icon: "./art/icon.png",
		Modules: map[string]string{"example.com/parts": "v0.1.0"},
		Parts: []recipe.PartEntry{
			{ID: "a", Kind: "example.com/parts/hello#loud"},
			{ID: "b", Kind: "example.com/parts/hello"},
			{ID: "c", Kind: "example.com/parts/hello"},
			{ID: "d", Kind: "github.com/wolfgarnet/pixframe/imagefs/browser"},
		}}
	assert.Equal(t, "hello-there", appName(made))
	assert.Equal(t, "app", appName(recipe.Recipe{Name: "!!"}))

	main := mainSource(made)
	assert.Contains(t, main, "//go:embed recipe.json art/icon.png\n")
	assert.Contains(t, main, "\tkind0 \"example.com/parts/hello\"\n\tkind1 \"github.com/wolfgarnet/pixframe/imagefs/browser\"\n")
	assert.Contains(t, main, "\t\tkind0.Recipe(),\n\t\tkind0.RecipeLoud(),\n\t\tkind1.Recipe(),\n")
	assert.Equal(t, 1, strings.Count(main, "kind0.Recipe()"), "a kind made once")

	built := plan{recipe: made, pixframe: source{folder: "/src/pixframe"}, replaces: map[string]string{"example.com/parts": "/src/parts", "example.com/extra": "/src/extra"}}
	assert.Equal(t, `module com.example.hello

go 1.26.0

require (
	example.com/extra v0.0.0-00010101000000-000000000000
	example.com/parts v0.1.0
	github.com/wolfgarnet/pixframe v0.0.0-00010101000000-000000000000
)

replace (
	github.com/wolfgarnet/pixframe => /src/pixframe
	github.com/ebitenui/ebitenui => github.com/wolfgarnet/ebitenui v1
	example.com/extra => /src/extra
	example.com/parts => /src/parts
)
`, goModSource(built, "1.26.0", []string{"github.com/ebitenui/ebitenui => github.com/wolfgarnet/ebitenui v1"}))

	built = plan{recipe: recipe.Recipe{ID: "a.b"}, pixframe: source{version: "v1.2.3"}}
	assert.Equal(t, "module a.b\n\ngo 1.26.0\n\nrequire (\n\tgithub.com/wolfgarnet/pixframe v1.2.3\n)\n", goModSource(built, "1.26.0", nil))
}

// run runs the tool's command line, and gives what it wrote.
func runTool(t *testing.T, arguments ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := command(arguments, &out)
	return out.String(), err
}

func TestCommands(t *testing.T) {
	images := filepath.Join(root(t), "recipes", "images", "recipe.json")
	out, err := runTool(t, "help")
	require.NoError(t, err)
	assert.Contains(t, out, "pixframe build")

	out, err = runTool(t, "kinds")
	require.NoError(t, err)
	assert.Contains(t, out, "github.com/wolfgarnet/pixframe/imagefs/browser\n")

	out, err = runTool(t, "check", images)
	require.NoError(t, err)
	assert.Contains(t, out, "fine")

	out, err = runTool(t, "describe", "-pixframe", root(t), "github.com/wolfgarnet/pixframe/imagefs/browser")
	require.NoError(t, err)
	assert.Contains(t, out, "engine.enabled")
	assert.Contains(t, out, "Enabled offers", "the field's comment")

	out, err = runTool(t, "schema", "-pixframe", root(t))
	require.NoError(t, err)
	var schema recipe.Schema
	require.NoError(t, json.Unmarshal([]byte(out), &schema))
	assert.Contains(t, schema.Properties["parts"].Items.Properties["kind"].Enum, "github.com/wolfgarnet/pixframe/imagefs/browser")
	assert.NotEmpty(t, schema.Properties["id"].Description, "the recipe's own fields described too")

	for _, broken := range [][]string{{"nothing"}, {"check"}, {"build", "a.json", "b.json"}, {"describe", "example.com/none"}, {"run", "-replace", "nofolder", "a.json"}} {
		_, err := runTool(t, broken...)
		assert.Error(t, err, broken)
	}
	bad := filepath.Join(t.TempDir(), "bad.json")
	require.NoError(t, os.WriteFile(bad, []byte(`{"recipe": 1, "id": "a.b", "name": "A", "parts": [{"id": "a", "kind": "github.com/wolfgarnet/pixframe/imagefs/browser", "options": {"sorce": "x"}}]}`), 0o644))
	_, err = runTool(t, "check", bad)
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown field "sorce"`)
}

// A recipe of another module's kinds is built into a program that runs
// on its own.
func TestBuildWithAnotherModulesKinds(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a program")
	}
	parts, err := filepath.Abs("testdata/parts")
	require.NoError(t, err)
	program := filepath.Join(t.TempDir(), executable("hello"))
	kept := filepath.Join(t.TempDir(), "module")
	out, err := runTool(t, "build", "-pixframe", root(t), "-replace", "example.com/parts="+parts, "-o", program, "-keep", kept, "testdata/hello.json")
	require.NoError(t, err)
	assert.Contains(t, out, "built "+program)
	assert.FileExists(t, filepath.Join(kept, "main.go"), "the module is kept")
	assert.FileExists(t, filepath.Join(kept, "go.sum"))

	checked, err := exec.Command(program, "-check").CombinedOutput()
	require.NoError(t, err, string(checked))
	written, err := exec.Command(program, "-schema").Output()
	require.NoError(t, err)
	assert.Contains(t, string(written), "example.com/parts/hello#loud")

	out, err = runTool(t, "describe", "-pixframe", root(t), "-replace", "example.com/parts="+parts, "testdata/hello.json")
	require.NoError(t, err)
	assert.Contains(t, out, "example.com/parts/hello\n")
	assert.Contains(t, out, `default "Hello"`)
	assert.Contains(t, out, "Greeting is what it says.")
}
