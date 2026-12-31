package units

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const goSource = `package sample

import "fmt"

// Pull is a pull request.
type Pull struct {
	Number int
}

const (
	a = 1
	b = 2
)

type (
	First  int
	Second string
)

var fields = "x"

// fetch gets it.
func fetch(number int) error {
	inner := func() {
		fmt.Println(number)
	}
	inner()
	return nil
}

func (worktree *Worktree) Prepare(commit string) error {
	return nil
}

func (list List[T]) Len() int { return 0 }
`

func TestEnclosingGo(t *testing.T) {
	tests := []struct {
		name string
		line int
		want Unit
		ok   bool
	}{
		{"package clause", 0, Unit{}, false},
		{"import", 2, Unit{}, false},
		{"doc comment belongs to its type", 4, Unit{First: 4, Last: 7, Name: "type Pull"}, true},
		{"inside a type", 6, Unit{First: 4, Last: 7, Name: "type Pull"}, true},
		{"const group is one unit", 10, Unit{First: 9, Last: 12, Name: "const (…)"}, true},
		{"a type in a group is its own", 16, Unit{First: 16, Last: 16, Name: "type Second"}, true},
		{"single var", 19, Unit{First: 19, Last: 19, Name: "var fields"}, true},
		{"a function literal counts as its function", 23, Unit{First: 21, Last: 28, Name: "func fetch"}, true},
		{"blank line between declarations", 20, Unit{}, false},
		{"method", 31, Unit{First: 30, Last: 32, Name: "method (*Worktree) Prepare"}, true},
		{"generic receiver", 34, Unit{First: 34, Last: 34, Name: "method (List[T]) Len"}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			unit, ok := Enclosing("a.go", goSource, test.line, 4)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, unit)
		})
	}
}

func TestEnclosingGoWithSyntaxErrors(t *testing.T) {
	source := "package sample\n\nfunc good() {\n\treturn\n}\n\nfunc broken( {\n"
	unit, ok := Enclosing("a.go", source, 3, 4)
	assert.True(t, ok, "what parses is still found")
	assert.Equal(t, "func good", unit.Name)
}

const jsonSource = `{
  "name": "x",
  "scripts": {
    "test": "go test",
    "build": "go build"
  },
  "items": [
    {"id": 1},
    {
      "id": 2
    }
  ]
}`

func TestEnclosingJSON(t *testing.T) {
	tests := []struct {
		name string
		line int
		want Unit
	}{
		{"top level", 1, Unit{First: 0, Last: 12, Name: "the top-level object"}},
		{"an object by its key", 3, Unit{First: 2, Last: 5, Name: "scripts"}},
		{"an array", 7, Unit{First: 7, Last: 7, Name: "items[0]"}},
		{"an element of an array", 9, Unit{First: 8, Last: 10, Name: "items[1]"}},
		{"the array itself", 11, Unit{First: 6, Last: 11, Name: "items"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			unit, ok := Enclosing("a.json", jsonSource, test.line, 4)
			assert.True(t, ok)
			assert.Equal(t, test.want, unit)
		})
	}
}

func TestEnclosingJSONNested(t *testing.T) {
	source := "{\"a\": {\"b\": [\n  {\"c\": {\n    \"d\": 1\n  }}\n]}}"
	unit, ok := Enclosing("a.json", source, 2, 4)
	assert.True(t, ok)
	assert.Equal(t, "a.b[0].c", unit.Name)
}

const blockSource = `import os

def fetch(number):
    if number:
        return os.getenv("X")
    return None

top = 1
`

func TestEnclosingBlock(t *testing.T) {
	tests := []struct {
		name string
		line int
		want Unit
		ok   bool
	}{
		{"a header is its own block", 2, Unit{First: 2, Last: 5, Name: "def fetch(number):"}, true},
		{"inside the inner block", 4, Unit{First: 3, Last: 4, Name: "if number:"}, true},
		{"a line in the function", 5, Unit{First: 2, Last: 5, Name: "def fetch(number):"}, true},
		{"top level, nothing under it", 7, Unit{}, false},
		{"blank line", 1, Unit{}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			unit, ok := EnclosingBy(Indentation, blockSource, test.line, 4)
			assert.Equal(t, test.ok, ok)
			assert.Equal(t, test.want, unit)
		})
	}
}

func TestEnclosingNames(t *testing.T) {
	source := "section:\n  " + "a very long line that goes on and on past forty characters:\n    x\n"
	unit, ok := EnclosingBy(Indentation, source, 1, 4)
	assert.True(t, ok)
	assert.Equal(t, "a very long line that goes on and on pa…", unit.Name, "cut at 40")

}

func TestOutline(t *testing.T) {
	names := func(name string, source string) []string {
		var found []string
		for _, each := range Outline(name, source) {
			found = append(found, each.Name)
		}
		return found
	}
	assert.Equal(t, []string{"type Pull", "const (…)", "type First", "type Second", "var fields", "func fetch", "method (*Worktree) Prepare", "method (List[T]) Len"}, names("a.go", goSource))
	assert.Equal(t, []string{"class Clock", "method tick", "function start"}, names("a.ts", "class Clock {\n  tick() {\n    const inner = 1\n  }\n}\n\nexport function start() {\n  return 1\n}\n"))
	assert.Equal(t, []string{".a, .b", "p"}, names("a.css", ".a,\n.b {\n  color: red;\n}\np {\n  margin: 0;\n}\n"))
	assert.Empty(t, names("a.yaml", "a:\n  b: 1\n"))
	assert.Empty(t, names("a.go", ""))
}

func TestOutlines(t *testing.T) {
	for name, want := range map[string]bool{"a.go": true, "a.ts": true, "a.tsx": true, "a.mjs": true, "a.scss": true, "a.less": false, "a.md": false, "a.py": true, "Makefile": false, "a.json": false} {
		assert.Equal(t, want, Outlines(name), name)
	}
}
