// Package browser shows files beside the code in the one picked: a tree of
// them, each opening into its functions and types, with signs on what
// changed. The app says which files there are and reads them; a folder and a
// diff are read here.
//
// Files is the tree alone, for an app that has a place of its own for the
// code; Browser is both.
package browser

import (
	"fmt"
	"image/color"
	"path"
	"slices"
	"strings"

	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/syntax/units"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Change is what was done to a file.
type Change string

const (
	Unchanged Change = ""
	Added     Change = "added"
	Changed   Change = "changed"
	Gone      Change = "gone"
)

// File is one of the files listed.
type File struct {
	// Path has / between folders, and doesn't begin with one.
	Path   string
	Change Change
	// Note is short dim text beside the name, as "generated".
	Note string
}

// List is which files there are.
type List struct {
	// Top names a row over all others, as the folder they are in; none when
	// empty.
	Top   string
	Files []File
	// More says there are more files than are listed.
	More bool
	// Open has every folder open to begin with, for a list so short that it
	// is all to be seen.
	Open bool
}

// Pick is a row of the tree.
type Pick struct {
	// Path is the file's, or a folder's with a / after it; "" for the top.
	Path   string
	Folder bool
	// Unit is the function or type picked in the file, nil for the file.
	Unit *units.Unit
}

// Files is the tree of files. Make it with NewFiles, place its Tree, and
// register that.
type Files struct {
	Tree *tree.Tree
	// OnPick is told of what the user picks, not of what Show does.
	OnPick func(pick Pick)
	// Outline gives the functions and types of a file, asked when its row is
	// first opened; nil for files that don't open.
	Outline func(path string) []units.Unit

	kit  widgets.Kit
	list List
	// rows are the files' and folders' rows by path, a folder's with a /
	// after it.
	rows map[string]*tree.Row
}

// topKey names the row over all others.
const topKey = "."

// NewFiles makes a tree with no files.
func NewFiles(kit widgets.Kit) *Files {
	files := &Files{kit: kit, Tree: tree.New(kit, []table.Column{{Name: "Files"}})}
	files.Tree.Children = files.outline
	files.Tree.OnCursor = files.picked
	return files
}

// List is what is listed.
func (files *Files) List() List { return files.list }

// Has says whether a file is listed.
func (files *Files) Has(path string) bool {
	return !strings.HasSuffix(path, "/") && files.rows[path] != nil
}

// First is the file to show when none was asked for: a readme at the top,
// else the first file there; "" when there is none.
func (files *Files) First() string {
	first := ""
	for _, each := range sorted(files.list.Files) {
		if strings.Contains(each.Path, "/") {
			continue
		}
		if strings.HasPrefix(strings.ToLower(each.Path), "readme") {
			return each.Path
		}
		if first == "" {
			first = each.Path
		}
	}
	return first
}

// SetFiles lists files, the folders open and the row picked as they were.
func (files *Files) SetFiles(list List) {
	first := len(files.Tree.Rows()) == 0 || list.Top != files.list.Top
	state := files.Tree.State()
	files.list = list
	rows, folders := files.rowsOf(list)
	files.Tree.SetRows(rows)
	if list.Open {
		for _, folder := range folders {
			state.Open = append(state.Open, files.Tree.Path(folder))
		}
	} else if first && list.Top != "" {
		state.Open = append(state.Open, []string{topKey})
	}
	files.Tree.SetState(state)
	files.Tree.Settle()
}

// Restyle takes the theme's colours again, after a switch of it.
func (files *Files) Restyle() {
	list := files.list
	list.Open = false // as the user has them now
	files.SetFiles(list)
}

// State is how the user has the tree.
func (files *Files) State() tree.State { return files.Tree.State() }

// SetState puts the tree as a State has it, once files are listed.
func (files *Files) SetState(state tree.State) {
	files.Tree.FoldAll()
	files.Tree.SetState(state)
	files.Tree.Settle()
}

// Show puts the cursor on a file, or a folder given with a / after it, its
// folders opened; false when it isn't listed.
func (files *Files) Show(path string) bool {
	row := files.rows[path]
	if row == nil {
		return false
	}
	files.Tree.SetCursor(row)
	files.Tree.Settle()
	return true
}

// Picked is the row the cursor is on; false when there is none.
func (files *Files) Picked() (Pick, bool) {
	row := files.Tree.Cursor()
	if row == nil {
		return Pick{}, false
	}
	pick, ok := row.Value.(Pick)
	return pick, ok
}

// Leave takes the tree from show, where the app puts something else in its
// place: it takes neither the mouse nor Escape then.
func (files *Files) Leave() { leave(files.Tree) }

func (files *Files) picked(row *tree.Row) {
	if row == nil || files.OnPick == nil {
		return
	}
	if pick, ok := row.Value.(Pick); ok {
		files.OnPick(pick)
	}
}

// outline are a file's functions and types, as rows under it.
func (files *Files) outline(row *tree.Row) []*tree.Row {
	pick, ok := row.Value.(Pick)
	if !ok || files.Outline == nil {
		return nil
	}
	var rows []*tree.Row
	for _, unit := range files.Outline(pick.Path) {
		rows = append(rows, &tree.Row{
			Cells: []table.Cell{table.TextCell(unit.Name)}, Key: fmt.Sprintf("%s:%d", unit.Name, unit.First),
			Colour: files.kit.Theme.Accent, Value: Pick{Path: pick.Path, Unit: &unit},
		})
	}
	return rows
}

// folder holds folders and files by name.
type folder struct {
	path    string
	folders map[string]*folder
	files   []File
}

// rowsOf are files as rows under their folders, folders first and each by
// name; and the folders' own.
func (files *Files) rowsOf(list List) (rows []*tree.Row, folders []*tree.Row) {
	root := &folder{folders: map[string]*folder{}}
	for _, each := range sorted(list.Files) {
		within := root
		parts := strings.Split(each.Path, "/")
		for _, part := range parts[:len(parts)-1] {
			next := within.folders[part]
			if next == nil {
				next = &folder{path: within.path + part + "/", folders: map[string]*folder{}}
				within.folders[part] = next
			}
			within = next
		}
		within.files = append(within.files, each)
	}

	files.rows = map[string]*tree.Row{}
	var under func(within *folder) []*tree.Row
	under = func(within *folder) []*tree.Row {
		var made []*tree.Row
		names := make([]string, 0, len(within.folders))
		for name := range within.folders {
			names = append(names, name)
		}
		slices.SortFunc(names, byName)
		for _, name := range names {
			shown, label, paths := within.folders[name], name, []string{within.folders[name].path}
			for len(shown.files) == 0 && len(shown.folders) == 1 {
				// A folder that only holds another is one row with it.
				for child, next := range shown.folders {
					label, shown = label+"/"+child, next
				}
				paths = append(paths, shown.path)
			}
			row := &tree.Row{
				Cells: []table.Cell{table.TextCell(label + "/")}, Key: label + "/", Folder: true,
				Value: Pick{Path: shown.path, Folder: true}, Children: under(shown),
			}
			for _, each := range paths {
				files.rows[each] = row
			}
			made, folders = append(made, row), append(folders, row)
		}
		for _, each := range within.files {
			row := files.rowOf(each)
			files.rows[each.Path] = row
			made = append(made, row)
		}
		return made
	}
	rows = under(root)
	if list.Top == "" {
		return rows, folders
	}
	top := &tree.Row{Cells: []table.Cell{table.TextCell(list.Top)}, Key: topKey, Folder: true, Value: Pick{Folder: true}, Children: rows}
	files.rows[""] = top
	return []*tree.Row{top}, append(folders, top)
}

func (files *Files) rowOf(file File) *tree.Row {
	name := path.Base(file.Path)
	row := &tree.Row{
		Cells: []table.Cell{table.TextCell(name)}, Key: name, Note: file.Note, Value: Pick{Path: file.Path},
		Lazy: files.Outline != nil && file.Change != Gone && units.Outlines(name),
	}
	palette := code.PaletteOf(files.kit.Theme)
	mark := map[Change]struct {
		sign   string
		colour color.Color
	}{
		Added: {"+", palette.AddedSign}, Changed: {"~", palette.Changed}, Gone: {"−", palette.RemovedSign},
	}[file.Change]
	row.Sign, row.Colour, row.Struck = mark.sign, mark.colour, file.Change == Gone
	return row
}

func sorted(files []File) []File {
	return slices.SortedStableFunc(slices.Values(files), func(first File, second File) int { return byName(first.Path, second.Path) })
}

// byName orders names as a reader looks for them: case aside, then as
// written.
func byName(first string, second string) int {
	if order := strings.Compare(strings.ToLower(first), strings.ToLower(second)); order != 0 {
		return order
	}
	return strings.Compare(first, second)
}
