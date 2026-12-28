package syntax

import (
	"strings"
	"testing"

	"github.com/alecthomas/chroma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLookup(t *testing.T) {
	testCases := []struct {
		name string
		want Language
		ok   bool
	}{
		{name: "go", want: Go, ok: true},
		{name: "json", want: JSON, ok: true},
		{name: "typescript", want: "typescript", ok: true},
		{name: "TypeScript", want: "typescript", ok: true},
		{name: "ts", want: "typescript", ok: true},
		{name: "yaml", want: "yaml", ok: true},
		{name: "yml", want: "yaml", ok: true},
		{name: "sh", want: "bash", ok: true},
		{name: " python ", want: "python", ok: true},
		{name: "indentation"},
		{name: "lines"},
		{name: "klingon"},
		{name: ""},
		{name: "plaintext"},
		{name: "*.ts"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			language, ok := Lookup(testCase.name)
			assert.Equal(t, testCase.ok, ok)
			assert.Equal(t, testCase.want, language)
		})
	}
}

func TestLookupRoundTrips(t *testing.T) {
	// A language is saved by its name, and coloured by looking the name up.
	for _, name := range []string{"typescript", "yaml", "bash", "css", "html", "markdown", "docker", "react", "xml"} {
		language, ok := Lookup(name)
		require.True(t, ok, name)
		again, ok := Lookup(string(language))
		assert.True(t, ok, name)
		assert.Equal(t, language, again, name)
	}
}

func TestHighlightTypeScript(t *testing.T) {
	source := strings.Join([]string{
		"// a box",
		"export const Box = (props: Props): number => {",
		"  const text = `sum ${1 + 2}`;",
		"  return <a href={to} className=\"x\">{text}</a>;",
		"};",
	}, "\n")
	spans := Highlight(source, "typescript")
	require.Len(t, spans, 5)
	got := kindsOf(source, spans)
	assert.Equal(t, Comment, got[0]["// a box"])
	assert.Equal(t, Keyword, got[1]["export"])
	assert.Equal(t, Keyword, got[1]["const"])
	assert.Equal(t, Builtin, got[1]["number"])
	assert.Equal(t, String, got[2]["`sum "])
	assert.Equal(t, Number, got[2]["1"])
	assert.Equal(t, Keyword, got[3]["return"])
	assert.Equal(t, Function, got[3]["a"], "a JSX tag")
	assert.Equal(t, Function, got[3]["href"], "a JSX attribute")
	assert.Equal(t, String, got[3][`"x"`])
}

func TestHighlightKeepsOffsets(t *testing.T) {
	testCases := []struct {
		name   string
		source string
		line   int
		want   string
	}{
		{name: "carriage returns", source: "a: 1\r\nkey: \"two\"\r\n", line: 1, want: `"two"`},
		{name: "multibyte runes before", source: "# æøå\nname: \"x\"", line: 1, want: `"x"`},
		{name: "no final newline", source: "a: \"end\"", line: 0, want: `"end"`},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			spans := Highlight(testCase.source, "yaml")
			assert.Equal(t, String, kindsOf(testCase.source, spans)[testCase.line][testCase.want])
		})
	}
}

func TestHighlightSkipsBrokenUTF8(t *testing.T) {
	spans := Highlight("a: \"\xff\"\nb: 2", "yaml")
	require.Len(t, spans, 2)
	assert.Empty(t, spans[0])
	assert.Empty(t, spans[1])
}

func TestKindOf(t *testing.T) {
	testCases := []struct {
		token chroma.TokenType
		want  Kind
		// base is how it was coloured before its kind came.
		base Kind
	}{
		{chroma.Keyword, Keyword, Keyword},
		{chroma.KeywordReserved, Keyword, Keyword},
		{chroma.KeywordType, Type, Builtin},
		{chroma.KeywordConstant, Constant, Builtin},
		{chroma.NameBuiltin, Builtin, Builtin},
		{chroma.NameFunction, Function, Function},
		{chroma.NameTag, Tag, Function},
		{chroma.NameAttribute, Attribute, Function},
		{chroma.NameDecorator, Decorator, Function},
		{chroma.NameClass, Type, Plain},
		{chroma.NameConstant, Constant, Plain},
		{chroma.NameOther, Plain, Plain},
		{chroma.LiteralString, String, String},
		{chroma.LiteralStringBacktick, String, String},
		{chroma.LiteralStringInterpol, String, String},
		{chroma.LiteralNumberFloat, Number, Number},
		{chroma.CommentSingle, Comment, Comment},
		{chroma.CommentMultiline, Comment, Comment},
		{chroma.CommentPreproc, Keyword, Keyword},
		{chroma.GenericHeading, Keyword, Keyword},
		{chroma.Punctuation, Punctuation, Plain},
		{chroma.Operator, Operator, Plain},
		{chroma.OperatorWord, Operator, Plain},
		{chroma.Text, Plain, Plain},
	}
	for _, testCase := range testCases {
		t.Run(testCase.token.String(), func(t *testing.T) {
			kind, base := kindOf(testCase.token)
			assert.Equal(t, testCase.want, kind)
			assert.Equal(t, testCase.base, base)
		})
	}
}
