package units

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe/syntax"
)

func TestAround(t *testing.T) {
	goSource := "package a\n\nimport \"fmt\"\n\n// Say says.\nfunc Say() {\n\tfmt.Println()\n\tfmt.Println()\n}\n\nvar limit = 1\n"
	jsonSource := "{\n  \"a\": {\n    \"b\": [\n      1,\n      2\n    ]\n  }\n}\n"
	scriptSource := "function outer() {\n  const inner = () => {\n    one();\n    two();\n  };\n}\n"
	yamlSource := "top:\n  middle:\n    one: 1\n    two: 2\n\nother: 3\n"
	tests := []struct {
		name   string
		way    Way
		source string
		limits Limits
		first  int
		last   int
		want   []Span
		whole  bool
	}{
		{name: "a Go function with its comment", way: Go, source: goSource, first: 6, last: 6, want: []Span{{4, 8}}, whole: true},
		{name: "a Go function too long, its first and last line", way: Go, source: goSource, limits: Limits{Go: 3}, first: 6, last: 6, want: []Span{{4, 4}, {8, 8}}},
		{name: "lines over two declarations", way: Go, source: goSource, first: 7, last: 10, want: []Span{{4, 8}, {10, 10}}, whole: true},
		{name: "between declarations", way: Go, source: goSource, first: 3, last: 3},
		{name: "JSON widened while it fits", way: JSON, source: jsonSource, limits: Limits{JSON: 6}, first: 3, last: 3, want: []Span{{1, 6}}, whole: true},
		{name: "JSON too long, its opening line", way: JSON, source: jsonSource, limits: Limits{JSON: 2}, first: 3, last: 3, want: []Span{{2, 2}}},
		{name: "a script widened while it fits", way: Script, source: scriptSource, first: 2, last: 2, want: []Span{{0, 5}}, whole: true},
		{name: "a script under the line of what holds it", way: Script, source: scriptSource, limits: Limits{Brackets: 4}, first: 2, last: 2, want: []Span{{1, 4}, {0, 0}}, whole: true},
		{name: "an indented block", way: Indentation, source: yamlSource, first: 2, last: 3, want: []Span{{1, 3}}, whole: true},
		{name: "a block too long, its header", way: Indentation, source: yamlSource, limits: Limits{Indentation: 2}, first: 2, last: 2, want: []Span{{1, 1}}},
		{name: "the top level", way: Indentation, source: yamlSource, first: 5, last: 5},
		{name: "past the end", way: Indentation, source: yamlSource, first: 50, last: 51},
		{name: "brackets that don't balance, by indentation", way: JSON, source: "{\n  a\n", first: 1, last: 1, want: []Span{{0, 1}}, whole: true},
		{name: "a way not known", way: "lines", source: yamlSource, first: 2, last: 2},
		{name: "nothing to read", way: Go, source: "", first: 0, last: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spans, whole := NewFinder(test.way, test.source, test.limits).Around(test.first, test.last)
			assert.Equal(t, test.want, spans)
			assert.Equal(t, test.whole, whole)
		})
	}
}

func TestWayFor(t *testing.T) {
	assert.Equal(t, ScriptJSX, WayFor("typescript", "App.tsx"))
	assert.Equal(t, Script, WayFor("typescript", "a.foo"))
	assert.Equal(t, Go, WayFor(syntax.Go, "a.tmpl"))
	assert.Equal(t, Indentation, WayFor("html", "a.tmpl"))
	assert.Equal(t, JSON, WayOf("notes", `{"a": 1}`), "told by its content")
}

func TestEnclosingBy(t *testing.T) {
	source := strings.Join([]string{"function a() {", "  b();", "}"}, "\n")
	unit, ok := EnclosingBy(Script, source, 1, 4)
	assert.True(t, ok)
	assert.Equal(t, Unit{First: 0, Last: 2, Name: "function a"}, unit)
	_, ok = EnclosingBy("lines", source, 1, 4)
	assert.False(t, ok, "a way not known finds none")
}
