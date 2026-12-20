package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wolfgarnet/pixframe/recipe"
)

// describeFields gives the properties of a schema the comments on the Go
// fields they are read into, from the packages' source, found by go
// list in folder. What can't be found is left undescribed.
func describeFields(schema *recipe.Schema, folder string) {
	var packages []string
	schema.Walk(func(property *recipe.Schema) {
		if property.Go == "" {
			return
		}
		pkg := packagePath(property.Go)
		if !slices.Contains(packages, pkg) {
			packages = append(packages, pkg)
		}
	})
	if len(packages) == 0 {
		return
	}
	arguments := append([]string{"list", "-e", "-f", "{{.ImportPath}}\t{{.Dir}}"}, packages...)
	output, err := goCommand(folder, arguments...)
	if err != nil {
		return
	}
	comments := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(output)), "\n") {
		pkg, dir, found := strings.Cut(line, "\t")
		if found && dir != "" {
			fieldComments(pkg, dir, comments)
		}
	}
	schema.Walk(func(property *recipe.Schema) {
		if comment, ok := comments[property.Go]; ok && property.Description == "" {
			property.Description = comment
		}
	})
}

// packagePath is the package of "path/to/package.Type.Field".
func packagePath(goField string) string {
	slash := strings.LastIndex(goField, "/")
	dot := strings.Index(goField[slash+1:], ".")
	if dot < 0 {
		return goField
	}
	return goField[:slash+1+dot]
}

// fieldComments reads the comments on the fields of a package's structs,
// as "path/to/package.Type.Field": the comment above a field, or beside
// it, on one line.
func fieldComments(pkg string, dir string, comments map[string]string) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	files := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(files, filepath.Join(dir, name), nil, parser.ParseComments)
		if err != nil {
			continue
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			spec, ok := node.(*ast.TypeSpec)
			if !ok {
				return true
			}
			fields, ok := spec.Type.(*ast.StructType)
			if !ok {
				return true
			}
			for _, field := range fields.Fields.List {
				text := field.Doc.Text()
				if text == "" {
					text = field.Comment.Text()
				}
				text = strings.Join(strings.Fields(text), " ")
				if text == "" {
					continue
				}
				for _, name := range field.Names {
					comments[pkg+"."+spec.Name.Name+"."+name.Name] = text
				}
			}
			return true
		})
	}
}
