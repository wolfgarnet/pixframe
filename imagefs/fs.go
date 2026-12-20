package imagefs

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"strings"
	"time"
)

// maxHops is the most symlinks followed for one path, as Linux allows.
const maxHops = 40

// resolve finds a path's node in a view, following symlinks on the way,
// and at its end too when follow is set. A link pointing above the root
// stays at the root, as it does in a container.
func resolve(root *Node, name string, follow bool) (*Node, error) {
	parts := splitPath(cleanName(name))
	current := root
	hops := 0
	for len(parts) > 0 {
		part := parts[0]
		parts = parts[1:]
		if current.Entry.Kind != Folder {
			return nil, fmt.Errorf("%s: %s is not a folder: %w", name, current.Path(), fs.ErrNotExist)
		}
		next := current.children[part]
		if next == nil || next.Entry.Change == Deleted {
			return nil, fmt.Errorf("%s: %w", name, fs.ErrNotExist)
		}
		if next.Entry.Kind == Symlink && (len(parts) > 0 || follow) {
			if hops++; hops > maxHops {
				return nil, fmt.Errorf("%s: too many links: %w", name, fs.ErrInvalid)
			}
			target := next.Entry.Target
			if !strings.HasPrefix(target, "/") {
				target = path.Join(current.Path(), target)
			}
			parts = append(splitPath(cleanName(target)), parts...)
			current = root
			continue
		}
		current = next
	}
	return current, nil
}

func splitPath(name string) []string {
	if name == "." {
		return nil
	}
	return strings.Split(name, "/")
}

// view is a tree of an image's files as an fs.FS.
type view struct {
	root  *Node
	image *Image
}

// FS is the image's files, all layers together, as an fs.FS. Symlinks
// are followed within the image; ReadLink and Lstat give the links
// themselves.
func (image *Image) FS() fs.FS { return view{root: image.root, image: image} }

// FSOf is any of the image's views as an fs.FS: a layer's own Files (its
// deletions left out), or the image UpTo a layer.
func (image *Image) FSOf(root *Node) fs.FS { return view{root: root, image: image} }

func (files view) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	node, err := resolve(files.root, name, true)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: unwrapped(err)}
	}
	info := fileInfo{node: node, name: path.Base(name)}
	if node.Entry.Kind == Folder {
		return &folderFile{info: info}, nil
	}
	return &file{info: info, image: files.image}, nil
}

// ReadLink is where a symlink points.
func (files view) ReadLink(name string) (string, error) {
	if !fs.ValidPath(name) {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
	}
	node, err := resolve(files.root, name, false)
	if err != nil {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: unwrapped(err)}
	}
	if node.Entry.Kind != Symlink {
		return "", &fs.PathError{Op: "readlink", Path: name, Err: fs.ErrInvalid}
	}
	return node.Entry.Target, nil
}

// Lstat describes a path without following a symlink at its end.
func (files view) Lstat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: fs.ErrInvalid}
	}
	node, err := resolve(files.root, name, false)
	if err != nil {
		return nil, &fs.PathError{Op: "lstat", Path: name, Err: unwrapped(err)}
	}
	return fileInfo{node: node, name: path.Base(name)}, nil
}

// unwrapped is the fs error under a resolving error, for PathError.
func unwrapped(err error) error {
	for _, known := range []error{fs.ErrNotExist, fs.ErrInvalid} {
		if errors.Is(err, known) {
			return known
		}
	}
	return err
}

// fileInfo describes a node. Sys gives its *Entry.
type fileInfo struct {
	node *Node
	name string
}

func (info fileInfo) Name() string { return info.name }

func (info fileInfo) Size() int64 {
	if info.node.Entry.Kind == Folder {
		return 0
	}
	return info.node.Entry.content().Size
}

func (info fileInfo) Mode() fs.FileMode { return info.node.Entry.Mode }

func (info fileInfo) ModTime() time.Time { return info.node.Entry.Modified }

func (info fileInfo) IsDir() bool { return info.node.Entry.Kind == Folder }

func (info fileInfo) Sys() any { return info.node.Entry }

// dirEntry is a node in a folder's listing.
type dirEntry struct{ info fileInfo }

func (entry dirEntry) Name() string               { return entry.info.name }
func (entry dirEntry) IsDir() bool                { return entry.info.IsDir() }
func (entry dirEntry) Type() fs.FileMode          { return entry.info.Mode().Type() }
func (entry dirEntry) Info() (fs.FileInfo, error) { return entry.info, nil }

// folderFile is a folder opened.
type folderFile struct {
	info fileInfo
	// listed is how many entries ReadDir has given.
	listed int
}

func (folder *folderFile) Stat() (fs.FileInfo, error) { return folder.info, nil }

func (folder *folderFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: folder.info.name, Err: errors.New("is a folder")}
}

func (folder *folderFile) Close() error { return nil }

func (folder *folderFile) ReadDir(count int) ([]fs.DirEntry, error) {
	var all []fs.DirEntry
	for _, child := range folder.info.node.Children() {
		if child.Entry.Change != Deleted {
			all = append(all, dirEntry{info: fileInfo{node: child, name: child.Name()}})
		}
	}
	rest := all[min(folder.listed, len(all)):]
	if count <= 0 {
		folder.listed = len(all)
		return rest, nil
	}
	if len(rest) == 0 {
		return nil, io.EOF
	}
	taken := rest[:min(count, len(rest))]
	folder.listed += len(taken)
	return taken, nil
}

// file is a file opened; its bytes are read from its layer when first
// asked for.
type file struct {
	info   fileInfo
	image  *Image
	reader io.ReadCloser
	closed bool
}

func (opened *file) Stat() (fs.FileInfo, error) { return opened.info, nil }

func (opened *file) Read(buffer []byte) (int, error) {
	if opened.closed {
		return 0, &fs.PathError{Op: "read", Path: opened.info.name, Err: fs.ErrClosed}
	}
	if opened.reader == nil {
		reader, err := opened.image.OpenEntry(opened.info.node.Entry)
		if err != nil {
			return 0, &fs.PathError{Op: "read", Path: opened.info.name, Err: err}
		}
		opened.reader = reader
	}
	return opened.reader.Read(buffer)
}

func (opened *file) Close() error {
	if opened.closed {
		return &fs.PathError{Op: "close", Path: opened.info.name, Err: fs.ErrClosed}
	}
	opened.closed = true
	if opened.reader != nil {
		return opened.reader.Close()
	}
	return nil
}
