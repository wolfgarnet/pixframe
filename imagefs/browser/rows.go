package browser

import (
	"fmt"
	"image/color"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/tree"
)

// layerColumns are the layers' columns.
var layerColumns = []table.Column{
	{Name: "Layer", Kind: table.Text},
	{Name: "Size", Kind: table.Integer, Tip: "The layer's bytes as stored"},
	{Name: "+", Kind: table.Integer, Tip: "Files the layer added"},
	{Name: "~", Kind: table.Integer, Tip: "Files the layer modified"},
	{Name: "−", Kind: table.Integer, Tip: "Files the layer deleted"},
	{Name: "Command", Kind: table.Text, Tip: "The step that made the layer"},
}

// sizeCell is a size in bytes, written short and sorted by its bytes.
func sizeCell(bytes int64) table.Cell {
	return table.Cell{Text: files.Size(bytes), Number: float64(bytes), Out: strconv.FormatInt(bytes, 10)}
}

// layerRows are "All layers" and each layer, bottom first.
func layerRows(image *imagefs.Image) []*tree.Row {
	if image == nil {
		return nil
	}
	rows := []*tree.Row{{
		Cells: []table.Cell{table.TextCell("All layers"), sizeCell(image.Size), {}, {}, {}, table.TextCell(image.Name)},
		Key:   "all",
	}}
	for _, layer := range image.Layers {
		rows = append(rows, &tree.Row{
			Cells: []table.Cell{
				table.TextCell(strconv.Itoa(layer.Index + 1)), sizeCell(layer.Size),
				table.IntegerCell(int64(layer.Added)), table.IntegerCell(int64(layer.Modified)), table.IntegerCell(int64(layer.Deleted)),
				table.TextCell(stepCommand(layer.Command)),
			},
			Value: layer,
		})
	}
	return rows
}

// stepCommand is a step's command as shown: without the shell docker puts
// before a RUN.
func stepCommand(step string) string {
	step = strings.TrimSpace(step)
	for _, shell := range []string{"/bin/sh -c #(nop) ", "/bin/sh -c "} {
		if rest, ok := strings.CutPrefix(step, shell); ok {
			if shell == "/bin/sh -c " {
				return "RUN " + strings.TrimSpace(rest)
			}
			return strings.TrimSpace(rest)
		}
	}
	return strings.Join(strings.Fields(step), " ")
}

// view is the tree of files for the layer picked.
func (browser *Browser) view() *imagefs.Node {
	image := browser.image
	switch {
	case browser.live != nil:
		return browser.live.root
	case image == nil:
		return nil
	case browser.layer < 0:
		return image.Files()
	case browser.options.UpToLayer:
		return image.UpTo(browser.layer)
	}
	return image.Layers[browser.layer].Files()
}

// fileRows are the rows at the root of the view: of the folder shown.
func (browser *Browser) fileRows() []*tree.Row {
	top := browser.shownRoot()
	if top == nil {
		return nil
	}
	return browser.childRows(&tree.Row{Value: top})
}

// shownRoot is the folder the files show, in the view: nil when the
// layer picked hasn't it.
func (browser *Browser) shownRoot() *imagefs.Node {
	root := browser.view()
	if root == nil || browser.top == "" {
		return root
	}
	return root.Lookup(browser.top)
}

// inside is a path's names from the folder shown, none for the folder
// itself, and whether it is in it at all.
func (browser *Browser) inside(name string) ([]string, bool) {
	names := splitPath(name)
	top := splitPath(browser.top)
	if len(names) < len(top) || !slices.Equal(names[:len(top)], top) {
		return nil, false
	}
	return names[len(top):], true
}

// childRows are a folder's children as rows, each folder's made when it
// opens. Of the image up to a layer with OnlyChanged, only what the layer
// changed shows, and the folders it is in.
func (browser *Browser) childRows(parent *tree.Row) []*tree.Row {
	node := parent.Value.(*imagefs.Node)
	if browser.live != nil {
		return browser.liveRows(node)
	}
	onlyChanged := browser.options.OnlyChanged && browser.options.UpToLayer && browser.layer >= 0
	var rows []*tree.Row
	for _, child := range node.Children() {
		if onlyChanged && !browser.changedUnder(child) {
			continue
		}
		rows = append(rows, browser.fileRow(child))
	}
	return rows
}

// changedUnder says whether a node, or anything under it, is from the
// layer picked.
func (browser *Browser) changedUnder(node *imagefs.Node) bool {
	found := false
	node.Walk(func(each *imagefs.Node) bool {
		if found {
			return false
		}
		if each.Entry.Layer == browser.layer && !isImplied(each.Entry) {
			found = true
		}
		return true
	})
	return found
}

// isImplied says whether an entry is a folder only there for the files in
// it: its layer's change is not its own.
func isImplied(entry *imagefs.Entry) bool {
	return entry.Kind == imagefs.Folder && entry.Change == imagefs.Unchanged
}

// fileRow is a node as a row, marked by its change when a layer is shown.
func (browser *Browser) fileRow(node *imagefs.Node) *tree.Row {
	entry := node.Entry
	values := map[string]table.Cell{
		ColumnName:  table.TextCell(node.Name()),
		ColumnMode:  table.TextCell(entry.Mode.String()),
		ColumnOwner: table.TextCell(owner(entry)),
		ColumnLayer: table.IntegerCell(int64(entry.Layer + 1)),
	}
	values[ColumnSize] = sizeCell(node.Size())
	if !entry.Modified.IsZero() {
		values[ColumnModified] = table.Cell{Text: entry.Modified.UTC().Format(time.DateTime), Time: entry.Modified}
	}
	if entry.Kind == imagefs.Symlink || entry.Kind == imagefs.HardLink {
		values[ColumnTarget] = table.TextCell(browser.targetText(node))
	}
	if browser.live != nil {
		return browser.liveRow(node)
	}
	empty := entry.Kind == imagefs.Folder && len(node.Children()) == 0
	if entry.Kind == imagefs.Folder {
		values[ColumnName] = table.Cell{Text: node.Name() + "/", Out: node.Name()}
	}
	if empty {
		// Nothing to open: said, so a missing arrow isn't taken for a fault.
		values[ColumnSize] = table.Cell{Text: "empty", Out: "0"}
	}
	row := &tree.Row{Key: node.Name(), Value: node, Lazy: len(node.Children()) > 0, Folder: entry.Kind == imagefs.Folder}
	if empty {
		row.Colour = browser.kit.Theme.Dim
	}
	for _, name := range browser.options.columns() {
		row.Cells = append(row.Cells, values[name])
	}
	if browser.layer >= 0 {
		browser.mark(row, entry)
	}
	return row
}

// mark signs and colours a row by what the layer picked did to it.
func (browser *Browser) mark(row *tree.Row, entry *imagefs.Entry) {
	theme := browser.kit.Theme
	if entry.Layer != browser.layer || isImplied(entry) {
		// Below the layer, or only the folder of what it changed.
		row.Colour = theme.Dim
		return
	}
	signs := map[imagefs.Change]struct {
		sign   string
		colour color.Color
	}{
		imagefs.Added:    {"+", theme.Link},
		imagefs.Modified: {"~", theme.Notice},
		imagefs.Deleted:  {"−", theme.Problem},
	}
	if mark, ok := signs[entry.Change]; ok {
		row.Sign, row.Colour = mark.sign, mark.colour
	}
	if entry.Change == imagefs.Deleted {
		row.Struck = true
		row.Note = "deleted"
	}
	if entry.Opaque {
		row.Note = "emptied of what is below"
	}
}

// owner is an entry's owner: names when the tar has them, else IDs.
func owner(entry *imagefs.Entry) string {
	user, group := entry.User, entry.Group
	if user == "" {
		user = strconv.Itoa(entry.UID)
	}
	if group == "" {
		group = strconv.Itoa(entry.GID)
	}
	return user + ":" + group
}

// ShowDetails shows the image's settings in a modal: what it runs, its
// environment, ports, volumes, labels and history.
func (browser *Browser) ShowDetails() {
	if browser.live != nil {
		browser.details.Show(ContainerDetails(browser.live.container, browser.live.mounts))
		return
	}
	if browser.image == nil {
		if browser.window != nil {
			browser.window.Notices.Notify("No image is open")
		}
		return
	}
	browser.details.Show(Details(browser.image, browser.source))
}

// Details is an image's settings as a detail modal shows them.
func Details(image *imagefs.Image, source string) detail.Detail {
	config := image.Config
	field := func(label string, value string) detail.Field { return detail.Field{Label: label, Value: value} }
	words := func(values []string) string { return strings.Join(values, " ") }
	about := []detail.Field{
		field("Name", image.Name),
		field("Tags", strings.Join(image.Tags, ", ")),
		{Label: "ID", Value: image.ID, Copy: true},
		field("Platform", image.Platform),
		field("Size", fmt.Sprintf("%s in %d layers", files.Size(image.Size), len(image.Layers))),
		field("Created", formatTime(config.Created)),
		field("Author", config.Author),
		{Label: "Source", Value: source, Copy: true},
	}
	runs := []detail.Field{
		field("Entrypoint", words(config.Entrypoint)),
		field("Command", words(config.Cmd)),
		field("Working folder", config.WorkingDir),
		field("User", config.User),
		field("Ports", strings.Join(config.ExposedPorts, ", ")),
		field("Volumes", strings.Join(config.Volumes, ", ")),
		field("Stop signal", config.StopSignal),
	}
	var environment []detail.Field
	for _, variable := range config.Env {
		name, value, _ := strings.Cut(variable, "=")
		environment = append(environment, field(name, value))
	}
	var labels []detail.Field
	for _, name := range slices.Sorted(maps.Keys(config.Labels)) {
		labels = append(labels, field(name, config.Labels[name]))
	}
	var history []detail.Field
	for index, step := range config.History {
		label := fmt.Sprintf("%d. %s", index+1, formatTime(step.Created))
		value := stepCommand(step.CreatedBy)
		if step.Layer >= 0 && step.Layer < len(image.Layers) {
			value += fmt.Sprintf("  (layer %d, %s)", step.Layer+1, files.Size(image.Layers[step.Layer].Size))
		}
		history = append(history, field(label, value))
	}
	sections := []detail.Section{{Fields: filled(about)}, {Name: "Runs", Fields: filled(runs)}}
	for _, section := range []detail.Section{{Name: "Environment", Fields: environment}, {Name: "Labels", Fields: labels}, {Name: "History", Fields: history}} {
		if len(section.Fields) > 0 {
			sections = append(sections, section)
		}
	}
	return detail.Detail{Title: image.Name, Sections: sections}
}

// filled are the fields with a value.
func filled(fields []detail.Field) []detail.Field {
	return slices.DeleteFunc(fields, func(field detail.Field) bool { return field.Value == "" })
}

func formatTime(moment time.Time) string {
	if moment.IsZero() {
		return ""
	}
	return moment.UTC().Format(time.DateTime)
}
