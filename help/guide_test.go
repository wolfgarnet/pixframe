package help

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

const guideSource = `Read this first.

## Company
Takes a CVR number.

## Has
Write ` + "`object.EmployeeID=…`" + ` for an employee.
`

// A guide shows its whole text without a filter; with one, the sections
// whose heading or text holds it, ignoring case, and not the text before
// the first heading.
func TestGuideText(t *testing.T) {
	theme := look.Dark
	tests := []struct {
		name     string
		filter   string
		contains []string
		lacks    []string
	}{
		{"everything", "", []string{"Read this first", "Company", "Has"}, nil},
		{"by heading, ignoring case", "COMPANY", []string{"Company", "CVR"}, []string{"Read this first", "Has"}},
		{"by text", "employee", []string{"Has", "EmployeeID"}, []string{"Company"}},
		{"nothing matches", "zzzz", []string{"Nothing matches"}, []string{"Company", "Has"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			shown := GuideText(&theme, guideSource, test.filter)
			for _, want := range test.contains {
				assert.Contains(t, shown, want)
			}
			for _, unwanted := range test.lacks {
				assert.NotContains(t, shown, unwanted)
			}
		})
	}
}

// A guide opens with its title and text, and closes.
func TestGuide(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	guide := NewGuide(widgets.Kit{Theme: &theme, Scale: 1, Text: &face})
	assert.False(t, guide.IsOpen())
	guide.Open("Search tips", guideSource)
	assert.True(t, guide.IsOpen())
	assert.Equal(t, "Search tips", guide.title.Label)
	assert.Contains(t, guide.Shown(), "Read this first")
	guide.Close()
	assert.False(t, guide.IsOpen())
}
