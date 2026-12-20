package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"unicode"

	"github.com/wolfgarnet/pixframe/recipe"
)

// pixframeModule is the framework's module path.
const pixframeModule = "github.com/wolfgarnet/pixframe"

// unversioned is the version a module replaced by a folder is required
// at: any will do, the folder is used.
const unversioned = "v0.0.0-00010101000000-000000000000"

// source is where the pixframe a recipe is built with comes from: a
// folder of its source, or a version to fetch.
type source struct {
	folder  string
	version string
}

// findPixframe says where pixframe is: as given (a folder, or a
// version), else the version this tool was installed at, else the one
// the module around near uses.
func findPixframe(given string, near string) (source, error) {
	if given != "" {
		if info, err := os.Stat(given); err == nil && info.IsDir() {
			folder, err := filepath.Abs(given)
			if err != nil {
				return source{}, fmt.Errorf("pixframe's folder: %w", err)
			}
			return source{folder: folder}, nil
		}
		return source{version: given}, nil
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Path == pixframeModule && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return source{version: info.Main.Version}, nil
	}
	output, err := goCommand(near, "list", "-m", "-f", "{{.Dir}}", pixframeModule)
	if err == nil && strings.TrimSpace(string(output)) != "" {
		return source{folder: strings.TrimSpace(string(output))}, nil
	}
	return source{}, errors.New("pixframe's source wasn't found: give -pixframe a folder or a version")
}

// goMod reads pixframe's go.mod: its go version, and its replace
// directives, which a module that uses it must repeat, as Go reads a
// dependency's replaces not at all. A replace by a folder is made
// absolute.
func (found source) goMod() (string, []string, error) {
	folder := found.folder
	if folder == "" {
		output, err := goCommand("", "mod", "download", "-json", pixframeModule+"@"+found.version)
		if err != nil {
			return "", nil, fmt.Errorf("fetching pixframe %s: %w", found.version, err)
		}
		var downloaded struct{ Dir string }
		if err := json.Unmarshal(output, &downloaded); err != nil {
			return "", nil, fmt.Errorf("fetching pixframe %s: %w", found.version, err)
		}
		folder = downloaded.Dir
	}
	data, err := os.ReadFile(filepath.Join(folder, "go.mod"))
	if err != nil {
		return "", nil, fmt.Errorf("reading pixframe's go.mod: %w", err)
	}
	goVersion, replaces := parseGoMod(string(data), folder)
	return goVersion, replaces, nil
}

// parseGoMod reads a go.mod's go version and replaces, a replace by a
// relative folder made absolute from base.
func parseGoMod(text string, base string) (string, []string) {
	var goVersion string
	var replaces []string
	block := false
	resolve := func(line string) string {
		from, to, found := strings.Cut(line, "=>")
		if !found {
			return line
		}
		target := strings.Fields(to)
		if len(target) == 1 && (strings.HasPrefix(target[0], "./") || strings.HasPrefix(target[0], "../") || target[0] == ".") {
			target[0] = filepath.Join(base, target[0])
		}
		return strings.TrimSpace(from) + " => " + strings.Join(target, " ")
	}
	for _, line := range strings.Split(text, "\n") {
		if comment := strings.Index(line, "//"); comment >= 0 {
			line = line[:comment]
		}
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case block && line == ")":
			block = false
		case block:
			replaces = append(replaces, resolve(line))
		case line == "replace (":
			block = true
		case strings.HasPrefix(line, "replace "):
			replaces = append(replaces, resolve(strings.TrimPrefix(line, "replace ")))
		case strings.HasPrefix(line, "go "):
			goVersion = strings.TrimSpace(strings.TrimPrefix(line, "go "))
		}
	}
	return goVersion, replaces
}

// plan is what a recipe is built from: the recipe, its file, pixframe,
// and the modules given folders in place of their versions.
type plan struct {
	recipe   recipe.Recipe
	file     string
	pixframe source
	// replaces are folders for modules, by module path.
	replaces map[string]string
}

// kindFunction is the package and function that make a kind: its path,
// and Recipe, or for "#name" RecipeName.
func kindFunction(kind string) (string, string) {
	pkg, name, found := strings.Cut(kind, "#")
	if !found {
		return pkg, "Recipe"
	}
	runes := []rune(name)
	runes[0] = unicode.ToUpper(runes[0])
	return pkg, "Recipe" + string(runes)
}

// mainSource is the app's main.go: the recipe's files embedded, and a
// call of each kind's function.
func mainSource(made recipe.Recipe) string {
	var kinds []string
	for _, part := range made.Parts {
		if !slices.Contains(kinds, part.Kind) {
			kinds = append(kinds, part.Kind)
		}
	}
	slices.Sort(kinds)
	var packages []string
	for _, kind := range kinds {
		pkg, _ := kindFunction(kind)
		if !slices.Contains(packages, pkg) {
			packages = append(packages, pkg)
		}
	}
	var text strings.Builder
	text.WriteString("// Code generated by pixframe build. DO NOT EDIT.\n\n")
	text.WriteString("// Command " + appName(made) + " is " + made.Name + ", made from its recipe.\n")
	text.WriteString("package main\n\nimport (\n\t\"embed\"\n\n\t\"github.com/wolfgarnet/pixframe/recipe\"\n")
	for index, pkg := range packages {
		fmt.Fprintf(&text, "\tkind%d %q\n", index, pkg)
	}
	text.WriteString(")\n\n// files are the recipe and what it names beside it.\n//\n")
	fmt.Fprintf(&text, "//go:embed %s\nvar files embed.FS\n\n", strings.Join(embedded(made), " "))
	text.WriteString("func main() {\n\trecipe.Main(files,\n")
	for _, kind := range kinds {
		pkg, function := kindFunction(kind)
		fmt.Fprintf(&text, "\t\tkind%d.%s(),\n", slices.Index(packages, pkg), function)
	}
	text.WriteString("\t)\n}\n")
	return text.String()
}

// embedded are the files the app embeds: the recipe, and its icon.
func embedded(made recipe.Recipe) []string {
	files := []string{recipe.RecipeFile}
	if made.Icon != "" {
		files = append(files, path.Clean(made.Icon))
	}
	return files
}

// goModSource is the app's go.mod: pixframe and the recipe's modules
// required, pixframe's replaces repeated, and the folders given used.
func goModSource(built plan, goVersion string, replaces []string) string {
	var text strings.Builder
	fmt.Fprintf(&text, "module %s\n\ngo %s\n\nrequire (\n", built.recipe.ID, goVersion)
	version := built.pixframe.version
	if built.pixframe.folder != "" {
		version = unversioned
	}
	requires := map[string]string{pixframeModule: version}
	for module, wanted := range built.recipe.Modules {
		requires[module] = wanted
	}
	for module := range built.replaces {
		if _, ok := requires[module]; !ok {
			requires[module] = unversioned
		}
	}
	modules := make([]string, 0, len(requires))
	for module := range requires {
		modules = append(modules, module)
	}
	slices.Sort(modules)
	for _, module := range modules {
		fmt.Fprintf(&text, "\t%s %s\n", module, requires[module])
	}
	text.WriteString(")\n")
	var lines []string
	if built.pixframe.folder != "" {
		lines = append(lines, pixframeModule+" => "+built.pixframe.folder)
	}
	lines = append(lines, replaces...)
	given := make([]string, 0, len(built.replaces))
	for module := range built.replaces {
		given = append(given, module)
	}
	slices.Sort(given)
	for _, module := range given {
		lines = append(lines, module+" => "+built.replaces[module])
	}
	if len(lines) > 0 {
		text.WriteString("\nreplace (\n")
		for _, line := range lines {
			text.WriteString("\t" + line + "\n")
		}
		text.WriteString(")\n")
	}
	return text.String()
}

// writeModule writes the app's module to folder: the recipe and its
// icon, main.go and go.mod, and go.sum by go mod tidy.
func writeModule(built plan, folder string) error {
	goVersion, replaces, err := built.pixframe.goMod()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return fmt.Errorf("the module's folder: %w", err)
	}
	data, err := os.ReadFile(built.file)
	if err != nil {
		return fmt.Errorf("reading the recipe: %w", err)
	}
	files := map[string][]byte{recipe.RecipeFile: data}
	if built.recipe.Icon != "" {
		icon := path.Clean(built.recipe.Icon)
		if path.IsAbs(icon) || icon == ".." || strings.HasPrefix(icon, "../") {
			return fmt.Errorf("icon: %s is outside the recipe's folder, and can't be embedded", built.recipe.Icon)
		}
		data, err := fs.ReadFile(built.recipe.Folder, icon)
		if err != nil {
			return fmt.Errorf("icon: %w", err)
		}
		files[icon] = data
	}
	files["main.go"] = []byte(mainSource(built.recipe))
	files["go.mod"] = []byte(goModSource(built, goVersion, replaces))
	for name, data := range files {
		target := filepath.Join(folder, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
		}
		if err := os.WriteFile(target, data, 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", name, err)
		}
	}
	if _, err := goCommand(folder, "mod", "tidy"); err != nil {
		return err
	}
	return nil
}

// compile builds the module in folder to output.
func compile(folder string, output string) error {
	output, err := filepath.Abs(output)
	if err != nil {
		return fmt.Errorf("the app's file: %w", err)
	}
	_, err = goCommand(folder, "build", "-o", output, ".")
	return err
}

// appName is the app's file name: its name, in lower case, words joined
// by dashes.
func appName(made recipe.Recipe) string {
	name := strings.Join(strings.FieldsFunc(strings.ToLower(made.Name), func(character rune) bool {
		return !unicode.IsLetter(character) && !unicode.IsDigit(character)
	}), "-")
	if name == "" {
		name = "app"
	}
	return name
}

// executable is a program's file name on this system.
func executable(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// goCommand runs the go command in a folder, outside any go.work, and
// says what it wrote when it fails.
func goCommand(folder string, arguments ...string) ([]byte, error) {
	command := exec.Command("go", arguments...)
	command.Dir = folder
	command.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=-mod=mod")
	var problems bytes.Buffer
	command.Stderr = &problems
	output, err := command.Output()
	if err != nil {
		return nil, fmt.Errorf("go %s: %s: %w", strings.Join(arguments, " "), strings.TrimSpace(problems.String()), err)
	}
	return output, nil
}
