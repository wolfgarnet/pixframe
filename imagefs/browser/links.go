package browser

import (
	"io/fs"
	"path"
	"strings"

	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/tree"
)

// maxHops is the most links followed for one path, as Linux allows.
const maxHops = 40

// going is where the browser goes once it can: a path, the last link
// on it followed or not, and what to do there.
type going struct {
	path   string
	follow bool
	there  func(node *imagefs.Node, row *tree.Row)
	// missing is told why the path can't be gone to: it isn't there, or
	// is outside the folder shown.
	missing func(why string)
	// found, when set, is told the node come to, nil when the path isn't
	// there, in place of going to its row: a path only resolved.
	found func(node *imagefs.Node)
}

// splitPath is a path's names, none for the root.
func splitPath(name string) []string {
	name = strings.Trim(path.Clean("/"+name), "/")
	if name == "" {
		return nil
	}
	return strings.Split(name, "/")
}

// linkTarget is where a link points, from the root, as the container
// resolves it: a relative target from the link's folder.
func linkTarget(entry *imagefs.Entry) string {
	target := entry.Target
	if !strings.HasPrefix(target, "/") {
		target = path.Join(path.Dir(entry.Path), target)
	}
	return strings.Trim(path.Clean("/"+target), "/")
}

// goTo finds a path in the files shown, the links on it followed (the
// last too with follow), and does there what there says with its node
// and row. In a container the folders on the way are read first.
func (browser *Browser) goTo(name string, follow bool, there func(node *imagefs.Node, row *tree.Row)) {
	browser.goToOr(name, follow, there, func(why string) { browser.problem("/" + strings.Join(splitPath(name), "/") + " " + why) })
}

func (browser *Browser) goToOr(name string, follow bool, there func(node *imagefs.Node, row *tree.Row), missing func(why string)) {
	going := &going{path: name, follow: follow, there: there, missing: missing}
	if browser.live != nil {
		browser.live.going = going
		browser.continueGoing()
		return
	}
	root := browser.view()
	if root == nil {
		return
	}
	info, err := fs.Lstat(browser.image.FSOf(root), resolvedParent(browser.image, root, name))
	if err != nil {
		browser.arrive(going, nil)
		return
	}
	entry := info.Sys().(*imagefs.Entry)
	if follow && entry.Kind == imagefs.Symlink {
		if info, err = fs.Stat(browser.image.FSOf(root), entry.Path); err != nil {
			browser.arrive(going, nil)
			return
		}
		entry = info.Sys().(*imagefs.Entry)
	}
	browser.arrive(going, root.Lookup(entry.Path))
}

// resolvedParent is a path with the links on the way to its last name
// followed, so the last can be looked at itself.
func resolvedParent(image *imagefs.Image, root *imagefs.Node, name string) string {
	parts := splitPath(name)
	if len(parts) < 2 {
		return strings.Join(parts, "/")
	}
	folder := strings.Join(parts[:len(parts)-1], "/")
	if info, err := fs.Stat(image.FSOf(root), folder); err == nil {
		folder = info.Sys().(*imagefs.Entry).Path
	}
	return path.Join(folder, parts[len(parts)-1])
}

// arrive does what going says at the node it came to: its row is found
// in the files, opening the folders on the way.
func (browser *Browser) arrive(going *going, node *imagefs.Node) {
	if node == nil {
		going.missing("isn't there")
		return
	}
	names, inside := browser.inside(node.Path())
	if !inside {
		going.missing("is outside /" + browser.top + ", the folder shown")
		return
	}
	if len(names) == 0 {
		// The folder shown: its first file, as there is no row for it.
		if rows := browser.files.Rows(); len(rows) > 0 {
			browser.files.SetCursor(rows[0])
		}
		browser.foot.Label = browser.footText()
		return
	}
	row := browser.files.Find(names)
	if row == nil {
		going.missing("isn't there")
		return
	}
	going.there(node, row)
	browser.foot.Label = browser.footText()
}

// followLink goes where a link to a folder points, opened, so Back
// comes back; a link to a file shows the file, as Enter on it does.
func (browser *Browser) followLink(link *imagefs.Node) {
	from := link.Path()
	browser.goToOr(linkTarget(link.Entry), true, func(node *imagefs.Node, row *tree.Row) {
		if !node.IsFolder() {
			browser.View(link)
			return
		}
		browser.back = append(browser.back, from)
		browser.files.SetCursor(row)
		browser.files.Open(row, true)
	}, func(why string) {
		if why == "isn't there" && browser.image != nil && browser.layer >= 0 && !browser.options.UpToLayer {
			// A layer's own files hold only what it changed.
			why = "isn't in this layer: All layers, or the image up to the layer, has what is below"
		}
		browser.problem("/" + from + " is a link to " + link.Entry.Target + ", which " + why)
	})
}

// Back goes back to the link the last link followed was.
func (browser *Browser) Back() {
	if len(browser.back) == 0 {
		return
	}
	from := browser.back[len(browser.back)-1]
	browser.back = browser.back[:len(browser.back)-1]
	browser.goTo(from, false, func(_ *imagefs.Node, row *tree.Row) { browser.files.SetCursor(row) })
}

// targetText is a link's target as the Target column shows it: a
// folder's ends with /, where it is known to be one.
func (browser *Browser) targetText(node *imagefs.Node) string {
	entry := node.Entry
	if entry.Kind != imagefs.Symlink {
		return entry.Target
	}
	if browser.live != nil {
		if found, _ := browser.live.walk(entry.Path, true); found != nil && found.IsFolder() {
			return strings.TrimSuffix(entry.Target, "/") + "/"
		}
		return entry.Target
	}
	if root := browser.view(); root != nil && browser.image != nil {
		if info, err := fs.Stat(browser.image.FSOf(root), resolvedParent(browser.image, root, entry.Path)); err == nil && info.IsDir() {
			return strings.TrimSuffix(entry.Target, "/") + "/"
		}
	}
	return entry.Target
}
