package coreframe

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// module is the module this repository builds. coreframe sits inside it
// for now, but must stand alone, so it may import only itself from it.
const module = "github.com/wolfgarnet/goreview"

// TestStandsAlone fails when a file under coreframe imports a package of
// the module outside coreframe. Direct imports are enough to check: a
// package outside coreframe can only be reached through one.
func TestStandsAlone(t *testing.T) {
	files := token.NewFileSet()
	checked := 0
	err := filepath.WalkDir(".", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		parsed, err := parser.ParseFile(files, path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		checked++
		for _, spec := range parsed.Imports {
			imported, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				return err
			}
			inModule := imported == module || strings.HasPrefix(imported, module+"/")
			inFramework := imported == module+"/coreframe" || strings.HasPrefix(imported, module+"/coreframe/")
			assert.False(t, inModule && !inFramework, "%s imports %s", path, imported)
		}
		return nil
	})
	require.NoError(t, err)
	assert.Greater(t, checked, 1, "no files found to check")
}
