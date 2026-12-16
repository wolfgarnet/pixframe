package table

import (
	"fmt"
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
)

// The bar at the right shows when there are more rows than fit; dragged,
// it scrolls and leaves the cursor where it was; a press on its track
// jumps there.
func TestDownBar(t *testing.T) {
	table, _, _ := testTable(t)
	assert.False(t, table.downShown, "four rows fit")
	assert.False(t, table.downSpan().Needed())
	rows := make([]Row, 500)
	for index := range rows {
		rows[index] = Row{Cells: []Cell{TextCell(fmt.Sprint("someone ", index)), TextCell("Red"), FloatCell(float64(index))}}
	}
	table.SetRows(rows)
	require.True(t, table.downShown)
	assert.Equal(t, float64(table.widget.Rect.Dx())-table.gutter()-float64(table.barSize()), table.viewWidth(),
		"the columns give the bar its room")

	none := pixframe.Modifiers{}
	span := table.downSpan()
	thumb := table.downBar.Thumb(span)
	assert.Equal(t, span.Track.Min.Y, thumb.Min.Y)
	assert.Equal(t, pixframe.CursorPointer, table.CursorAt(thumb.Min))
	grab := thumb.Min.Add(stdimage.Pt(1, 1))
	table.Pointer(grab, true, false, none)
	table.Pointer(stdimage.Pt(grab.X, span.Track.Max.Y+100), false, false, none)
	assert.Equal(t, len(table.lines)-table.pageRows(), table.top, "dragged to the end")
	assert.Zero(t, table.cursor, "the cursor stays")
	table.Pointer(stdimage.Pt(grab.X, span.Track.Max.Y+100), false, true, none)
	assert.False(t, table.downBar.Dragging())

	table.Pointer(stdimage.Pt(grab.X, span.Track.Min.Y+span.Track.Dy()/2), true, false, none)
	table.Pointer(stdimage.Pt(grab.X, span.Track.Min.Y+span.Track.Dy()/2), false, true, none)
	assert.InDelta(t, (len(table.lines)-table.pageRows())/2, table.top, 3, "a press on the track jumps there")
	assert.Zero(t, table.cursor)
	table.Render(ebiten.NewImage(800, 400))
}

// The bar under the rows shows when the columns are wider than the
// table, but not while they wrap.
func TestAcrossBar(t *testing.T) {
	table, _, _ := testTable(t)
	assert.False(t, table.acrossShown)
	table.SetLocation(stdimage.Rect(0, 0, 200, 400))
	require.True(t, table.acrossShown)
	none := pixframe.Modifiers{}
	span := table.acrossSpan()
	assert.Equal(t, table.footerTop(), span.Track.Max.Y, "just above the footer")
	thumb := table.acrossBar.Thumb(span)
	table.Pointer(thumb.Min.Add(stdimage.Pt(1, 1)), true, false, none)
	table.Pointer(stdimage.Pt(span.Track.Max.X+100, thumb.Min.Y), false, true, none)
	assert.InDelta(t, table.contentWidth()-table.viewWidth(), table.left, 0.5, "dragged to the last column's end")
	table.Render(ebiten.NewImage(800, 400))

	table.SetWrap(true)
	assert.False(t, table.acrossShown)
	assert.Zero(t, table.left)
}
