package tree

import (
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
	"github.com/wolfgarnet/pixframe/table"
)

// RecipeKind is the tree's kind's name in a recipe.
const RecipeKind = "github.com/wolfgarnet/pixframe/tree"

// RecipeOptions say which source the tree shows, and how.
type RecipeOptions struct {
	// Source is the id of the source whose records are the rows; a
	// record's children, as the source reads them, are the rows under
	// it.
	Source string `json:"source"`
	// Columns are the fields shown, in order; every field, its kind
	// told by its values, when left out.
	Columns []table.Field `json:"columns,omitempty"`
	// Key is the field that names a row among its siblings, so it stays
	// open when read again; the first column's when left out.
	Key string `json:"key,omitempty"`
	// FoldersFirst puts rows with rows under them before those without.
	FoldersFirst bool `json:"foldersFirst,omitempty"`
}

// Sourced is a tree showing a source's records.
type Sourced struct {
	Tree    *Tree
	source  *source.Source
	options RecipeOptions
	kept    *State
	filled  bool
	window  *pixframe.Window
}

// Recipe is the tree's kind: its options are RecipeOptions, as JSON; the
// source comes before it in the recipe.
func Recipe() recipe.Kind {
	return recipe.KindOf(RecipeKind,
		func() RecipeOptions { return RecipeOptions{} },
		func(app *recipe.App, options RecipeOptions) (recipe.Part, error) {
			from, err := source.Find(app, options.Source)
			if err != nil {
				return nil, err
			}
			columns, _, err := table.ColumnsOf(options.Columns, nil, nil)
			if err != nil {
				return nil, err
			}
			shown := &Sourced{Tree: New(app.Kit, columns), source: from, options: options}
			shown.Tree.FoldersFirst = options.FoldersFirst
			from.Watch(shown.show)
			return shown, nil
		})
}

// SourcedOf is the tree a recipe's part is, false for a part of another
// kind.
func SourcedOf(made recipe.Part) (*Sourced, bool) {
	shown, ok := made.(*Sourced)
	return shown, ok
}

// show puts what the source read in the tree, the rows open and the
// cursor kept.
func (shown *Sourced) show(data source.Data) {
	var all []map[string]any
	var gather func(records []source.Record)
	gather = func(records []source.Record) {
		for _, record := range records {
			all = append(all, record.Values)
			gather(record.Children)
		}
	}
	gather(data.Records)
	columns, fields, err := table.ColumnsOf(shown.options.Columns, data.Fields, all)
	if err != nil {
		if shown.window != nil {
			shown.window.Notices.Notify(err.Error())
		}
		return
	}
	key := shown.options.Key
	if key == "" && len(fields) > 0 {
		key = fields[0]
	}
	var rowsOf func(records []source.Record) []*Row
	rowsOf = func(records []source.Record) []*Row {
		rows := make([]*Row, len(records))
		for index, record := range records {
			rows[index] = &Row{Cells: table.CellsOf(columns, fields, record.Values), Children: rowsOf(record.Children),
				Folder: len(record.Children) > 0, Key: table.CellOf(table.Text, record.Values[key]).Text}
		}
		return rows
	}
	state := shown.Tree.State()
	if !slices.EqualFunc(columns, shown.Tree.Columns(), func(one table.Column, other table.Column) bool {
		return one.Name == other.Name && one.Kind == other.Kind
	}) {
		shown.Tree.SetColumns(columns)
	}
	shown.Tree.SetRows(rowsOf(data.Records))
	switch {
	case shown.filled:
		shown.Tree.SetState(state)
	case shown.kept != nil:
		shown.Tree.SetState(*shown.kept)
		shown.kept = nil
	}
	shown.filled = true
}

func (shown *Sourced) Widget() widget.PreferredSizeLocateableWidget { return shown.Tree }

// Register registers the tree.
func (shown *Sourced) Register(window *pixframe.Window) {
	shown.window = window
	shown.Tree.Register(window)
}

// Actions open and fold every row.
func (shown *Sourced) Actions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "Open all", Run: func() {
			for _, row := range shown.Tree.Rows() {
				shown.Tree.OpenAll(row)
			}
		}},
		{Name: "Fold all", Run: shown.Tree.FoldAll},
	}
}

// Summary says how many rows there are, and when they were read.
func (shown *Sourced) Summary() string {
	if problem := shown.source.Problem(); problem != "" {
		return problem
	}
	data := shown.source.Data()
	if data.Read.IsZero() {
		return shown.source.Summary()
	}
	return fmt.Sprintf("%s · %d rows · %s", shown.source.Name(), len(shown.Tree.Rows()), data.Read.Format(time.TimeOnly))
}

// State is how the user has the tree.
func (shown *Sourced) State() any {
	if shown.kept != nil {
		return *shown.kept
	}
	return shown.Tree.State()
}

// SetState keeps a state, to put once there are rows.
func (shown *Sourced) SetState(data json.RawMessage) error {
	var state State
	if err := json.Unmarshal(data, &state); err != nil {
		return fmt.Errorf("the tree's state: %w", err)
	}
	if shown.filled {
		shown.Tree.SetState(state)
		return nil
	}
	shown.kept = &state
	return nil
}
