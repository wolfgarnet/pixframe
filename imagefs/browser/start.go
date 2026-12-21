package browser

import (
	"context"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"

	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/tree"
)

// Start's words, beside a path.
const (
	StartHome    = "home"
	StartWorkdir = "workdir"
)

// mostPasswd is the most of /etc/passwd read: more is not one.
const mostPasswd = 1 << 20

// startFolder is where the files start for what runs as user in
// workdir, by the options; passwd is read only when the home is asked.
// "" is the root.
func (browser *Browser) startFolder(user string, workdir string, passwd func() []byte) string {
	switch start := browser.options.Start; start {
	case "", StartHome:
		return imagefs.HomeFolder(passwd(), user)
	case StartWorkdir:
		return workdir
	default:
		return start
	}
}

// startIn opens the folder the files start in, the cursor on it; the
// root, or a folder that isn't there, leaves them as they are.
func (browser *Browser) startIn(folder string) {
	if len(splitPath(folder)) == 0 {
		return
	}
	browser.goToOr(folder, true, func(node *imagefs.Node, row *tree.Row) {
		browser.files.SetCursor(row)
		if node.IsFolder() {
			browser.files.Open(row, true)
		}
	}, func(string) {})
}

// rootOf is the folder Root names in an image, the links on the way
// followed: "" for the whole.
func rootOf(image *imagefs.Image, root string) (string, error) {
	if len(splitPath(root)) == 0 {
		return "", nil
	}
	info, err := fs.Stat(image.FS(), strings.Join(splitPath(root), "/"))
	if err != nil {
		return "", fmt.Errorf("it has no /%s: %w", strings.Join(splitPath(root), "/"), err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("/%s in it isn't a folder", strings.Join(splitPath(root), "/"))
	}
	return info.Sys().(*imagefs.Entry).Path, nil
}

// listedTo lists a container's folders from the root to Root, the links
// on the way followed, behind the block: the path it comes to, "" for
// the whole, and each folder's entries by its path, in the order read.
func listedTo(ctx context.Context, files *imagefs.Live, root string) (string, []folderListing, error) {
	read := map[string][]*imagefs.Entry{}
	var order []folderListing
	list := func(folder string) ([]*imagefs.Entry, error) {
		if entries, ok := read[folder]; ok {
			return entries, nil
		}
		entries, err := files.List(ctx, "/"+folder)
		if err != nil {
			return nil, err
		}
		read[folder] = entries
		order = append(order, folderListing{folder: folder, entries: entries})
		return entries, nil
	}
	parts := splitPath(root)
	folder := ""
	for hops := 0; ; {
		entries, err := list(folder)
		if err != nil {
			return "", order, err
		}
		if len(parts) == 0 {
			return folder, order, nil
		}
		var found *imagefs.Entry
		for _, entry := range entries {
			if path.Base(entry.Path) == parts[0] {
				found = entry
			}
		}
		switch {
		case found == nil:
			return "", order, fmt.Errorf("it has no /%s", strings.Join(splitPath(root), "/"))
		case found.Kind == imagefs.Symlink:
			if hops++; hops > maxHops {
				return "", order, fmt.Errorf("/%s goes round in links", strings.Join(splitPath(root), "/"))
			}
			parts = append(splitPath(linkTarget(found)), parts[1:]...)
			folder = ""
		case found.Kind != imagefs.Folder:
			return "", order, fmt.Errorf("/%s in it isn't a folder", strings.Join(splitPath(root), "/"))
		default:
			folder = path.Join(folder, parts[0])
			parts = parts[1:]
		}
	}
}

// folderListing is a folder of a container read, by its path.
type folderListing struct {
	folder  string
	entries []*imagefs.Entry
}

// mountsIn are the mounts in the folder shown, or all for the whole.
func mountsIn(mounts []imagefs.Mount, top string) []imagefs.Mount {
	if top == "" {
		return mounts
	}
	var inside []imagefs.Mount
	for _, mount := range mounts {
		if mount.Destination == top || strings.HasPrefix(mount.Destination, top+"/") {
			inside = append(inside, mount)
		}
	}
	return inside
}

// readSmall is a small file of a container, nothing when it can't be
// read.
func readSmall(ctx context.Context, files *imagefs.Live, name string) []byte {
	_, reader, err := files.Read(ctx, name)
	if err != nil {
		return nil
	}
	defer reader.Close()
	data, _ := io.ReadAll(io.LimitReader(reader, mostPasswd))
	return data
}
