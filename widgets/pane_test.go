package widgets

import (
	stdimage "image"
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// layOut places a widget and draws it, as a container lays out as it
// draws: twice, as a grid in a grid settles on the second.
func layOut(target widget.PreferredSizeLocateableWidget, rect stdimage.Rectangle) {
	target.SetLocation(rect)
	screen := ebiten.NewImage(rect.Max.X+10, rect.Max.Y+10)
	for range 2 {
		target.(widget.Renderer).Render(screen)
	}
}

// filler is a block of a height, to fill a column.
func filler(height int) *widget.Container {
	return widget.NewContainer(widget.ContainerOpts.WidgetOpts(
		widget.WidgetOpts.MinSize(10, height),
		widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
	))
}

func TestSidePane(t *testing.T) {
	kit := testKit(t)
	pane := kit.SidePane("Fruit")
	pane.SetCount("4")
	assert.Equal(t, "Fruit", pane.Title())
	assert.Equal(t, "4", pane.Count())
	ran := 0
	button := pane.AddAction("+ New", "Adds a fruit", func() { ran++ })
	require.Equal(t, []*widget.Button{button}, pane.Actions())
	button.Click()
	event.ExecuteDeferred()
	assert.Equal(t, 1, ran)

	body := filler(20)
	pane.SetBody(body)
	footer := filler(16)
	pane.SetFooter(footer)
	layOut(pane.Container(), stdimage.Rect(0, 0, 240, 400))
	bodyRect, footerRect := body.GetWidget().Rect, footer.GetWidget().Rect
	assert.Equal(t, 400-panePadding, footerRect.Max.Y, "the footer at the foot")
	assert.Equal(t, footerRect.Min.Y-paneGap, bodyRect.Max.Y, "the body takes what is left")
	assert.Equal(t, 240-2*panePadding, bodyRect.Dx())
	assert.Same(t, body, pane.Body())

	pane.SetFooter(nil)
	layOut(pane.Container(), stdimage.Rect(0, 0, 240, 400))
	assert.Nil(t, pane.Footer())
	assert.Equal(t, 400-panePadding, body.GetWidget().Rect.Max.Y, "no footer: the body to the foot")
}

func TestScrollingBody(t *testing.T) {
	kit := testKit(t)
	pane := kit.SidePane("Settings")
	column := pane.ScrollingBody()
	for range 10 {
		column.AddChild(filler(50))
	}
	layOut(pane.Container(), stdimage.Rect(0, 0, 240, 200))
	scroll := pane.Body().(*Scroll)
	assert.Same(t, column, scroll.Content())
	room := scroll.GetWidget().Rect.Dy()
	assert.Less(t, room, 200, "the scroll gets what the header leaves, not the column's height")

	thumb, track := scroll.thumb()
	require.False(t, thumb.Empty(), "longer than the room: a bar")
	assert.Equal(t, track.Min.Y, thumb.Min.Y)
	scroll.ScrollBy(100)
	assert.Equal(t, 100, scroll.Offset())
	scroll.ScrollBy(10_000)
	assert.Equal(t, scroll.overflow(), scroll.Offset(), "kept within the column")
	scroll.ScrollBy(-10_000)
	assert.Equal(t, 0, scroll.Offset())

	scroll.Press(stdimage.Pt(track.Min.X+1, track.Max.Y-1))
	assert.Equal(t, scroll.overflow(), scroll.Offset(), "a press at the track's foot goes to the end")
	scroll.Drag(stdimage.Pt(track.Min.X+1, track.Min.Y))
	assert.Equal(t, 0, scroll.Offset(), "dragged back to the top")

	short := kit.Scroll(kit.Column())
	short.Content().AddChild(filler(20))
	layOut(short, stdimage.Rect(0, 0, 200, 200))
	thumb, _ = short.thumb()
	assert.True(t, thumb.Empty(), "a column that fits has no bar")
	short.ScrollBy(50)
	assert.Equal(t, 0, short.Offset())
}

func TestSection(t *testing.T) {
	kit := testKit(t)
	section := kit.Section("Plants")
	section.SetCount("3")
	section.Body().AddChild(filler(40))
	assert.Equal(t, "▼ PLANTS", section.headingText())
	assert.Equal(t, "3", section.Count())
	layOut(section.Container(), stdimage.Rect(0, 0, 200, 300))
	_, open := section.Container().PreferredSize()

	var heard []bool
	section.OnFold(func(folded bool) { heard = append(heard, folded) })
	section.heading.Click()
	event.ExecuteDeferred()
	assert.True(t, section.Folded(), "a click on the heading folds it")
	assert.Equal(t, "► PLANTS", section.headingText())
	_, folded := section.Container().PreferredSize()
	assert.Less(t, folded, open-30, "folded, only the heading's height")
	section.SetFolded(true)
	section.Toggle()
	assert.Equal(t, []bool{true, false}, heard, "told only of changes")
	assert.Len(t, section.Body().Children(), 1, "the body keeps its children")
	section.SetTooltip("Where the fruit grows")
}

func TestPropertyRow(t *testing.T) {
	kit := testKit(t)
	value := kit.PropertyValue("Spring")
	row := kit.PropertyRow("Season", value)
	assert.Equal(t, "Season", row.Name())
	assert.Same(t, value, row.Control())
	layOut(row.Container(), stdimage.Rect(0, 0, 300, 40))
	assert.Equal(t, PropertyNameWidth+propertyGap, value.GetWidget().Rect.Min.X, "the control starts after the name's column")

	other := kit.PropertyRow("Watering needed", kit.PropertyValue("Weekly"))
	layOut(other.Container(), stdimage.Rect(0, 0, 300, 40))
	assert.Equal(t, value.GetWidget().Rect.Min.X, other.Control().GetWidget().Rect.Min.X, "rows line up whatever their names")

	replaced := kit.PropertyValue("Summer")
	row.SetControl(replaced)
	assert.Same(t, replaced, row.Control())
	assert.Len(t, row.Container().Children(), 2)
	row.SetTooltip("When it fruits")
}
