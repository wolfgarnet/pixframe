// Command pixframe makes apps from recipes: it runs one, builds one into
// a program, checks one, and describes the kinds a recipe can use.
//
//	pixframe run [-fresh] app.json
//	pixframe build [-o file] [-keep folder] app.json
//	pixframe check app.json
//	pixframe describe kind | app.json
//	pixframe schema [app.json]
//	pixframe kinds
//
// A recipe of pixframe's own kinds runs and is checked here, with no
// build. One that names kinds of other modules is built first, with the
// Go toolchain: -replace module=folder uses a module's source in place
// of its version, and -pixframe a folder or a version of pixframe in
// place of this tool's.
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/recipe/builtin"
)

const usage = `pixframe makes apps from recipes.

  pixframe run [-fresh] app.json        run the app
  pixframe build [-o file] app.json     build it into a program
  pixframe check app.json               check it, and say what is wrong
  pixframe describe kind | app.json     a kind's options, or a recipe's kinds'
  pixframe schema [app.json]            a JSON Schema of recipes, for editors
  pixframe kinds                        pixframe's own kinds

A recipe naming kinds of other modules is built with the Go toolchain:
  -replace module=folder   use a module's source in place of its version
  -pixframe folder|version  the pixframe to build with
  -keep folder              keep the module built, to grow Go of its own
`

func main() {
	if err := command(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pixframe:", err)
		os.Exit(1)
	}
}

// replaceFlags are -replace module=folder, given again for each.
type replaceFlags map[string]string

func (flags replaceFlags) String() string { return "" }

func (flags replaceFlags) Set(value string) error {
	module, folder, found := strings.Cut(value, "=")
	if !found || module == "" || folder == "" {
		return fmt.Errorf("-replace %q: not module=folder", value)
	}
	absolute, err := filepath.Abs(folder)
	if err != nil {
		return fmt.Errorf("-replace %q: %w", value, err)
	}
	flags[module] = absolute
	return nil
}

// settings are the flags every command takes.
type settings struct {
	flags    *flag.FlagSet
	replaces replaceFlags
	pixframe *string
	keep     *string
	output   *string
	fresh    *bool
}

func newSettings(name string) settings {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	found := settings{flags: flags, replaces: replaceFlags{}}
	flags.Var(found.replaces, "replace", "module=folder: a module's source in place of its version")
	found.pixframe = flags.String("pixframe", "", "a folder or a version of pixframe to build with")
	found.keep = flags.String("keep", "", "a folder to keep the module built in")
	found.output = flags.String("o", "", "the program built")
	found.fresh = flags.Bool("fresh", false, "start from the recipe alone")
	return found
}

// command runs a command line, without the program's name.
func command(arguments []string, out io.Writer) error {
	if len(arguments) == 0 || arguments[0] == "help" || arguments[0] == "-h" || arguments[0] == "--help" {
		fmt.Fprint(out, usage)
		return nil
	}
	found := newSettings(arguments[0])
	if err := found.flags.Parse(arguments[1:]); err != nil {
		return fmt.Errorf("%s: %w", arguments[0], err)
	}
	rest := found.flags.Args()
	one := func() (string, error) {
		if len(rest) != 1 {
			return "", fmt.Errorf("%s: give one recipe", arguments[0])
		}
		return rest[0], nil
	}
	switch arguments[0] {
	case "kinds":
		for _, kind := range builtin.Kinds() {
			fmt.Fprintln(out, kind.Name)
		}
		return nil
	case "run":
		file, err := one()
		if err != nil {
			return err
		}
		return run(file, found)
	case "build":
		file, err := one()
		if err != nil {
			return err
		}
		output, err := build(file, found)
		if err != nil {
			return err
		}
		fmt.Fprintln(out, "built", output)
		return nil
	case "check":
		file, err := one()
		if err != nil {
			return err
		}
		if err := check(file, found); err != nil {
			return err
		}
		fmt.Fprintln(out, file+": fine")
		return nil
	case "describe":
		if len(rest) != 1 {
			return errors.New("describe: give a kind, or a recipe")
		}
		return describe(rest[0], found, out)
	case "schema":
		if len(rest) > 1 {
			return errors.New("schema: give one recipe, or none")
		}
		file := ""
		if len(rest) == 1 {
			file = rest[0]
		}
		schema, _, err := schemaOf(file, found)
		if err != nil {
			return err
		}
		encoder := json.NewEncoder(out)
		encoder.SetIndent("", "  ")
		return encoder.Encode(schema)
	}
	return fmt.Errorf("%q is no command: run pixframe help", arguments[0])
}

// planOf is what a recipe is built from.
func planOf(file string, found settings) (plan, error) {
	made, err := recipe.Read(file)
	if err != nil {
		return plan{}, err
	}
	pixframe, err := findPixframe(*found.pixframe, filepath.Dir(file))
	if err != nil {
		return plan{}, err
	}
	return plan{recipe: made, file: file, pixframe: pixframe, replaces: found.replaces}, nil
}

// build builds a recipe into a program, and says where it is. The module
// is written to -keep, or to a temporary folder, removed after.
func build(file string, found settings) (string, error) {
	built, err := planOf(file, found)
	if err != nil {
		return "", err
	}
	output := *found.output
	if output == "" {
		output = executable(appName(built.recipe))
	}
	folder, done, err := moduleFolder(found)
	if err != nil {
		return "", err
	}
	defer done()
	if err := writeModule(built, folder); err != nil {
		return "", err
	}
	if err := compile(folder, output); err != nil {
		return "", err
	}
	return output, nil
}

// moduleFolder is where the module is written: -keep, or a temporary
// folder, and what to do once done with it.
func moduleFolder(found settings) (string, func(), error) {
	if *found.keep != "" {
		folder, err := filepath.Abs(*found.keep)
		return folder, func() {}, err
	}
	folder, err := os.MkdirTemp("", "pixframe-build-*")
	if err != nil {
		return "", nil, fmt.Errorf("a folder to build in: %w", err)
	}
	return folder, func() { os.RemoveAll(folder) }, nil
}

// withProgram builds a recipe to a temporary program and gives it to
// use: for a recipe of kinds this tool hasn't got.
func withProgram(file string, found settings, use func(program string, module string) error) error {
	built, err := planOf(file, found)
	if err != nil {
		return err
	}
	folder, done, err := moduleFolder(found)
	if err != nil {
		return err
	}
	defer done()
	if err := writeModule(built, folder); err != nil {
		return err
	}
	program := filepath.Join(folder, executable(appName(built.recipe)))
	if err := compile(folder, program); err != nil {
		return err
	}
	return use(program, folder)
}

// runProgram runs a built program, its output this tool's.
func runProgram(program string, arguments ...string) error {
	command := exec.Command(program, arguments...)
	command.Stdin, command.Stdout, command.Stderr = os.Stdin, os.Stdout, os.Stderr
	if err := command.Run(); err != nil {
		return fmt.Errorf("%s: %w", filepath.Base(program), err)
	}
	return nil
}

// run runs a recipe: here, if its kinds are pixframe's own, else built.
func run(file string, found settings) error {
	made, err := recipe.Read(file)
	if err != nil {
		return err
	}
	if builtin.Has(made) {
		return recipe.Run(made, recipe.Options{Kinds: builtin.Kinds(), Fresh: *found.fresh})
	}
	return withProgram(file, found, func(program string, _ string) error {
		if *found.fresh {
			return runProgram(program, "-fresh")
		}
		return runProgram(program)
	})
}

// check makes the app of a recipe without running it, and says what is
// wrong: here, if its kinds are pixframe's own, else built.
func check(file string, found settings) error {
	made, err := recipe.Read(file)
	if err != nil {
		return err
	}
	if !builtin.Has(made) {
		return withProgram(file, found, func(program string, _ string) error {
			command := exec.Command(program, "-check")
			output, err := command.CombinedOutput()
			if err != nil {
				return fmt.Errorf("%s", strings.TrimSpace(string(output)))
			}
			return nil
		})
	}
	folder, err := os.MkdirTemp("", "pixframe-check-*")
	if err != nil {
		return fmt.Errorf("checking: %w", err)
	}
	defer os.RemoveAll(folder)
	_, err = recipe.Build(made, recipe.Options{Kinds: builtin.Kinds(), Folder: folder, Fresh: true})
	return err
}

// schemaOf is the schema of recipes: of pixframe's own kinds, or of a
// recipe's kinds, as its program says; each property described by its
// field's comment. It says the kinds' names too.
func schemaOf(file string, found settings) (*recipe.Schema, []string, error) {
	describeIn := func(schema *recipe.Schema, folder string) (*recipe.Schema, []string, error) {
		describeFields(schema, folder)
		return schema, kindNames(schema), nil
	}
	if file == "" {
		return describeIn(recipe.RecipeSchema(builtin.Kinds()), pixframeFolder(found, "."))
	}
	made, err := recipe.Read(file)
	if err != nil {
		return nil, nil, err
	}
	if builtin.Has(made) {
		return describeIn(recipe.RecipeSchema(builtin.Kinds()), pixframeFolder(found, filepath.Dir(file)))
	}
	var schema *recipe.Schema
	err = withProgram(file, found, func(program string, module string) error {
		output, err := exec.Command(program, "-schema").Output()
		if err != nil {
			return fmt.Errorf("%s -schema: %w", filepath.Base(program), err)
		}
		schema = &recipe.Schema{}
		if err := json.Unmarshal(output, schema); err != nil {
			return fmt.Errorf("%s -schema: %w", filepath.Base(program), err)
		}
		describeFields(schema, module)
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return schema, kindNames(schema), nil
}

// pixframeFolder is a folder go list finds pixframe's packages from:
// its source, else near.
func pixframeFolder(found settings, near string) string {
	pixframe, err := findPixframe(*found.pixframe, near)
	if err == nil && pixframe.folder != "" {
		return pixframe.folder
	}
	return near
}

// kindNames are the kinds a recipe schema knows.
func kindNames(schema *recipe.Schema) []string {
	var names []string
	for _, each := range schema.Properties["parts"].Items.AllOf {
		names = append(names, each.If.Properties["kind"].Const)
	}
	return names
}

// describe writes a kind's options: their paths, types, defaults and
// what their comments say. Given a recipe, every kind it names.
func describe(what string, found settings, out io.Writer) error {
	file := ""
	if strings.HasSuffix(what, ".json") {
		file = what
	}
	schema, names, err := schemaOf(file, found)
	if err != nil {
		return err
	}
	wanted := []string{what}
	if file != "" {
		made, err := recipe.Read(file)
		if err != nil {
			return err
		}
		wanted = nil
		for _, part := range made.Parts {
			if !slices.Contains(wanted, part.Kind) {
				wanted = append(wanted, part.Kind)
			}
		}
	}
	for index, name := range wanted {
		at := slices.Index(names, name)
		if at < 0 {
			return fmt.Errorf("%s: not a kind pixframe has; describe a recipe that names it", name)
		}
		if index > 0 {
			fmt.Fprintln(out)
		}
		options := schema.Properties["parts"].Items.AllOf[at].Then.Properties["options"]
		writeOptions(out, name, options)
	}
	return nil
}

// writeOptions writes a kind's options as lines.
func writeOptions(out io.Writer, name string, options *recipe.Schema) {
	fmt.Fprintln(out, name)
	table := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	options.Describe(func(path string, property *recipe.Schema) {
		kind := property.Type
		if kind == "array" && property.Items != nil && property.Items.Type != "" {
			kind = "array of " + property.Items.Type
		}
		if kind == "" {
			kind = "any"
		}
		value := ""
		if property.Default != nil {
			data, err := json.Marshal(property.Default)
			if err == nil {
				value = "default " + string(data)
			}
		}
		fmt.Fprintf(table, "  %s\t%s\t%s\t%s\n", path, kind, value, property.Description)
	})
	table.Flush()
}
