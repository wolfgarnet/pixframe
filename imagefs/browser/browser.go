// Package browser shows a container image's files: its layers, the files
// of all of them together or of one, marked by what the layer changed,
// the file the cursor is on, and the image's settings. Images are read by
// imagefs, off the window's goroutine, with progress and a cancel.
//
// Everything it can be set to is in Options, plain data with JSON names,
// so a recipe can set it.
package browser

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/command"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Column names, as Options.Columns lists them.
const (
	ColumnName     = "name"
	ColumnSize     = "size"
	ColumnMode     = "mode"
	ColumnOwner    = "owner"
	ColumnLayer    = "layer"
	ColumnModified = "modified"
	ColumnTarget   = "target"
)

// AllColumns are the files' columns, in their order by default.
var AllColumns = []string{ColumnName, ColumnSize, ColumnMode, ColumnOwner, ColumnLayer, ColumnModified, ColumnTarget}

// Options say what the browser opens and how it shows it. Every one has a
// default when left out.
type Options struct {
	// Source is an image to open at the start: an archive or a layout's
	// folder. None: the browser waits for one.
	Source string `json:"source,omitempty"`
	// Image picks one of several images in a source, by tag or ID; the
	// first by default.
	Image string `json:"image,omitempty"`
	// Platform picks one of several platforms, as "linux/arm64"; the
	// machine's by default, else the first.
	Platform string `json:"platform,omitempty"`
	// UpToLayer shows, for a layer picked, the image as it is once the
	// layer is on; by default, the layer's own files.
	UpToLayer bool `json:"upToLayer,omitempty"`
	// OnlyChanged shows, of the image up to a layer, only the files the
	// layer changed, and the folders they are in.
	OnlyChanged bool `json:"onlyChanged,omitempty"`
	// Columns are the files' columns shown, in order, by name (see
	// AllColumns); the name is always first. All by default.
	Columns []string `json:"columns,omitempty"`
	// TempDir is where a gzipped source is unpacked; the system's by
	// default.
	TempDir string `json:"tempDir,omitempty"`
	// MaxPreview is the most bytes of a file the viewer reads and shows;
	// DefaultMaxPreview (1 MiB) by default. Saving writes it whole.
	MaxPreview int64 `json:"maxPreview,omitempty"`
	// Engine is the local Docker or Podman to open images from: off by
	// default, and Docker's commands when on.
	Engine Engine `json:"engine,omitzero"`
	// KeepSaved is a folder the images opened from the engine are kept
	// in, so opening one again is quick; a new build of a tag takes the
	// place of the one kept before. By default they are written to a
	// temporary file, removed once the image is closed. In a recipe, a
	// leading ~ is the home folder.
	KeepSaved string `json:"keepSaved,omitempty"`
	// Start is the folder the files start in, opened with the cursor on
	// it, when an image or container opens with no state of the last run
	// to put back: "home" (the default) is the home of the user it runs
	// as, else of its only regular user, else root's; "workdir" is the
	// folder it runs in; "/" is the root; any other path is that path.
	Start string `json:"start,omitempty"`
	// Root is the one folder of an image or container shown, as
	// "/home/dev": the files are what is in it, and nothing above it
	// can be gone to. An image or container without it isn't opened. The
	// whole of it by default.
	Root string `json:"root,omitempty"`
	// PutInto are the folders of a running container a file may be put
	// in, with what is under them, as "/home/dev/work"; a folder counts
	// where the links on its way lead. None by default, and then Put a
	// file here… isn't offered.
	PutInto []string `json:"putInto,omitempty"`
	// ContainersOnly hides what is for images: opening one, the layers'
	// views and the layer column. Off by default.
	ContainersOnly bool `json:"containersOnly,omitempty"`
}

// columns are the options' columns, the name first, unknown names left
// out; with ContainersOnly, the layer's too.
func (options Options) columns() []string {
	asked := options.Columns
	if len(asked) == 0 {
		asked = AllColumns
	}
	shown := []string{ColumnName}
	for _, name := range asked {
		if name != ColumnName && slices.Contains(AllColumns, name) && !slices.Contains(shown, name) {
			shown = append(shown, name)
		}
	}
	if options.ContainersOnly {
		shown = slices.DeleteFunc(shown, func(name string) bool { return name == ColumnLayer })
	}
	return shown
}

// Browser is the view. Make it with New, place Container in the app's
// layout, and register it on the window.
type Browser struct {
	// Container holds the layers, the files and the line at the foot.
	Container *widget.Container
	// Files is the dialog Open image… asks with; with none, it does
	// nothing.
	Files *files.Dialog
	// Commands is the command line Open from Docker… asks in; with none,
	// it does nothing.
	Commands *command.Line
	// OnImage is told when an image is opened, and nil when closed, so
	// the app can say so: in its status bar, its title.
	OnImage func(image *imagefs.Image)

	options Options
	kit     widgets.Kit
	window  *pixframe.Window
	layers  *tree.Tree
	files   *tree.Tree
	foot    *widget.Text
	details *detail.Stack

	image  *imagefs.Image
	source string
	// layer is the layer picked, -1 for all.
	layer int
	// job is the work going on, nil for none.
	job *job
	// viewer shows a file's contents.
	viewer *viewer
	// saveFolder is where the last file was saved.
	saveFolder string
	// temporary is the file the image shown was written to by the
	// engine, removed when it is closed; "" for none.
	temporary string
	// pending is a state given before its image was open: put once it
	// is.
	pending *State
	// live is the running container shown, nil for none.
	live *live
	// back are the links followed, the last last, for Back.
	back []string
	// top is the path of the folder shown, Root with the links on the
	// way followed: "" for the whole.
	top string
	// ask asks a question, and runs yes on yes: the window's, once
	// registered.
	ask func(question widgets.Question, yes func())
	// putFrom is the folder the last file put in was picked from.
	putFrom string
	// sideKeys says the side's tree takes the keys, not the files'.
	sideKeys bool
}

// New makes a browser with options; with a Source, Register starts to
// open it.
func New(kit widgets.Kit, options Options) *Browser {
	browser := &Browser{options: options, kit: kit, layer: -1}
	browser.layers = tree.New(kit, layerColumns)
	if options.ContainersOnly {
		browser.layers.SetColumns(containerColumns)
	}
	browser.layers.OnCursor = browser.pickLayer
	browser.layers.OnActivate = browser.activateSide
	// One tree takes the keys: the one pressed in last, the files at
	// first.
	browser.layers.Keys = func() bool { return browser.sideKeys }
	browser.layers.OnPress = func() { browser.sideKeys = true }
	browser.files = tree.New(kit, fileColumns(options.columns()))
	browser.files.FoldersFirst = true
	browser.files.Children = browser.childRows
	browser.files.OnCursor = func(*tree.Row) { browser.foot.Label = browser.footText() }
	browser.files.OnActivate = browser.activate
	browser.files.Keys = func() bool { return !browser.sideKeys }
	browser.files.OnPress = func() { browser.sideKeys = false }
	browser.details = detail.New(kit)
	browser.viewer = &viewer{browser: browser}

	browser.foot = widget.NewText(widget.TextOpts.Text("", kit.MonoFace(), kit.Theme.Dim),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.MinSize(0, int(24*kit.Factor()))))
	side := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
	)))
	side.AddChild(browser.layers)
	column := widgets.NewSideWidth(side, int(360*kit.Factor()), int(6*kit.Factor()), kit.Factor(), kit.Theme)
	content := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(2),
		widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
	)))
	content.AddChild(column, browser.files)
	browser.Container = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true, false}),
		widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * kit.Factor()), Right: int(8 * kit.Factor())}),
	)))
	browser.Container.AddChild(content, browser.foot)
	browser.show(nil)
	return browser
}

// Register gives the browser its keys, its poll, its details modal and
// its viewer, and starts to open Options.Source. Register it before the
// files dialog, so the dialog opens over the viewer to save.
func (browser *Browser) Register(window *pixframe.Window) {
	browser.window = window
	browser.layers.Register(window)
	browser.files.Register(window)
	browser.details.Register(window)
	browser.viewer.register(window)
	window.AddPoll(browser.poll)
	if browser.ask == nil {
		browser.ask = window.Ask
	}
	open := browser.options.Engine.Containers.Open
	if !browser.options.Engine.Containers.Enabled {
		open = ""
	}
	switch {
	case open != "":
		// The one container: a state of another is for that one.
		if browser.pending != nil && browser.pending.Container != open {
			browser.pending = nil
		}
		browser.OpenContainer(imagefs.Container{Name: open})
	case browser.pending != nil && browser.pending.Container != "":
		browser.OpenContainer(imagefs.Container{Name: browser.pending.Container})
	case browser.options.Source != "" && !browser.options.ContainersOnly:
		browser.Open(browser.options.Source)
	}
}

// Options are the options as they are now: those given, and what the
// user changed since.
func (browser *Browser) Options() Options {
	options := browser.options
	options.Source = browser.source
	return options
}

// Image is the image shown, nil for none.
func (browser *Browser) Image() *imagefs.Image { return browser.image }

// Source is the path of the image shown, "" for none.
func (browser *Browser) Source() string { return browser.source }

// Layers is the tree of layers, and FilesTree the tree of files: for an
// app that sets their state or reads their cursor.
func (browser *Browser) Layers() *tree.Tree    { return browser.layers }
func (browser *Browser) FilesTree() *tree.Tree { return browser.files }

// Actions are what the browser does, for the app's menus and command
// line. Opening asks with Files: set it before they run. Each says where
// it applies, so a context menu offers a file's on a file and a
// folder's on a folder.
func (browser *Browser) Actions() []pixframe.Action {
	images := !browser.options.ContainersOnly
	shownImage := func() bool { return browser.image != nil }
	onRow := func() bool { return browser.cursorNode() != nil }
	var actions []pixframe.Action
	if images {
		actions = append(actions,
			pixframe.Action{Name: "Open image…", Run: browser.AskForFile},
			pixframe.Action{Name: "Open image folder…", Run: browser.AskForFolder})
	}
	if images && browser.options.Engine.Enabled {
		actions = append(actions, pixframe.Action{Name: "Open from Docker…", Run: browser.AskForLocal})
	}
	containers := browser.options.Engine.Containers.Enabled
	if containers {
		actions = append(actions,
			pixframe.Action{Name: "Open running container…", Run: browser.AskForContainer},
			pixframe.Action{Name: "Read the folders again", Key: "f5", Run: browser.ReadAgain,
				Applies: func() bool { return browser.live != nil || browser.options.Engine.Containers.Open != "" }})
	}
	details := "Image details"
	if !images {
		details = "Container details"
	}
	actions = append(actions,
		pixframe.Action{Name: details, Run: browser.ShowDetails, Applies: browser.shownAny},
		pixframe.Action{Name: "View the file", Run: browser.ViewFile, Applies: browser.onFile},
		pixframe.Action{Name: "Save the file as…", Run: browser.SaveFile, Applies: browser.onFile})
	if containers && len(browser.options.PutInto) > 0 {
		actions = append(actions, pixframe.Action{Name: "Put a file here…", Run: browser.AskToPut, Applies: browser.mayPutHere})
	}
	actions = append(actions,
		pixframe.Action{Name: "Copy the file's path", Run: browser.CopyPath, Applies: onRow},
		pixframe.Action{Name: "Back", Key: "alt+left", Run: browser.Back, Applies: func() bool { return len(browser.back) > 0 }})
	if images {
		actions = append(actions,
			pixframe.Action{Name: "Show the image up to the layer", Run: func() { browser.SetUpToLayer(!browser.options.UpToLayer) }, Applies: shownImage},
			pixframe.Action{Name: "Show only what the layer changed", Run: func() { browser.SetOnlyChanged(!browser.options.OnlyChanged) }, Applies: shownImage})
	}
	return append(actions, pixframe.Action{Name: "Close", Run: browser.Close, Applies: browser.shownAny})
}

// AskForFile asks for an image archive with the files dialog, and opens
// it.
func (browser *Browser) AskForFile() {
	if browser.Files == nil {
		return
	}
	browser.Files.Open(files.Request{Title: "Open an image", Folder: browser.folder(),
		Extensions: []string{".tar", ".gz", ".tgz"}}, browser.Open)
}

// AskForFolder asks for an OCI image layout's folder, and opens it.
func (browser *Browser) AskForFolder() {
	if browser.Files == nil {
		return
	}
	browser.Files.Open(files.Request{Kind: files.PickFolder, Title: "Open an image folder", Folder: browser.folder()}, browser.Open)
}

// folder is where the dialog starts: by the image shown.
func (browser *Browser) folder() string {
	if browser.source == "" {
		return ""
	}
	return filepath.Dir(browser.source)
}

// SetUpToLayer shows, for a layer picked, the image up to it, or the
// layer's own files.
func (browser *Browser) SetUpToLayer(upTo bool) {
	browser.options.UpToLayer = upTo
	browser.showFiles()
}

// SetOnlyChanged shows, of the image up to a layer, only what the layer
// changed, or all.
func (browser *Browser) SetOnlyChanged(only bool) {
	browser.options.OnlyChanged = only
	browser.showFiles()
}

// Close closes the image or container shown, and stops one being
// opened.
func (browser *Browser) Close() {
	browser.cancelJob()
	browser.viewer.close()
	browser.show(nil)
}

// Layer is the layer picked, -1 for all.
func (browser *Browser) Layer() int { return browser.layer }

// PickLayer shows a layer's files, or with -1 all the image's.
func (browser *Browser) PickLayer(layer int) {
	rows := browser.layers.Rows()
	if layer+1 >= 0 && layer+1 < len(rows) {
		browser.layers.SetCursor(rows[layer+1])
		browser.pickLayer(rows[layer+1])
	}
}

// Summary says what image is shown, for the app's status bar: its name,
// platform, size and layers.
func (browser *Browser) Summary() string {
	if browser.live != nil {
		return browser.containerSummary()
	}
	if browser.image == nil {
		if browser.Loading() {
			return "Opening " + filepath.Base(browser.job.opening) + "…"
		}
		return "No image"
	}
	image := browser.image
	return fmt.Sprintf("%s · %s · %s · %d layers", image.Name, image.Platform, files.Size(image.Size), len(image.Layers))
}

// show puts an image in the view, closing the one there; nil shows none.
func (browser *Browser) show(image *imagefs.Image) {
	if browser.image != nil && browser.image != image {
		browser.image.Close()
		browser.forgetTemporary()
	}
	browser.closeContainer()
	browser.back = nil
	browser.image = image
	if image == nil {
		browser.source = ""
	}
	browser.layer = -1
	browser.layers.SetRows(layerRows(image))
	browser.showFiles()
	if browser.OnImage != nil {
		browser.OnImage(image)
	}
}

// activate opens or folds a folder, and shows a file's contents.
func (browser *Browser) activate(row *tree.Row) {
	node, ok := row.Value.(*imagefs.Node)
	if !ok {
		return
	}
	if node.IsFolder() {
		browser.files.Open(row, !browser.files.Opened(row))
		return
	}
	if node.Entry.Kind == imagefs.Symlink {
		browser.followLink(node)
		return
	}
	browser.View(node)
}

// pickLayer shows the files of the layer row the cursor is on.
func (browser *Browser) pickLayer(row *tree.Row) {
	layer := -1
	if row != nil {
		if picked, ok := row.Value.(*imagefs.Layer); ok {
			layer = picked.Index
		}
	}
	if layer == browser.layer {
		return
	}
	browser.layer = layer
	browser.showFiles()
}

// showFiles fills the files' tree for the layer picked and the options,
// keeping what was open and the cursor where the paths are still there.
func (browser *Browser) showFiles() {
	state := browser.files.State()
	if browser.live != nil && browser.live.restoring != nil {
		// Folders open deeper than those read yet: kept until they are.
		state = *browser.live.restoring
	}
	browser.files.SetRows(browser.fileRows())
	browser.files.SetState(state)
	browser.foot.Label = browser.footText()
}

// footText says what the file under the cursor is, or with none, what
// is shown.
func (browser *Browser) footText() string {
	if browser.live != nil {
		return browser.liveFootText()
	}
	if browser.image == nil {
		if browser.Files != nil {
			return "No image. Open image… picks one."
		}
		return "No image."
	}
	row := browser.files.Cursor()
	if row == nil {
		return "Nothing here."
	}
	node, ok := row.Value.(*imagefs.Node)
	if !ok {
		return ""
	}
	entry := node.Entry
	parts := []string{"/" + entry.Path}
	switch {
	case entry.Kind == imagefs.Folder && len(node.Children()) == 0:
		parts = append(parts, "empty folder")
	case entry.Kind == imagefs.Folder:
		parts = append(parts, fmt.Sprintf("folder of %d files, %s", node.Files(), files.Size(node.Size())))
	case entry.Kind == imagefs.Symlink || entry.Kind == imagefs.HardLink:
		parts = append(parts, entry.Kind.String()+" to "+entry.Target)
	default:
		parts = append(parts, files.Size(entry.Size))
	}
	parts = append(parts, entry.Mode.String(), owner(entry))
	if entry.Change == imagefs.Deleted {
		parts = append(parts, fmt.Sprintf("deleted in layer %d", entry.Layer+1))
	} else if !isImplied(entry) {
		parts = append(parts, fmt.Sprintf("from layer %d", entry.Layer+1))
	}
	return strings.Join(parts, "  ·  ")
}

func (browser *Browser) loadOptions() imagefs.Options {
	return imagefs.Options{Image: browser.options.Image, Platform: browser.options.Platform, TempDir: browser.options.TempDir}
}

// fileColumns are the table columns for column names.
func fileColumns(names []string) []table.Column {
	var columns []table.Column
	for _, name := range names {
		columns = append(columns, fileColumn[name])
	}
	return columns
}

var fileColumn = map[string]table.Column{
	ColumnName:     {Name: "Name", Kind: table.Text},
	ColumnSize:     {Name: "Size", Kind: table.Integer},
	ColumnMode:     {Name: "Mode", Kind: table.ID},
	ColumnOwner:    {Name: "Owner", Kind: table.Text},
	ColumnLayer:    {Name: "Layer", Kind: table.Integer, Tip: "The layer the file is from"},
	ColumnModified: {Name: "Modified", Kind: table.Time},
	ColumnTarget:   {Name: "Target", Kind: table.Text, Tip: "Where a link points"},
}
