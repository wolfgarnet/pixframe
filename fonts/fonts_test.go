package fonts

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

func TestEveryStyleReads(t *testing.T) {
	for _, style := range []look.Style{0, look.Bold, look.Italic, look.Bold | look.Italic} {
		t.Run(look.FormatStyle(style), func(t *testing.T) {
			source, err := Source(style)
			require.NoError(t, err)
			assert.NotNil(t, source)
			face, err := Face(style, 14)
			require.NoError(t, err)
			assert.Equal(t, 14.0, face.Size)
		})
	}
	plain, _ := Source(0)
	bold, _ := Source(look.Bold)
	assert.NotSame(t, plain, bold, "each style its own")
}
