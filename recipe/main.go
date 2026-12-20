package recipe

import (
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// RecipeFile is the recipe's name in an app's files.
const RecipeFile = "recipe.json"

// Main runs an app from its files, the recipe and what it names beside
// it, as embedded in the app, with the kinds its parts are made by: the
// whole of an app's main. -fresh starts from the recipe alone; -check
// checks the recipe and its parts, and quits; -schema writes the schema
// of recipes of the app's kinds, and quits. A problem is written out,
// and the program ends with 1.
func Main(files fs.FS, kinds ...Kind) {
	fresh := flag.Bool("fresh", false, "start from the recipe alone, the state kept left unread")
	check := flag.Bool("check", false, "check the recipe and its parts, and quit")
	schema := flag.Bool("schema", false, "write the schema of recipes of this app's kinds, and quit")
	flag.Parse()
	if *schema {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		if err := encoder.Encode(RecipeSchema(kinds)); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if err := mainOf(files, kinds, *fresh, *check); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

// mainOf is Main, its flags read.
func mainOf(files fs.FS, kinds []Kind, fresh bool, check bool) error {
	recipe, err := FromFiles(files)
	if err != nil {
		return err
	}
	if check {
		// Made, not run, nor its state read or written.
		folder, err := os.MkdirTemp("", "recipe-check-*")
		if err != nil {
			return fmt.Errorf("checking: %w", err)
		}
		defer os.RemoveAll(folder)
		_, err = Build(recipe, Options{Kinds: kinds, Folder: folder, Fresh: true})
		return err
	}
	return Run(recipe, Options{Kinds: kinds, Fresh: fresh})
}

// FromFiles reads the recipe in an app's files, its own files read from
// the same.
func FromFiles(files fs.FS) (Recipe, error) {
	data, err := fs.ReadFile(files, RecipeFile)
	if err != nil {
		return Recipe{}, fmt.Errorf("reading the recipe: %w", err)
	}
	recipe, err := Parse(data, files)
	if err != nil {
		return Recipe{}, fmt.Errorf("%s: %w", RecipeFile, err)
	}
	return recipe, nil
}

// Path is a path as a recipe writes it, made the system's: a leading ~
// is the user's home folder.
func Path(written string) string {
	if written == "~" || strings.HasPrefix(written, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, strings.TrimPrefix(written, "~"))
		}
	}
	return filepath.FromSlash(written)
}
