package markdown

import "strings"

// BlockKind is what a block of Markdown is.
type BlockKind int

const (
	// TextBlock is text: paragraphs, headings, lists, quotes, tables.
	TextBlock BlockKind = iota
	// CodeBlock is a fenced block of code.
	CodeBlock
	// DiagramBlock is a fenced block of Mermaid, to draw.
	DiagramBlock
)

// Block is a part of a Markdown source shown on its own.
type Block struct {
	Kind BlockKind
	// Source is the block as written: for text and code, Markdown that
	// Render shows as before, fences and all; for a diagram, what is
	// between its fences.
	Source string
	// Line is where it starts in the source, from 1.
	Line int
	// Language is a fenced block's, as written after its fence.
	Language string
}

// Blocks cuts Markdown into blocks: text, and the fenced blocks in it,
// those in Mermaid diagrams. Blank lines between blocks are left out; an
// unclosed fence runs to the end, as Render shows it, and is code even
// in Mermaid.
func Blocks(source string) []Block {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	lines := strings.Split(source, "\n")
	var blocks []Block
	var text []string
	textLine := 0
	flushText := func() {
		joined := strings.Trim(strings.Join(text, "\n"), "\n")
		if strings.TrimSpace(joined) != "" {
			blocks = append(blocks, Block{Kind: TextBlock, Source: joined, Line: textLine})
		}
		text, textLine = nil, 0
	}
	for index := 0; index < len(lines); index++ {
		line := strings.TrimRight(lines[index], " \t")
		fence := fencePattern.FindStringSubmatch(line)
		if fence == nil {
			if textLine == 0 && strings.TrimSpace(line) != "" {
				textLine = index + 1
			}
			if textLine != 0 {
				text = append(text, lines[index])
			}
			continue
		}
		flushText()
		start := index
		language := strings.ToLower(strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(line), "`~")))
		if space := strings.IndexAny(language, " \t{"); space >= 0 {
			language = language[:space]
		}
		var inner []string
		closed := false
		for index++; index < len(lines); index++ {
			if strings.HasPrefix(strings.TrimSpace(lines[index]), fence[1]) {
				closed = true
				break
			}
			inner = append(inner, lines[index])
		}
		block := Block{Kind: CodeBlock, Line: start + 1, Language: language}
		// A diagram whose fence isn't closed is still being written, as an
		// answer arrives: code until it is whole.
		if language == "mermaid" && closed {
			block.Kind, block.Source = DiagramBlock, strings.Join(inner, "\n")
		} else {
			end := index
			if !closed {
				end = len(lines) - 1
			}
			block.Source = strings.Join(lines[start:min(end+1, len(lines))], "\n")
		}
		blocks = append(blocks, block)
	}
	flushText()
	return blocks
}
