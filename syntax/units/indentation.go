package units

import "strings"

// indentationFinder finds blocks by how far lines are set in.
type indentationFinder struct {
	lines    []string
	tabWidth int
	// maxLines caps what around shows whole.
	maxLines int
}

func newIndentationFinder(source string, tabWidth int) *indentationFinder {
	return &indentationFinder{
		lines:    strings.Split(strings.TrimSuffix(source, "\n"), "\n"),
		tabWidth: max(1, tabWidth),
	}
}

// indent is a line's indentation in columns, or -1 for a blank line.
func (finder *indentationFinder) indent(line int) int {
	columns := 0
	for _, character := range finder.lines[line] {
		switch character {
		case ' ':
			columns++
		case '\t':
			columns += finder.tabWidth - columns%finder.tabWidth
		default:
			return columns
		}
	}
	return -1
}

// block finds the block lines first to last are indented within: up to the
// nearest line above indented less (the block's header), down to where
// indentation returns to the header's, taking a closing line at the header's
// indent with it. Lines at the top level are in none.
func (finder *indentationFinder) block(first int, last int) (span, bool) {
	if first >= len(finder.lines) {
		return span{}, false
	}
	last = min(last, len(finder.lines)-1)
	base := -1
	for line := first; line <= last; line++ {
		if indent := finder.indent(line); indent >= 0 && (base < 0 || indent < base) {
			base = indent
		}
	}
	if base <= 0 {
		return span{}, false // top level, or only blank lines
	}
	header := first - 1
	for ; header >= 0; header-- {
		if indent := finder.indent(header); indent >= 0 && indent < base {
			break
		}
	}
	if header < 0 {
		return span{}, false
	}
	headerIndent := finder.indent(header)
	end := len(finder.lines) - 1
	for next := last + 1; next < len(finder.lines); next++ {
		indent := finder.indent(next)
		if indent < 0 || indent > headerIndent {
			continue
		}
		end = next - 1
		if indent == headerIndent && closes(finder.lines[next]) {
			end = next
		}
		break
	}
	for end > last && finder.indent(end) < 0 {
		end-- // blank lines after it are no part of the block
	}
	return span{header, end}, true
}

// around is the block, or its header alone when it is longer than maxLines.
func (finder *indentationFinder) around(first int, last int) ([]span, bool) {
	block, ok := finder.block(first, last)
	switch {
	case !ok:
		return nil, false
	case block.size() > finder.maxLines:
		return []span{{block.first, block.first}}, false
	}
	return []span{block}, true
}

// closes reports whether a line ends a block: a closing bracket or tag, or an
// end keyword.
func closes(line string) bool {
	trimmed := strings.TrimSpace(line)
	for _, prefix := range []string{"}", "]", ")", "</", "end"} {
		if strings.HasPrefix(trimmed, prefix) {
			return true
		}
	}
	return false
}
