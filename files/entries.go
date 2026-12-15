// Package files lets the user pick files rather than type them: a dialog
// that moves through folders to open a file, save one under a name, or
// pick a folder.
package files

import (
	"cmp"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Entry is a file or a folder in a folder listed.
type Entry struct {
	Name    string
	Folder  bool
	Size    int64
	Changed time.Time
}

// Listing says what a folder's list leaves out: hidden entries (a
// leading dot) unless Hidden, files when FoldersOnly, and files whose
// extension isn't one of Extensions when there are some.
type Listing struct {
	Hidden      bool
	FoldersOnly bool
	Extensions  []string
}

// Read lists a folder: folders first, then files, each by name with case
// ignored. A link counts as what it points to.
func Read(folder string, listing Listing) ([]Entry, error) {
	found, err := os.ReadDir(folder)
	if err != nil {
		return nil, fmt.Errorf("reading %s: %w", folder, err)
	}
	var entries []Entry
	for _, each := range found {
		name := each.Name()
		if !listing.Hidden && strings.HasPrefix(name, ".") {
			continue
		}
		var info fs.FileInfo
		if each.Type()&fs.ModeSymlink != 0 {
			info, err = os.Stat(filepath.Join(folder, name))
		} else {
			info, err = each.Info()
		}
		if err != nil {
			continue // gone since the folder was read, or a broken link
		}
		entry := Entry{Name: name, Folder: info.IsDir(), Changed: info.ModTime()}
		if !entry.Folder {
			if listing.FoldersOnly || !matches(name, listing.Extensions) {
				continue
			}
			entry.Size = info.Size()
		}
		entries = append(entries, entry)
	}
	slices.SortFunc(entries, func(first Entry, second Entry) int {
		if first.Folder != second.Folder {
			if first.Folder {
				return -1
			}
			return 1
		}
		return cmp.Or(
			cmp.Compare(strings.ToLower(first.Name), strings.ToLower(second.Name)),
			cmp.Compare(first.Name, second.Name))
	})
	return entries, nil
}

// matches says whether a file's name has one of the extensions, case
// ignored; any does when none are given.
func matches(name string, extensions []string) bool {
	if len(extensions) == 0 {
		return true
	}
	extension := filepath.Ext(name)
	for _, wanted := range extensions {
		if strings.EqualFold(extension, wanted) {
			return true
		}
	}
	return false
}

// Resolve is the path a typed name means in a folder: ~ is the home
// folder, and a name that isn't absolute is in the folder.
func Resolve(folder string, typed string) string {
	typed = strings.TrimSpace(typed)
	if typed == "~" || strings.HasPrefix(typed, "~/") || strings.HasPrefix(typed, "~"+string(filepath.Separator)) {
		if home, err := os.UserHomeDir(); err == nil {
			typed = filepath.Join(home, typed[1:])
		}
	}
	if !filepath.IsAbs(typed) {
		typed = filepath.Join(folder, typed)
	}
	return filepath.Clean(typed)
}

// Size is a file's size as a person reads it: 512 B, 3.2 KB, 1.4 MB.
func Size(bytes int64) string {
	if bytes < 1024 {
		return fmt.Sprintf("%d B", bytes)
	}
	value := float64(bytes) / 1024
	for _, unit := range []string{"KB", "MB", "GB"} {
		if value < 1024 {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1024
	}
	return fmt.Sprintf("%.1f TB", value)
}

// crumb is a part of a folder's path: its name as shown and the folder it
// goes to.
type crumb struct {
	name string
	path string
}

// crumbs are a folder's path in parts, from the top: "/", "home/",
// "you/", each going to its folder.
func crumbs(folder string) []crumb {
	var parts []crumb
	for current := filepath.Clean(folder); ; {
		parent := filepath.Dir(current)
		if parent == current {
			parts = append(parts, crumb{name: current, path: current})
			break
		}
		name := filepath.Base(current)
		if len(parts) > 0 {
			name += string(filepath.Separator)
		}
		parts = append(parts, crumb{name: name, path: current})
		current = parent
	}
	slices.Reverse(parts)
	return parts
}
