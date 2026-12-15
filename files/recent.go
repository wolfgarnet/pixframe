package files

import (
	"os"
	"path/filepath"
	"slices"

	"github.com/wolfgarnet/pixframe/menu"
)

// RecentLimit is how many files Recent keeps unless told otherwise.
const RecentLimit = 8

// Recent keeps the files opened or saved, newest first, each once. The
// app gives them back after a run with Restore and keeps them with State,
// where it keeps its settings.
type Recent struct {
	// Limit is how many are kept; RecentLimit when 0.
	Limit int

	paths []string
}

func (recent *Recent) limit() int {
	if recent.Limit > 0 {
		return recent.Limit
	}
	return RecentLimit
}

// Add puts a file first, cleaned and absolute, the oldest let go past the
// limit.
func (recent *Recent) Add(path string) {
	if absolute, err := filepath.Abs(path); err == nil {
		path = absolute
	}
	path = filepath.Clean(path)
	recent.paths = slices.DeleteFunc(recent.paths, func(each string) bool { return each == path })
	recent.paths = slices.Insert(recent.paths, 0, path)
	if len(recent.paths) > recent.limit() {
		recent.paths = recent.paths[:recent.limit()]
	}
}

// Remove lets a file go, as one that couldn't be opened.
func (recent *Recent) Remove(path string) {
	path = filepath.Clean(path)
	recent.paths = slices.DeleteFunc(recent.paths, func(each string) bool { return each == path })
}

// Paths are the files kept, newest first.
func (recent *Recent) Paths() []string { return slices.Clone(recent.paths) }

// State is what to keep between runs: the paths, newest first.
func (recent *Recent) State() []string { return recent.Paths() }

// Restore takes back what State gave, within the limit.
func (recent *Recent) Restore(paths []string) {
	recent.paths = nil
	for index := len(paths) - 1; index >= 0; index-- {
		recent.Add(paths[index])
	}
}

// Items are menu items for an "Open recent" submenu, newest first: a
// file's name, with its folder when two share a name. A file no longer
// there is left out; with none, one item says so and does nothing. The
// app sets its menus again when the files change.
func (recent *Recent) Items(open func(path string)) []menu.Item {
	var there []string
	for _, path := range recent.paths {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			there = append(there, path)
		}
	}
	if len(there) == 0 {
		return []menu.Item{{Name: "No files yet"}}
	}
	names := map[string]int{}
	for _, path := range there {
		names[filepath.Base(path)]++
	}
	var items []menu.Item
	for _, path := range there {
		name := filepath.Base(path)
		if names[name] > 1 {
			name += " — " + filepath.Dir(path)
		}
		items = append(items, menu.Item{Name: name, Run: func() { open(path) }})
	}
	return items
}
