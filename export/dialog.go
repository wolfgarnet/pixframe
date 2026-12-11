package export

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/wolfgarnet/goreview/coreframe/atomicfile"
	"github.com/wolfgarnet/goreview/coreframe/form"
	"github.com/wolfgarnet/goreview/coreframe/table"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

// Choices in the export form.
const (
	allShown  = "every row shown"
	marked    = "the marked rows"
	clipboard = "the clipboard"
	file      = "a file"
)

// Options say what to export and where: Name is the file's name without
// its extension, Directory where a file goes unless a full path is given.
// Done says how it went, for the status bar.
type Options struct {
	Title     string
	Name      string
	Directory string
	Done      func(message string, err error)
}

// Dialog asks how to export a table, and remembers the answer for next
// time.
type Dialog struct {
	Options Options

	kit    widgets.Kit
	modal  *form.Modal
	source *table.Table
	last   form.Values
}

// NewDialog makes an export dialog for a table, shown in a form modal. It
// copies to the kit's clipboard.
func NewDialog(kit widgets.Kit, modal *form.Modal, source *table.Table, options Options) *Dialog {
	return &Dialog{Options: options, kit: kit, modal: modal, source: source}
}

// Open opens the export form: the format, which rows, and where to.
// Marked rows are offered first when there are some.
func (dialog *Dialog) Open() {
	var formats []string
	for _, format := range Formats {
		formats = append(formats, string(format))
	}
	rows := []string{allShown, marked}
	if len(dialog.source.Marked()) > 0 {
		rows = []string{marked, allShown}
	}
	title := dialog.Options.Title
	if title == "" {
		title = "Export"
	}
	last := dialog.last
	dialog.modal.Open(form.Form{
		Title:  title,
		Submit: "Export",
		Fields: []form.Field{
			{Name: "format", Label: "Format", Kind: form.Choice, Choices: formats, Value: last["format"]},
			{Name: "rows", Label: "Rows", Kind: form.Choice, Picker: form.Stepper, Choices: rows},
			{Name: "to", Label: "To", Kind: form.Choice, Picker: form.Stepper, Choices: []string{clipboard, file}, Value: last["to"]},
			{Name: "file", Label: "File", Kind: form.Text, Value: last["file"],
				Hint: strings.TrimSuffix(dialog.Path(Text, ""), Text.Extension()) + ".…"},
		},
	}, dialog.export)
}

// directory is where a file goes unless a full path is given.
func (dialog *Dialog) directory() string {
	if dialog.Options.Directory != "" {
		return dialog.Options.Directory
	}
	return "."
}

// Path is where a file is written: the name given, or the options' name,
// with the format's extension when it has none, in the directory unless
// it is a full path; ~/ is the home directory.
func (dialog *Dialog) Path(format Format, given string) string {
	name := strings.TrimSpace(given)
	if name == "" {
		name = dialog.Options.Name
		if name == "" {
			name = "export"
		}
	}
	if filepath.Ext(name) == "" {
		name += format.Extension()
	}
	if rest, ok := strings.CutPrefix(name, "~/"); ok {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, rest)
		}
	}
	if !filepath.IsAbs(name) {
		name = filepath.Join(dialog.directory(), name)
	}
	return name
}

// export writes what the form asked for.
func (dialog *Dialog) export(values form.Values) {
	dialog.last = values
	format := Format(values["format"])
	places := Rows(dialog.source, values["rows"] == marked)
	data, err := Write(format, dialog.source.Columns(), dialog.source.Rows(), places)
	if err != nil {
		dialog.done("", err)
		return
	}
	count := fmt.Sprintf("%d rows", len(places))
	if len(places) == 1 {
		count = "1 row"
	}
	if values["to"] == clipboard {
		if dialog.kit.Clipboard == nil {
			dialog.done("", fmt.Errorf("exporting to the clipboard: no clipboard"))
			return
		}
		if err := dialog.kit.Clipboard.Write(string(data)); err != nil {
			dialog.done("", fmt.Errorf("copying the export: %w", err))
			return
		}
		dialog.done(fmt.Sprintf("Copied %s as %s", count, format), nil)
		return
	}
	path := dialog.Path(format, values["file"])
	if err := atomicfile.Write(path, data, 0o644); err != nil {
		dialog.done("", fmt.Errorf("writing %s: %w", path, err))
		return
	}
	dialog.done(fmt.Sprintf("Wrote %s as %s to %s", count, format, path), nil)
}

func (dialog *Dialog) done(message string, err error) {
	if dialog.Options.Done != nil {
		dialog.Options.Done(message, err)
	}
}
