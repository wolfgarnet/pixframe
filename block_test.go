package pixframe

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
)

// The blocked screen draws its sun beside the message, with or without a
// detail under it.
func TestBlockedScreenDraws(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	window := &Window{Theme: &theme, Face: &face, Scale: 1}
	screen := ebiten.NewImage(640, 400)
	window.Block("Fetching #7", BlockOptions{Cancel: func() {}})
	window.drawBlocked(screen)
	window.Block("Sending", BlockOptions{Detail: func() string { return "3 of 9\nslowly" }})
	window.EndBlock(window.ShownBlock())
	window.drawBlocked(screen)
}

// A click outside the blocked screen's box cancels the block, as Escape
// does: pressed and let go outside, and only a block that can be
// cancelled.
func TestAClickOutsideCancels(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	window := &Window{Theme: &theme, Face: &face, Scale: 1}
	window.Layout(800, 600)
	cancelled := 0
	cancel := BlockOptions{Cancel: func() { cancelled++ }}
	outside := stdimage.Pt(10, 10)

	block := window.Block("Working", cancel)
	box := window.blockedLayout(block, window.Bounds()).box
	require.True(t, box.In(window.Bounds()))
	inside := box.Min.Add(stdimage.Pt(4, 4))
	assert.True(t, inside.In(box))

	for _, click := range []struct {
		name         string
		press, letGo stdimage.Point
	}{
		{"inside", inside, inside},
		{"pressed inside, let go outside", inside, outside},
		{"pressed outside, let go inside", outside, inside},
	} {
		window.ClickBlocked(click.press, true, false)
		window.ClickBlocked(click.letGo, false, true)
		assert.Zero(t, cancelled, click.name)
	}
	window.ClickBlocked(outside, false, true)
	assert.Zero(t, cancelled, "let go outside, pressed before the block")

	window.ClickBlocked(outside, true, false)
	window.ClickBlocked(outside, false, true)
	assert.Equal(t, 1, cancelled, "a click outside cancels")
	assert.Nil(t, window.ShownBlock())

	window.Block("Sending", BlockOptions{})
	window.ClickBlocked(outside, true, false)
	window.ClickBlocked(outside, false, true)
	assert.NotNil(t, window.ShownBlock(), "what can't be cancelled stays")
}
