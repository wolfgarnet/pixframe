package chart

import (
	"time"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
	"github.com/wolfgarnet/pixframe/table"
)

// RecipeKind is the chart's kind's name in a recipe.
const RecipeKind = "github.com/wolfgarnet/pixframe/chart"

// RecipeOptions say which source the chart shows, and how: its records
// as a table's rows, charted by the setup beside them.
type RecipeOptions struct {
	// Source is the id of the source whose records are charted.
	Source string `json:"source"`
	// Columns are the fields charted, as a table's columns: the setup
	// names them by their names. Every field, its kind told by its
	// values, when left out.
	Columns []table.Field `json:"columns,omitempty"`
	// Setup says how the rows become a chart; with no x, one is chosen
	// by the columns, as "show as chart" does.
	Setup
}

// Sourced is a chart of a source's records.
type Sourced struct {
	View    *View
	source  *source.Source
	options RecipeOptions
	window  *pixframe.Window
	problem string
	drawn   bool
}

// Recipe is the chart's kind: its options are RecipeOptions, as JSON;
// the source comes before it in the recipe.
func Recipe() recipe.Kind {
	return recipe.KindOf(RecipeKind,
		func() RecipeOptions { return RecipeOptions{} },
		func(app *recipe.App, options RecipeOptions) (recipe.Part, error) {
			from, err := source.Find(app, options.Source)
			if err != nil {
				return nil, err
			}
			if _, _, err := table.ColumnsOf(options.Columns, nil, nil); err != nil {
				return nil, err
			}
			shown := &Sourced{View: New(app.Kit), source: from, options: options}
			from.Watch(shown.show)
			return shown, nil
		})
}

// SourcedOf is the chart a recipe's part is, false for a part of another
// kind.
func SourcedOf(made recipe.Part) (*Sourced, bool) {
	shown, ok := made.(*Sourced)
	return shown, ok
}

// show charts what the source read: at once when read again, the series
// hidden kept.
func (shown *Sourced) show(data source.Data) {
	values := data.Values()
	columns, fields, err := table.ColumnsOf(shown.options.Columns, data.Fields, values)
	if err != nil {
		shown.say(err.Error())
		return
	}
	setup := shown.options.Setup
	if setup.X == "" {
		guessed := Guess(columns)
		if setup.Kind != Bars {
			guessed.Kind = setup.Kind
		}
		guessed.Title = setup.Title
		setup = guessed
	}
	rows := table.RowsOf(columns, fields, values)
	places := make([]int, len(rows))
	for index := range places {
		places[index] = index
	}
	made, err := FromTable(columns, rows, places, setup)
	if err != nil {
		shown.say(err.Error())
		return
	}
	shown.problem = ""
	hidden := map[int]bool{}
	for series := range shown.View.Chart().Series {
		hidden[series] = shown.View.Hidden(series)
	}
	still := shown.View.Still
	shown.View.Still = still || shown.drawn
	shown.View.SetChart(made)
	shown.View.Still = still
	for series, hide := range hidden {
		if hide && series < len(made.Series) {
			shown.View.SetHidden(series, true)
		}
	}
	shown.drawn = true
}

// say says what is wrong, once.
func (shown *Sourced) say(problem string) {
	if problem != shown.problem && shown.window != nil {
		shown.window.Notices.Notify(problem)
	}
	shown.problem = problem
}

func (shown *Sourced) Widget() widget.PreferredSizeLocateableWidget { return shown.View }

// Register registers the chart.
func (shown *Sourced) Register(window *pixframe.Window) {
	shown.window = window
	shown.View.Register(window)
}

// Actions: the chart's keys are its own.
func (shown *Sourced) Actions() []pixframe.Action { return nil }

// Summary says what is charted, and when it was read, or what is wrong.
func (shown *Sourced) Summary() string {
	if shown.problem != "" {
		return shown.problem
	}
	if problem := shown.source.Problem(); problem != "" {
		return problem
	}
	data := shown.source.Data()
	if data.Read.IsZero() {
		return shown.source.Summary()
	}
	return shown.View.Chart().Title + " · " + data.Read.Format(time.TimeOnly)
}
