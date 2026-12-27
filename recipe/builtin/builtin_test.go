package builtin

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe/imagefs/browser"
	"github.com/wolfgarnet/pixframe/recipe"
)

func TestKinds(t *testing.T) {
	names := map[string]bool{}
	for _, kind := range Kinds() {
		assert.False(t, names[kind.Name], "named once: %s", kind.Name)
		names[kind.Name] = true
		assert.NotNil(t, kind.Options())
	}
	assert.True(t, names[browser.Kind])
	assert.Len(t, names, 10)
	assert.True(t, Has(recipe.Recipe{Parts: []recipe.PartEntry{{Kind: browser.Kind}}}))
	assert.False(t, Has(recipe.Recipe{Parts: []recipe.PartEntry{{Kind: browser.Kind}, {Kind: "example.com/parts/hello"}}}))
}
