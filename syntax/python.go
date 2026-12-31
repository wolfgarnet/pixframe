package syntax

import "github.com/wolfgarnet/pixframe/syntax/internal/python"

// highlightPython colours Python as Go is: what is called, declared or
// predeclared is told from other names.
func highlightPython(source string, lines *liner) {
	tokens := python.Tokens(source)
	text := func(index int) string {
		if index < 0 || index >= len(tokens) || tokens[index].Kind == python.Newline {
			return ""
		}
		return source[tokens[index].Start:tokens[index].End]
	}
	// starts says the token is the first of a statement.
	starts := true
	for index := 0; index < len(tokens); index++ {
		token := tokens[index]
		first := starts
		switch token.Kind {
		case python.Newline:
			starts = true
			continue
		case python.Comment:
			lines.add(token.Start, token.End, Comment)
			continue // the statement is still to start
		}
		starts = token.Depth == 0 && text(index) == ";"
		switch token.Kind {
		case python.Number:
			lines.add(token.Start, token.End, Number)
		case python.String:
			lines.add(token.Start, token.End, String)
		case python.Punctuation:
			lines.addAs(token.Start, token.End, Punctuation, Plain)
		case python.Operator:
			if first && text(index) == "@" && index+1 < len(tokens) && tokens[index+1].Kind == python.Name {
				index++
				for text(index+1) == "." && index+2 < len(tokens) && tokens[index+2].Kind == python.Name {
					index += 2
				}
				lines.addAs(token.Start, tokens[index].End, Decorator, Function)
				continue
			}
			lines.addAs(token.Start, token.End, Operator, Plain)
		case python.Name:
			kind, base := pythonNameKind(text(index), text(index-1), text(index+1), token.Depth > 0)
			if first && pythonSoftKeyword(tokens, index, text) {
				kind, base = Keyword, Keyword
				if text(index) == "type" {
					index++
					lines.add(token.Start, token.End, Keyword)
					token, kind, base = tokens[index], Type, Plain
				}
			}
			if kind != Plain {
				lines.addAs(token.Start, token.End, kind, base)
			}
		}
	}
}

// pythonNameKind is a name's kind, and what it shows as without its own
// colour, by the tokens beside it.
func pythonNameKind(name string, before string, after string, bracketed bool) (Kind, Kind) {
	switch {
	case pythonConstants[name] && before != ".":
		return Constant, Builtin
	case pythonKeywords[name]:
		return Keyword, Keyword
	case before == "def":
		return Function, Function
	case before == "class":
		return Type, Plain
	case bracketed && after == "=":
		return Plain, Plain // an argument's name, whatever else it names
	case before == ".":
	case pythonTypes[name]:
		return Type, Builtin
	case pythonBuiltins[name]:
		return Builtin, Builtin
	}
	if after == "(" {
		return Function, Function
	}
	return Plain, Plain
}

// pythonSoftKeyword says whether a name that starts a statement is a keyword
// there: match and case before a pattern and a colon, type before a name that
// is declared. Elsewhere they are names as any.
func pythonSoftKeyword(tokens []python.Token, index int, text func(index int) string) bool {
	if index+1 >= len(tokens) {
		return false
	}
	after := tokens[index+1]
	switch text(index) {
	case "type":
		return after.Kind == python.Name && !pythonKeywords[text(index+1)] && (text(index+2) == "=" || text(index+2) == "[")
	case "match", "case":
		switch after.Kind {
		case python.Name, python.Number, python.String:
		default:
			switch text(index + 1) {
			case "(", "[", "{", "-", "*", "~", "...":
			default:
				return false
			}
		}
		for next := index + 1; next < len(tokens) && tokens[next].Kind != python.Newline; next++ {
			if tokens[next].Depth == 0 && text(next) == ":" {
				return true
			}
		}
	}
	return false
}

func setOf(names ...string) map[string]bool {
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}

var pythonConstants = setOf("True", "False", "None", "NotImplemented", "Ellipsis", "__debug__")

var pythonKeywords = setOf(
	"and", "as", "assert", "async", "await", "break", "class", "continue", "def", "del", "elif", "else", "except",
	"finally", "for", "from", "global", "if", "import", "in", "is", "lambda", "nonlocal", "not", "or", "pass", "raise",
	"return", "try", "while", "with", "yield",
)

// pythonTypes are the builtin types, exceptions included.
var pythonTypes = setOf(
	"bool", "bytearray", "bytes", "complex", "dict", "float", "frozenset", "int", "list", "memoryview", "object", "set",
	"str", "tuple", "type",

	"ArithmeticError", "AssertionError", "AttributeError", "BaseException", "BaseExceptionGroup", "BlockingIOError",
	"BrokenPipeError", "BufferError", "BytesWarning", "ChildProcessError", "ConnectionAbortedError", "ConnectionError",
	"ConnectionRefusedError", "ConnectionResetError", "DeprecationWarning", "EOFError", "EncodingWarning",
	"EnvironmentError", "Exception", "ExceptionGroup", "FileExistsError", "FileNotFoundError", "FloatingPointError",
	"FutureWarning", "GeneratorExit", "IOError", "ImportError", "ImportWarning", "IndentationError", "IndexError",
	"InterruptedError", "IsADirectoryError", "KeyError", "KeyboardInterrupt", "LookupError", "MemoryError",
	"ModuleNotFoundError", "NameError", "NotADirectoryError", "NotImplementedError", "OSError", "OverflowError",
	"PendingDeprecationWarning", "PermissionError", "ProcessLookupError", "RecursionError", "ReferenceError",
	"ResourceWarning", "RuntimeError", "RuntimeWarning", "StopAsyncIteration", "StopIteration", "SyntaxError",
	"SyntaxWarning", "SystemError", "SystemExit", "TabError", "TimeoutError", "TypeError", "UnboundLocalError",
	"UnicodeDecodeError", "UnicodeEncodeError", "UnicodeError", "UnicodeTranslateError", "UnicodeWarning",
	"UserWarning", "ValueError", "Warning", "ZeroDivisionError",
)

// pythonBuiltins are the builtin functions, and the names a method's own
// object and class go by.
var pythonBuiltins = setOf(
	"__import__", "abs", "aiter", "all", "anext", "any", "ascii", "bin", "breakpoint", "callable", "chr", "classmethod",
	"compile", "delattr", "dir", "divmod", "enumerate", "eval", "exec", "filter", "format", "getattr", "globals",
	"hasattr", "hash", "help", "hex", "id", "input", "isinstance", "issubclass", "iter", "len", "locals", "map", "max",
	"min", "next", "oct", "open", "ord", "pow", "print", "property", "range", "repr", "reversed", "round", "setattr",
	"slice", "sorted", "staticmethod", "sum", "super", "vars", "zip",

	"self", "cls",
)
