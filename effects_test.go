package coreframe

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

// TestEffectShadersCompile compiles every shader; none is drawn.
func TestEffectShadersCompile(t *testing.T) {
	for name, source := range effectShaders {
		t.Run(name, func(t *testing.T) {
			_, err := ebiten.NewShader([]byte(source))
			assert.NoError(t, err)
		})
	}
	for _, name := range look.EffectNames {
		assert.Contains(t, effectShaders, shaderOf(name), "every effect has a shader")
	}
}
