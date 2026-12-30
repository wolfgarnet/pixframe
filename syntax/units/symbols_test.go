package units

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const symbolSource = `package shapes

import "math"

// Square is a square.
type Square struct {
	Side float64
}

// Area is its area.
func (square *Square) Area() float64 {
	return square.Side * square.Side
}

func (box Box[T]) Open() {}

const (
	// Pi is near enough.
	Pi    = math.Pi
	Tau   = 2 * Pi
)

var limit, _ = 10, 20

func main() {
}
`

func TestGoSymbol(t *testing.T) {
	tests := []struct {
		line int
		want string
	}{
		{line: 4, want: "Square"},
		{line: 6, want: "Square"},
		{line: 9, want: "Square.Area"},
		{line: 11, want: "Square.Area"},
		{line: 14, want: "Box.Open"},
		{line: 17, want: "Pi"},
		{line: 19, want: "Tau"},
		{line: 22, want: "limit"},
		{line: 25, want: "main"},
	}
	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			name, ok := GoSymbol(symbolSource, test.line)
			assert.True(t, ok)
			assert.Equal(t, test.want, name)
		})
	}
	t.Run("outside any", func(t *testing.T) {
		_, ok := GoSymbol(symbolSource, 2)
		assert.False(t, ok, "imports are no symbol")
	})
}

func TestFindGoSymbol(t *testing.T) {
	unit, ok := FindGoSymbol(symbolSource, "Square.Area")
	assert.True(t, ok)
	assert.Equal(t, 9, unit.First, "from the doc comment")
	assert.Equal(t, 12, unit.Last)

	unit, ok = FindGoSymbol(symbolSource, "Tau")
	assert.True(t, ok)
	assert.Equal(t, 19, unit.First)
	assert.Equal(t, 19, unit.Last)

	_, ok = FindGoSymbol(symbolSource, "Circle")
	assert.False(t, ok)
}
