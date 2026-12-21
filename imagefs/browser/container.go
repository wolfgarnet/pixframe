package browser

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"image/color"
	"slices"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/command"
	"github.com/wolfgarnet/pixframe/crash"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/palette"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/tree"
)

// Containers are the running containers the browser opens, live: its
// commands, and whether "Open running container…" is offered. Its JSON
// is flat: {"enabled": true, "list": "…", "exec": "…", …}.
type Containers struct {
	// Enabled offers "Open running container…"; off by default.
	Enabled bool `json:"enabled,omitempty"`
	// Open is a container to open at the start, by its name, as
	// "godev": the app made for one needn't ask. Read the folders again
	// tries again when it isn't running. None by default.
	Open string `json:"open,omitempty"`
	imagefs.ContainerCommands
}

// live is a running container shown: its files read as they open.
type live struct {
	files     *imagefs.Live
	container imagefs.Container
	mounts    []imagefs.Mount
	// user is who the container runs as, "" for root; userRead says
	// whether the engine said.
	user     string
	userRead bool
	root     *imagefs.Node
	// listed are the folders read; failed says why one couldn't be.
	listed map[*imagefs.Node]bool
	failed map[*imagefs.Node]string
	// queue are the folders to read, one at a time; reading the one
	// being read, and results where it is told when done.
	queue   []*imagefs.Node
	reading *imagefs.Node
	results chan listing
	ctx     context.Context
	cancel  context.CancelFunc
	// going is where to go once the folders on the way are read;
	// restoring the files' state to put back as they are.
	going     *going
	restoring *tree.State
}

// listing is a folder read.
type listing struct {
	shown   *live
	node    *imagefs.Node
	entries []*imagefs.Entry
	err     error
}

// containerColumns are the side's columns while a container is shown:
// the container, then each mount.
var containerColumns = []table.Column{
	{Name: "Container", Kind: table.Text},
	{Name: "Kind", Kind: table.Text, Tip: "A mount's kind: volume, bind or tmpfs"},
	{Name: "From", Kind: table.Text, Tip: "Where the mount's files are kept"},
}

// engine is the engine with the container commands the options give.
func (browser *Browser) engine() imagefs.Engine {
	engine := browser.options.Engine.Engine
	engine.ContainerCommands = browser.options.Engine.Containers.ContainerCommands
	return engine
}

// ShownContainer is the container shown, false with none.
func (browser *Browser) ShownContainer() (imagefs.Container, bool) {
	if browser.live == nil {
		return imagefs.Container{}, false
	}
	return browser.live.container, true
}

// AskForContainer lists the running containers and asks in the command
// line for one to open. With no Commands, it does nothing.
func (browser *Browser) AskForContainer() {
	if browser.Commands == nil {
		return
	}
	browser.ListContainers(func(containers []imagefs.Container) {
		browser.Commands.Pick(&command.Pick{
			Heading: "Open a running container",
			Entries: func(typed string) []command.Entry { return browser.containerEntries(containers, typed) },
		})
	})
}

// ListContainers lists the running containers behind the block, and
// gives them to listed; none, or a failure, is a notice instead.
func (browser *Browser) ListContainers(listed func(containers []imagefs.Container)) {
	engine := browser.engine()
	browser.start("Listing the running containers", "", func(ctx context.Context, started *job) func() {
		containers, err := engine.Containers(ctx)
		return func() {
			switch {
			case err != nil:
				browser.problem("Not listed: " + err.Error())
			case len(containers) == 0:
				browser.say("No container is running")
			default:
				listed(containers)
			}
		}
	})
}

// containerEntries are the containers whose names match typed, best
// first.
func (browser *Browser) containerEntries(containers []imagefs.Container, typed string) []command.Entry {
	type match struct {
		entry command.Entry
		score int
	}
	var matches []match
	for _, container := range containers {
		label := container.Label()
		score, positions, ok := palette.Match(typed, label)
		if !ok {
			continue
		}
		matches = append(matches, match{score: score, entry: command.Entry{
			Label: label, Positions: positions, Hint: container.Status,
			Detail: container.Image + " · " + container.Name,
			Fit:    command.FitMatch,
			Run:    func() { browser.OpenContainer(container) },
		}})
	}
	if typed != "" {
		slices.SortStableFunc(matches, func(first match, second match) int { return cmp.Compare(second.score, first.score) })
	}
	entries := make([]command.Entry, len(matches))
	for index, found := range matches {
		entries[index] = found.entry
	}
	return entries
}

// OpenContainer shows a running container's files, as they are now: its
// mounts and its root are read behind the block, and each folder after
// when it opens. The image or container shown is closed once it is.
func (browser *Browser) OpenContainer(container imagefs.Container) {
	name := cmp.Or(container.Name, container.ID)
	engine := browser.engine()
	files := engine.Live(name)
	browser.start("Opening "+container.Label(), name, func(ctx context.Context, started *job) func() {
		if container.Image == "" {
			// Named only, as from a state kept: the rest as listed.
			running, err := engine.Containers(ctx)
			found := false
			for _, listed := range running {
				if listed.Name == name || listed.ID == name {
					container, found = listed, true
				}
			}
			if err == nil && !found {
				return func() { browser.notRunning(name) }
			}
		}
		inspected, mountsErr := files.Inspect(ctx)
		mounts := inspected.Mounts
		start := browser.startFolder(inspected.User, inspected.WorkingDir, func() []byte {
			return readSmall(ctx, files, "etc/passwd")
		})
		top, listings, err := listedTo(ctx, files, browser.options.Root)
		return func() {
			if err != nil && (!errors.Is(err, imagefs.ErrNoLister) || browser.options.Root != "") {
				browser.problem("Not opened: " + err.Error())
				return
			}
			if mountsErr != nil {
				browser.say("Its mounts weren't read: " + mountsErr.Error())
			}
			browser.show(nil)
			shown := &live{files: files, container: container, mounts: mounts, root: imagefs.LiveRoot(),
				user: inspected.User, userRead: mountsErr == nil,
				listed: map[*imagefs.Node]bool{}, failed: map[*imagefs.Node]string{}, results: make(chan listing, 1)}
			shown.ctx, shown.cancel = context.WithCancel(context.Background())
			if err != nil {
				shown.failed[shown.root] = err.Error()
			}
			for _, listed := range listings {
				node := shown.root.Lookup(listed.folder)
				node.SetChildren(listed.entries)
				shown.listed[node] = true
			}
			browser.live = shown
			browser.top = top
			browser.layers.SetColumns(containerColumns)
			browser.layers.SetRows(containerRows(container, mountsIn(mounts, top)))
			browser.showFiles()
			if !browser.applyPendingContainer(name) {
				browser.startIn(start)
			}
		}
	})
}

// closeContainer stops reading the container shown, and forgets it.
func (browser *Browser) closeContainer() {
	if browser.live == nil {
		return
	}
	browser.live.cancel()
	browser.live = nil
	if !browser.options.ContainersOnly {
		browser.layers.SetColumns(layerColumns)
	}
}

// notRunning says a container named to open isn't running; for the one
// the options open, how to try again.
func (browser *Browser) notRunning(name string) {
	if name == browser.options.Engine.Containers.Open {
		browser.problem(name + " isn't running: start it, then Read the folders again (F5)")
		return
	}
	browser.problem("Not opened: " + name + " isn't running")
}

// containerRows are the container, then its mounts.
func containerRows(container imagefs.Container, mounts []imagefs.Mount) []*tree.Row {
	rows := []*tree.Row{{
		Cells: []table.Cell{table.TextCell(container.Label()), table.TextCell(container.Status), table.TextCell(container.Image)},
		Key:   "container",
	}}
	for _, mount := range mounts {
		kind := mount.Kind
		if mount.ReadOnly {
			kind += ", read only"
		}
		rows = append(rows, &tree.Row{
			Cells: []table.Cell{table.TextCell("/" + mount.Destination), table.TextCell(kind), table.TextCell(mount.Source)},
			Sign:  "↔",
			Value: mount,
		})
	}
	return rows
}

// activateSide goes to a mount's folder in the files.
func (browser *Browser) activateSide(row *tree.Row) {
	if mount, ok := row.Value.(imagefs.Mount); ok && browser.live != nil {
		// The keys go with the cursor, to the files.
		browser.sideKeys = false
		browser.Reveal(mount.Destination)
	}
}

// Reveal moves the files' cursor to a path of the container, opened,
// reading the folders on the way first.
func (browser *Browser) Reveal(name string) {
	browser.goTo(name, false, func(node *imagefs.Node, row *tree.Row) {
		browser.files.SetCursor(row)
		if node.IsFolder() {
			browser.files.Open(row, true)
		}
	})
}

// walk follows a path through the container's folders read, the links
// on the way followed, and the last one too with follow: the node it
// comes to, or else the folder to read first; neither when the path
// isn't there.
func (shown *live) walk(name string, follow bool) (*imagefs.Node, *imagefs.Node) {
	parts := splitPath(name)
	node := shown.root
	for hops := 0; len(parts) > 0; {
		if !shown.listed[node] {
			return nil, node
		}
		child := node.Child(parts[0])
		if child == nil {
			return nil, nil
		}
		parts = parts[1:]
		if child.Entry.Kind == imagefs.Symlink && (len(parts) > 0 || follow) {
			if hops++; hops > maxHops {
				return nil, nil
			}
			parts = append(splitPath(linkTarget(child.Entry)), parts...)
			node = shown.root
			continue
		}
		node = child
	}
	return node, nil
}

// continueGoing goes on to where the browser is going, once the folders
// on the way are read, reading the next.
func (browser *Browser) continueGoing() {
	shown := browser.live
	if shown == nil || shown.going == nil {
		return
	}
	going := shown.going
	arrived, unread := shown.walk(going.path, going.follow)
	if unread != nil {
		if _, failed := shown.failed[unread]; !failed {
			browser.queueListing(unread)
			return
		}
	}
	shown.going = nil
	if going.found != nil {
		going.found(arrived)
		return
	}
	browser.arrive(going, arrived)
}

// queueListing reads a folder of the container, after those queued.
func (browser *Browser) queueListing(node *imagefs.Node) {
	shown := browser.live
	if shown == nil || shown.reading == node || slices.Contains(shown.queue, node) {
		return
	}
	shown.queue = append(shown.queue, node)
	browser.nextListing()
}

// nextListing starts reading the next folder queued, when none is being
// read.
func (browser *Browser) nextListing() {
	shown := browser.live
	if shown == nil || shown.reading != nil || len(shown.queue) == 0 {
		return
	}
	node := shown.queue[0]
	shown.queue, shown.reading = shown.queue[1:], node
	go func() {
		defer crash.Recover("reading a container's folder", nil)
		entries, err := shown.files.List(shown.ctx, node.Path())
		shown.results <- listing{shown: shown, node: node, entries: entries, err: err}
	}()
}

// pollListing takes in a folder read, and shows it.
func (browser *Browser) pollListing() {
	shown := browser.live
	if shown == nil {
		return
	}
	var done listing
	select {
	case done = <-shown.results:
	default:
		return
	}
	shown.reading = nil
	if done.err != nil {
		shown.failed[done.node] = done.err.Error()
	} else {
		done.node.SetChildren(done.entries)
		shown.listed[done.node] = true
		delete(shown.failed, done.node)
	}
	browser.nextListing()
	browser.showFiles()
	browser.continueGoing()
	if shown.restoring != nil && shown.reading == nil && len(shown.queue) == 0 {
		shown.restoring = nil
	}
}

// Listing says whether a folder of the container is being read.
func (browser *Browser) Listing() bool {
	return browser.live != nil && (browser.live.reading != nil || len(browser.live.queue) > 0)
}

// ReadAgain reads the container's folders read before again, as they
// are now: what is open and the cursor stay, where they still are.
func (browser *Browser) ReadAgain() {
	shown := browser.live
	if shown == nil {
		if open := browser.options.Engine.Containers.Open; open != "" && browser.options.Engine.Containers.Enabled && !browser.Busy() {
			browser.OpenContainer(imagefs.Container{Name: open})
		}
		return
	}
	state := browser.files.State()
	shown.restoring = &state
	shown.root.Walk(func(node *imagefs.Node) bool {
		if !shown.listed[node] {
			return false
		}
		browser.queueListing(node)
		return true
	})
}

// liveRows are a folder's children as rows, the folder read first when
// it isn't: a row says it is being read, or why it couldn't be.
func (browser *Browser) liveRows(node *imagefs.Node) []*tree.Row {
	shown := browser.live
	if problem, failed := shown.failed[node]; failed {
		return []*tree.Row{noteRow("Not read: "+problem, browser.kit.Theme.Problem)}
	}
	if !shown.listed[node] {
		browser.queueListing(node)
		return []*tree.Row{noteRow("Reading…", browser.kit.Theme.Dim)}
	}
	var rows []*tree.Row
	for _, child := range node.Children() {
		rows = append(rows, browser.fileRow(child))
	}
	return rows
}

// noteRow is a row that says something of a folder, in place of what
// it holds.
func noteRow(message string, colour color.Color) *tree.Row {
	return &tree.Row{Cells: []table.Cell{table.TextCell(message)}, Key: "\x00" + message, Colour: colour}
}

// mountAt is the mount at a path of the container, false for none.
func (browser *Browser) mountAt(name string) (imagefs.Mount, bool) {
	if browser.live == nil {
		return imagefs.Mount{}, false
	}
	for _, mount := range browser.live.mounts {
		if mount.Destination == name {
			return mount, true
		}
	}
	return imagefs.Mount{}, false
}

// mountNote says what is mounted at a folder, short.
func mountNote(mount imagefs.Mount) string {
	note := mount.Kind
	if mount.Kind == "bind" {
		note += " from " + mount.Source
	}
	if mount.ReadOnly {
		note += ", read only"
	}
	return note
}

// containerSummary says what container is shown, for the status bar.
func (browser *Browser) containerSummary() string {
	container := browser.live.container
	return fmt.Sprintf("%s · %s · %s · %d mounts", container.Label(), container.Image, container.Status, len(browser.live.mounts))
}

// ContainerDetails is a container as a detail modal shows it.
func ContainerDetails(container imagefs.Container, mounts []imagefs.Mount) detail.Detail {
	field := func(label string, value string) detail.Field { return detail.Field{Label: label, Value: value} }
	about := []detail.Field{field("Name", container.Name), field("ID", container.ID), field("Image", container.Image),
		field("Status", container.Status)}
	if container.Service != "" {
		about = append(about, field("Compose app", container.Project), field("Service", container.Service))
	}
	sections := []detail.Section{{Fields: about}}
	var mounted []detail.Field
	for _, mount := range mounts {
		kind := mount.Kind
		if mount.ReadOnly {
			kind += ", read only"
		}
		mounted = append(mounted, field("/"+mount.Destination, kind+": "+mount.Source))
	}
	if len(mounted) > 0 {
		sections = append(sections, detail.Section{Name: "Mounts", Fields: mounted})
	}
	return detail.Detail{Title: container.Label(), Sections: sections}
}

// liveRow is a container's entry as a row: a folder not read yet opens,
// one read and empty says so, and a mount is signed with what it is.
func (browser *Browser) liveRow(node *imagefs.Node) *tree.Row {
	entry, shown := node.Entry, browser.live
	folder := entry.Kind == imagefs.Folder
	values := map[string]table.Cell{
		ColumnName:  table.TextCell(node.Name()),
		ColumnMode:  table.TextCell(entry.Mode.String()),
		ColumnOwner: table.TextCell(owner(entry)),
	}
	if !folder {
		values[ColumnSize] = sizeCell(entry.Size)
	}
	if !entry.Modified.IsZero() {
		values[ColumnModified] = table.Cell{Text: entry.Modified.UTC().Format(time.DateTime), Time: entry.Modified}
	}
	if entry.Kind == imagefs.Symlink || entry.Kind == imagefs.HardLink {
		values[ColumnTarget] = table.TextCell(browser.targetText(node))
	}
	empty := folder && shown.listed[node] && len(node.Children()) == 0
	if folder {
		values[ColumnName] = table.Cell{Text: node.Name() + "/", Out: node.Name()}
	}
	if empty {
		values[ColumnSize] = table.Cell{Text: "empty", Out: "0"}
	}
	row := &tree.Row{Key: node.Name(), Value: node, Folder: folder, Lazy: folder && !empty}
	for _, name := range browser.options.columns() {
		row.Cells = append(row.Cells, values[name])
	}
	if empty {
		row.Colour = browser.kit.Theme.Dim
	}
	if mount, ok := browser.mountAt(entry.Path); ok {
		row.Sign, row.Colour, row.Note = "↔", browser.kit.Theme.Link, mountNote(mount)
	}
	return row
}

// liveFootText says what the container's file under the cursor is.
func (browser *Browser) liveFootText() string {
	row := browser.files.Cursor()
	if row == nil {
		return "Nothing here."
	}
	node, ok := row.Value.(*imagefs.Node)
	if !ok {
		return row.Cells[0].Text
	}
	entry := node.Entry
	parts := []string{"/" + entry.Path}
	switch {
	case entry.Kind == imagefs.Folder && !browser.live.listed[node]:
		parts = append(parts, "folder")
	case entry.Kind == imagefs.Folder && len(node.Children()) == 0:
		parts = append(parts, "empty folder")
	case entry.Kind == imagefs.Folder:
		parts = append(parts, fmt.Sprintf("folder of %d", len(node.Children())))
	case entry.Kind == imagefs.Symlink || entry.Kind == imagefs.HardLink:
		parts = append(parts, entry.Kind.String()+" to "+entry.Target)
	default:
		parts = append(parts, files.Size(entry.Size))
	}
	parts = append(parts, entry.Mode.String(), owner(entry))
	if mount, ok := browser.mountAt(entry.Path); ok {
		parts = append(parts, "mounted: "+mountNote(mount))
	}
	return strings.Join(parts, "  ·  ")
}

// applyPendingContainer puts the state given for a container once it is
// open; the folders it has open are read, and put back as they come.
func (browser *Browser) applyPendingContainer(name string) bool {
	pending := browser.pending
	browser.pending = nil
	if pending == nil || pending.Container != name || browser.live == nil {
		return false
	}
	state := pending.Files
	browser.live.restoring = &state
	browser.files.SetState(state)
	browser.foot.Label = browser.footText()
	return true
}
