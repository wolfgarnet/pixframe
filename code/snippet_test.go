package code

import (
	stdimage "image"
	"strings"
	"testing"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/widgets"
)

var _ widget.PreferredSizeLocateableWidget = (*Snippet)(nil)

const farm = "package farm\n\n/* Total adds\n   them. */\nfunc Total() int {\n\tif some {\n\t\treturn 1\n\n\t}\n\treturn 0\n}\n"

func snippet(t *testing.T, excerpt Excerpt) *Snippet {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face, theme := text.Face(plain), look.Dark
	return NewSnippet(widgets.Kit{Theme: &theme, Scale: 1, Text: &face, Mono: &face}, excerpt)
}

func TestExcerpts(t *testing.T) {
	for name, test := range map[string]struct {
		first, last int
		want        string
	}{
		"as it is":             {4, 5, "func Total() int {\n\tif some {"},
		"less its indent":      {5, 8, "if some {\n\treturn 1\n\n}"},
		"cut to what is":       {9, 90, "\treturn 0\n}"},
		"past the end":         {40, 50, ""},
		"before the start":     {-4, 0, "package farm"},
		"none, the last lower": {5, 4, ""},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, test.want, ExcerptOf("farm.go", farm, test.first, test.last).Text())
		})
	}
	assert.Equal(t, "a\n\tb", ExcerptOf("a", "\ta\r\n\t\tb\r\n", 0, 1).Text())
}

func TestAnExcerptHasTheNumbersAndColoursOfTheWhole(t *testing.T) {
	inComment := ExcerptOf("farm.go", farm, 3, 3)
	require.Len(t, inComment.spans, 1)
	assert.Equal(t, syntax.Comment, inComment.spans[0][0].Kind, "it began on the line before")
	assert.Equal(t, len("them. */"), inComment.spans[0][0].End, "moved with the indent")
	assert.Equal(t, 4, inComment.lines[0].New)

	deep := strings.Repeat("\n", 1200) + "last := 1"
	assert.Equal(t, 4, snippet(t, ExcerptOf("a.go", deep, 1200, 1200)).view.digits(), "1201 has room")
	numbered := ExcerptOf("a.go", "one\ntwo", 0, 1)
	assert.Zero(t, snippet(t, numbered.Unnumbered()).view.digits())
	assert.Equal(t, 2, numbered.lines[1].New, "the one it is of keeps them")
}

func TestAnExcerptOfAChange(t *testing.T) {
	file := diff.Between("farm.go", farm, strings.Replace(farm, "\t\treturn 1\n", "\t\treturn 2\n\t\t// more\n", 1))
	excerpt := ExcerptOfChange(file, 1)
	assert.Equal(t, 5, excerpt.Lines())
	assert.Equal(t, "if some {\n\treturn 2\n\t// more\n", excerpt.Text())
	assert.Equal(t, "\t\treturn 1", file.Lines[6].Text, "the file is as it was")
	shown := snippet(t, excerpt)
	assert.NotEmpty(t, shown.view.words[1], "the words changed are told")
	assert.Equal(t, 3, excerpt.Cut(3).Lines())
	assert.Equal(t, 0, ExcerptOfChange(diff.Between("farm.go", farm, farm), 2).Lines())
	assert.Equal(t, 5, excerpt.Cut(99).Lines())
}

func TestASnippetIsAsHighAsItsLines(t *testing.T) {
	shown := snippet(t, ExcerptOf("farm.go", farm, 0, 4))
	_, height := shown.PreferredSize()
	assert.Equal(t, 5*int(shown.view.lineHeight()), height)
	shown.SetLocation(stdimage.Rect(0, 0, 300, height))
	shown.view.keepInRange()
	assert.Equal(t, 5, shown.view.shownRows())
	assert.Zero(t, shown.view.barSize())
}

func TestDrawingSnippets(t *testing.T) {
	change := diff.Between("a.go", "one := 1\n", "two := 1 // "+strings.Repeat("long ", 40)+"\n")
	for name, excerpt := range map[string]Excerpt{
		"nothing": {}, "lines": ExcerptOf("farm.go", farm, 2, 9), "a change": ExcerptOfChange(change, 3),
	} {
		t.Run(name, func(t *testing.T) {
			shown, screen := snippet(t, excerpt), ebiten.NewImage(300, 200)
			for _, rect := range []stdimage.Rectangle{stdimage.Rect(5, 5, 250, 150), stdimage.Rect(5, 900, 250, 950), {}} {
				shown.SetLocation(rect)
				assert.NotPanics(t, func() { shown.Render(screen) })
			}
		})
	}
}
