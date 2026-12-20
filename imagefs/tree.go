package imagefs

import (
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// Kind is what an entry is.
type Kind int

const (
	File Kind = iota
	Folder
	Symlink
	// HardLink is another name for a file; its size and content are the
	// file's.
	HardLink
	Device
	Pipe
)

var kindNames = []string{"file", "folder", "symlink", "hard link", "device", "pipe"}

// String is the kind's name, as "symlink".
func (kind Kind) String() string {
	if kind < File || kind > Pipe {
		return "unknown"
	}
	return kindNames[kind]
}

// Change is what a layer did to an entry.
type Change int

const (
	// Unchanged is a folder a layer names, as its files' parent, without
	// changing it.
	Unchanged Change = iota
	// Added is new: no layer below has it.
	Added
	// Modified replaces what a layer below has at the path.
	Modified
	// Deleted takes away what a layer below has at the path.
	Deleted
)

var changeNames = []string{"unchanged", "added", "modified", "deleted"}

// String is the change's name, as "added".
func (change Change) String() string {
	if change < Unchanged || change > Deleted {
		return "unknown"
	}
	return changeNames[change]
}

// Entry is a file, a folder or a link in a layer. Path is its path from
// the image's root, without a leading slash ("etc/hosts"). Size is a
// file's bytes; a folder's is in its Node. Target is where a link
// points. Layer is the layer it is in, from 0 at the bottom; Change what
// that layer did with it. Opaque says a folder hides what the layers
// below have in it.
type Entry struct {
	Path     string
	Kind     Kind
	Size     int64
	Mode     fs.FileMode
	UID      int
	GID      int
	User     string
	Group    string
	Modified time.Time
	Target   string
	Layer    int
	Change   Change
	Opaque   bool

	// offset is where the content starts in the layer's tar, unpacked;
	// linked the file a hard link names.
	offset int64
	linked *Entry
	// implied says the layer has no entry for the folder: one of its
	// files is in it.
	implied bool
}

// Name is the last part of the entry's path; "/" for the root.
func (entry *Entry) Name() string {
	if entry.Path == "." {
		return "/"
	}
	return path.Base(entry.Path)
}

// typeBits is the mode's type, for fs.
func (entry *Entry) typeBits() fs.FileMode {
	switch entry.Kind {
	case Folder:
		return fs.ModeDir
	case Symlink:
		return fs.ModeSymlink
	case Device:
		return fs.ModeDevice
	case Pipe:
		return fs.ModeNamedPipe
	}
	return 0
}

// content is the entry that holds the bytes: a hard link's file, or
// itself.
func (entry *Entry) content() *Entry {
	for hops := 0; entry.linked != nil && hops < 8; hops++ {
		entry = entry.linked
	}
	return entry
}

// Node is an entry in a view of the files: the image's, a layer's, or
// the image up to a layer. A folder's node has children, and its size is
// the sum of the files under it.
type Node struct {
	Entry    *Entry
	parent   *Node
	children map[string]*Node
	// sorted are the children by name, made when first asked for.
	sorted []*Node
	size   int64
	files  int
}

func newNode(entry *Entry, parent *Node) *Node {
	node := &Node{Entry: entry, parent: parent}
	if entry.Kind == Folder {
		node.children = map[string]*Node{}
	}
	return node
}

// Name is the node's name; "/" for the root.
func (node *Node) Name() string { return node.Entry.Name() }

// Path is the node's path from the root, "." for the root.
func (node *Node) Path() string { return node.Entry.Path }

// IsFolder says whether the node is a folder.
func (node *Node) IsFolder() bool { return node.Entry.Kind == Folder }

// Parent is the folder the node is in, nil for the root.
func (node *Node) Parent() *Node { return node.parent }

// Children are what a folder holds, by name; none for a file.
func (node *Node) Children() []*Node {
	if node.sorted == nil && len(node.children) > 0 {
		node.sorted = make([]*Node, 0, len(node.children))
		for _, child := range node.children {
			node.sorted = append(node.sorted, child)
		}
		slices.SortFunc(node.sorted, func(left *Node, right *Node) int { return strings.Compare(left.Name(), right.Name()) })
	}
	return node.sorted
}

// Child is a folder's child by name, or nil.
func (node *Node) Child(name string) *Node { return node.children[name] }

// Size is a file's size, or the sum of the files under a folder. Deleted
// entries count nothing.
func (node *Node) Size() int64 { return node.size }

// Files is how many files, links and other entries but folders are under
// a folder; 1 for a file.
func (node *Node) Files() int { return node.files }

// Lookup is the node at a path under this one, or nil. Links aren't
// followed.
func (node *Node) Lookup(name string) *Node {
	name = cleanName(name)
	if name == "." {
		return node
	}
	current := node
	for _, part := range strings.Split(name, "/") {
		if current = current.children[part]; current == nil {
			return nil
		}
	}
	return current
}

// Walk calls visit for the node and everything under it, folders before
// what they hold, children by name; visit returning false skips what is
// under a folder.
func (node *Node) Walk(visit func(node *Node) bool) {
	if !visit(node) {
		return
	}
	for _, child := range node.Children() {
		child.Walk(visit)
	}
}

// rootEntry is the root folder of a view.
func rootEntry() *Entry {
	return &Entry{Path: ".", Kind: Folder, Mode: fs.ModeDir | 0o755, Change: Unchanged, implied: true}
}

// folderFor makes sure a path's folders are in a tree, making each
// missing one with newFolder, and gives the folder that holds the path.
func folderFor(root *Node, name string, newFolder func(name string) *Entry) *Node {
	dir := path.Dir(name)
	if dir == "." {
		return root
	}
	current := root
	walked := ""
	for _, part := range strings.Split(dir, "/") {
		walked = path.Join(walked, part)
		next := current.children[part]
		if next == nil || next.Entry.Kind != Folder {
			// A file where a folder must be is replaced, as a layer's
			// folder replaces it.
			next = newNode(newFolder(walked), current)
			current.children[part] = next
			current.sorted = nil
		}
		current = next
	}
	return current
}

// put sets the node at an entry's path, keeping a folder's children when
// a folder replaces a folder.
func put(root *Node, entry *Entry, newFolder func(name string) *Entry) {
	parent := folderFor(root, entry.Path, newFolder)
	name := path.Base(entry.Path)
	if existing := parent.children[name]; existing != nil && existing.Entry.Kind == Folder && entry.Kind == Folder {
		existing.Entry = entry
		return
	}
	parent.children[name] = newNode(entry, parent)
	parent.sorted = nil
}

// remove takes the node at a path out of a tree, and gives it.
func remove(root *Node, name string) *Node {
	found := root.Lookup(name)
	if found == nil || found.parent == nil {
		return nil
	}
	delete(found.parent.children, path.Base(name))
	found.parent.sorted = nil
	return found
}

// total sums sizes and counts of files up a tree.
func total(node *Node) {
	if node.Entry.Kind != Folder {
		node.size, node.files = 0, 0
		if node.Entry.Change != Deleted {
			node.size, node.files = node.Entry.content().Size, 1
		}
		return
	}
	node.size, node.files = 0, 0
	for _, child := range node.children {
		total(child)
		node.size += child.size
		node.files += child.files
	}
}

// apply puts a layer over a tree of the layers below: its whiteouts and
// opaque folders first, then its entries. With record set, it marks the
// layer's entries with what they change, and gives the deletions it
// made, for the layer's own view.
func apply(root *Node, layer *Layer, record bool) []*Entry {
	implied := func(name string) *Entry {
		return &Entry{Path: name, Kind: Folder, Mode: fs.ModeDir | 0o755, Layer: layer.Index, Change: Added, implied: true}
	}
	var deletions []*Entry
	deleted := func(lower *Node, name string) {
		if !record {
			return
		}
		entry := &Entry{Path: name, Kind: File, Layer: layer.Index, Change: Deleted}
		if lower != nil {
			was := lower.Entry
			entry.Kind, entry.Size, entry.Mode = was.Kind, was.content().Size, was.Mode
			entry.UID, entry.GID, entry.User, entry.Group = was.UID, was.GID, was.User, was.Group
		}
		deletions = append(deletions, entry)
	}
	for _, folder := range layer.opaques {
		found := root.Lookup(folder)
		if found == nil || found.Entry.Kind != Folder {
			continue
		}
		for _, child := range found.Children() {
			deleted(child, child.Path())
		}
		found.children = map[string]*Node{}
		found.sorted = nil
	}
	for _, name := range layer.whiteouts {
		lower := remove(root, name)
		deleted(lower, name)
	}
	for _, entry := range layer.entries {
		if record {
			lower := root.Lookup(entry.Path)
			switch {
			case lower == nil:
				entry.Change = Added
			case lower.Entry.Kind == Folder && entry.Kind == Folder:
				was := lower.Entry
				entry.Change = Unchanged
				if was.Mode != entry.Mode || was.UID != entry.UID || was.GID != entry.GID || entry.Opaque {
					entry.Change = Modified
				}
			default:
				entry.Change = Modified
			}
		}
		put(root, entry, implied)
	}
	return deletions
}

// layerTree is a layer's own view: its entries, its deletions, and the
// folders they are in.
func layerTree(layer *Layer, below *Node) *Node {
	root := newNode(rootEntry(), nil)
	folder := func(name string) *Entry {
		entry := &Entry{Path: name, Kind: Folder, Mode: fs.ModeDir | 0o755, Layer: layer.Index, Change: Added, implied: true}
		if lower := below.Lookup(name); lower != nil {
			entry.Change = Unchanged
			entry.Mode, entry.UID, entry.GID, entry.User, entry.Group = lower.Entry.Mode, lower.Entry.UID, lower.Entry.GID, lower.Entry.User, lower.Entry.Group
		}
		return entry
	}
	for _, entry := range layer.entries {
		put(root, entry, folder)
	}
	for _, entry := range layer.deletions {
		put(root, entry, folder)
	}
	total(root)
	return root
}

// copyTree is a tree's nodes made again, sharing its entries, so a
// layer can be put over it without changing it.
func copyTree(node *Node, parent *Node) *Node {
	made := &Node{Entry: node.Entry, parent: parent}
	if node.children != nil {
		made.children = make(map[string]*Node, len(node.children))
		for name, child := range node.children {
			made.children[name] = copyTree(child, made)
		}
	}
	return made
}
