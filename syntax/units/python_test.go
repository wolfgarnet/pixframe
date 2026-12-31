package units

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

const pythonUnitsSource = `import os
from a import (
    b,
)

# How many at most.
LIMIT = 3
first, second = 1, 2

# Not of the class.

# Clock ticks.
@dataclass(
    frozen=True,
)
class Clock(Base):
    """Tells the time.

def not_code():
    """
    hands: int = 2

    @property
    def time(self):
        if self.hands:
            return """
0
"""
        # nothing more

    @time.setter
    def time(self, value): pass

    class Face:
        def draw(self,
                 on):
            pass

async def start(clock):
    def inner():
        return 1

    return inner

try:
    import fast
    def run(): pass
except ImportError:
    fast = None

LIMIT = 4
start(LIMIT)
type Pair[T] = tuple[T, T]
if __name__ == "__main__":
    start(1)
`

// pythonLine is the line of pythonUnitsSource that has a text first.
func pythonLine(t *testing.T, text string) int {
	before, _, found := strings.Cut(pythonUnitsSource, text)
	assert.True(t, found, text)
	return strings.Count(before, "\n")
}

func TestEnclosingPython(t *testing.T) {
	tests := []struct {
		name  string
		at    string
		want  string
		first string
		last  string
	}{
		{name: "an import", at: "import os"},
		{name: "an import over lines", at: "    b,"},
		{name: "a comment that is no unit's", at: "# Not of"},
		{name: "a value, its comment with it", at: "# How many", want: "LIMIT", first: "# How many", last: "LIMIT = 3"},
		{name: "values", at: "first, second", want: "first, second", first: "first, second", last: "first, second"},
		{name: "a decorator", at: "frozen", want: "class Clock", first: "# Clock", last: "            pass"},
		{name: "code in a string", at: "def not_code", want: "class Clock", first: "# Clock", last: "            pass"},
		{name: "a class' attribute", at: "hands: int", want: "class Clock", first: "# Clock", last: "            pass"},
		{name: "a method, past a string at the margin", at: "\n0\n", want: "method Clock.time", first: "    @property", last: "# nothing more"},
		{name: "a class in a class", at: "class Face", want: "class Clock.Face", first: "class Face", last: "            pass"},
		{name: "a header over lines", at: "on):", want: "method Clock.Face.draw", first: "def draw", last: "            pass"},
		{name: "a function", at: "return inner", want: "def start", first: "async def", last: "return inner"},
		{name: "a function in a function", at: "return 1", want: "def inner", first: "def inner", last: "return 1"},
		{name: "a block goes on", at: "fast = None", want: "try:", first: "try:", last: "fast = None"},
		{name: "a function in a block", at: "def run", want: "def run", first: "def run", last: "def run"},
		{name: "a statement alone", at: "start(LIMIT)"},
		{name: "a type", at: "type Pair", want: "type Pair", first: "type Pair", last: "type Pair"},
		{name: "a block", at: "    start(1)", want: `if __name__ == "__main__":`, first: "if __name__", last: "    start(1)"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			at := pythonLine(t, test.at)
			unit, ok := Enclosing("a.py", pythonUnitsSource, at, 4)
			assert.Equal(t, test.want != "", ok)
			if test.want != "" {
				assert.Equal(t, Unit{First: pythonLine(t, test.first), Last: pythonLine(t, test.last), Name: test.want}, unit)
			}
		})
	}
}

func TestEnclosingPythonBroken(t *testing.T) {
	source := "def broken(a,\n    b = (1\n\ndef good():\n\treturn 1\n"
	unit, ok := Enclosing("a.py", source, 4, 4)
	assert.True(t, ok, "a bracket left open ends at the next function")
	assert.Equal(t, Unit{First: 3, Last: 4, Name: "def good"}, unit)
	for _, source := range []string{"", "def", "class", "@", "@a", "async", "a,", "a = ", "type", "    x = 1", "else:\n  a", "if a:", "class A:\n  def"} {
		Enclosing("a.py", source, 0, 4)
		Outline("a.py", source)
	}
}

func TestOutlinePython(t *testing.T) {
	var names []string
	for _, unit := range Outline("a.py", pythonUnitsSource) {
		names = append(names, unit.Name)
	}
	assert.Equal(t, []string{
		"LIMIT", "first, second", "class Clock", "method Clock.time", "method Clock.time", "class Clock.Face",
		"method Clock.Face.draw", "def start", "def run", "type Pair",
	}, names)
}

func TestPythonSymbol(t *testing.T) {
	tests := []struct {
		at   string
		want string
	}{
		{at: "LIMIT = 3", want: "LIMIT"},
		{at: "hands: int", want: "Clock"},
		{at: "return \"\"\"", want: "Clock.time"},
		{at: "on):", want: "Clock.Face.draw"},
		{at: "return 1", want: "start"},
		{at: "def run", want: "run"},
		{at: "type Pair", want: "Pair"},
		{at: "import os"},
		{at: "    start(1)"},
	}
	for _, test := range tests {
		t.Run(test.at, func(t *testing.T) {
			name, ok := PythonSymbol(pythonUnitsSource, pythonLine(t, test.at))
			assert.Equal(t, test.want != "", ok)
			assert.Equal(t, test.want, name)
			if !ok {
				return
			}
			unit, ok := FindPythonSymbol(pythonUnitsSource, name)
			assert.True(t, ok, "found again")
			assert.Equal(t, name, unit.Name)
			assert.LessOrEqual(t, unit.First, pythonLine(t, test.at))
			assert.GreaterOrEqual(t, unit.Last, pythonLine(t, test.at))
		})
	}
	unit, ok := FindPythonSymbol(pythonUnitsSource, "second")
	assert.True(t, ok, "each of several names")
	assert.Equal(t, pythonLine(t, "first, second"), unit.First)
	_, ok = FindPythonSymbol(pythonUnitsSource, "inner")
	assert.False(t, ok, "what is in a function isn't found from outside")
}

func TestAroundPython(t *testing.T) {
	source := "class A:\n    x = 1\n\n    # Does.\n    def b(self):\n        one()\n        two()\n\n    def c(self):\n        pass\n\ny = 2\n"
	tests := []struct {
		name   string
		source string
		most   int
		first  int
		last   int
		want   []Span
		whole  bool
	}{
		{name: "a class whole", source: source, first: 5, last: 5, want: []Span{{0, 9}}, whole: true},
		{name: "a method under its class' line", source: source, most: 5, first: 5, last: 5, want: []Span{{0, 0}, {3, 6}}, whole: true},
		{name: "a method too long", source: source, most: 3, first: 5, last: 5, want: []Span{{0, 0}, {4, 4}}},
		{name: "an attribute of a class too long", source: source, most: 5, first: 1, last: 1, want: []Span{{0, 0}}},
		{name: "a method and a value", source: source, most: 5, first: 9, last: 11, want: []Span{{0, 0}, {8, 9}, {11, 11}}, whole: true},
		{name: "between units", source: source, first: 10, last: 10},
		{name: "no units, by indentation", source: "    a:\n        b\n", first: 1, last: 1, want: []Span{{0, 1}}, whole: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spans, whole := NewFinder(Python, test.source, Limits{Python: test.most}).Around(test.first, test.last)
			assert.Equal(t, test.want, spans)
			assert.Equal(t, test.whole, whole)
		})
	}
}
