package widgets

import (
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/look"
)

// testKit is a kit in the dark theme, with Go Mono to draw with.
func testKit(t *testing.T) (Kit, *text.Face) {
	t.Helper()
	plain, err := fonts.Face(0, 12) // plain
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	return Kit{Theme: &theme, Scale: 1}, &face
}

func TestSegmented(t *testing.T) {
	kit, face := testKit(t)
	var picked []string
	segmented := kit.Segmented(face, []Choice{{Label: "Edit", Value: "edit"}, {Label: "Level", Value: "level"}, {Label: "View", Value: "view"}}, "edit", func(value string) {
		picked = append(picked, value)
	})
	require.Len(t, segmented.Container().Children(), 3, "a button a segment")
	assert.Equal(t, "edit", segmented.Value())

	segmented.buttons[1].Click()
	event.ExecuteDeferred() // ebitenui fires a click's handlers later
	assert.Equal(t, "level", segmented.Value(), "a press chooses")
	assert.Equal(t, []string{"level"}, picked)

	segmented.Pick("level")
	segmented.Pick("nothing")
	assert.Equal(t, []string{"level"}, picked, "the one chosen, or none, changes nothing")

	segmented.Show("view")
	assert.Equal(t, "view", segmented.Value())
	assert.Equal(t, []string{"level"}, picked, "shown is not picked")

	segmented.Step(1)
	assert.Equal(t, "edit", segmented.Value(), "stepping wraps round")
	segmented.Step(-1)
	assert.Equal(t, "view", segmented.Value())
	assert.Equal(t, []string{"level", "edit", "view"}, picked)

	segmented.SetTooltip(face, "view", "Show the level as the player sees it")
	assert.Len(t, segmented.buttons[2].GetWidget().ToolTips, 1)
}
