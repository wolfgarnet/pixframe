package syntax

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHighlightPython(t *testing.T) {
	testCases := []struct {
		name   string
		source string
		want   []map[string]Kind
	}{
		{
			name:   "a function, its types and calls",
			source: "async def fetch(count: int) -> str:\n    return os.getenv(len(count), None)",
			want: []map[string]Kind{
				{"async": Keyword, "def": Keyword, "fetch": Function, "int": Type, "str": Type},
				{"return": Keyword, "getenv": Function, "len": Builtin, "None": Constant},
			},
		},
		{
			name:   "a class",
			source: "class Box(Base):  # holds\n    def open(self): raise ValueError(1)",
			want: []map[string]Kind{
				{"class": Keyword, "Box": Type, "# holds": Comment},
				{"def": Keyword, "open": Function, "self": Builtin, "raise": Keyword, "ValueError": Type, "1": Number},
			},
		},
		{
			name:   "decorators, and the operator",
			source: "@app.route(\"/x\")\n@property\na @ b",
			want:   []map[string]Kind{{"@app.route": Decorator, `"/x"`: String}, {"@property": Decorator}, {}},
		},
		{
			name:   "a string over lines",
			source: "\"\"\"One\ndef two\"\"\"\nimport a",
			want:   []map[string]Kind{{`"""One`: String}, {`def two"""`: String}, {"import": Keyword}},
		},
		{
			name:   "code in a string's fields",
			source: `f"a {len(b):>4}"`,
			want:   []map[string]Kind{{`f"a `: String, "len": Builtin, ">4": String, `"`: String}},
		},
		{
			name:   "match and case as keywords",
			source: "match (a):\n    case [1]: pass",
			want:   []map[string]Kind{{"match": Keyword}, {"case": Keyword, "1": Number, "pass": Keyword}},
		},
		{
			name:   "match, case and type as names",
			source: "match = a\ncase.b\ntype(a)\nmatch(a)",
			want:   []map[string]Kind{{}, {}, {"type": Type}, {"match": Function}},
		},
		{
			name:   "a type declared",
			source: "type Pair[T] = tuple",
			want:   []map[string]Kind{{"type": Keyword, "Pair": Type, "tuple": Type}},
		},
		{
			name:   "builtin names as arguments and attributes",
			source: "f(id=1, max = 2)\na.id",
			want:   []map[string]Kind{{"f": Function, "1": Number, "2": Number}, {}},
		},
		{
			name:   "a relative import",
			source: "from . import a",
			want:   []map[string]Kind{{"from": Keyword, "import": Keyword}},
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			spans := Highlight(testCase.source, Python)
			require.Len(t, spans, len(testCase.want))
			got := readSpans(testCase.source, spans, func(span Span) (Kind, bool) {
				return span.Kind, span.Kind != Punctuation && span.Kind != Operator
			})
			assert.Equal(t, testCase.want, got)
		})
	}
}

func TestPythonByName(t *testing.T) {
	for _, name := range []string{"a.py", "a.pyi", "a.pyw", "A.PY"} {
		assert.Equal(t, Python, Guess(name, ""), name)
	}
	for _, name := range []string{"py", "python", "Python", "python3"} {
		language, ok := Lookup(name)
		assert.True(t, ok, name)
		assert.Equal(t, Python, language, name)
	}
}
