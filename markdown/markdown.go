// Package markdown renders GitHub Markdown as coloured text for a text area
// with one monospaced font: BBCode colour tags, no sizes or weights. It
// covers what descriptions written in it use: headings, emphasis, code,
// links, lists, task lists, quotes, rules, tables, and HTML comments and
// tags, which are dropped. Line breaks are kept, as GitHub keeps them.
package markdown

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Style is the colour of each kind of text, as #rrggbb.
type Style struct {
	Heading  string
	Strong   string
	Emphasis string
	Code     string
	Link     string
	Dim      string
	// Targets, when set, makes links clickable: each is written as the
	// text area's link, its ID its place in Targets, where its target is
	// added. Links then show without their address after them.
	Targets *[]string
}

var (
	commentPattern  = regexp.MustCompile(`(?s)<!--.*?(-->|$)`)
	headingPattern  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	rulePattern     = regexp.MustCompile(`^\s{0,3}([-*_])(\s*[-*_]){2,}\s*$`)
	fencePattern    = regexp.MustCompile("^\\s{0,3}(```+|~~~+)")
	bulletPattern   = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	taskPattern     = regexp.MustCompile(`^\[([ xX])\]\s+(.*)$`)
	orderedPattern  = regexp.MustCompile(`^(\s*)(\d+[.)])\s+(.*)$`)
	quotePattern    = regexp.MustCompile(`^\s{0,3}>\s?(.*)$`)
	separatorRow    = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
	setextPattern   = regexp.MustCompile(`^\s{0,3}(=+|-+)\s*$`)
	imageTagPattern = regexp.MustCompile(`(?i)<img\b[^>]*?\balt="([^"]*)"[^>]*>`)
	tagPattern      = regexp.MustCompile(`</?[a-zA-Z][a-zA-Z0-9-]*(\s[^<>]*)?/?>`)
	// bbcodePattern is the text the text area would read as BBCode.
	bbcodePattern = regexp.MustCompile(`(?i)\[(/?color|/?link)`)
)

// ruleWidth is how wide a rule is drawn.
const ruleWidth = 40

// Render turns Markdown into BBCode.
func Render(source string, style Style) string {
	source = strings.ReplaceAll(source, "\r\n", "\n")
	source = commentPattern.ReplaceAllString(source, "")
	lines := strings.Split(source, "\n")

	var output []string
	for index := 0; index < len(lines); index++ {
		line := strings.TrimRight(lines[index], " \t")

		if fence := fencePattern.FindStringSubmatch(line); fence != nil {
			marker := fence[1]
			index++
			for ; index < len(lines); index++ {
				if strings.HasPrefix(strings.TrimSpace(lines[index]), marker) {
					break
				}
				output = append(output, colour(style.Code, "    "+escape(expandTabs(lines[index]))))
			}
			continue
		}
		if strings.HasPrefix(strings.TrimLeft(line, " "), "|") && index+1 < len(lines) && separatorRow.MatchString(lines[index+1]) {
			var rows []string
			rows = append(rows, line)
			index += 2 // the separator row only says how to align
			for ; index < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[index]), "|"); index++ {
				rows = append(rows, lines[index])
			}
			index--
			output = append(output, table(rows, style)...)
			continue
		}
		if index+1 < len(lines) && strings.TrimSpace(line) != "" && !isBlock(line) {
			if setext := setextPattern.FindStringSubmatch(lines[index+1]); setext != nil {
				output = append(output, heading(strings.TrimSpace(line), setext[1][0] == '=', style)...)
				index++
				continue
			}
		}
		output = append(output, block(line, style)...)
	}
	return strings.Join(trimBlank(output), "\n")
}

// isBlock says whether a line starts a block of its own, so a line of
// dashes under it is not a heading underline.
func isBlock(line string) bool {
	return bulletPattern.MatchString(line) || orderedPattern.MatchString(line) ||
		quotePattern.MatchString(line) || headingPattern.MatchString(line) || rulePattern.MatchString(line)
}

// block renders one line outside code blocks and tables.
func block(line string, style Style) []string {
	if strings.TrimSpace(line) == "" {
		return []string{""}
	}
	if match := headingPattern.FindStringSubmatch(line); match != nil {
		return heading(match[2], len(match[1]) == 1, style)
	}
	if rulePattern.MatchString(line) {
		return []string{colour(style.Dim, strings.Repeat("─", ruleWidth))}
	}
	if match := quotePattern.FindStringSubmatch(line); match != nil {
		inner := block(match[1], style)
		for index, text := range inner {
			inner[index] = colour(style.Dim, "│ ") + text
		}
		return inner
	}
	if match := bulletPattern.FindStringSubmatch(line); match != nil {
		indent, text := expandTabs(match[1]), match[2]
		if task := taskPattern.FindStringSubmatch(text); task != nil {
			box := "[ ]"
			if task[1] != " " {
				box = "[x]"
			}
			return []string{indent + colour(style.Dim, box) + " " + inline(task[2], style)}
		}
		return []string{indent + colour(style.Dim, "•") + " " + inline(text, style)}
	}
	if match := orderedPattern.FindStringSubmatch(line); match != nil {
		return []string{expandTabs(match[1]) + colour(style.Dim, match[2]) + " " + inline(match[3], style)}
	}
	text := inline(strings.TrimSpace(line), style)
	if strings.TrimSpace(text) == "" {
		return nil // a line that held only HTML tags
	}
	return []string{text}
}

// heading is a heading's text in its colour, underlined when it is a top
// one (# or ===), with a blank line above to set it off.
func heading(text string, top bool, style Style) []string {
	rendered := colour(style.Heading, plainInline(text))
	if !top {
		return []string{"", rendered}
	}
	width := utf8.RuneCountInString(plainInline(text))
	return []string{"", rendered, colour(style.Dim, strings.Repeat("═", width))}
}

// table aligns a table's columns; the header row is in the strong colour.
func table(rows []string, style Style) []string {
	var cells [][]string
	var widths []int
	for _, row := range rows {
		row = strings.TrimSpace(row)
		row = strings.TrimPrefix(row, "|")
		row = strings.TrimSuffix(row, "|")
		var fields []string
		for column, field := range splitCells(row) {
			field = strings.TrimSpace(field)
			fields = append(fields, field)
			width := utf8.RuneCountInString(plainInline(field))
			if column >= len(widths) {
				widths = append(widths, width)
			} else {
				widths[column] = max(widths[column], width)
			}
		}
		cells = append(cells, fields)
	}
	var output []string
	for rowIndex, fields := range cells {
		var builder strings.Builder
		for column, field := range fields {
			if column > 0 {
				builder.WriteString(colour(style.Dim, " │ "))
			}
			text := inline(field, style)
			if rowIndex == 0 {
				text = colour(style.Strong, plainInline(field))
			}
			builder.WriteString(text)
			if column < len(fields)-1 {
				builder.WriteString(strings.Repeat(" ", widths[column]-utf8.RuneCountInString(plainInline(field))))
			}
		}
		output = append(output, builder.String())
		if rowIndex == 0 {
			var rule []string
			for _, width := range widths {
				rule = append(rule, strings.Repeat("─", width))
			}
			output = append(output, colour(style.Dim, strings.Join(rule, "─┼─")))
		}
	}
	return output
}

// splitCells splits a table row at pipes that are not escaped or in code.
func splitCells(row string) []string {
	var cells []string
	var current strings.Builder
	inCode := false
	for index := 0; index < len(row); index++ {
		character := row[index]
		switch {
		case character == '\\' && index+1 < len(row) && row[index+1] == '|':
			current.WriteByte('|')
			index++
			continue
		case character == '`':
			inCode = !inCode
		case character == '|' && !inCode:
			cells = append(cells, current.String())
			current.Reset()
			continue
		}
		current.WriteByte(character)
	}
	return append(cells, current.String())
}

// inline renders the spans of a line: code, images, links, emphasis,
// strikethrough, mentions and references; HTML tags are dropped.
func inline(text string, style Style) string {
	text = imageTagPattern.ReplaceAllString(text, "![$1]()")
	text = tagPattern.ReplaceAllString(text, "")
	return render(spans(text), style)
}

// plainInline is a span's text without its marks, for measuring and for
// text drawn in one colour.
func plainInline(text string) string {
	text = imageTagPattern.ReplaceAllString(text, "![$1]()")
	text = tagPattern.ReplaceAllString(text, "")
	var builder strings.Builder
	for _, piece := range spans(text) {
		builder.WriteString(piece.text)
	}
	return builder.String()
}

// kind is what a piece of inline text is.
type kind int

const (
	plain kind = iota
	code
	strong
	emphasis
	struck
	link
	address
	image
)

type piece struct {
	kind kind
	text string
	// target is where a link goes, and for an address the link it
	// belongs to.
	target string
}

var (
	linkPattern     = regexp.MustCompile(`^\[([^\]]*)\]\(([^)\s]*)(\s+"[^"]*")?\)`)
	autolinkPattern = regexp.MustCompile(`^<(https?://[^>\s]+)>`)
	urlPattern      = regexp.MustCompile(`^https?://[^\s<>()\[\]]*[^\s<>()\[\].,;:!?'"]`)
	mentionPattern  = regexp.MustCompile(`^@[A-Za-z0-9](?:[A-Za-z0-9-]*[A-Za-z0-9])?(?:/[A-Za-z0-9_.-]+)?|^#[0-9]+\b`)
)

// spans cuts inline Markdown into pieces. Emphasis inside emphasis is kept
// to one level: the outer kind wins, as a single colour can only show one.
func spans(text string) []piece {
	var pieces []piece
	var plainText strings.Builder
	flush := func() {
		if plainText.Len() > 0 {
			pieces = append(pieces, piece{kind: plain, text: plainText.String()})
			plainText.Reset()
		}
	}
	add := func(kind kind, content string) {
		flush()
		pieces = append(pieces, piece{kind: kind, text: content})
	}
	addLink := func(kind kind, content string, target string) {
		flush()
		pieces = append(pieces, piece{kind: kind, text: content, target: target})
	}
	for index := 0; index < len(text); {
		rest := text[index:]
		previous := rune(' ')
		if index > 0 {
			previous, _ = utf8.DecodeLastRuneInString(text[:index])
		}
		switch {
		case rest[0] == '\\' && len(rest) > 1 && strings.ContainsRune("\\`*_{}[]()#+-.!|~<>", rune(rest[1])):
			plainText.WriteByte(rest[1])
			index += 2
			continue
		case rest[0] == '`':
			ticks := len(rest) - len(strings.TrimLeft(rest, "`"))
			fence := rest[:ticks]
			if end := strings.Index(rest[ticks:], fence); end >= 0 {
				content := rest[ticks : ticks+end]
				if strings.HasPrefix(content, " ") && strings.HasSuffix(content, " ") && strings.TrimSpace(content) != "" {
					content = content[1 : len(content)-1]
				}
				add(code, content)
				index += 2*ticks + end
				continue
			}
		case strings.HasPrefix(rest, "!["):
			if match := linkPattern.FindStringSubmatch(rest[1:]); match != nil {
				add(image, "[image: "+plainOf(match[1])+"]")
				index += 1 + len(match[0])
				continue
			}
		case rest[0] == '[':
			if match := linkPattern.FindStringSubmatch(rest); match != nil {
				label := plainOf(match[1])
				addLink(link, label, match[2])
				if match[2] != "" && match[2] != label && !strings.HasPrefix(match[2], "#") {
					addLink(address, " ("+match[2]+")", match[2])
				}
				index += len(match[0])
				continue
			}
		case rest[0] == '<':
			if match := autolinkPattern.FindStringSubmatch(rest); match != nil {
				addLink(link, match[1], match[1])
				index += len(match[0])
				continue
			}
		case strings.HasPrefix(rest, "http://") || strings.HasPrefix(rest, "https://"):
			if match := urlPattern.FindString(rest); match != "" && !isWordRune(previous) {
				addLink(link, match, match)
				index += len(match)
				continue
			}
		case (rest[0] == '@' || rest[0] == '#') && !isWordRune(previous):
			if match := mentionPattern.FindString(rest); match != "" {
				add(link, match)
				index += len(match)
				continue
			}
		case strings.HasPrefix(rest, "~~"):
			if end := strings.Index(rest[2:], "~~"); end > 0 {
				add(struck, plainOf(rest[2:2+end]))
				index += 4 + end
				continue
			}
		case strings.HasPrefix(rest, "**") || strings.HasPrefix(rest, "__"):
			marker := rest[:2]
			if end := closing(rest[2:], marker); end > 0 && opens(previous, rest, 2, marker[0]) {
				add(strong, plainOf(rest[2:2+end]))
				index += 4 + end
				continue
			}
		case rest[0] == '*' || rest[0] == '_':
			marker := rest[:1]
			if end := closing(rest[1:], marker); end > 0 && opens(previous, rest, 1, marker[0]) {
				add(emphasis, plainOf(rest[1:1+end]))
				index += 2 + end
				continue
			}
		}
		character, size := utf8.DecodeRuneInString(rest)
		plainText.WriteRune(character)
		index += size
	}
	flush()
	return pieces
}

// opens says whether a run of emphasis markers can open emphasis: not
// followed by a space, and for underscores not inside a word, so
// snake_case stays as it is.
func opens(previous rune, rest string, width int, marker byte) bool {
	if width >= len(rest) || rest[width] == ' ' {
		return false
	}
	return marker != '_' || !isWordRune(previous)
}

// closing finds where emphasis closes: the marker, not after a space, and
// for underscores not followed by a word character.
func closing(text string, marker string) int {
	for start := 0; start < len(text); {
		end := strings.Index(text[start:], marker)
		if end < 0 {
			return -1
		}
		end += start
		after := end + len(marker)
		beforeSpace := end > 0 && text[end-1] == ' '
		next, _ := utf8.DecodeRuneInString(text[after:])
		// A marker followed by the same marker is part of a longer run.
		longer := after < len(text) && text[after] == marker[0]
		if end > 0 && !beforeSpace && !longer && (marker[0] != '_' || after >= len(text) || !isWordRune(next)) {
			return end
		}
		start = end + 1
	}
	return -1
}

// plainOf is inline Markdown's text without marks, for spans drawn in one
// colour.
func plainOf(text string) string {
	var builder strings.Builder
	for _, piece := range spans(text) {
		builder.WriteString(piece.text)
	}
	return builder.String()
}

func isWordRune(character rune) bool {
	return unicode.IsLetter(character) || unicode.IsDigit(character) || character == '_'
}

// render writes pieces as BBCode.
func render(pieces []piece, style Style) string {
	var builder strings.Builder
	for _, piece := range pieces {
		text := escape(piece.text)
		switch piece.kind {
		case code:
			builder.WriteString(colour(style.Code, text))
		case strong:
			builder.WriteString(colour(style.Strong, text))
		case emphasis:
			builder.WriteString(colour(style.Emphasis, text))
		case address:
			if style.Targets == nil || piece.target == "" {
				builder.WriteString(colour(style.Dim, text))
			}
		case struck, image:
			builder.WriteString(colour(style.Dim, text))
		case link:
			if style.Targets != nil && piece.target != "" {
				// The text area colours a link itself, idle and hovered.
				*style.Targets = append(*style.Targets, piece.target)
				builder.WriteString("[link=" + strconv.Itoa(len(*style.Targets)-1) + "]" + text + "[/link]")
				continue
			}
			builder.WriteString(colour(style.Link, text))
		default:
			builder.WriteString(text)
		}
	}
	return builder.String()
}

// Text is plain text in one colour, safe from being read as BBCode.
func Text(text string, hex string) string {
	return colour(hex, escape(text))
}

// KeepBrackets keeps every bracket in value from being read as a tag,
// keeping the text's width where it can: a space after a bracket becomes
// the no-break space escape uses, and only a bracket before anything else
// grows by one. Keys such as "[ / ]" so stay lined up in a column.
func KeepBrackets(value string) string {
	var escaped strings.Builder
	runes := []rune(value)
	for index := 0; index < len(runes); index++ {
		escaped.WriteRune(runes[index])
		if runes[index] != '[' {
			continue
		}
		escaped.WriteRune('\u00a0')
		if index+1 < len(runes) && runes[index+1] == ' ' {
			index++
		}
	}
	return escaped.String()
}

// colour wraps text in a colour tag; an empty colour leaves it as it is.
func colour(hex string, text string) string {
	if hex == "" || text == "" {
		return text
	}
	return "[color=" + hex + "]" + text + "[/color]"
}

// escape keeps text that looks like BBCode from being read as it. The
// lexer trims spaces in a tag's name but not a no-break space, which makes
// the name unknown, so the text is drawn as written. The font has no
// zero-width character to use instead.
func escape(text string) string {
	return bbcodePattern.ReplaceAllString(text, "[\u00a0$1")
}

func expandTabs(text string) string {
	return strings.ReplaceAll(text, "\t", "    ")
}

// trimBlank drops blank lines at the ends and runs of more than one.
func trimBlank(lines []string) []string {
	var output []string
	for _, line := range lines {
		if line == "" && (len(output) == 0 || output[len(output)-1] == "") {
			continue
		}
		output = append(output, line)
	}
	for len(output) > 0 && output[len(output)-1] == "" {
		output = output[:len(output)-1]
	}
	return output
}
