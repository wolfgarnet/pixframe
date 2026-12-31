// Package python splits Python source into tokens, for colouring it and for
// finding its units. It stands code that doesn't parse: a string left open
// ends at its line, and a bracket left open at the next statement that can't
// be inside one.
package python

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Kind is what a token is.
type Kind int

const (
	// Newline ends a logical line: none is given inside brackets, strings
	// or after a backslash.
	Newline Kind = iota
	// Name is an identifier or a keyword.
	Name
	Number
	// String is a string, or a piece of one with fields: the fields'
	// tokens come between its pieces.
	String
	Comment
	Operator
	// Punctuation groups and separates.
	Punctuation
)

// formFeed is a blank between pages of a source. It is a number, as it is no
// character to draw.
const formFeed = 0x0C

// Token is the byte range [Start, End) of a source.
type Token struct {
	Kind  Kind
	Start int
	End   int
	// Depth is how many brackets it is in; a bracket itself is outside.
	Depth int
}

// Tokens splits a source, whole.
func Tokens(source string) []Token {
	reader := &reader{source: source, lineStart: true}
	for reader.index < len(source) {
		reader.next()
	}
	return reader.tokens
}

type reader struct {
	source string
	index  int
	tokens []Token
	depth  int
	// floor is the depth a closing bracket can't go below: that of the
	// field of a string being read.
	floor int
	// lineStart says no token came yet on this line of the source.
	lineStart bool
}

func (reader *reader) add(kind Kind, start int, end int) {
	if end > start {
		reader.tokens = append(reader.tokens, Token{Kind: kind, Start: start, End: end, Depth: reader.depth})
	}
	reader.lineStart = false
}

// at is the byte some places on, 0 past the end.
func (reader *reader) at(offset int) byte {
	if index := reader.index + offset; index < len(reader.source) {
		return reader.source[index]
	}
	return 0
}

// next reads one token, or what is between tokens.
func (reader *reader) next() {
	start := reader.index
	character := reader.at(0)
	switch {
	case character == '\n':
		if reader.depth == 0 {
			reader.add(Newline, start, start+1)
		}
		reader.index++
		reader.lineStart = true
	case character == ' ' || character == '\t' || character == '\r' || character == formFeed:
		reader.index++
	case character == '\\':
		reader.index++
		reader.skipLineEnd()
	case character == '#':
		reader.index = len(reader.source)
		if length := strings.IndexByte(reader.source[start:], '\n'); length >= 0 {
			reader.index = start + length
		}
		reader.add(Comment, start, start+len(strings.TrimRight(reader.source[start:reader.index], "\r")))
	case character == '"' || character == '\'':
		reader.text("")
	case isDigit(character) || character == '.' && isDigit(reader.at(1)):
		reader.number()
	case nameLength(reader.source[start:]) > 0:
		reader.name()
	case strings.IndexByte("([{", character) >= 0:
		reader.index++
		reader.add(Punctuation, start, reader.index)
		reader.depth++
	case strings.IndexByte(")]}", character) >= 0:
		reader.index++
		reader.depth = max(reader.depth-1, reader.floor)
		reader.add(Punctuation, start, reader.index)
	default:
		reader.operator()
	}
}

// skipLineEnd goes past one line end, if it is next.
func (reader *reader) skipLineEnd() {
	if reader.at(0) == '\r' && reader.at(1) == '\n' {
		reader.index++
	}
	if reader.at(0) == '\n' {
		reader.index++
	}
}

func isDigit(character byte) bool { return character >= '0' && character <= '9' }

// nameLength is how many bytes of a name a text starts with.
func nameLength(text string) int {
	for index, character := range text {
		switch {
		case character == '_' || unicode.IsLetter(character):
		case index > 0 && (unicode.IsDigit(character) || unicode.IsMark(character)):
		default:
			return index
		}
	}
	return len(text)
}

// statements are keywords that only start a statement, so one at the start of
// a line says that a bracket before it was left open.
var statements = map[string]bool{
	"assert": true, "break": true, "class": true, "continue": true, "def": true, "del": true, "except": true,
	"finally": true, "global": true, "import": true, "nonlocal": true, "pass": true, "raise": true,
	"return": true, "try": true, "while": true, "with": true,
}

func (reader *reader) name() {
	start := reader.index
	reader.index += nameLength(reader.source[start:])
	name := reader.source[start:reader.index]
	if quote := reader.at(0); (quote == '"' || quote == '\'') && isPrefix(name) {
		reader.index = start
		reader.text(name)
		return
	}
	if reader.lineStart && reader.depth > 0 && reader.floor == 0 && (statements[name] || name == "async" && reader.definesAsync()) {
		reader.depth = 0
		reader.add(Newline, start-1, start)
	}
	reader.add(Name, start, reader.index)
}

// definesAsync says whether def is next, after async.
func (reader *reader) definesAsync() bool {
	rest := strings.TrimLeft(reader.source[reader.index:min(reader.index+16, len(reader.source))], " \t")
	return strings.HasPrefix(rest, "def ")
}

// isPrefix says whether a name before a quote is part of the string.
func isPrefix(name string) bool {
	switch strings.ToLower(name) {
	case "r", "b", "u", "f", "t", "br", "rb", "fr", "rf", "tr", "rt":
		return true
	}
	return false
}

func (reader *reader) number() {
	start := reader.index
	hexadecimal := reader.at(0) == '0' && (reader.at(1) == 'x' || reader.at(1) == 'X')
	for ; reader.index < len(reader.source); reader.index++ {
		character := reader.at(0)
		exponent := (character == '+' || character == '-') && !hexadecimal && reader.index > start &&
			strings.IndexByte("eE", reader.source[reader.index-1]) >= 0
		letter := character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z'
		if !isDigit(character) && !letter && !exponent && character != '.' && character != '_' {
			break
		}
	}
	reader.add(Number, start, reader.index)
}

// operators are those longer than a character, the longest first.
var operators = []string{
	"**=", "//=", ">>=", "<<=", "...",
	"**", "//", ">>", "<<", "<=", ">=", "==", "!=", "->", ":=", "+=", "-=", "*=", "/=", "%=", "&=", "|=", "^=", "@=",
}

func (reader *reader) operator() {
	start := reader.index
	for _, operator := range operators {
		if strings.HasPrefix(reader.source[start:], operator) {
			reader.index += len(operator)
			reader.add(Operator, start, reader.index)
			return
		}
	}
	_, size := utf8.DecodeRuneInString(reader.source[start:])
	reader.index += size
	switch character := reader.source[start]; {
	case strings.IndexByte(",:.;", character) >= 0:
		reader.add(Punctuation, start, reader.index)
	case strings.IndexByte("+-*/%&|^~<>=@!", character) >= 0:
		reader.add(Operator, start, reader.index)
	}
}

// text reads a string that starts with a prefix.
func (reader *reader) text(prefix string) {
	piece := reader.index
	prefix = strings.ToLower(prefix)
	raw := strings.Contains(prefix, "r")
	fields := strings.ContainsAny(prefix, "ft")
	reader.index += len(prefix)
	quote := reader.source[reader.index : reader.index+1]
	if triple := strings.Repeat(quote, 3); strings.HasPrefix(reader.source[reader.index:], triple) {
		quote = triple
	}
	reader.index += len(quote)
	for reader.index < len(reader.source) {
		switch character := reader.at(0); {
		case strings.HasPrefix(reader.source[reader.index:], quote):
			reader.index += len(quote)
			reader.add(String, piece, reader.index)
			return
		case character == '\n' && len(quote) == 1:
			reader.add(String, piece, reader.index)
			return
		case character == '\\':
			reader.escape(raw, fields)
		case fields && character == '{' && reader.at(1) == '{':
			reader.index += 2
		case fields && character == '{':
			reader.add(String, piece, reader.index)
			reader.field(quote)
			piece = reader.index
		default:
			reader.index++
		}
	}
	reader.add(String, piece, reader.index)
}

// escape goes past a backslash in a string and what it escapes. In a raw
// string too, a quote after one doesn't end the string.
func (reader *reader) escape(raw bool, fields bool) {
	reader.index++
	switch character := reader.at(0); {
	case character == '\r' || character == '\n':
		reader.skipLineEnd()
	case fields && character == '{':
		// A field still starts here.
	case fields && !raw && character == 'N' && reader.at(1) == '{':
		// A character by its name, not a field.
		reader.index += 2
	case reader.index < len(reader.source):
		reader.index++
	}
}

// field reads a {field} of a string with that quote, its format included.
func (reader *reader) field(quote string) {
	depth, floor := reader.depth, reader.floor
	defer func() { reader.depth, reader.floor = depth, floor }()
	mark := func() {
		reader.index++
		reader.add(Punctuation, reader.index-1, reader.index)
	}
	mark()
	reader.depth++
	reader.floor = reader.depth
	for reader.index < len(reader.source) {
		character := reader.at(0)
		outside := reader.depth == reader.floor
		switch {
		case character == '\n' && len(quote) == 1:
			return // left open
		case outside && character == '}':
			mark()
			return
		case outside && character == ':':
			mark()
			reader.format(quote)
			return
		default:
			reader.next()
		}
	}
}

// format reads a field's format, which may have fields of its own, and the
// brace that ends both.
func (reader *reader) format(quote string) {
	piece := reader.index
	for reader.index < len(reader.source) {
		character := reader.at(0)
		switch {
		case character == '\n' && len(quote) == 1, strings.HasPrefix(reader.source[reader.index:], quote):
			reader.add(String, piece, reader.index)
			return // left open
		case character == '{':
			reader.add(String, piece, reader.index)
			reader.field(quote)
			piece = reader.index
		case character == '}':
			reader.add(String, piece, reader.index)
			reader.index++
			reader.add(Punctuation, reader.index-1, reader.index)
			return
		default:
			reader.index++
		}
	}
	reader.add(String, piece, reader.index)
}
