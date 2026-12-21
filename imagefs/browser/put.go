package browser

import (
	"context"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/widgets"
)

// AskToPut asks with the files dialog for a file of the machine, and
// puts it in the container's folder the cursor is in, or on: one file
// at a time, only in a folder PutInto allows.
func (browser *Browser) AskToPut() {
	if browser.Files == nil {
		browser.problem("Putting needs the browser's Files dialog")
		return
	}
	folder, ok := browser.putHere()
	if !ok {
		return
	}
	browser.putFolder(folder, func(resolved string, _ *imagefs.Node) {
		start := browser.putFrom
		if start == "" {
			start, _ = os.UserHomeDir()
		}
		browser.Files.Open(files.Request{Kind: files.PickFile, Title: "Put a file in /" + resolved, Folder: start},
			func(source string) { browser.Put(folder, source) })
	})
}

// putHere is the container's folder the cursor is in, or on; the
// folder shown when it is on none. False, saying why, with no
// container shown.
func (browser *Browser) putHere() (string, bool) {
	if browser.live == nil {
		browser.problem("Files are put in a running container: open one first")
		return "", false
	}
	node := browser.cursorNode()
	switch {
	case node == nil:
		return browser.top, true
	case node.IsFolder():
		return node.Path(), true
	default:
		return path.Dir(node.Path()), true
	}
}

// Put puts a file of the machine in a folder of the container shown,
// by its path there: the folder, its links followed, must be one of
// PutInto or under one. The folder is read again first: a file by the
// name is replaced once the user says so, a folder by it refuses. A
// container that runs as root is said so before, as the file will be
// root's. Then the folder is read again, the cursor on the file.
func (browser *Browser) Put(folder string, source string) {
	info, err := os.Stat(source)
	switch {
	case err != nil:
		browser.problem("Not put: " + err.Error())
		return
	case !info.Mode().IsRegular():
		browser.problem("Not put: " + source + " isn't a file; one file is put at a time")
		return
	}
	browser.putFrom = filepath.Dir(source)
	name := filepath.Base(source)
	browser.putFolder(folder, func(resolved string, node *imagefs.Node) {
		shown := browser.live
		browser.start("Reading /"+resolved, "", func(ctx context.Context, started *job) func() {
			entries, err := shown.files.List(ctx, "/"+resolved)
			return func() {
				if err != nil {
					browser.problem("Not put: " + err.Error())
					return
				}
				if browser.live != shown {
					return
				}
				node.SetChildren(entries)
				shown.listed[node] = true
				browser.showFiles()
				browser.askToPut(shown, node, resolved, name, source, info.Size())
			}
		})
	})
}

// askToPut asks before putting a file where it replaces one, or will be
// root's, and puts it on yes; with neither, it puts it at once.
func (browser *Browser) askToPut(shown *live, node *imagefs.Node, folder string, name string, source string, size int64) {
	target := "/" + path.Join(folder, name)
	var replacing bool
	if child := node.Child(name); child != nil {
		if child.IsFolder() {
			browser.problem("Not put: " + target + " is a folder")
			return
		}
		replacing = true
	}
	var warning string
	switch {
	case !shown.userRead:
		warning = "It may belong to root: who the container runs as wasn't read."
	case rootUser(shown.user):
		warning = "It will belong to root: the container sets no user."
	}
	put := func() { browser.putFile(shown, node, folder, name, source, size) }
	if !replacing && warning == "" {
		put()
		return
	}
	question := widgets.Question{Title: "Put " + name, Yes: "Put it", No: "Cancel"}
	if replacing {
		question.Title, question.Yes, question.Risky = "Replace "+name, "Replace it", true
		question.Text = "Replace " + target + " in the container?"
	} else {
		question.Text = "Put " + name + " in /" + folder + "?"
	}
	if warning != "" {
		question.Text += " " + warning
	}
	if browser.ask == nil {
		browser.problem("Not put: there is nothing to ask with")
		return
	}
	browser.ask(question, put)
}

// rootUser says whether a container's user is root: none, or root by
// name or number, a group or not.
func rootUser(user string) bool {
	user, _, _ = strings.Cut(user, ":")
	return user == "" || user == "root" || user == "0"
}

// putFile writes a file into the container behind the block, then
// shows its folder as it is, the cursor on the file.
func (browser *Browser) putFile(shown *live, node *imagefs.Node, folder string, name string, source string, size int64) {
	target := path.Join(folder, name)
	browser.start("Putting "+name+" in /"+folder, "", func(ctx context.Context, started *job) func() {
		err := putFrom(ctx, shown.files, folder, name, source, size, started)
		var entries []*imagefs.Entry
		var listErr error
		if err == nil {
			entries, listErr = shown.files.List(ctx, "/"+folder)
		}
		return func() {
			if err != nil {
				browser.problem("Not put: " + err.Error())
				return
			}
			browser.say(fmt.Sprintf("Put %s in /%s (%s)", name, folder, files.Size(size)))
			if browser.live != shown {
				return
			}
			if listErr != nil {
				shown.failed[node] = listErr.Error()
				browser.showFiles()
				return
			}
			node.SetChildren(entries)
			shown.listed[node] = true
			browser.showFiles()
			browser.goTo(target, false, func(_ *imagefs.Node, row *tree.Row) { browser.files.SetCursor(row) })
		}
	})
}

// putFrom puts a file of the machine into a folder of a container,
// saying how far it has come.
func putFrom(ctx context.Context, container *imagefs.Live, folder string, name string, source string, size int64, started *job) error {
	file, err := os.Open(source)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("reading %s: %w", source, err)
	}
	if info.Size() != size {
		return fmt.Errorf("%s changed since it was picked: put it again", source)
	}
	counted := &counting{reader: file, started: started, total: size}
	return container.Put(ctx, "/"+folder, name, counted, size, info.ModTime())
}

// putFolder resolves a folder of the container, the folders on the way
// read first and the links followed, and gives where it leads, and its
// node, to then when PutInto allows it; else it says why not.
func (browser *Browser) putFolder(folder string, then func(resolved string, node *imagefs.Node)) {
	shown := browser.live
	if shown == nil {
		browser.problem("Files are put in a running container: open one first")
		return
	}
	asked := "/" + strings.Join(splitPath(folder), "/")
	going := &going{path: folder, follow: true, found: func(node *imagefs.Node) {
		if browser.live != shown {
			return
		}
		switch {
		case node == nil:
			browser.problem("Not put: " + asked + " isn't there")
		case !node.IsFolder():
			browser.problem("Not put: " + asked + " isn't a folder")
		case !browser.mayPut(node.Path()):
			where := asked
			if resolved := "/" + node.Path(); resolved != asked {
				where += ", which leads to " + resolved + ","
			}
			browser.problem("Not put: " + where + " isn't one files may be put in: " + browser.putIntoText())
		default:
			then(node.Path(), node)
		}
	}}
	shown.going = going
	browser.continueGoing()
}

// mayPut says whether PutInto allows a folder of the container, by its
// path with no links on the way.
func (browser *Browser) mayPut(folder string) bool {
	parts := splitPath(folder)
	for _, allowed := range browser.options.PutInto {
		within := splitPath(allowed)
		if len(within) <= len(parts) && slices.Equal(within, parts[:len(within)]) {
			return true
		}
	}
	return false
}

// putIntoText lists the folders PutInto allows, for a refusal.
func (browser *Browser) putIntoText() string {
	if len(browser.options.PutInto) == 0 {
		return "none are allowed"
	}
	var folders []string
	for _, allowed := range browser.options.PutInto {
		folders = append(folders, "/"+strings.Join(splitPath(allowed), "/"))
	}
	return strings.Join(folders, ", ")
}
