// Package sourced is a table of a source's records, as a recipe places
// it: read again as the source is, filtered, sorted and grouped as the
// user leaves it, and exported. It is a part of its own as export, which
// it offers, imports the table.
package sourced

import (
	"encoding/json"
	"fmt"
	stdimage "image"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/export"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
	"github.com/wolfgarnet/pixframe/table"
)

// Kind is the table's kind's name in a recipe.
const Kind = "github.com/wolfgarnet/pixframe/table/sourced"

// Options say which source the table shows, and how.
type Options struct {
	// Source is the id of the source whose records are the rows.
	Source string `json:"source"`
	// Columns are the fields shown, in order; every field, its kind
	// told by its values, when left out.
	Columns []table.Field `json:"columns,omitempty"`
	// Sort is the column the rows sort by until the user sorts them,
	// by its name; a leading - sorts it from the largest.
	Sort string `json:"sort,omitempty"`
	// Group is the column the rows are grouped by until the user says
	// otherwise, by its name.
	Group string `json:"group,omitempty"`
}

// Sourced is a table showing a source's records.
type Sourced struct {
	Table    *table.Table
	source   *source.Source
	options  Options
	fields   []string
	modal    *form.Modal
	exporter *export.Dialog
	window   *pixframe.Window
	// kept is the state to put once there are rows: the columns it
	// names aren't there before.
	kept   *table.State
	filled bool
}

// Recipe is the table's kind: its options are Options, as JSON; the
// source comes before it in the recipe.
func Recipe() recipe.Kind {
	return recipe.KindOf(Kind,
		func() Options { return Options{} },
		func(app *recipe.App, options Options) (recipe.Part, error) {
			from, err := source.Find(app, options.Source)
			if err != nil {
				return nil, err
			}
			columns, fields, err := table.ColumnsOf(options.Columns, nil, nil)
			if err != nil {
				return nil, err
			}
			shown := &Sourced{Table: table.New(app.Kit, columns), source: from, options: options, fields: fields}
			shown.modal = form.New(app.Kit)
			home, err := os.UserHomeDir()
			if err != nil {
				home = "."
			}
			shown.exporter = export.NewDialog(app.Kit, shown.modal, shown.Table, export.Options{
				Title: "Export " + from.Name(), Name: from.Name(), Directory: home, Files: app.Files,
				Done: func(message string, err error) {
					if err != nil {
						message = "Not exported: " + err.Error()
					}
					app.Window.Notices.Notify(message)
				},
			})
			from.Watch(shown.show)
			return shown, nil
		})
}

// Of is the table a recipe's part is, false for a part of another kind.
func Of(made recipe.Part) (*Sourced, bool) {
	shown, ok := made.(*Sourced)
	return shown, ok
}

// show puts what the source read in the table.
func (shown *Sourced) show(data source.Data) {
	columns, fields, err := table.ColumnsOf(shown.options.Columns, data.Fields, data.Values())
	if err != nil {
		shown.say(err.Error())
		return
	}
	shown.fields = fields
	if !slices.Equal(names(columns), names(shown.Table.Columns())) || !sameKinds(columns, shown.Table.Columns()) {
		shown.Table.SetColumns(columns)
	}
	rows := table.RowsOf(columns, fields, data.Values())
	if shown.filled {
		shown.Table.ReplaceRows(rows)
		return
	}
	shown.filled = true
	shown.Table.SetRows(rows)
	if shown.kept != nil {
		shown.Table.SetState(*shown.kept)
		shown.kept = nil
		return
	}
	shown.start()
}

// start sorts and groups the rows as the options say, before the user
// has.
func (shown *Sourced) start() {
	columns := names(shown.Table.Columns())
	if sort := shown.options.Sort; sort != "" {
		descending := strings.HasPrefix(sort, "-")
		if column := slices.Index(columns, strings.TrimPrefix(sort, "-")); column >= 0 {
			shown.Table.SortBy(column, descending)
		}
	}
	if column := slices.Index(columns, shown.options.Group); shown.options.Group != "" && column >= 0 {
		shown.Table.GroupBy(column)
	}
}

func names(columns []table.Column) []string {
	named := make([]string, len(columns))
	for index, column := range columns {
		named[index] = column.Name
	}
	return named
}

func sameKinds(left []table.Column, right []table.Column) bool {
	return slices.EqualFunc(left, right, func(one table.Column, other table.Column) bool { return one.Kind == other.Kind })
}

func (shown *Sourced) say(message string) {
	if shown.window != nil {
		shown.window.Notices.Notify(message)
	}
}

func (shown *Sourced) Widget() widget.PreferredSizeLocateableWidget { return shown.Table }

// Register registers the table, and the form the export asks in.
func (shown *Sourced) Register(window *pixframe.Window) {
	shown.window = window
	shown.Table.Register(window)
	shown.modal.Register(window)
}

// Actions export the rows, and copy the cell picked, or the row, as
// Ctrl+C does: in a context menu, the cell right-clicked.
func (shown *Sourced) Actions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "Export…", Key: "ctrl+e", Run: shown.exporter.Open},
		{Name: "Copy", Run: shown.Table.Copy, Applies: func() bool { return shown.Table.Cursor() >= 0 }},
	}
}

// OnContext has open called on a right click on a row, or the Menu key
// on one, with where: to open a context menu there.
func (shown *Sourced) OnContext(open func(point stdimage.Point)) {
	shown.Table.OnContext = func(_ int, point stdimage.Point) { open(point) }
}

// Summary says how many rows show, of how many, and when they were read.
func (shown *Sourced) Summary() string {
	if problem := shown.source.Problem(); problem != "" {
		return problem
	}
	data := shown.source.Data()
	if data.Read.IsZero() {
		return shown.source.Summary()
	}
	count := fmt.Sprintf("%d rows", len(shown.Table.Rows()))
	if showing := len(shown.Table.Shown()); showing != len(shown.Table.Rows()) {
		count = fmt.Sprintf("%d of %d rows", showing, len(shown.Table.Rows()))
	}
	if marked := len(shown.Table.Marked()); marked > 0 {
		count += fmt.Sprintf(", %d marked", marked)
	}
	return shown.source.Name() + " · " + count + " · " + data.Read.Format(time.TimeOnly)
}

// State is how the user has the table, but its marks: rows read again
// aren't the rows marked.
func (shown *Sourced) State() any {
	if shown.kept != nil {
		return *shown.kept
	}
	state := shown.Table.State()
	state.Marked, state.OnlyMarked = nil, false
	return state
}

// SetState keeps a state, to put once there are rows.
func (shown *Sourced) SetState(data json.RawMessage) error {
	var state table.State
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("the table's state: %w", err)
	}
	if shown.filled {
		shown.Table.SetState(state)
		return nil
	}
	shown.kept = &state
	return nil
}
