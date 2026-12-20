package editor

import (
	"bytes"
	"image"
	"strings"
	"testing"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/image/font/gofont/gomono"
)

func newEditor(t *testing.T, options Options) *Editor {
	t.Helper()
	source, err := text.NewGoTextFaceSource(bytes.NewReader(gomono.TTF))
	require.NoError(t, err)
	options.Face = &text.GoTextFace{Source: source, Size: 10}
	options.MaxLines = 3
	editor := New(options)
	// Room for 10 columns.
	width := int(10*editor.characterWidth) + 2
	editor.SetLocation(image.Rect(0, 0, width, 100))
	return editor
}

func TestGrowsThenScrolls(t *testing.T) {
	editor := newEditor(t, Options{})
	_, oneLine := editor.PreferredSize()

	editor.SetText("one\ntwo")
	_, twoLines := editor.PreferredSize()
	assert.Greater(t, twoLines, oneLine)

	update := &widget.UpdateObject{}
	editor.Update(update)
	assert.True(t, update.RelayoutRequested, "taller: a new layout")

	editor.SetText("1\n2\n3\n4\n5")
	_, most := editor.PreferredSize()
	editor.SetText("1\n2\n3")
	_, three := editor.PreferredSize()
	assert.Equal(t, three, most, "no taller than MaxLines")
	editor.SetText("1\n2\n3\n4\n5")
	assert.Equal(t, 2, editor.top, "scrolled to the caret at the end")

	editor.Key(ebiten.KeyHome, false, true)
	assert.Equal(t, 0, editor.top, "and back with it")
	editor.Scroll(10)
	assert.Equal(t, 2, editor.top, "no further than the last rows")
}

func TestKeys(t *testing.T) {
	var submitted []string
	var copied string
	editor := newEditor(t, Options{
		TabWidth: 4,
		Submit:   func(text string) { submitted = append(submitted, text) },
		Copy:     func(text string) { copied = text },
		Paste:    func() string { return "pasted\nlines" },
	})
	editor.Focus(true)

	editor.Text().Type("one")
	editor.Key(ebiten.KeyEnter, true, false)
	editor.Text().Type("two")
	assert.Equal(t, "one\ntwo", editor.GetText(), "Shift+Enter adds a line")

	editor.Key(ebiten.KeyEnter, false, false)
	assert.Equal(t, []string{"one\ntwo"}, submitted, "Enter submits")

	editor.Key(ebiten.KeyUp, false, false)
	editor.Key(ebiten.KeyHome, true, false)
	assert.Equal(t, "one", editor.Text().SelectedText())
	editor.Key(ebiten.KeyC, false, true)
	assert.Equal(t, "one", copied)
	editor.Key(ebiten.KeyX, false, true)
	assert.Equal(t, "\ntwo", editor.GetText())
	editor.Key(ebiten.KeyV, false, true)
	assert.Equal(t, "pasted\nlines\ntwo", editor.GetText(), "a paste keeps its lines")
	editor.Key(ebiten.KeyZ, false, true)
	assert.Equal(t, "\ntwo", editor.GetText())
	editor.Key(ebiten.KeyZ, true, true)
	assert.Equal(t, "pasted\nlines\ntwo", editor.GetText(), "Ctrl+Shift+Z redoes")

	editor.Key(ebiten.KeyA, false, true)
	editor.Key(ebiten.KeyBackspace, false, false)
	assert.Empty(t, editor.GetText())
	editor.Key(ebiten.KeyTab, false, false)
	assert.Equal(t, "    ", editor.GetText(), "Tab types spaces to the next stop")
	assert.False(t, editor.Key(ebiten.KeyA, false, false), "a letter without Control types, through typed text")
}

func TestMouse(t *testing.T) {
	editor := newEditor(t, Options{})
	editor.SetText("one two\nthree")
	at := func(row int, column int) image.Point {
		return image.Pt(int((float64(column)+0.2)*editor.characterWidth), int((float64(row)+0.5)*editor.lineHeight))
	}
	now := time.Now()

	editor.Press(at(1, 2), false, now)
	assert.True(t, editor.IsFocused(), "a press focuses")
	assert.Equal(t, 10, editor.Text().Caret())

	editor.Drag(at(0, 4))
	assert.Equal(t, "two\nth", editor.Text().SelectedText(), "a drag selects")

	editor.Press(at(0, 5), false, now.Add(time.Second))
	editor.Press(at(0, 5), false, now.Add(time.Second+100*time.Millisecond))
	assert.Equal(t, "two", editor.Text().SelectedText(), "a double-click selects the word")

	editor.Press(at(1, 0), true, now.Add(3*time.Second))
	assert.Equal(t, 8, editor.Text().Caret(), "Shift+click extends")
	assert.True(t, editor.Text().HasSelection())
}

func TestIntercept(t *testing.T) {
	var taken []ebiten.Key
	editor := newEditor(t, Options{Intercept: func(key ebiten.Key, shift bool, control bool) bool {
		if key == ebiten.KeyUp || key == ebiten.KeyDown {
			taken = append(taken, key)
			return true
		}
		return false
	}})
	editor.Focus(true)
	editor.Text().Type("ab")
	editor.Key(ebiten.KeyLeft, false, false)
	assert.True(t, editor.Key(ebiten.KeyUp, false, false))
	assert.Equal(t, 1, editor.Text().Caret(), "Up taken: the caret stays")
	assert.Equal(t, []ebiten.Key{ebiten.KeyUp}, taken)
	editor.Key(ebiten.KeyBackspace, false, false)
	assert.Equal(t, "b", editor.GetText(), "other keys still edit")
}

func TestEnterAddsALineWithoutSubmit(t *testing.T) {
	editor := newEditor(t, Options{})
	editor.Text().Type("one")
	assert.True(t, editor.Key(ebiten.KeyEnter, false, false))
	editor.Text().Type("two")
	assert.Equal(t, "one\ntwo", editor.GetText())
}

func TestRescale(t *testing.T) {
	editor := newEditor(t, Options{Padding: 2})
	width, height := editor.characterWidth, editor.lineHeight
	face := *editor.options.Face.(*text.GoTextFace)
	face.Size = 20
	editor.Rescale(&face, 4)
	assert.InDelta(t, 2*width, editor.characterWidth, 0.5, "measured again")
	assert.InDelta(t, 2*height, editor.lineHeight, 1.5)
	assert.Equal(t, 4, editor.options.Padding)
}

// Filling, the editor shows as many lines as its place has, and asks for
// no more than a line, so its place can shrink.
func TestFillsItsPlace(t *testing.T) {
	editor := newEditor(t, Options{Fill: true, MaxLines: 2})
	_, oneLine := editor.PreferredSize()
	editor.SetText(strings.Repeat("line\n", 50))
	_, many := editor.PreferredSize()
	assert.Equal(t, oneLine, many, "a line, whatever the text")
	editor.SetLocation(image.Rect(0, 0, 400, int(editor.lineHeight*10)+2*editor.options.Padding))
	assert.Equal(t, 10, editor.shownRows, "the rows its place has, not MaxLines")
}
