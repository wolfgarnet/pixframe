package widgets

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestWrapWords(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		columns int
		want    string
	}{
		{"short", "Copy the answer.", 20, "Copy the answer."},
		{"broken between words", "Write the value where Save to points", 16, "Write the value\nwhere Save to\npoints"},
		{"a long word left whole", "see ~/.config/app/settings.yaml now", 10, "see\n~/.config/app/settings.yaml\nnow"},
		{"spaces squeezed", "  a   b  ", 10, "a b"},
		{"empty", "", 10, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, WrapWords(test.text, test.columns))
		})
	}
}
