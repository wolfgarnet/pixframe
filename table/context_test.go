package table

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/pixframe"
)

func TestARightPressOnATableRow(t *testing.T) {
	table, _, _ := testTable(t)
	var told []int
	var points []stdimage.Point
	table.OnContext = func(row int, point stdimage.Point) {
		told = append(told, row)
		points = append(points, point)
	}
	line := func(at int) int { return int(table.slotHeight()*float64(at+1) + table.slotHeight()/2) }

	table.ContextPress(stdimage.Pt(int(table.gutter())+10, line(2)))
	assert.Equal(t, []int{2}, told, "the row pressed, by its place in Rows")
	assert.Equal(t, 2, table.Cursor(), "the cursor on it")

	table.ContextPress(stdimage.Pt(40, 2))
	table.ContextPress(stdimage.Pt(40, line(20)))
	assert.Len(t, told, 1, "not on the names or below the rows")

	table.GroupBy(1)
	table.ContextPress(stdimage.Pt(int(table.gutter())+10, line(0)))
	assert.Len(t, told, 1, "not on a group's header")

	table.Key(ebiten.KeyF10, pixframe.Modifiers{Shift: true})
	assert.Len(t, told, 2, "Shift+F10 on the cursor's row")
	table.Key(ebiten.KeyContextMenu, pixframe.Modifiers{})
	assert.Len(t, told, 3, "and the Menu key")
	assert.Equal(t, told[1], told[2])
}
