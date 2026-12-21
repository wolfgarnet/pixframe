package imagefs

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"path"
)

// FS is the container's files as an fs.FS, read as they are asked for:
// a folder listed when opened, a file copied when read. ctx stops what
// runs.
func (live *Live) FS(ctx context.Context) fs.FS { return liveFS{live: live, ctx: ctx} }

// liveFS is a container's files as an fs.FS.
type liveFS struct {
	live *Live
	ctx  context.Context
}

// stat finds an entry by listing its folder.
func (files liveFS) stat(name string) (*Entry, error) {
	if name == "." {
		return rootEntry(), nil
	}
	entries, err := files.live.List(files.ctx, path.Dir(name))
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.Path == name {
			return entry, nil
		}
	}
	return nil, fs.ErrNotExist
}

func (files liveFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	entry, err := files.stat(name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: unwrapped(err)}
	}
	if entry.Kind == Folder {
		folder, err := files.folder(entry)
		if err != nil {
			return nil, &fs.PathError{Op: "open", Path: name, Err: unwrapped(err)}
		}
		return &folderFile{info: fileInfo{node: folder, name: path.Base(name)}}, nil
	}
	found, reader, err := files.live.Read(files.ctx, name)
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: unwrapped(err)}
	}
	if entry.Kind == Symlink {
		found.Path = entry.Path
		entry = found
	}
	return &liveFile{info: fileInfo{node: newNode(entry, nil), name: path.Base(name)}, reader: reader}, nil
}

// folder is a folder's node, holding what it lists.
func (files liveFS) folder(entry *Entry) (*Node, error) {
	entries, err := files.live.List(files.ctx, entry.Path)
	if err != nil {
		return nil, err
	}
	folder := newNode(entry, nil)
	for _, child := range entries {
		folder.children[path.Base(child.Path)] = newNode(child, folder)
	}
	return folder, nil
}

func (files liveFS) ReadDir(name string) ([]fs.DirEntry, error) {
	file, err := files.Open(name)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	folder, ok := file.(*folderFile)
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a folder")}
	}
	return folder.ReadDir(-1)
}

func (files liveFS) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}
	entry, err := files.stat(name)
	if err != nil {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: unwrapped(err)}
	}
	return fileInfo{node: newNode(entry, nil), name: path.Base(name)}, nil
}

// liveFile is a container's file, read as the engine copies it.
type liveFile struct {
	info   fileInfo
	reader io.ReadCloser
}

func (opened *liveFile) Stat() (fs.FileInfo, error) { return opened.info, nil }

func (opened *liveFile) Read(buffer []byte) (int, error) { return opened.reader.Read(buffer) }

func (opened *liveFile) Close() error { return opened.reader.Close() }

// LiveRoot is the root folder of a tree of a container's files, holding
// nothing until its folders are listed and put in it by SetChildren.
func LiveRoot() *Node { return newNode(rootEntry(), nil) }

// SetChildren puts what a folder lists as what it holds, as a
// container's folders are read when they open: a child that was a
// folder and still is keeps what it holds, so the folders read under it
// stay. Sizes are the entries' own; a folder's isn't summed, as what it
// holds isn't all read.
func (node *Node) SetChildren(entries []*Entry) {
	children := make(map[string]*Node, len(entries))
	for _, entry := range entries {
		name := path.Base(entry.Path)
		child := node.children[name]
		if child != nil && child.Entry.Kind == Folder && entry.Kind == Folder {
			child.Entry = entry
		} else {
			child = newNode(entry, node)
		}
		child.size, child.files = 0, 0
		if entry.Kind != Folder {
			child.size, child.files = entry.Size, 1
		}
		children[name] = child
	}
	node.children, node.sorted = children, nil
}
