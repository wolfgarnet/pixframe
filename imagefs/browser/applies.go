package browser

import (
	stdimage "image"

	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/tree"
)

// shownAny says whether an image or a container is shown.
func (browser *Browser) shownAny() bool { return browser.image != nil || browser.live != nil }

// onFile says whether the cursor is on a file with content to read: a
// file, or a link that leads to one. A container's link that leads into
// a folder not read yet counts: reading it says.
func (browser *Browser) onFile() bool {
	node := browser.cursorNode()
	if node == nil {
		return false
	}
	entry := node.Entry
	switch {
	case entry.Kind == imagefs.Folder:
		return false
	case browser.live == nil:
		_, err := browser.contentOf(node)
		return err == nil
	case entry.Kind != imagefs.Symlink:
		return entry.Kind == imagefs.File || entry.Kind == imagefs.HardLink
	}
	arrived, unread := browser.live.walk(node.Path(), true)
	if unread != nil {
		return true
	}
	return arrived != nil && !arrived.IsFolder()
}

// mayPutHere says whether a file may be put where the cursor is, as far
// as the folders read show: a folder of a container that PutInto allows,
// or a file in one. A folder on the way not read yet counts: putting
// says.
func (browser *Browser) mayPutHere() bool {
	if browser.live == nil || len(browser.options.PutInto) == 0 || browser.cursorNode() == nil {
		return false
	}
	folder, _ := browser.putHere()
	arrived, unread := browser.live.walk(folder, true)
	if unread != nil {
		return true
	}
	return arrived != nil && arrived.IsFolder() && browser.mayPut(arrived.Path())
}

// OnContext has open called on a right click on a file's row, or the
// Menu key on one, with where: to open a context menu there, its actions
// acting on the row, as the cursor is on it. A row that only says
// something ("Reading…") has none.
func (browser *Browser) OnContext(open func(point stdimage.Point)) {
	browser.files.OnContext = func(row *tree.Row, point stdimage.Point) {
		if _, ok := row.Value.(*imagefs.Node); ok && open != nil {
			open(point)
		}
	}
}
