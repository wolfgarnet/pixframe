package textedit

import (
	"strings"
	"unicode/utf8"
)

// Rows are the text's shown rows: one per line, a line longer than the
// width wrapped into several. There is always at least one.
func (edited *Text) Rows() []Row { return edited.rows }

// RowText is a row's text.
func (edited *Text) RowText(row Row) string { return edited.text[row.Start:row.End] }

// wrap works the rows out again. A line wraps after the last space that
// fits, or at the width when a word is longer; the space stays at the end
// of its row.
func (edited *Text) wrap() {
	edited.rows = edited.rows[:0]
	start := 0
	for {
		end := strings.IndexByte(edited.text[start:], '\n')
		if end < 0 {
			end = len(edited.text)
		} else {
			end += start
		}
		edited.wrapLine(start, end)
		if end == len(edited.text) {
			return
		}
		start = end + 1
	}
}

func (edited *Text) wrapLine(start int, end int) {
	if edited.width <= 0 {
		edited.rows = append(edited.rows, Row{start, end})
		return
	}
	rowStart, column, lastBreak := start, 0, -1
	for offset := start; offset < end; {
		character, size := utf8.DecodeRuneInString(edited.text[offset:])
		width := edited.runeWidth(character, column)
		if column+width > edited.width && offset > rowStart {
			cut := offset
			if lastBreak > rowStart {
				cut = lastBreak
			}
			edited.rows = append(edited.rows, Row{rowStart, cut})
			rowStart, lastBreak = cut, -1
			column = edited.columns(rowStart, offset)
			continue
		}
		column += width
		offset += size
		if character == ' ' || character == '\t' {
			lastBreak = offset
		}
	}
	edited.rows = append(edited.rows, Row{rowStart, end})
}

// runeWidth is a rune's columns at a column: a tab runs to the next stop.
func (edited *Text) runeWidth(character rune, column int) int {
	if character == '\t' {
		return edited.tabWidth - column%edited.tabWidth
	}
	return 1
}

// columns counts the columns from one offset to another in a row.
func (edited *Text) columns(from int, to int) int {
	column := 0
	for _, character := range edited.text[from:to] {
		column += edited.runeWidth(character, column)
	}
	return column
}

// lastOfLine says whether a row ends its line: the text's end or a line
// break follows.
func (edited *Text) lastOfLine(row int) bool {
	end := edited.rows[row].End
	return end == len(edited.text) || edited.text[end] == '\n'
}

// rowOf is the row an offset shows on. An offset at the end of a wrapped
// row is the next row's start, and shows there.
func (edited *Text) rowOf(offset int) int {
	for index, row := range edited.rows {
		if offset < row.Start {
			return max(index-1, 0)
		}
		if offset < row.End || offset == row.End && edited.lastOfLine(index) {
			return index
		}
	}
	return len(edited.rows) - 1
}

// Position is the caret's row and column.
func (edited *Text) Position() (int, int) { return edited.PositionOf(edited.caret) }

// PositionOf is an offset's row and column.
func (edited *Text) PositionOf(offset int) (int, int) {
	row := edited.rowOf(offset)
	return row, edited.columns(edited.rows[row].Start, offset)
}

// OffsetAt is the offset nearest a row and column, as a click picks: the
// boundary before a character when the column is in its first half. Past
// the end of a wrapped row it stops before the row's last character, which
// would show at the next row's start.
func (edited *Text) OffsetAt(row int, column int) int {
	if row < 0 {
		return 0
	}
	if row >= len(edited.rows) {
		return len(edited.text)
	}
	bounds := edited.rows[row]
	end := bounds.End
	if !edited.lastOfLine(row) && end > bounds.Start {
		_, size := utf8.DecodeLastRuneInString(edited.text[bounds.Start:end])
		end -= size
	}
	at := 0
	for offset := bounds.Start; offset < end; {
		character, size := utf8.DecodeRuneInString(edited.text[offset:])
		width := edited.runeWidth(character, at)
		if column < at+(width+1)/2 {
			return offset
		}
		at += width
		offset += size
	}
	return end
}

// ColumnIn is an offset's column in a row, the offset between the row's
// start and end. Unlike PositionOf, the end of a wrapped row counts as in
// it, for drawing a selection to there.
func (edited *Text) ColumnIn(row Row, offset int) int {
	return edited.columns(row.Start, min(max(offset, row.Start), row.End))
}

// ShownText is a row's text as drawn in a monospaced face: tabs as spaces
// to the next tab stop.
func (edited *Text) ShownText(row Row) string {
	value := edited.text[row.Start:row.End]
	if !strings.Contains(value, "\t") {
		return value
	}
	var builder strings.Builder
	column := 0
	for _, character := range value {
		width := edited.runeWidth(character, column)
		if character == '\t' {
			builder.WriteString(strings.Repeat(" ", width))
		} else {
			builder.WriteRune(character)
		}
		column += width
	}
	return builder.String()
}
