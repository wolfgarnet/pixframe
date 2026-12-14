package widgets

import (
	stdimage "image"
	"image/color"
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCard(t *testing.T) {
	kit := testKit(t)
	renamed := 0
	rename := kit.FlatButton("Rename", "Gives it another name", func() { renamed++ })
	card := kit.Card()
	title := kit.CardTitle("apple", rename)
	card.AddChild(title, kit.Chips(nil, kit.Chip("red", color.RGBA{R: 200, A: 255}), kit.Chip("tree", nil)))
	require.Len(t, title.Children(), 2, "the title and its action")
	assert.Len(t, kit.CardTitle("pear", nil).Children(), 1, "no action, no button")
	assert.Len(t, rename.GetWidget().ToolTips, 1)
	assert.Empty(t, kit.FlatButton("Go", "", nil).GetWidget().ToolTips, "no tip, no tooltip")

	card.SetLocation(stdimage.Rect(0, 0, 200, 100))
	card.Validate()
	rename.Click()
	event.ExecuteDeferred() // ebitenui fires a click's handlers later
	assert.Equal(t, 1, renamed)

	width, height := card.PreferredSize()
	assert.Positive(t, width)
	assert.Positive(t, height)
}

func TestChips(t *testing.T) {
	kit := testKit(t)
	coloured := kit.Chip("red", color.RGBA{R: 200, A: 255})
	plain := kit.Chip("tree", nil)
	assert.Len(t, coloured.Children(), 2, "a swatch, then the label")
	assert.Len(t, plain.Children(), 1, "the label alone")
	_, colouredHeight := coloured.PreferredSize()
	_, plainHeight := plain.PreferredSize()
	assert.Equal(t, plainHeight, colouredHeight, "chips line up, swatch or not")

	relaid := 0
	var chips []widget.PreferredSizeLocateableWidget
	for range 6 {
		chips = append(chips, kit.Chip("summer", nil))
	}
	row := kit.Chips(func() { relaid++ }, chips...)
	chipWidth, chipHeight := chips[0].PreferredSize()
	row.SetLocation(stdimage.Rect(0, 0, 3*chipWidth+2*chipGap, 500))
	row.Render(ebiten.NewImage(10, 10)) // a container lays out as it draws
	assert.Equal(t, 1, relaid, "a new width asks for room")
	assert.Equal(t, chips[0].GetWidget().Rect.Min.Y, chips[2].GetWidget().Rect.Min.Y, "as many on a line as fit")
	assert.Greater(t, chips[3].GetWidget().Rect.Min.Y, chips[2].GetWidget().Rect.Min.Y+chipHeight-1, "then a new line")
}
