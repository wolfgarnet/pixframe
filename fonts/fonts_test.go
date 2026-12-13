package fonts

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/wolfgarnet/pixframe/look"
)

func TestEveryStyleReads(t *testing.T) {
	for _, style := range []look.Style{0, look.Bold, look.Italic, look.Bold | look.Italic} {
		t.Run(look.FormatStyle(style), func(t *testing.T) {
			source, err := Source(style)
			require.NoError(t, err)
			assert.NotNil(t, source)
			face, err := Face(style, 14)
			require.NoError(t, err)
			assert.Equal(t, 14.0, face.Size)
		})
	}
	plain, _ := Source(0)
	bold, _ := Source(look.Bold)
	assert.NotSame(t, plain, bold, "each style its own")
}

func TestMissing(t *testing.T) {
	missing, err := Missing("ab √ ► ✓ ✓ ▸\n\t")
	require.NoError(t, err)
	assert.Equal(t, []rune{'✓', '▸'}, missing)
}

// Every character pixframe draws from its own code is in Go Mono: one
// that isn't shows as a box.
func TestCoreframeDrawsNoMissingCharacters(t *testing.T) {
	root := ".."
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		files := token.NewFileSet()
		parsedFile, err := parser.ParseFile(files, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(parsedFile, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || (literal.Kind != token.STRING && literal.Kind != token.CHAR) {
				return true
			}
			value := literal.Value
			if literal.Kind == token.STRING {
				value, err = strconv.Unquote(literal.Value)
			} else {
				var character rune
				character, _, _, err = strconv.UnquoteChar(literal.Value[1:len(literal.Value)-1], '\'')
				value = string(character)
			}
			require.NoError(t, err)
			missing, err := Missing(value)
			require.NoError(t, err)
			assert.Empty(t, missing, "%s: %q", files.Position(literal.Pos()), string(missing))
			return true
		})
		return nil
	})
	require.NoError(t, err)
}

func TestMissingFrom(t *testing.T) {
	missing, err := MissingFrom(goregular.TTF, "Side: Any ▼ ✓")
	require.NoError(t, err)
	assert.NotEmpty(t, missing, "Go's regular face lacks some symbols Go Mono has")
	_, err = MissingFrom([]byte("not a font"), "a")
	assert.Error(t, err)
}
