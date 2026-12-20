package browser

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/wolfgarnet/pixframe/atomicfile"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/imagefs"
)

// DefaultMaxPreview is the most bytes of a file the viewer shows when
// Options.MaxPreview is left out.
const DefaultMaxPreview = 1 << 20

// maxPreview is the option, or its default.
func (options Options) maxPreview() int64 {
	if options.MaxPreview > 0 {
		return options.MaxPreview
	}
	return DefaultMaxPreview
}

// content is what a node's bytes are read from: the entry that holds
// them, and how it was come to, as "through the link to /x".
type content struct {
	entry *imagefs.Entry
	how   string
}

// contentOf finds the entry whose bytes a node shows: a file's own, a
// link's target's within the view, or for a deletion, the file as it was
// in the layers below.
func (browser *Browser) contentOf(node *imagefs.Node) (content, error) {
	image, entry := browser.image, node.Entry
	if image == nil {
		return content{}, errors.New("no image is open")
	}
	switch {
	case entry.Change == imagefs.Deleted:
		if entry.Layer == 0 {
			return content{}, fmt.Errorf("/%s was deleted", entry.Path)
		}
		found, err := follow(image, image.UpTo(entry.Layer-1), entry.Path)
		if err != nil {
			return content{}, fmt.Errorf("/%s, before it was deleted: %w", entry.Path, err)
		}
		return content{entry: found, how: fmt.Sprintf("as it was before layer %d deleted it", entry.Layer+1)}, nil
	case entry.Kind == imagefs.Symlink:
		view := image.Files()
		if browser.layer >= 0 {
			view = image.UpTo(browser.layer)
		}
		found, err := follow(image, view, entry.Path)
		if err != nil {
			return content{}, fmt.Errorf("/%s, a link to %s: %w", entry.Path, entry.Target, err)
		}
		return content{entry: found, how: "through the link to " + entry.Target}, nil
	case entry.Kind == imagefs.File || entry.Kind == imagefs.HardLink:
		return content{entry: entry}, nil
	}
	return content{}, fmt.Errorf("/%s is a %s: it has no content to read", entry.Path, entry.Kind)
}

// follow finds the file a path comes to in a view, following links.
func follow(image *imagefs.Image, view *imagefs.Node, path string) (*imagefs.Entry, error) {
	info, err := fs.Stat(image.FSOf(view), path)
	if err != nil {
		return nil, fmt.Errorf("finding it: %w", err)
	}
	entry := info.Sys().(*imagefs.Entry)
	if entry.Kind == imagefs.Folder {
		return nil, errors.New("it is a folder")
	}
	return entry, nil
}

// cursorNode is the node of the files' row under the cursor, nil for
// none.
func (browser *Browser) cursorNode() *imagefs.Node {
	if row := browser.files.Cursor(); row != nil {
		node, _ := row.Value.(*imagefs.Node)
		return node
	}
	return nil
}

// ViewFile shows the contents of the file under the cursor.
func (browser *Browser) ViewFile() {
	if node := browser.cursorNode(); node != nil && !node.IsFolder() {
		browser.View(node)
	}
}

// View reads a file's first bytes, up to MaxPreview, off the window's
// goroutine, and shows them: text with its lines numbered, anything else
// as hex.
func (browser *Browser) View(node *imagefs.Node) {
	found, err := browser.contentOf(node)
	if err != nil {
		browser.problem(err.Error())
		return
	}
	image, most := browser.image, browser.options.maxPreview()
	browser.start("Reading "+node.Name(), "", func(ctx context.Context, started *job) func() {
		data, err := readStart(ctx, image, found.entry, most, started)
		return func() {
			if err != nil {
				browser.problem(fmt.Sprintf("Not read: /%s: %s", node.Path(), err.Error()))
				return
			}
			browser.viewer.show(node, found, data, browser.options)
		}
	})
}

// readStart reads up to most bytes of an entry.
func readStart(ctx context.Context, image *imagefs.Image, entry *imagefs.Entry, most int64, started *job) ([]byte, error) {
	started.progress(0, min(entry.Size, most))
	reader, err := image.OpenEntryContext(ctx, entry)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(io.LimitReader(reader, most))
	if err != nil {
		return nil, fmt.Errorf("reading: %w", err)
	}
	return data, nil
}

// SaveFile asks where to save the file under the cursor, or the one
// shown, and saves it there.
func (browser *Browser) SaveFile() {
	node := browser.cursorNode()
	if browser.viewer.open {
		node = browser.viewer.node
	}
	if node == nil || node.IsFolder() {
		browser.problem("Saving: pick a file")
		return
	}
	browser.SaveAs(node)
}

// SaveAs asks with the files dialog where to save a file, and writes it
// there whole, off the window's goroutine.
func (browser *Browser) SaveAs(node *imagefs.Node) {
	found, err := browser.contentOf(node)
	if err != nil {
		browser.problem(err.Error())
		return
	}
	if browser.Files == nil {
		browser.problem("Saving needs the browser's Files dialog")
		return
	}
	folder := browser.saveFolder
	if folder == "" {
		folder, _ = os.UserHomeDir()
	}
	browser.Files.Open(files.Request{Kind: files.SaveFile, Title: "Save /" + node.Path(), Folder: folder, Name: node.Name()},
		func(path string) { browser.saveTo(node, found, path) })
}

// saveTo writes a file's content to a path, behind a block.
func (browser *Browser) saveTo(node *imagefs.Node, found content, path string) {
	image := browser.image
	browser.saveFolder = filepath.Dir(path)
	browser.start("Saving "+node.Name(), "", func(ctx context.Context, started *job) func() {
		err := save(ctx, image, found.entry, path, started)
		return func() {
			if err != nil {
				browser.problem("Not saved: " + err.Error())
				return
			}
			browser.say(fmt.Sprintf("Saved /%s to %s (%s)", node.Path(), path, files.Size(found.entry.Size)))
		}
	})
}

// save writes an entry's bytes to a path, whole or not at all, readable
// and writable by the user whatever its mode in the image.
func save(ctx context.Context, image *imagefs.Image, entry *imagefs.Entry, path string, started *job) error {
	reader, err := image.OpenEntryContext(ctx, entry)
	if err != nil {
		return err
	}
	defer reader.Close()
	counted := &counting{reader: reader, started: started, total: entry.Size}
	return atomicfile.WriteFrom(path, counted, entry.Mode.Perm()|0o600)
}

// counting tells a job how far a read has come.
type counting struct {
	reader  io.Reader
	started *job
	read    int64
	total   int64
}

func (reader *counting) Read(buffer []byte) (int, error) {
	read, err := reader.reader.Read(buffer)
	reader.read += int64(read)
	// A total that was a guess may be passed: it grows with the read.
	total := reader.total
	if total > 0 && reader.read > total {
		total = reader.read
	}
	reader.started.progress(reader.read, total)
	return read, err
}

// CopyPath copies the path of the file under the cursor, or the one
// shown, as the image has it: "/etc/hosts".
func (browser *Browser) CopyPath() {
	node := browser.cursorNode()
	if browser.viewer.open {
		node = browser.viewer.node
	}
	if node == nil {
		return
	}
	browser.kit.Copy("/"+node.Path(), browser.notices())
}
