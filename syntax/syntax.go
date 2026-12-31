// Package syntax colours source code: it splits each line into spans of token
// kinds. Go, Python and JSON have highlighters of their own; every other
// language chroma knows is coloured by chroma.
package syntax

import (
	"encoding/json"
	"go/scanner"
	"go/token"
	"path"
	"strings"
)

// Kind is the colour class of a span.
type Kind int

const (
	Plain Kind = iota
	Keyword
	String
	Number
	Comment
	Builtin
	Function
	// The kinds below came later. A theme that doesn't colour one colours
	// its spans as their Base, so older themes look as they did.
	Type
	Constant
	Operator
	Punctuation
	Tag
	Attribute
	Decorator
)

// LastKind is the last kind there is.
const LastKind = Decorator

// Fallback is the kind a later kind shows as where a span names none:
// what that kind's spans were coloured as before it came.
var Fallback = map[Kind]Kind{
	Type: Builtin, Constant: Builtin, Operator: Plain, Punctuation: Plain,
	Tag: Function, Attribute: Function, Decorator: Function,
}

// Span is a byte range [Start, End) within one line.
type Span struct {
	Start int
	End   int
	Kind  Kind
	// Base is the kind it shows as in a theme that doesn't colour Kind:
	// what it was coloured as before Kind came. Kind itself for the first
	// kinds.
	Base Kind
}

// DefaultMaxBytes is the size over which a file stays uncoloured, unless the
// settings say otherwise: colouring a huge generated file would hold up
// loading.
const DefaultMaxBytes = 256 << 10

// Language is how a source is coloured: go, python, json, or the lower-case
// name of a chroma lexer, as "typescript".
type Language string

const (
	// None leaves a source uncoloured.
	None   Language = ""
	Go     Language = "go"
	Python Language = "python"
	JSON   Language = "json"
)

// Guess picks the language from the file name and content: Go for .go
// files, Python for .py, .pyi and .pyw, JSON for .json and .jsonc, the
// language chroma gives the name, JSON for content that parses as JSON, else None.
func Guess(name string, source string) Language {
	switch strings.ToLower(path.Ext(name)) {
	case ".go":
		return Go
	case ".py", ".pyi", ".pyw":
		return Python
	case ".json", ".jsonc":
		return JSON
	}
	if language := byFileName(name); language != None {
		return language
	}
	if IsJSON(source) {
		return JSON
	}
	return None
}

// IsJSON reports whether source is a JSON object or array.
func IsJSON(source string) bool {
	trimmed := strings.TrimSpace(source)
	if trimmed == "" || (trimmed[0] != '{' && trimmed[0] != '[') {
		return false
	}
	return json.Valid([]byte(trimmed))
}

// Highlight tokenizes a whole source and returns the spans of each line; the
// result has one entry per line of source, and no spans for None.
// Tokenizing the whole file, rather than line by line, keeps raw strings and
// block comments that span several lines coloured correctly.
func Highlight(source string, language Language) [][]Span {
	lines := newLiner(source)
	switch language {
	case Go:
		highlightGo(source, lines)
	case Python:
		highlightPython(source, lines)
	case JSON:
		highlightJSON(source, lines)
	case None:
	default:
		highlightChroma(source, language, lines)
	}
	return lines.spans
}

// liner hands out spans to the lines they fall on.
type liner struct {
	source     string
	lineStarts []int
	spans      [][]Span
	line       int
}

func newLiner(source string) *liner {
	lineStarts := []int{0}
	for index := 0; index < len(source); index++ {
		if source[index] == '\n' {
			lineStarts = append(lineStarts, index+1)
		}
	}
	return &liner{source: source, lineStarts: lineStarts, spans: make([][]Span, len(lineStarts))}
}

// add records the byte range [start, end) of the source as a kind, shown
// as itself. Ranges must come in order of start.
func (lines *liner) add(start int, end int, kind Kind) {
	lines.addAs(start, end, kind, kind)
}

// addAs records a range as a kind, shown as base where a theme doesn't
// colour the kind.
func (lines *liner) addAs(start int, end int, kind Kind, base Kind) {
	for lines.line+1 < len(lines.lineStarts) && lines.lineStarts[lines.line+1] <= start {
		lines.line++
	}
	// Split a token that crosses line ends into one span per line.
	for current := lines.line; start < end; current++ {
		lineEnd := len(lines.source)
		if current+1 < len(lines.lineStarts) {
			lineEnd = lines.lineStarts[current+1] - 1
		}
		stop := min(end, lineEnd)
		if stop > start {
			lines.spans[current] = append(lines.spans[current], Span{
				Start: start - lines.lineStarts[current],
				End:   stop - lines.lineStarts[current],
				Kind:  kind,
				Base:  base,
			})
		}
		if current+1 >= len(lines.lineStarts) {
			break
		}
		start = lines.lineStarts[current+1]
	}
}

func highlightGo(source string, lines *liner) {
	add := lines.add

	fileSet := token.NewFileSet()
	file := fileSet.AddFile("", fileSet.Base(), len(source))
	var tokenizer scanner.Scanner
	tokenizer.Init(file, []byte(source), func(token.Position, string) {}, scanner.ScanComments)

	type pending struct {
		start     int
		end       int
		valid     bool
		afterType bool
	}
	var lastIdentifier pending
	// afterType is set after the keyword type: the name that follows is a
	// type's.
	afterType := false

	for {
		position, kind, literal := tokenizer.Scan()
		if kind == token.EOF {
			break
		}
		if kind == token.SEMICOLON && literal == "\n" {
			continue // inserted automatically, not in the source
		}
		start := file.Offset(position)

		if lastIdentifier.valid {
			identifierKind, base := identifierKindOf(source[lastIdentifier.start:lastIdentifier.end], kind == token.LPAREN, lastIdentifier.afterType)
			if identifierKind != Plain {
				lines.addAs(lastIdentifier.start, lastIdentifier.end, identifierKind, base)
			}
			lastIdentifier.valid = false
		}

		length := len(literal)
		if literal == "" {
			length = len(kind.String())
		}
		end := min(start+length, len(source))
		if kind == token.COMMENT || kind == token.STRING {
			end = tokenEnd(source, start, kind)
		}

		switch {
		case kind == token.IDENT:
			lastIdentifier = pending{start: start, end: end, valid: true, afterType: afterType}
		case kind.IsKeyword():
			add(start, end, Keyword)
		case goPunctuation[kind]:
			lines.addAs(start, end, Punctuation, Plain)
		case kind.IsOperator():
			lines.addAs(start, end, Operator, Plain)
		case kind == token.STRING || kind == token.CHAR:
			add(start, end, String)
		case kind == token.INT || kind == token.FLOAT || kind == token.IMAG:
			add(start, end, Number)
		case kind == token.COMMENT:
			add(start, end, Comment)
		}
		if kind != token.COMMENT {
			afterType = kind == token.TYPE
		}
	}
	if lastIdentifier.valid {
		identifierKind, base := identifierKindOf(source[lastIdentifier.start:lastIdentifier.end], false, lastIdentifier.afterType)
		if identifierKind != Plain {
			lines.addAs(lastIdentifier.start, lastIdentifier.end, identifierKind, base)
		}
	}
}

// identifierKindOf is a Go name's kind, and what it shows as without its
// own colour: a predeclared type, constant or function, a function called,
// or a type declared.
func identifierKindOf(name string, called bool, declaredType bool) (Kind, Kind) {
	switch {
	case predeclaredConstants[name]:
		return Constant, Builtin
	case predeclaredTypes[name]:
		return Type, Builtin
	case builtins[name]:
		return Builtin, Builtin
	case called:
		return Function, Function
	case declaredType:
		return Type, Plain
	}
	return Plain, Plain
}

// goPunctuation are Go's tokens that group and separate, not operate.
var goPunctuation = map[token.Token]bool{
	token.LPAREN: true, token.RPAREN: true, token.LBRACK: true, token.RBRACK: true,
	token.LBRACE: true, token.RBRACE: true, token.COMMA: true, token.PERIOD: true,
	token.SEMICOLON: true, token.COLON: true,
}

var predeclaredConstants = map[string]bool{"true": true, "false": true, "nil": true, "iota": true}

var predeclaredTypes = map[string]bool{
	"bool": true, "byte": true, "rune": true, "string": true, "error": true, "any": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true,
	"float32": true, "float64": true, "complex64": true, "complex128": true, "comparable": true,
}

// tokenEnd measures comments and strings in the source itself: the scanner's
// literal drops carriage returns, so its length can fall short.
func tokenEnd(source string, start int, kind token.Token) int {
	rest := source[start:]
	switch {
	case kind == token.COMMENT && strings.HasPrefix(rest, "//"):
		if index := strings.IndexByte(rest, '\n'); index >= 0 {
			return start + index
		}
		return len(source)
	case kind == token.COMMENT:
		if index := strings.Index(rest[2:], "*/"); index >= 0 {
			return start + 2 + index + 2
		}
		return len(source)
	case strings.HasPrefix(rest, "`"):
		if index := strings.IndexByte(rest[1:], '`'); index >= 0 {
			return start + 1 + index + 1
		}
		return len(source)
	}
	// An interpreted string ends at the first unescaped quote on its line.
	for index := 1; index < len(rest); index++ {
		switch rest[index] {
		case '\\':
			index++
		case '"', '\n':
			return start + index + 1
		}
	}
	return len(source)
}

// builtins are Go's predeclared functions.
var builtins = map[string]bool{
	"append": true, "cap": true, "clear": true, "close": true, "complex": true, "copy": true,
	"delete": true, "imag": true, "len": true, "make": true, "max": true, "min": true,
	"new": true, "panic": true, "print": true, "println": true, "real": true, "recover": true,
}
