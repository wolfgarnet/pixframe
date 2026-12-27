package graph

import (
	"fmt"
	"time"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/recipe"
	"github.com/wolfgarnet/pixframe/source"
)

// RecipeKind is the graph's kind's name in a recipe.
const RecipeKind = "github.com/wolfgarnet/pixframe/graph"

// RecipeOptions say which source the graph shows: each of its records is
// an edge, its nodes the values of two fields.
type RecipeOptions struct {
	// Source is the id of the source whose records are the edges.
	Source string `json:"source"`
	// From and To name the fields an edge goes from and to: "from" and
	// "to" when left out.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// Label names the field written on an edge; none when left out.
	Label string `json:"label,omitempty"`
	// Group names the field that colours the node an edge goes to, by
	// the first record that names it: nodes with one value, one colour.
	// None when left out.
	Group string `json:"group,omitempty"`
	// Direction is "left-to-right", the default, "top-to-bottom",
	// "right-to-left" or "bottom-to-top".
	Direction string `json:"direction,omitempty"`
	// Centre is the node the graph is about, marked; none when left out.
	Centre string `json:"centre,omitempty"`
}

// Sourced is a graph of a source's records.
type Sourced struct {
	View    *View
	source  *source.Source
	options RecipeOptions
	window  *pixframe.Window
	problem string
}

// Recipe is the graph's kind: its options are RecipeOptions, as JSON; the
// source comes before it in the recipe.
func Recipe() recipe.Kind {
	return recipe.KindOf(RecipeKind,
		func() RecipeOptions { return RecipeOptions{} },
		func(app *recipe.App, options RecipeOptions) (recipe.Part, error) {
			from, err := source.Find(app, options.Source)
			if err != nil {
				return nil, err
			}
			if _, err := directionOf(options.Direction); err != nil {
				return nil, err
			}
			if options.From == "" {
				options.From = "from"
			}
			if options.To == "" {
				options.To = "to"
			}
			shown := &Sourced{View: New(app.Kit), source: from, options: options}
			from.Watch(shown.show)
			return shown, nil
		})
}

// directionOf reads a direction's name.
func directionOf(name string) (Direction, error) {
	switch name {
	case "", "left-to-right":
		return LeftToRight, nil
	case "top-to-bottom":
		return TopToBottom, nil
	case "right-to-left":
		return RightToLeft, nil
	case "bottom-to-top":
		return BottomToTop, nil
	}
	return 0, fmt.Errorf("direction %q: use left-to-right, top-to-bottom, right-to-left or bottom-to-top", name)
}

// SourcedOf is the graph a recipe's part is, false for a part of another
// kind.
func SourcedOf(made recipe.Part) (*Sourced, bool) {
	shown, ok := made.(*Sourced)
	return shown, ok
}

// GraphOf makes the graph of records, by the options: nodes in the order
// they first come, groups numbered in the order their values come. A
// record with one end only names a node alone.
func GraphOf(values []map[string]any, options RecipeOptions) Graph {
	direction, _ := directionOf(options.Direction)
	graph := Graph{Direction: direction, Centre: options.Centre}
	seen := map[string]int{}
	groups := map[string]int{}
	grouped := map[int]bool{}
	add := func(id string) int {
		if place, ok := seen[id]; ok {
			return place
		}
		seen[id] = len(graph.Nodes)
		graph.Nodes = append(graph.Nodes, Node{ID: id, Label: id})
		return seen[id]
	}
	text := func(record map[string]any, field string) string {
		value, ok := record[field]
		if field == "" || !ok || value == nil {
			return ""
		}
		return fmt.Sprint(value)
	}
	for _, record := range values {
		from, to := text(record, options.From), text(record, options.To)
		if from != "" {
			add(from)
		}
		// The node the record is about: its edge's end, or the one node it
		// names alone.
		about := to
		if about == "" {
			about = from
		}
		if about == "" {
			continue
		}
		place := add(about)
		if group := text(record, options.Group); group != "" && !grouped[place] {
			grouped[place] = true
			if _, ok := groups[group]; !ok {
				groups[group] = len(groups)
			}
			graph.Nodes[place].Group = groups[group]
		}
		if from != "" && to != "" {
			graph.Edges = append(graph.Edges, Edge{From: from, To: to, Label: text(record, options.Label)})
		}
	}
	return graph
}

// show lays out what the source read.
func (shown *Sourced) show(data source.Data) {
	shown.View.SetGraph(GraphOf(data.Values(), shown.options))
	if problem := shown.View.Problem(); problem != shown.problem && problem != "" && shown.window != nil {
		shown.window.Notices.Notify(problem)
	}
	shown.problem = shown.View.Problem()
}

func (shown *Sourced) Widget() widget.PreferredSizeLocateableWidget { return shown.View }

// Register registers the graph.
func (shown *Sourced) Register(window *pixframe.Window) {
	shown.window = window
	shown.View.Register(window)
}

// Actions are the view's: fit, zoom in, zoom out, with keys, as a recipe
// app has no code of its own to give them.
func (shown *Sourced) Actions() []pixframe.Action {
	actions := shown.View.Actions()
	for index, key := range []string{"ctrl+digit0", "ctrl+equal", "ctrl+minus"} {
		actions[index].Key = key
	}
	return actions
}

// Summary says how many nodes and edges, and when they were read, or what
// is wrong.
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
	graph := shown.View.Graph()
	return fmt.Sprintf("%d nodes, %d edges · %s", len(graph.Nodes), len(graph.Edges), data.Read.Format(time.TimeOnly))
}
