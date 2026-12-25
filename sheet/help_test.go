package sheet

import (
	stdimage "image"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
)

func TestLongHelpIsReadable(t *testing.T) {
	const long = "Whether the shop is open on the days that are neither work days nor holidays, which some towns have more of than others"
	story := strings.TrimSpace(strings.Repeat("Bread since 1901. ", 8))
	testCases := []struct {
		name   string
		row    Row
		height int
		lines  int
		// whole is how many lines are the value.
		whole int
		// cut is whether not all of it fits.
		cut bool
	}{
		{name: "short", row: Row{Name: "row", Description: "Its name"}, height: 400, lines: 1},
		{name: "a long description", row: Row{Name: "row", Description: long}, height: 400, lines: 3},
		{name: "a long value", row: Row{Name: "row", Value: story, Description: "Its story"}, height: 400, lines: 5, whole: 4},
		{name: "both", row: Row{Name: "row", Value: story, Description: long}, height: 400, lines: 5, whole: 4, cut: true},
		{name: "a low sheet", row: Row{Name: "row", Description: long}, height: 110, lines: 1, cut: true},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			sheet, _ := testSheet(t)
			sheet.SetRows([]Row{{Name: "other", Description: "Something"}, testCase.row})
			sheet.SetLocation(stdimage.Rect(0, 0, 320, testCase.height))
			before := sheet.area()
			sheet.Mark("row")
			lines, whole := sheet.helpShown(sheet.marked)
			assert.Len(t, lines, testCase.lines, lines)
			assert.Equal(t, testCase.whole, whole)
			assert.Equal(t, testCase.cut, strings.HasSuffix(lines[len(lines)-1], "…"))
			sheet.Render(ebiten.NewImage(320, testCase.height))
			assert.Equal(t, before, sheet.area(), "the rows have the same room whichever is marked")
		})
	}
}
