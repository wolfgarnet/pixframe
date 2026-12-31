package units

import (
	"strings"

	"github.com/wolfgarnet/pixframe/syntax/internal/python"
)

// pythonKind is what a unit of Python is.
type pythonKind int

const (
	pythonFunction pythonKind = iota
	pythonClass
	// pythonValue is a name given a value at the top level, or a type
	// declared there.
	pythonValue
	// pythonBlock is any other statement at the top level over several
	// lines, as if __name__ == "__main__".
	pythonBlock
)

// pythonUnit is a function, class, value or block, with those in it. Its
// lines are with the decorators and the comment right above it.
type pythonUnit struct {
	span
	kind pythonKind
	// header is the line that names it.
	header int
	indent int
	// name is how it is shown, symbols what it is found by: "Name" or
	// "Class.method", none in a function.
	name     string
	symbols  []string
	children []*pythonUnit
}

// pythonStatement is one logical line, or a line with only a comment.
type pythonStatement struct {
	span
	indent  int
	comment bool
	words   []string
}

// pythonTab is how wide Python itself reads a tab.
const pythonTab = 8

// pythonStatements splits a source into its statements, in order. Of one with
// several on a line only the first is told.
func pythonStatements(source string) []pythonStatement {
	var found []pythonStatement
	var current *pythonStatement
	line, lineStart, read := 0, 0, 0
	advance := func(to int) {
		for ; read < to; read++ {
			if source[read] == '\n' {
				line, lineStart = line+1, read+1
			}
		}
	}
	for _, token := range python.Tokens(source) {
		if token.Kind == python.Newline {
			current = nil
			continue
		}
		advance(token.Start)
		if current == nil {
			found = append(found, pythonStatement{
				span: span{first: line}, comment: token.Kind == python.Comment,
				indent: pythonIndent(source[lineStart:token.Start]),
			})
			current = &found[len(found)-1]
		}
		current.words = append(current.words, source[token.Start:token.End])
		advance(token.End)
		current.last = line
	}
	return found
}

func pythonIndent(blank string) int {
	columns := 0
	for index := 0; index < len(blank); index++ {
		switch blank[index] {
		case '\t':
			columns += pythonTab - columns%pythonTab
		case ' ':
			columns++
		}
	}
	return columns
}

// word is one of a statement's, "" past its end.
func (statement pythonStatement) word(index int) string {
	if index < len(statement.words) {
		return statement.words[index]
	}
	return ""
}

// unit is what a statement starts; false for one that is no unit whatever
// follows it, as an import. A block is one only over several lines.
func (statement pythonStatement) unit(source []string) (*pythonUnit, bool) {
	unit := &pythonUnit{span: statement.span, header: statement.first, indent: statement.indent}
	keyword, name := statement.word(0), statement.word(1)
	if keyword == "async" {
		keyword, name = name, statement.word(2)
	}
	switch {
	case (keyword == "def" || keyword == "class") && isPythonName(name):
		unit.name, unit.symbols = keyword+" "+name, []string{name}
		if keyword == "class" {
			unit.kind = pythonClass
		}
		return unit, true
	case statement.indent > 0 || keyword == "import" || keyword == "from":
		return nil, false
	case keyword == "type" && isPythonName(name) && (statement.word(2) == "=" || statement.word(2) == "["):
		unit.kind, unit.name, unit.symbols = pythonValue, "type "+name, []string{name}
		return unit, true
	}
	if names := statement.assigned(); len(names) > 0 {
		unit.kind, unit.name, unit.symbols = pythonValue, strings.Join(names, ", "), names
		return unit, true
	}
	unit.kind, unit.name = pythonBlock, strings.TrimSpace(source[statement.first])
	return unit, true
}

// assigned are the names a statement gives a value or a type: a in a = 1 and
// a: int, a and b in a, b = 1, 2 and a = b = 1.
func (statement pythonStatement) assigned() []string {
	var names []string
	for start := 0; ; {
		var targets []string
		index := start
		for isPythonName(statement.word(index)) {
			targets = append(targets, statement.word(index))
			index++
			if statement.word(index) != "," {
				break
			}
			index++
		}
		switch after := statement.word(index); {
		case len(targets) > 0 && after == "=":
			names = append(names, targets...)
			start = index + 1
		case start == 0 && index == 1 && after == ":" && !pythonOpens[targets[0]]:
			return targets
		default:
			return names
		}
	}
}

// pythonOpens are the keywords with a colon right after them, which is no
// type's.
var pythonOpens = map[string]bool{"try": true, "else": true, "finally": true, "except": true}

// pythonContinues are the keywords that go on with the block before them.
var pythonContinues = map[string]bool{"elif": true, "else": true, "except": true, "finally": true}

func isPythonName(word string) bool {
	if word == "" {
		return false
	}
	first := word[0]
	// Other than a name, only a string starts with a letter, and ends with
	// its quote or a field.
	return (first == '_' || first >= 'a' && first <= 'z' || first >= 'A' && first <= 'Z' || first >= 0x80) &&
		!strings.ContainsAny(word, `"'`)
}

// pythonUnits are a source's units at the top level, each with those in it.
func pythonUnits(source string) []*pythonUnit {
	lines := strings.Split(source, "\n")
	root := &pythonUnit{indent: -1, kind: pythonBlock}
	// open are the units the next statement may be in, innermost last.
	open := []*pythonUnit{root}
	// above is where what belongs to the next statement starts: its
	// decorators, and the comment right above them; -1 for nothing.
	above, aboveEnd, aboveIndent, decorated := -1, -1, 0, false
	for _, statement := range pythonStatements(source) {
		if statement.comment {
			for _, unit := range open[1:] {
				if unit.indent < statement.indent {
					unit.last = statement.last
				}
			}
			if !decorated && (above < 0 || aboveEnd != statement.first-1 || aboveIndent != statement.indent) {
				above = statement.first
			}
			aboveEnd, aboveIndent = statement.last, statement.indent
			continue
		}
		start := statement.first
		if above >= 0 && aboveIndent == statement.indent && (decorated || aboveEnd == statement.first-1) {
			start = above
		}
		if statement.word(0) == "@" {
			above, aboveEnd, aboveIndent, decorated = start, statement.last, statement.indent, true
			continue
		}
		above, decorated = -1, false

		for len(open) > 1 {
			innermost := open[len(open)-1]
			if innermost.indent < statement.indent ||
				innermost.indent == statement.indent && innermost.kind == pythonBlock && pythonContinues[statement.word(0)] {
				break
			}
			open = open[:len(open)-1]
		}
		for _, unit := range open[1:] {
			unit.last = statement.last
		}
		around := open[len(open)-1]
		if around.indent == statement.indent {
			continue // it goes on with that block
		}
		unit, ok := statement.unit(lines)
		if !ok {
			continue
		}
		unit.first = start
		unit.within(around)
		around.children = append(around.children, unit)
		if unit.kind != pythonValue {
			open = append(open, unit)
		}
	}
	var found []*pythonUnit
	for _, unit := range root.children {
		if unit.kind != pythonBlock || unit.last > unit.header {
			found = append(found, unit)
		}
	}
	return found
}

// within names a unit by what it is in: a class' function is its method, and
// what is in a function has no name outside it.
func (unit *pythonUnit) within(around *pythonUnit) {
	switch around.kind {
	case pythonFunction:
		unit.symbols = nil
	case pythonClass:
		if len(around.symbols) == 0 {
			unit.symbols = nil
			return
		}
		keyword := "class "
		if unit.kind == pythonFunction {
			keyword = "method "
		}
		symbol := around.symbols[0] + "." + unit.symbols[0]
		unit.name, unit.symbols = keyword+symbol, []string{symbol}
	}
}

// walkPython visits units and those in them, in order, until visit is false.
func walkPython(found []*pythonUnit, visit func(unit *pythonUnit) bool) bool {
	for _, unit := range found {
		if !visit(unit) || !walkPython(unit.children, visit) {
			return false
		}
	}
	return true
}

// enclosingPython is the innermost function or class around a line, or the
// value or block at the top level. Imports are no unit.
func enclosingPython(source string, line int) (Unit, bool) {
	var innermost *pythonUnit
	walkPython(pythonUnits(source), func(unit *pythonUnit) bool {
		if line >= unit.first && line <= unit.last {
			innermost = unit
		}
		return true
	})
	if innermost == nil {
		return Unit{}, false
	}
	return Unit{First: innermost.first, Last: innermost.last, Name: innermost.name}, true
}

// outlinePython are the classes with their methods, the functions, and the
// values of the top level, each where it is first given.
func outlinePython(source string) []Unit {
	var found []Unit
	given := map[string]bool{}
	walkPython(pythonUnits(source), func(unit *pythonUnit) bool {
		if len(unit.symbols) == 0 || unit.kind == pythonValue && given[unit.name] {
			return true
		}
		given[unit.name] = true
		found = append(found, Unit{First: unit.first, Last: unit.last, Name: cut(unit.name)})
		return true
	})
	return found
}

// PythonSymbol is the name of the Python declaration around a 0-based line:
// "Name" for a function, a class or a value of the top level, "Class.method"
// for what is in a class. A function in another is part of that one.
func PythonSymbol(source string, line int) (string, bool) {
	symbol := ""
	walkPython(pythonUnits(source), func(unit *pythonUnit) bool {
		if line >= unit.first && line <= unit.last && len(unit.symbols) > 0 {
			symbol = unit.symbols[0]
		}
		return true
	})
	return symbol, symbol != ""
}

// FindPythonSymbol is where a Python declaration is, by the name PythonSymbol
// gives: 0-based lines, inclusive. Of several with a name, as a property's
// getter and setter, it is the first.
func FindPythonSymbol(source string, name string) (Unit, bool) {
	var found *pythonUnit
	walkPython(pythonUnits(source), func(unit *pythonUnit) bool {
		for _, symbol := range unit.symbols {
			if symbol == name {
				found = unit
			}
		}
		return found == nil
	})
	if found == nil {
		return Unit{}, false
	}
	return Unit{First: found.first, Last: found.last, Name: name}, true
}

type pythonFinder struct {
	units    []*pythonUnit
	maxLines int
}

// newPythonFinder reads the units of source; nil when there are none, so the
// caller can fall back.
func newPythonFinder(source string, maxLines int) *pythonFinder {
	found := pythonUnits(source)
	if len(found) == 0 {
		return nil
	}
	return &pythonFinder{units: found, maxLines: maxLines}
}

func (finder *pythonFinder) around(first int, last int) ([]span, bool) {
	spans, whole := finder.within(finder.units, first, last)
	return spans, whole && len(spans) > 0
}

// within are the units lines are in. Of one too long the line that names it
// is given, and those in it that the lines are in; it is whole when they
// hold all the lines.
func (finder *pythonFinder) within(found []*pythonUnit, first int, last int) ([]span, bool) {
	var spans []span
	whole := true
	for _, unit := range found {
		if unit.last < first || unit.first > last {
			continue
		}
		if unit.size() <= finder.maxLines {
			spans = append(spans, unit.span)
			continue
		}
		spans = append(spans, span{unit.header, unit.header})
		inner, complete := finder.within(unit.children, first, last)
		spans = append(spans, inner...)
		covered := 0
		from, to := max(first, unit.first), min(last, unit.last)
		for _, child := range unit.children {
			covered += max(0, min(to, child.last)-max(from, child.first)+1)
		}
		whole = whole && complete && covered >= to-from+1
	}
	return spans, whole
}
