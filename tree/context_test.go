package tree

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
)

// contextTree is the test tree, its context told of in told.
func contextTree(t *testing.T) (*Tree, *[]string, *[]stdimage.Point) {
	t.Helper()
	tree := testTree(t)
	var told []string
	var points []stdimage.Point
	tree.OnContext = func(row *Row, point stdimage.Point) {
		told = append(told, row.cell(0).Text)
		points = append(points, point)
	}
	return tree, &told, &points
}

func TestARightPressOnARow(t *testing.T) {
	line := func(tree *Tree, at int) int { return int(tree.lineHeight()*float64(at+1) + tree.lineHeight()/2) }
	tests := []struct {
		name   string
		point  func(tree *Tree) stdimage.Point
		told   []string
		cursor string
	}{
		{name: "on a row", point: func(tree *Tree) stdimage.Point { return stdimage.Pt(40, line(tree, 2)) },
			told: []string{"README"}, cursor: "README"},
		{name: "on the names", point: func(tree *Tree) stdimage.Point { return stdimage.Pt(40, 2) }, cursor: "etc"},
		{name: "below the rows", point: func(tree *Tree) stdimage.Point { return stdimage.Pt(40, line(tree, 10)) }, cursor: "etc"},
		{name: "outside", point: func(tree *Tree) stdimage.Point { return stdimage.Pt(700, line(tree, 1)) }, cursor: "etc"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tree, told, points := contextTree(t)
			point := test.point(tree)
			tree.ContextPress(point)
			assert.Equal(t, test.told, *told)
			assert.Equal(t, test.cursor, tree.Cursor().cell(0).Text, "the cursor on the row pressed")
			if len(test.told) > 0 {
				assert.Equal(t, []stdimage.Point{point}, *points, "where the mouse is")
			}
		})
	}
}

func TestARightPressUnset(t *testing.T) {
	tree := testTree(t)
	tree.ContextPress(stdimage.Pt(40, int(tree.lineHeight()*3.5)))
	assert.Equal(t, "etc", tree.Cursor().cell(0).Text, "with no OnContext, a right press does nothing")
}

func TestTheMenuKey(t *testing.T) {
	tests := []struct {
		name      string
		key       ebiten.Key
		modifiers pixframe.Modifiers
		told      []string
	}{
		{name: "the Menu key", key: ebiten.KeyContextMenu, told: []string{"usr"}},
		{name: "Shift+F10", key: ebiten.KeyF10, modifiers: pixframe.Modifiers{Shift: true}, told: []string{"usr"}},
		{name: "F10 alone is the bar's", key: ebiten.KeyF10},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			tree, told, points := contextTree(t)
			tree.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
			tree.Key(test.key, test.modifiers)
			assert.Equal(t, test.told, *told)
			if len(test.told) > 0 {
				require.Len(t, *points, 1)
				assert.Equal(t, 1, tree.lineAt((*points)[0].Y-1), "the point just below the cursor's row")
			}
		})
	}
}
