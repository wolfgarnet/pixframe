package syntax

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// kindsOf reads each span back as the text it covers, by what it shows as
// in a theme with only the first kinds: how code looked before the later
// kinds came. Spans that show as plain are left out.
func kindsOf(source string, spans [][]Span) []map[string]Kind {
	return readSpans(source, spans, func(span Span) (Kind, bool) { return span.Base, span.Base != Plain })
}

// newKindsOf reads each span back by its kind, for the later kinds only.
func newKindsOf(source string, spans [][]Span) []map[string]Kind {
	return readSpans(source, spans, func(span Span) (Kind, bool) { return span.Kind, span.Kind > Function })
}

func readSpans(source string, spans [][]Span, read func(span Span) (Kind, bool)) []map[string]Kind {
	lines := splitLines(source)
	result := make([]map[string]Kind, len(spans))
	for index, lineSpans := range spans {
		result[index] = map[string]Kind{}
		for _, span := range lineSpans {
			if kind, ok := read(span); ok {
				result[index][lines[index][span.Start:span.End]] = kind
			}
		}
	}
	return result
}

func TestLaterKinds(t *testing.T) {
	testCases := []struct {
		name     string
		source   string
		language Language
		want     []map[string]Kind
	}{
		{"go", "type Point struct{ x int }\nvar p = nil", Go, []map[string]Kind{
			{"Point": Type, "{": Punctuation, "}": Punctuation, "int": Type},
			{"=": Operator, "nil": Constant},
		}},
		{"json", `{"a": [true, null]}`, JSON, []map[string]Kind{
			{"{": Punctuation, ":": Punctuation, "[": Punctuation, ",": Punctuation, "]": Punctuation, "}": Punctuation, "true": Constant, "null": Constant},
		}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, newKindsOf(testCase.source, Highlight(testCase.source, testCase.language)))
		})
	}
	assert.Equal(t, Builtin, Fallback[Type], "every later kind has a fallback")
	for kind := Type; kind <= LastKind; kind++ {
		assert.Contains(t, Fallback, kind)
	}
}

func splitLines(source string) []string {
	var lines []string
	start := 0
	for index := 0; index < len(source); index++ {
		if source[index] == '\n' {
			lines = append(lines, source[start:index])
			start = index + 1
		}
	}
	return append(lines, source[start:])
}

func TestHighlight(t *testing.T) {
	testCases := []struct {
		name   string
		source string
		want   []map[string]Kind
	}{
		{
			name:   "keywords, builtins, calls, numbers",
			source: "func f() int { return len(x) + 42 }",
			want: []map[string]Kind{{
				"func": Keyword, "f": Function, "int": Builtin, "return": Keyword, "len": Builtin, "42": Number,
			}},
		},
		{
			name:   "line comment and string",
			source: "x := \"a // b\" // note",
			want:   []map[string]Kind{{`"a // b"`: String, "// note": Comment}},
		},
		{
			name:   "raw string across lines",
			source: "s := `one\ntwo`\nreturn",
			want:   []map[string]Kind{{"`one": String}, {"two`": String}, {"return": Keyword}},
		},
		{
			name:   "block comment across lines",
			source: "/* a\nb */ var",
			want:   []map[string]Kind{{"/* a": Comment}, {"b */": Comment, "var": Keyword}},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			spans := Highlight(testCase.source, Go)
			require.Len(t, spans, len(testCase.want))
			assert.Equal(t, testCase.want, kindsOf(testCase.source, spans))
		})
	}
}

func TestHighlightSurvivesBrokenSource(t *testing.T) {
	spans := Highlight("func (( \"unterminated\n}", Go)
	assert.Len(t, spans, 2)
}

func TestHighlightJSON(t *testing.T) {
	testCases := []struct {
		name   string
		source string
		want   []map[string]Kind
	}{
		{
			name:   "keys, strings, numbers, literals",
			source: `{"name": "box", "size": -1.5e3, "on": true, "off": false, "none": null}`,
			want: []map[string]Kind{{
				`"name"`: Function, `"box"`: String, `"size"`: Function, "-1.5e3": Number,
				`"on"`: Function, "true": Builtin, `"off"`: Function, "false": Builtin, `"none"`: Function, "null": Builtin,
			}},
		},
		{
			name:   "a key with space before its colon",
			source: "{\"a\"\n  : \"b\"}",
			want:   []map[string]Kind{{`"a"`: Function}, {`"b"`: String}},
		},
		{
			name:   "strings in arrays are values",
			source: `["a", "b:c"]`,
			want:   []map[string]Kind{{`"a"`: String, `"b:c"`: String}},
		},
		{
			name:   "escaped quotes stay in the string",
			source: `{"a": "say \"hi\""}`,
			want:   []map[string]Kind{{`"a"`: Function, `"say \"hi\""`: String}},
		},
		{
			name:   "comments",
			source: "// top\n{\"a\": 1 /* one\ntwo */}",
			want:   []map[string]Kind{{"// top": Comment}, {`"a"`: Function, "1": Number, "/* one": Comment}, {"two */": Comment}},
		},
		{
			name:   "an unterminated string ends at the line",
			source: "{\"a\": \"open\n\"b\": 2}",
			want:   []map[string]Kind{{`"a"`: Function, `"open`: String}, {`"b"`: Function, "2": Number}},
		},
		{
			name:   "other words are plain",
			source: `{"a": nope}`,
			want:   []map[string]Kind{{`"a"`: Function}},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			spans := Highlight(testCase.source, JSON)
			require.Len(t, spans, len(testCase.want))
			assert.Equal(t, testCase.want, kindsOf(testCase.source, spans))
		})
	}
}

func TestHighlightNone(t *testing.T) {
	spans := Highlight("func f()\nx", None)
	require.Len(t, spans, 2)
	assert.Empty(t, spans[0])
	assert.Empty(t, spans[1])
}

func TestGuess(t *testing.T) {
	testCases := []struct {
		name   string
		path   string
		source string
		want   Language
	}{
		{name: "go by extension", path: "a/b.go", source: "package b", want: Go},
		{name: "json by content", path: "level.pxlvl", source: `{"tiles": [1, 2]}`, want: JSON},
		{name: "json array", path: "list", source: " [1, 2] ", want: JSON},
		{name: "json by extension, broken or not", path: "x.json", source: `{"a": `, want: JSON},
		{name: "jsonc by extension", path: "wrangler.jsonc", source: "// c\n{}", want: JSON},
		{name: "invalid json without an extension", path: "data", source: `{"a": `, want: None},
		{name: "markdown link in a text file", path: "x.txt", source: "[link](url)", want: None},
		{name: "plain text", path: "x.txt", source: "hello", want: None},
		{name: "typescript", path: "src/a.ts", want: "typescript"},
		{name: "tsx", path: "src/App.tsx", want: "typescript"},
		{name: "yaml", path: ".github/workflows/ci.yml", want: "yaml"},
		{name: "a file name", path: "Dockerfile", want: "docker"},
		{name: "go module files are not another language", path: "go.mod", want: None},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Equal(t, testCase.want, Guess(testCase.path, testCase.source))
		})
	}
}
