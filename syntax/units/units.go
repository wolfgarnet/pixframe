// Package units finds the units of a source: the function, type, object, rule
// or block around a line, and a file's outline. It reads the text alone, so
// it needs no build and stands code that doesn't parse whole.
package units

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"github.com/wolfgarnet/pixframe/syntax"
)

// Unit is a code unit around a line, whole, for asking about it.
type Unit struct {
	// First and Last are lines of the source, 0-based and inclusive.
	First int
	Last  int
	// Name says which unit it is, for a menu: "func fetch", "type Pull",
	// "scripts.test", or a block's first line.
	Name string
}

// maxNameLength cuts long names, such as a block's first line.
const maxNameLength = 40

// Way is a way of finding units. An app names one where a file's name and
// content don't say which suits it.
type Way string

const (
	Go     Way = "go"
	Python Way = "python"
	JSON   Way = "json"
	// Indentation finds blocks by how far lines are set in.
	Indentation Way = "indentation"
)

// WayOf is how a file's units are found, by its name and content.
func WayOf(name string, source string) Way {
	return WayFor(syntax.Guess(name, source), name)
}

// WayFor is how the units of a language are found, in a file of a name:
// Go's, Python's and JSON's own, brackets for TypeScript, JavaScript and CSS, else
// indentation.
func WayFor(language syntax.Language, name string) Way {
	switch language {
	case syntax.Go:
		return Go
	case syntax.Python, "python 2":
		return Python
	case syntax.JSON:
		return JSON
	}
	if found, ok := bracketWay(string(language), name); ok {
		return found
	}
	return Indentation
}

// Enclosing finds the innermost unit around a line, 0-based, of a file with
// a name: a Go declaration, a Python function, class, value or block,
// a JSON object or array, a TypeScript function, type, member or test, a CSS rule, or an indented block. It is never cut
// short, however long. tabWidth is the columns of a tab, for indentation.
func Enclosing(name string, source string, line int, tabWidth int) (Unit, bool) {
	return EnclosingBy(WayOf(name, source), source, line, tabWidth)
}

// EnclosingBy is Enclosing with the way of finding units given. A way not
// known finds none.
func EnclosingBy(kind Way, source string, line int, tabWidth int) (Unit, bool) {
	var unit Unit
	var ok bool
	switch kind {
	case Go:
		unit, ok = enclosingGo(source, line)
	case Python:
		unit, ok = enclosingPython(source, line)
	case JSON:
		unit, ok = enclosingJSON(source, line)
	case Script, ScriptJSX, CSS, SCSS:
		unit, ok = enclosingBrackets(source, kind, line)
		if !ok {
			unit, ok = enclosingBlock(source, line, tabWidth)
		}
	case Indentation:
		unit, ok = enclosingBlock(source, line, tabWidth)
	}
	if ok {
		unit.Name = cut(unit.Name)
	}
	return unit, ok
}

// Outline are a file's named units, in order: Go's declarations, Python's
// classes with their methods, functions and values, and the functions, types, classes with their methods, and rules of TypeScript,
// JavaScript and CSS. Other languages have none.
func Outline(name string, source string) []Unit {
	switch kind := WayOf(name, source); kind {
	case Go:
		return outlineGo(source)
	case Python:
		return outlinePython(source)
	case Script, ScriptJSX, CSS, SCSS:
		return outlineBrackets(source, kind)
	}
	return nil
}

// Outlines says whether a file of this name can have an Outline, without
// reading it.
func Outlines(name string) bool {
	switch WayOf(name, "") {
	case Go, Python, Script, ScriptJSX, CSS, SCSS:
		return true
	}
	return false
}

// span is an inclusive range of lines.
type span struct {
	first int
	last  int
}

func (unit span) size() int { return unit.last - unit.first + 1 }

func cut(name string) string {
	runes := []rune(name)
	if len(runes) > maxNameLength {
		return string(runes[:maxNameLength-1]) + "…"
	}
	return name
}

// enclosingGo is the top-level declaration around a line, doc comment
// included. In a group, a type is its own unit; a const or var group is
// one unit. Imports are no unit.
func enclosingGo(source string, line int) (Unit, bool) {
	for _, each := range declarations(source) {
		if line >= each.First && line <= each.Last {
			return each.Unit, true
		}
	}
	return Unit{}, false
}

// outlineGo are the top-level declarations, a grouped type each on its own.
func outlineGo(source string) []Unit {
	var found []Unit
	for _, each := range declarations(source) {
		if !each.around {
			each.Name = cut(each.Name)
			found = append(found, each.Unit)
		}
	}
	return found
}

// declared is a declaration's unit; around says it is a group of types,
// whose units come before it.
type declared struct {
	Unit
	around bool
}

func declarations(source string) []declared {
	fileSet := token.NewFileSet()
	file, _ := parser.ParseFile(fileSet, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	lineOf := func(position token.Pos) int { return fileSet.Position(position).Line - 1 }
	unit := func(doc *ast.CommentGroup, node ast.Node, name string) Unit {
		start := node.Pos()
		if doc != nil {
			start = doc.Pos()
		}
		return Unit{First: lineOf(start), Last: lineOf(node.End()), Name: name}
	}
	var found []declared
	for _, declaration := range file.Decls {
		switch typed := declaration.(type) {
		case *ast.FuncDecl:
			found = append(found, declared{Unit: unit(typed.Doc, typed, functionName(typed))})
		case *ast.GenDecl:
			if typed.Tok == token.IMPORT || len(typed.Specs) == 0 {
				continue
			}
			if !typed.Lparen.IsValid() {
				found = append(found, declared{Unit: unit(typed.Doc, typed, specName(typed.Tok, typed.Specs[0]))})
				continue
			}
			for _, spec := range typed.Specs {
				if typeSpec, isType := spec.(*ast.TypeSpec); isType {
					found = append(found, declared{Unit: unit(typeSpec.Doc, typeSpec, "type "+typeSpec.Name.Name)})
				}
			}
			found = append(found, declared{Unit: unit(typed.Doc, typed, typed.Tok.String()+" (…)"), around: typed.Tok == token.TYPE})
		}
	}
	return found
}

func functionName(function *ast.FuncDecl) string {
	if function.Recv == nil || len(function.Recv.List) == 0 {
		return "func " + function.Name.Name
	}
	return fmt.Sprintf("method (%s) %s", typeName(function.Recv.List[0].Type), function.Name.Name)
}

// typeName writes a receiver's type the way it reads in code.
func typeName(expression ast.Expr) string {
	switch typed := expression.(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.StarExpr:
		return "*" + typeName(typed.X)
	case *ast.IndexExpr:
		return typeName(typed.X) + "[" + typeName(typed.Index) + "]"
	case *ast.IndexListExpr:
		var names []string
		for _, index := range typed.Indices {
			names = append(names, typeName(index))
		}
		return typeName(typed.X) + "[" + strings.Join(names, ", ") + "]"
	case *ast.SelectorExpr:
		return typeName(typed.X) + "." + typed.Sel.Name
	}
	return "?"
}

func specName(keyword token.Token, spec ast.Spec) string {
	switch typed := spec.(type) {
	case *ast.TypeSpec:
		return "type " + typed.Name.Name
	case *ast.ValueSpec:
		var names []string
		for _, name := range typed.Names {
			names = append(names, name.Name)
		}
		return keyword.String() + " " + strings.Join(names, ", ")
	}
	return keyword.String()
}

// jsonContainer is one {} or [] with the path that leads to it.
type jsonContainer struct {
	span
	path string
	// object, key and index track where the next child goes.
	object bool
	key    string
	index  int
}

// enclosingJSON is the innermost object or array around a line, named by
// the keys and indices that lead to it.
func enclosingJSON(source string, line int) (Unit, bool) {
	var all []*jsonContainer
	var open []*jsonContainer
	current := 0
	inString := false
	var text strings.Builder
	lastString := ""
	for index := 0; index < len(source); index++ {
		character := source[index]
		if inString {
			switch character {
			case '\\':
				index++
			case '"':
				inString, lastString = false, text.String()
			default:
				text.WriteByte(character)
			}
			if character == '\n' {
				current++
			}
			continue
		}
		switch character {
		case '\n':
			current++
		case '"':
			inString = true
			text.Reset()
		case ':':
			if len(open) > 0 && open[len(open)-1].object {
				open[len(open)-1].key = lastString
			}
		case ',':
			if len(open) > 0 && !open[len(open)-1].object {
				open[len(open)-1].index++
			}
		case '{', '[':
			path := ""
			if len(open) > 0 {
				parent := open[len(open)-1]
				switch {
				case parent.object && parent.path == "":
					path = parent.key
				case parent.object:
					path = parent.path + "." + parent.key
				default:
					path = fmt.Sprintf("%s[%d]", parent.path, parent.index)
				}
			}
			container := &jsonContainer{span: span{first: current, last: -1}, path: path, object: character == '{'}
			all = append(all, container)
			open = append(open, container)
		case '}', ']':
			if len(open) == 0 {
				return Unit{}, false
			}
			open[len(open)-1].last = current
			open = open[:len(open)-1]
		}
	}
	var innermost *jsonContainer
	for _, container := range all {
		if container.last >= 0 && container.first <= line && container.last >= line &&
			(innermost == nil || container.size() <= innermost.size()) {
			innermost = container
		}
	}
	if innermost == nil {
		return Unit{}, false
	}
	name := innermost.path
	switch {
	case name == "" && innermost.object:
		name = "the top-level object"
	case name == "":
		name = "the top-level array"
	}
	return Unit{First: innermost.first, Last: innermost.last, Name: name}, true
}

// enclosingBlock is the indented block a line is in, or the one it heads.
// A line at the top level with nothing indented under it is in no block.
func enclosingBlock(source string, line int, tabWidth int) (Unit, bool) {
	finder := newIndentationFinder(source, tabWidth)
	if line < 0 || line >= len(finder.lines) || finder.indent(line) < 0 {
		return Unit{}, false
	}
	// A header: the block starts here, so ask about its first child.
	asked := line
	for next := line + 1; next < len(finder.lines); next++ {
		if indent := finder.indent(next); indent >= 0 {
			if indent > finder.indent(line) {
				asked = next
			}
			break
		}
	}
	block, ok := finder.block(asked, asked)
	if !ok {
		return Unit{}, false
	}
	return Unit{First: block.first, Last: block.last, Name: strings.TrimSpace(finder.lines[block.first])}, true
}
