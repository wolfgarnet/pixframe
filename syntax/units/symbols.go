package units

import (
	"go/ast"
	"go/parser"
	"go/token"
)

// declaration is a Go declaration at the top level, by the name it is
// found by: "Name", or "Type.Method" for a method. Lines are 0-based and
// inclusive, doc comment included.
type declaration struct {
	name  string
	first int
	last  int
}

// goDeclarations are a Go file's top-level declarations: functions,
// methods, types, and each name of a const or var. Source that doesn't
// parse gives what parsed.
func goDeclarations(source string) []declaration {
	fileSet := token.NewFileSet()
	file, _ := parser.ParseFile(fileSet, "", source, parser.ParseComments|parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	lineOf := func(position token.Pos) int { return fileSet.Position(position).Line - 1 }
	span := func(doc *ast.CommentGroup, node ast.Node) (int, int) {
		start := node.Pos()
		if doc != nil {
			start = doc.Pos()
		}
		return lineOf(start), lineOf(node.End())
	}
	var found []declaration
	for _, top := range file.Decls {
		switch typed := top.(type) {
		case *ast.FuncDecl:
			first, last := span(typed.Doc, typed)
			name := typed.Name.Name
			if typed.Recv != nil && len(typed.Recv.List) > 0 {
				name = baseType(typed.Recv.List[0].Type) + "." + name
			}
			found = append(found, declaration{name: name, first: first, last: last})
		case *ast.GenDecl:
			if typed.Tok == token.IMPORT {
				continue
			}
			grouped := typed.Lparen.IsValid()
			for _, spec := range typed.Specs {
				first, last := span(typed.Doc, typed)
				switch spec := spec.(type) {
				case *ast.TypeSpec:
					if grouped {
						first, last = span(spec.Doc, spec)
					}
					found = append(found, declaration{name: spec.Name.Name, first: first, last: last})
				case *ast.ValueSpec:
					if grouped {
						first, last = span(spec.Doc, spec)
					}
					for _, name := range spec.Names {
						if name.Name != "_" {
							found = append(found, declaration{name: name.Name, first: first, last: last})
						}
					}
				}
			}
		}
	}
	return found
}

// baseType is a receiver's type without pointer or type parameters.
func baseType(expression ast.Expr) string {
	switch typed := expression.(type) {
	case *ast.Ident:
		return typed.Name
	case *ast.StarExpr:
		return baseType(typed.X)
	case *ast.IndexExpr:
		return baseType(typed.X)
	case *ast.IndexListExpr:
		return baseType(typed.X)
	case *ast.ParenExpr:
		return baseType(typed.X)
	}
	return "?"
}

// GoSymbol is the name of the top-level Go declaration around a 0-based
// line: "Name", or "Type.Method".
func GoSymbol(source string, line int) (string, bool) {
	for _, found := range goDeclarations(source) {
		if line >= found.first && line <= found.last {
			return found.name, true
		}
	}
	return "", false
}

// FindGoSymbol is where a top-level Go declaration is, by the name
// GoSymbol gives: 0-based lines, inclusive.
func FindGoSymbol(source string, name string) (Unit, bool) {
	for _, found := range goDeclarations(source) {
		if found.name == name {
			return Unit{First: found.first, Last: found.last, Name: found.name}, true
		}
	}
	return Unit{}, false
}
