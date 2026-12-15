package export

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wolfgarnet/pixframe/atomicfile"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/widgets"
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
// Done says how it went, for the status bar. Answered is given each
// answer the form is submitted with, so an app can keep it for its next
// run and give it back with SetLast. Files, when set, is the dialog the
// File field browses with, to save a file; registered over the form.
type Options struct {
	Title     string
	Name      string
	Directory string
	Done      func(message string, err error)
	Answered  func(values form.Values)
	Files     *files.Dialog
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

// SetLast makes values the last answer, which the form starts from. The
// rows are not taken from it: marked rows come first when there are some.
func (dialog *Dialog) SetLast(values form.Values) {
	dialog.last = values
}

// Last is the last answer the form was submitted with, or given by
// SetLast; nil when there is none.
func (dialog *Dialog) Last() form.Values {
	return dialog.last
}

// Open opens the export form: the format, which rows, which columns, and
// where to. Marked rows are offered first when there are some. Every
// column is picked, unless some were left out last time and the table
// still has the ones picked then.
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
	var names, picked []string
	for _, column := range dialog.source.Columns() {
		names = append(names, column.Name)
		if slices.Contains(last.Picked("columns"), column.Name) {
			picked = append(picked, column.Name)
		}
	}
	if len(picked) == 0 {
		picked = names
	}
	dialog.modal.Open(form.Form{
		Title:  title,
		Submit: "Export",
		Fields: []form.Field{
			{Name: "format", Label: "Format", Kind: form.Choice, Choices: formats, Value: last["format"]},
			{Name: "rows", Label: "Rows", Kind: form.Choice, Picker: form.Stepper, Choices: rows},
			{Name: "columns", Label: "Columns", Kind: form.Checklist, Choices: names, Value: form.JoinPicked(picked...), Required: true,
				Description: "Space or a click opens the list; there, space or a click picks a column or leaves it out."},
			{Name: "to", Label: "To", Kind: form.Choice, Picker: form.Stepper, Choices: []string{clipboard, file}, Value: last["to"]},
			{Name: "file", Label: "File", Kind: form.Text, Value: last["file"], Browse: dialog.browse(),
				Hint: strings.TrimSuffix(dialog.Path(Text, ""), Text.Extension()) + ".…"},
		},
	}, dialog.export)
}

// browse is the File field's Browse: the files dialog, saving, in the
// folder of the file typed, or the directory; nil without a dialog.
func (dialog *Dialog) browse() func(current string, put func(value string)) {
	if dialog.Options.Files == nil {
		return nil
	}
	return func(current string, put func(value string)) {
		folder, name := dialog.directory(), dialog.Options.Name
		if typed := strings.TrimSpace(current); typed != "" {
			path := files.Resolve(dialog.directory(), typed)
			folder, name = filepath.Dir(path), filepath.Base(path)
		}
		dialog.Options.Files.Open(files.Request{Kind: files.SaveFile, Title: "Export to", Folder: folder, Name: name}, put)
	}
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
	if dialog.Options.Answered != nil {
		dialog.Options.Answered(values)
	}
	format := Format(values["format"])
	places := Rows(dialog.source, values["rows"] == marked)
	var columns []int
	for index, column := range dialog.source.Columns() {
		if slices.Contains(values.Picked("columns"), column.Name) {
			columns = append(columns, index)
		}
	}
	data, err := WriteColumns(format, dialog.source.Columns(), dialog.source.Rows(), places, columns)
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
