package browser

import (
	"errors"
	"fmt"
	"io/fs"
	"path"
	"strings"
	"unicode/utf8"

	"github.com/wolfgarnet/pixframe/diff"
)

// Errors of files that can't be shown.
var (
	ErrLarge  = errors.New("it is too large to show")
	ErrBinary = errors.New("it isn't text")
	errNone   = errors.New("there are no files")
)

// Folder is the files of a folder, as os.DirFS gives them.
type Folder struct {
	FS fs.FS
	// Name is shown over the files; none when empty.
	Name string
	// Hidden lists the files and folders whose names begin with a dot too.
	Hidden bool
	// Ignore are names left out, * matching any text, as "node_modules".
	Ignore []string
	// Most is the most files listed, 20,000 for 0; MostBytes the largest
	// one shown, 1 MB for 0.
	Most      int
	MostBytes int64
}

// List walks the folder. What can't be read in it is left out, and links are
// not followed.
func (folder Folder) List() (List, error) {
	most := folder.Most
	if most == 0 {
		most = 20_000
	}
	list := List{Top: folder.Name}
	err := fs.WalkDir(folder.FS, ".", func(name string, entry fs.DirEntry, err error) error {
		switch {
		case err != nil && name == ".":
			return err
		case err != nil:
			return nil
		case name == ".":
			return nil
		case folder.leftOut(entry.Name()):
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		case !entry.Type().IsRegular():
			return nil
		case len(list.Files) == most:
			list.More = true
			return fs.SkipAll
		}
		list.Files = append(list.Files, File{Path: name})
		return nil
	})
	if err != nil {
		return List{}, fmt.Errorf("listing the files: %w", err)
	}
	return list, nil
}

func (folder Folder) leftOut(name string) bool {
	if !folder.Hidden && strings.HasPrefix(name, ".") {
		return true
	}
	for _, pattern := range folder.Ignore {
		if matched, err := path.Match(pattern, name); err == nil && matched {
			return true
		}
	}
	return false
}

// Read reads a file of the folder.
func (folder Folder) Read(name string) (Content, error) {
	most := folder.MostBytes
	if most == 0 {
		most = 1 << 20
	}
	info, err := fs.Stat(folder.FS, name)
	if err != nil {
		return Content{}, fmt.Errorf("reading the file: %w", err)
	}
	if info.Size() > most {
		return Content{}, ErrLarge
	}
	data, err := fs.ReadFile(folder.FS, name)
	if err != nil {
		return Content{}, fmt.Errorf("reading the file: %w", err)
	}
	if !utf8.Valid(data) || strings.ContainsRune(string(data), 0) {
		return Content{}, ErrBinary
	}
	return Content{Text: string(data)}, nil
}

// Diff is the files changed by a diff, each shown as its change.
type Diff []*diff.File

// List is every file, signed by what was done to it.
func (files Diff) List() (List, error) {
	list := List{Open: true}
	for _, each := range files {
		file := File{Path: each.Path(), Change: Changed}
		switch each.Status {
		case diff.AddedFile:
			file.Change = Added
		case diff.DeletedFile:
			file.Change = Gone
		case diff.Renamed:
			file.Note = "was " + each.OldPath
		}
		list.Files = append(list.Files, file)
	}
	return list, nil
}

// Read is a file's change.
func (files Diff) Read(name string) (Content, error) {
	for _, each := range files {
		if each.Path() == name {
			return Content{Change: each}, nil
		}
	}
	return Content{}, fmt.Errorf("%s isn't changed", name)
}
