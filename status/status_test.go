package status

import (
	"image/color"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/notice"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

func TestShown(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	bar := New(widgets.Kit{Theme: &theme, Scale: 1}, &face)
	bar.Left, bar.Right = "Local database · read only", "4 rows"

	shown, role := bar.Shown()
	assert.Equal(t, "Local database · read only", shown)
	assert.Empty(t, role)

	board := &notice.Board{}
	bar.Notices = board
	board.Notify("Exported")
	shown, role = bar.Shown()
	assert.Equal(t, "Exported", shown, "a fresh notice over the left text")
	assert.Equal(t, "notice", role)

	board.SetProblem("No connection")
	shown, role = bar.Shown()
	assert.Equal(t, "No connection", shown, "a problem over a notice")
	assert.Equal(t, "problem", role)

	board.SetProblem("")
	for range notice.Showing * ebiten.TPS() {
		bar.Update(&widget.UpdateObject{})
	}
	shown, _ = bar.Shown()
	assert.Equal(t, "Local database · read only", shown, "the bar ticked the notice away")
}

// An alert draws the bar in the problem colour, its texts in the background colour.
func TestAlert(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	bar := New(widgets.Kit{Theme: &theme, Scale: 1}, &face)
	background, left, right := bar.colours()
	assert.Equal(t, theme.HeaderBackground, background)
	assert.Equal(t, theme.Text, left)
	assert.Equal(t, theme.Dim, right)

	bar.Alert = true
	background, left, right = bar.colours()
	assert.Equal(t, theme.Problem, background)
	assert.Equal(t, theme.Background, left)
	assert.Equal(t, theme.Background, right)
}

// A bar in colours of its own has its texts and a notice in its text
// colour, and a problem draws the whole bar in the problem colour.
func TestOwnColours(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	bar := New(widgets.Kit{Theme: &theme, Scale: 1}, &face)
	green, white := color.Color(color.NRGBA{0x1f, 0x82, 0x34, 0xff}), color.Color(color.NRGBA{0xff, 0xff, 0xff, 0xff})
	bar.Background, bar.Text = green, white
	board := &notice.Board{}
	bar.Notices = board

	background, left, right := bar.colours()
	assert.Equal(t, []color.Color{green, white, white}, []color.Color{background, left, right})
	board.Notify("Exported")
	background, left, _ = bar.colours()
	assert.Equal(t, []color.Color{green, white}, []color.Color{background, left}, "a notice in the bar's text colour")
	board.SetProblem("No connection")
	background, left, right = bar.colours()
	assert.Equal(t, []color.Color{theme.Problem, theme.Background, theme.Background}, []color.Color{background, left, right})
}
