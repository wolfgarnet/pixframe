package pixframe

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestColoursComeFromTheTheme keeps colours in the theme, so a theme
// colours every part: none is written where it is used.
func TestColoursComeFromTheTheme(t *testing.T) {
	colour := regexp.MustCompile(`color\.(NRGBA|RGBA)\{|color\.(White|Black)\b|hex\(0x|"#[0-9a-fA-F]{6}"`)
	tests := []struct {
		folder  string
		allowed map[string]bool
	}{
		// builtin.go is the built-in themes; names.go, expression.go and
		// make.go read colours from text; oklab.go works them out;
		// effect.go gives effects their own tints.
		{"look", map[string]bool{"builtin.go": true, "names.go": true, "expression.go": true, "make.go": true, "oklab.go": true, "effect.go": true}},
		{"markdown", map[string]bool{}},
	}
	for _, test := range tests {
		t.Run(test.folder, func(t *testing.T) {
			files, err := filepath.Glob(filepath.Join(test.folder, "*.go"))
			require.NoError(t, err)
			require.NotEmpty(t, files)
			for _, file := range files {
				name := filepath.Base(file)
				if strings.HasSuffix(name, "_test.go") || test.allowed[name] {
					continue
				}
				data, err := os.ReadFile(file)
				require.NoError(t, err)
				for number, line := range strings.Split(string(data), "\n") {
					assert.False(t, colour.MatchString(line), "%s:%d writes a colour; put it in the theme: %s", name, number+1, strings.TrimSpace(line))
				}
			}
		})
	}
}
