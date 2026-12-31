package syntax

import (
	path "path"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/lexers"
)

// Lookup finds the language a name stands for: go, python, json, or a language
// chroma knows by its name, an alias or a file extension, as "typescript"
// for "ts" and "yaml" for "yml".
func Lookup(name string) (Language, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return None, false
	}
	// chroma's own lookup guesses widely; only an exact name or alias, or
	// a real extension, counts here, so a misspelling is refused.
	if lexer := lexers.Get(name); lexer != nil {
		config := lexer.Config()
		exact := strings.EqualFold(config.Name, name) || slices.ContainsFunc(config.Aliases, func(alias string) bool {
			return strings.EqualFold(alias, name)
		})
		if exact {
			language := fromLexer(lexer)
			return language, language != None
		}
	}
	if !strings.ContainsAny(name, "./*?[ ") {
		if language := byFileName("file." + name); language != None {
			return language, true
		}
	}
	return None, false
}

// byFileName is the language chroma gives a file name, None for none or
// plain text.
func byFileName(name string) Language {
	base := path.Base(name)
	if language, ok := fileNames[base]; ok {
		return language
	}
	if language, ok := matched.Load(base); ok {
		return language.(Language)
	}
	language := None
	if lexer := lexers.Match(base); lexer != nil {
		language = fromLexer(lexer)
	}
	matched.Store(base, language)
	return language
}

// matched remembers chroma's answer by file name: it tries every lexer's
// patterns in turn, a few milliseconds a name, and a review asks for each
// file several times.
var matched sync.Map

// fileNames are names chroma takes for something else: Go's module files
// end in .mod and .sum, which chroma gives to other languages.
var fileNames = map[string]Language{"go.mod": None, "go.sum": None, "go.work": None, "go.work.sum": None}

// fromLexer names a chroma lexer as a language. Go, Python and JSON
// are ours.
func fromLexer(lexer chroma.Lexer) Language {
	switch name := strings.ToLower(lexer.Config().Name); name {
	case "go":
		return Go
	case "python":
		return Python
	case "json":
		return JSON
	case "plaintext", "plain text", "text":
		return None
	default:
		return Language(name)
	}
}

// highlightChroma colours a source with chroma's lexer for the language.
func highlightChroma(source string, language Language, lines *liner) {
	lexer := lexers.Get(string(language))
	// chroma reads runes: offsets would drift on bytes that aren't UTF-8.
	if lexer == nil || !utf8.ValidString(source) {
		return
	}
	// Line ends stay as they are, so offsets match the source.
	iterator, err := chroma.Coalesce(lexer).Tokenise(&chroma.TokeniseOptions{State: "root"}, source)
	if err != nil {
		return
	}
	offset := 0
	for token := iterator(); token != chroma.EOF; token = iterator() {
		start := offset
		offset += len(token.Value)
		if start >= len(source) {
			break // a final newline chroma added
		}
		if kind, base := kindOf(token.Type); kind != Plain {
			lines.addAs(start, min(offset, len(source)), kind, base)
		}
	}
}

// kindOf maps a chroma token type onto the kinds themes colour, and the
// kind it shows as in a theme that doesn't colour that one.
func kindOf(tokenType chroma.TokenType) (Kind, Kind) {
	switch {
	case tokenType == chroma.KeywordType:
		return Type, Builtin
	case tokenType == chroma.KeywordConstant:
		return Constant, Builtin
	case tokenType.InCategory(chroma.Keyword):
		return Keyword, Keyword
	case tokenType == chroma.NameBuiltin || tokenType == chroma.NameBuiltinPseudo:
		return Builtin, Builtin
	case tokenType == chroma.NameFunction || tokenType == chroma.NameFunctionMagic:
		return Function, Function
	case tokenType == chroma.NameTag:
		return Tag, Function
	case tokenType == chroma.NameAttribute:
		return Attribute, Function
	case tokenType == chroma.NameDecorator:
		return Decorator, Function
	case tokenType == chroma.NameClass:
		return Type, Plain
	case tokenType == chroma.NameConstant:
		return Constant, Plain
	case tokenType.InSubCategory(chroma.LiteralString):
		return String, String
	case tokenType.InSubCategory(chroma.LiteralNumber) || tokenType == chroma.LiteralDate:
		return Number, Number
	case tokenType == chroma.CommentPreproc || tokenType == chroma.CommentPreprocFile:
		return Keyword, Keyword
	case tokenType.InCategory(chroma.Comment):
		return Comment, Comment
	case tokenType == chroma.GenericHeading || tokenType == chroma.GenericSubheading:
		return Keyword, Keyword
	case tokenType.InCategory(chroma.Operator):
		return Operator, Plain
	case tokenType.InCategory(chroma.Punctuation):
		return Punctuation, Plain
	}
	return Plain, Plain
}
