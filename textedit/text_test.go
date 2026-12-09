package textedit

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// rows writes a text's rows, joined by "|".
func rows(edited *Text) string {
	var parts []string
	for _, row := range edited.Rows() {
		parts = append(parts, edited.RowText(row))
	}
	return strings.Join(parts, "|")
}

func TestWrap(t *testing.T) {
	testCases := []struct {
		name  string
		text  string
		width int
		want  string
	}{
		{"no width: one row a line", "one two\nthree", 0, "one two|three"},
		{"empty", "", 5, ""},
		{"at the last space that fits", "one two three", 8, "one two |three"},
		{"a long word at the width", "abcdefghij", 4, "abcd|efgh|ij"},
		{"a word after a long one", "ab abcdefgh", 4, "ab |abcd|efgh"},
		{"empty lines kept", "a\n\nb", 5, "a||b"},
		{"tabs to the next stop", "\tab cd", 7, "\tab |cd"},
		{"a tab is a place to wrap", "\tab cd", 6, "\t|ab cd"},
		{"runes, not bytes", "äöü äöü", 4, "äöü |äöü"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			edited := New(testCase.text)
			edited.SetWidth(testCase.width)
			assert.Equal(t, testCase.want, rows(edited))
		})
	}
}

func TestPositions(t *testing.T) {
	edited := New("one two three\nfour")
	edited.SetWidth(8) // "one two |three|four"
	testCases := []struct {
		name   string
		offset int
		row    int
		column int
	}{
		{"start", 0, 0, 0},
		{"end of a wrapped row shows on the next", 8, 1, 0},
		{"end of a line stays on it", 13, 1, 5},
		{"after a line break", 14, 2, 0},
		{"the end", 18, 2, 4},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			row, column := edited.PositionOf(testCase.offset)
			assert.Equal(t, []int{testCase.row, testCase.column}, []int{row, column})
		})
	}

	assert.Equal(t, 4, edited.OffsetAt(0, 4))
	assert.Equal(t, 7, edited.OffsetAt(0, 20), "past a wrapped row: before its last space")
	assert.Equal(t, 13, edited.OffsetAt(1, 20), "past a line's last row: its end")
	assert.Equal(t, 0, edited.OffsetAt(-1, 3))
	assert.Equal(t, 18, edited.OffsetAt(9, 0))

	tabbed := New("\tx")
	assert.Equal(t, 0, tabbed.OffsetAt(0, 1), "in a tab's first half: before it")
	assert.Equal(t, 1, tabbed.OffsetAt(0, 2), "in its second half: after it")
}

func TestMoves(t *testing.T) {
	testCases := []struct {
		name   string
		text   string
		caret  int
		width  int
		motion Motion
		want   int
	}{
		{"left over a rune", "aä", 3, 0, Left, 1},
		{"right at the end", "ab", 2, 0, Right, 2},
		{"word left over spaces and a word", "one  two", 8, 0, WordLeft, 5},
		{"word left from a word's start", "one  two", 5, 0, WordLeft, 0},
		{"word left: punctuation is its own kind", "a.b", 3, 0, WordLeft, 2},
		{"word right over a word and spaces", "one  two", 0, 0, WordRight, 5},
		{"word right across a line", "one\n  two", 3, 0, WordRight, 6},
		{"row start of a wrapped row", "one two three", 10, 8, RowStart, 8},
		{"row end of a wrapped row", "one two three", 2, 8, RowEnd, 7},
		{"row end of a line", "one\ntwo", 0, 0, RowEnd, 3},
		{"up from the first row: the start", "one\ntwo", 2, 0, Up, 0},
		{"down from the last row: the end", "one\ntwo", 5, 0, Down, 7},
		{"down by a wrapped row", "one two three", 2, 8, Down, 10},
		{"text start", "a\nb", 3, 0, TextStart, 0},
		{"text end", "a\nb", 0, 0, TextEnd, 3},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			edited := New(testCase.text)
			edited.SetWidth(testCase.width)
			edited.SetCaret(testCase.caret, false)
			edited.Move(testCase.motion, false)
			assert.Equal(t, testCase.want, edited.Caret())
			assert.False(t, edited.HasSelection())
		})
	}
}

func TestUpAndDownKeepTheColumn(t *testing.T) {
	edited := New("long line\nab\nlong line")
	edited.SetCaret(7, false)
	edited.Move(Down, false)
	assert.Equal(t, 12, edited.Caret(), "the short line's end")
	edited.Move(Down, false)
	assert.Equal(t, 20, edited.Caret(), "back to column 7")
	edited.Move(Left, false)
	edited.Move(Up, false)
	assert.Equal(t, 12, edited.Caret())
	edited.Move(Up, false)
	assert.Equal(t, 6, edited.Caret(), "a sideways move set a new column")
}

func TestSelection(t *testing.T) {
	edited := New("one two")
	edited.SetCaret(0, false)
	edited.Move(WordRight, true)
	edited.Move(Right, true)
	assert.Equal(t, "one t", edited.SelectedText())

	edited.Move(Left, false)
	assert.Equal(t, 0, edited.Caret(), "left closes the selection at its start")
	assert.False(t, edited.HasSelection())

	edited.SetCaret(5, false)
	edited.SetCaret(2, true)
	assert.Equal(t, "e t", edited.SelectedText(), "a drag back")

	edited.SelectWord(5)
	assert.Equal(t, "two", edited.SelectedText())
	edited.SelectWord(3)
	assert.Equal(t, " ", edited.SelectedText())
	edited.SelectAll()
	assert.Equal(t, "one two", edited.SelectedText())
}

func TestEdits(t *testing.T) {
	testCases := []struct {
		name  string
		text  string
		start int
		end   int
		edit  func(edited *Text)
		want  string
		caret int
	}{
		{"type at the caret", "ac", 1, 1, func(edited *Text) { edited.Type("b") }, "abc", 2},
		{"type over the selection", "a-c", 1, 2, func(edited *Text) { edited.Type("b") }, "abc", 2},
		{"paste keeps line breaks, made plain", "", 0, 0, func(edited *Text) { edited.Paste("a\r\nb") }, "a\nb", 3},
		{"backspace a rune", "aä", 3, 3, func(edited *Text) { edited.Backspace() }, "a", 1},
		{"backspace at the start", "a", 0, 0, func(edited *Text) { edited.Backspace() }, "a", 0},
		{"delete", "ab", 0, 0, func(edited *Text) { edited.Delete() }, "b", 0},
		{"delete the selection", "abc", 0, 2, func(edited *Text) { edited.Delete() }, "c", 0},
		{"delete a word back", "one two", 7, 7, func(edited *Text) { edited.DeleteWordBack() }, "one ", 4},
		{"delete a word forward", "one two", 0, 0, func(edited *Text) { edited.DeleteWordForward() }, "two", 0},
		{"tab to the next stop", "ab", 2, 2, func(edited *Text) { edited.Tab() }, "ab  ", 4},
		{"tab on a new line", "abcde\nx", 7, 7, func(edited *Text) { edited.Tab() }, "abcde\nx   ", 10},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			edited := New(testCase.text)
			edited.SetCaret(testCase.start, false)
			edited.SetCaret(testCase.end, true)
			testCase.edit(edited)
			assert.Equal(t, testCase.want, edited.String())
			assert.Equal(t, testCase.caret, edited.Caret())
		})
	}

	edited := New("one two")
	edited.SetCaret(0, false)
	edited.Move(WordRight, true)
	assert.Equal(t, "one ", edited.Cut())
	assert.Equal(t, "two", edited.String())
}

func TestUndo(t *testing.T) {
	edited := New("")
	edited.Type("o")
	edited.Type("n")
	edited.Type("e")
	edited.Type("\n")
	edited.Type("t")
	edited.Type("w")
	assert.Equal(t, "one\ntw", edited.String())

	require.True(t, edited.Undo())
	assert.Equal(t, "one\n", edited.String(), "typed characters are one step")
	require.True(t, edited.Undo())
	assert.Equal(t, "one", edited.String(), "a line break is a step of its own")
	require.True(t, edited.Undo())
	assert.Equal(t, "", edited.String())
	assert.False(t, edited.Undo())

	require.True(t, edited.Redo())
	assert.Equal(t, "one", edited.String())
	assert.Equal(t, 3, edited.Caret())

	edited.Move(Left, false)
	edited.Type("x")
	assert.Equal(t, "onxe", edited.String())
	require.True(t, edited.Undo())
	assert.Equal(t, "one", edited.String(), "a move ends the typing step")
	edited.Type("!")
	assert.False(t, edited.Redo(), "an edit forgets what was undone")

	edited.SetText("fresh")
	assert.False(t, edited.Undo(), "a new text forgets undo")

	many := New("")
	for index := 0; index < maxUndo+10; index++ {
		many.Paste("x")
	}
	undone := 0
	for many.Undo() {
		undone++
	}
	assert.Equal(t, maxUndo, undone)
}

// TestImportsStayShareable keeps the model to the standard library, and
// the widget to it, ebiten and ebitenui.
func TestImportsStayShareable(t *testing.T) {
	allowed := map[string]func(path string) bool{
		".": func(path string) bool { return !strings.Contains(strings.Split(path, "/")[0], ".") },
		"editor": func(path string) bool {
			return !strings.Contains(strings.Split(path, "/")[0], ".") ||
				strings.HasPrefix(path, "github.com/hajimehoshi/ebiten/") ||
				strings.HasPrefix(path, "github.com/ebitenui/ebitenui/") ||
				path == "github.com/wolfgarnet/goreview/coreframe/textedit"
		},
	}
	for folder, allow := range allowed {
		files, err := filepath.Glob(filepath.Join(folder, "*.go"))
		require.NoError(t, err)
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			source, err := os.ReadFile(file)
			require.NoError(t, err)
			parsed, err := parser.ParseFile(token.NewFileSet(), file, source, parser.ImportsOnly)
			require.NoError(t, err)
			for _, imported := range parsed.Imports {
				path := strings.Trim(imported.Path.Value, `"`)
				assert.True(t, allow(path), "%s imports %s", file, path)
			}
		}
	}
}

func TestEdges(t *testing.T) {
	edited := New("\tx")
	edited.SetTabWidth(2)
	edited.SetWidth(2)
	assert.Equal(t, "\t|x", rows(edited), "a tab of 2 fills the row")

	runes := New("aä")
	runes.SetCaret(2, false)
	assert.Equal(t, 1, runes.Caret(), "inside a rune: back to its start")
	runes.SetCaret(99, false)
	assert.Equal(t, 3, runes.Caret(), "past the end: the end")

	words := New("one\n\ntwo")
	words.SelectWord(3)
	assert.Equal(t, "one", words.SelectedText(), "at a line's end: the word before")
	words.SelectWord(4)
	assert.False(t, words.HasSelection(), "an empty line: nothing")
	assert.Equal(t, 4, words.Caret())

	words.SelectAll()
	words.Move(Right, false)
	assert.Equal(t, 8, words.Caret(), "right closes the selection at its end")

	pasted := New("abc")
	pasted.Paste("")
	assert.False(t, pasted.Undo(), "pasting nothing is no step")
	pasted.SelectAll()
	pasted.Paste("")
	assert.Equal(t, "", pasted.String(), "pasting nothing over a selection removes it")
	pasted.Type("")
	assert.False(t, pasted.Redo())
}

func TestShownRows(t *testing.T) {
	edited := New("a\tb cd")
	edited.SetWidth(6) // "a\tb |cd"
	rows := edited.Rows()
	require.Len(t, rows, 2)
	assert.Equal(t, "a   b ", edited.ShownText(rows[0]), "the tab to the next stop")
	assert.Equal(t, "cd", edited.ShownText(rows[1]))
	assert.Equal(t, 4, edited.ColumnIn(rows[0], 2), "after the tab")
	assert.Equal(t, 6, edited.ColumnIn(rows[0], rows[0].End), "a wrapped row's end is in it")
	assert.Equal(t, 0, edited.ColumnIn(rows[1], 0), "clamped to the row")
}
