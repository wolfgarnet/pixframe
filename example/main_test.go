package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

// TestBuilds makes the example's window without opening it.
func TestBuilds(t *testing.T) {
	for name, theme := range map[string]look.Theme{"dark": look.Dark, "light": look.Light} {
		t.Run(name, func(t *testing.T) {
			example, err := newExample(theme, 1)
			require.NoError(t, err)
			assert.Len(t, example.list.Entries(), 4)
			example.press()
			assert.Equal(t, "Pressed 1 times", example.count.Label)
		})
	}
}
