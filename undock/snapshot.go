package undock

import (
	"fmt"
	"os"
	"slices"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/export"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/keys"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/menu"
	"github.com/wolfgarnet/pixframe/table"
)

// The framework's own kinds, and the asks their viewers make.
const (
	tableKind = reserved + "table"
	chartKind = reserved + "chart"
	// detailAsk asks for a row's detail, by its place in the rows sent.
	detailAsk = reserved + "detail"
	// linkAsk asks what a link opens: the app's HandleLinks.
	linkAsk = reserved + "link"
)

// TableOptions are a table snapshot's window.
type TableOptions struct {
	Options
	// Chart opens the window as this chart of the rows, as the app's
	// chart dialog shows it, with the table under it; nil opens the table.
	Chart *chart.Setup
}

// ChartOptions are a chart snapshot's window.
type ChartOptions struct {
	Options
	// Format names the function that writes the chart's values, among
	// ServeOptions.Formats; "" writes them as numbers. The chart's own
	// Format is a function, and doesn't cross.
	Format string
}

// tableSnapshot is a table as it crosses: its columns and rows, and how
// the user had it.
type tableSnapshot struct {
	Columns []table.Column
	// Rows go without their Detail, a function: Detailed says which had
	// one, and the viewer asks the app for it when the row opens.
	Rows     []table.Row
	Detailed []bool
	State    table.State
	Chart    *chart.Setup
	// Links says the app opens links (HandleLinks).
	Links bool
}

// chartSnapshot is a chart as it crosses. Its series' colours go as text
// beside it, by series, "" for a series with none of its own.
type chartSnapshot struct {
	Chart   chart.Chart
	Colours []string
	Hidden  []int
	Format  string
	Links   bool
}

// HandleLinks has the app open the links followed in its snapshots, a
// table's cells, an open row's fields, a chart's points, as the detail it
// would show: the viewer shows it in its own window. Without it, a
// snapshot's links are plain text.
func HandleLinks(host *Host, open func(link detail.Link) (detail.Detail, error)) {
	Handle(host, linkAsk, open)
}

// OpenTable opens a snapshot of a table in a window of its own: its
// columns, every row it holds, and its sort, filters, groups, widths and
// marks. The rows never change after. A row's detail is asked of the app
// when the row is opened, so the app keeps the rows until the window
// closes. In the window the user sorts, filters, marks, copies, exports
// and charts, as in the app.
func (host *Host) OpenTable(source *table.Table, options TableOptions) error {
	rows := source.Rows()
	snapshot := tableSnapshot{Columns: source.Columns(), Rows: rows, State: source.State(), Chart: options.Chart, Links: host.answersLinks()}
	for index, row := range rows {
		if row.Detail != nil {
			if snapshot.Detailed == nil {
				snapshot.Detailed = make([]bool, len(rows))
			}
			snapshot.Detailed[index] = true
		}
	}
	opened, err := host.open(tableKind, snapshot, options.Options, nil)
	if err != nil {
		return err
	}
	if snapshot.Detailed != nil {
		opened.handlers[detailAsk] = handlerOf(detailAsk, func(row int, answer func([]detail.Field, error)) {
			if row < 0 || row >= len(rows) || rows[row].Detail == nil {
				answer(nil, fmt.Errorf("row %d has no detail", row))
				return
			}
			answer(rows[row].Detail(), nil)
		})
	}
	return nil
}

// OpenChart opens a snapshot of a chart in a window of its own: its
// series, their colours, and which are hidden.
func (host *Host) OpenChart(source *chart.View, options ChartOptions) error {
	shown := source.Chart()
	shown.Format = nil
	shown.Series = slices.Clone(shown.Series)
	snapshot := chartSnapshot{Format: options.Format, Links: host.answersLinks()}
	for index := range shown.Series {
		written := ""
		if colour := shown.Series[index].Colour; colour != nil {
			written = look.Format(colour)
		}
		snapshot.Colours = append(snapshot.Colours, written)
		shown.Series[index].Colour = nil
		if source.Hidden(index) {
			snapshot.Hidden = append(snapshot.Hidden, index)
		}
	}
	snapshot.Chart = shown
	_, err := host.open(chartKind, snapshot, options.Options, nil)
	return err
}

// answersLinks says whether the app opens links (HandleLinks).
func (host *Host) answersLinks() bool {
	_, ok := host.handlers[linkAsk]
	return ok
}

// buildTable makes a table snapshot's window: the table, with export and
// the chart dialog, and the detail of links.
func buildTable(viewer *Viewer, snapshot tableSnapshot) error {
	kit := viewer.Kit
	shown := table.New(kit, snapshot.Columns)
	rows := snapshot.Rows
	for index := range rows {
		if index < len(snapshot.Detailed) && snapshot.Detailed[index] {
			rows[index].Detail = viewer.askDetail(shown, index)
		}
	}
	shown.SetRows(rows)
	shown.SetState(snapshot.State)
	shown.Register(viewer.Window)
	viewer.SetContent(shown)

	done := func(message string, err error) {
		if err != nil {
			message = err.Error()
		}
		viewer.Window.Notices.Notify(message)
	}
	charter := chart.NewDialog(kit, shown, chart.DialogOptions{Done: done})
	charter.Register(viewer.Window)
	asker := form.New(kit)
	asker.Register(viewer.Window)
	picker := files.New(kit)
	picker.Register(viewer.Window)
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	exporter := export.NewDialog(kit, asker, shown, export.Options{
		Title: "Export rows", Name: "rows", Directory: home, Files: picker,
		Done: func(message string, err error) {
			if err != nil {
				message = "Not exported: " + err.Error()
			}
			viewer.Window.Notices.Notify(message)
		},
	})
	viewer.SetMenus([]menu.Menu{{Name: "&Table", Items: []menu.Item{
		menu.Action(pixframe.Action{Name: "Export…", Key: "ctrl+e", Run: exporter.Open}),
		menu.Action(pixframe.Action{Name: "Show as chart", Key: "ctrl+g", Run: charter.Open}),
		menu.Action(pixframe.Action{Name: "Change the chart…", Run: charter.OpenForm}),
		menu.Separator,
		menu.Action(pixframe.Action{Name: "Mark all shown", Key: "ctrl+a", Run: shown.MarkShown}),
		menu.Action(pixframe.Action{Name: "Clear marks", Run: shown.ClearMarks}),
		menu.Action(pixframe.Action{Name: "Wrap rows", Run: func() { shown.SetWrap(!shown.Wrapped()) }}),
	}}})
	viewer.Window.AddOpener(func(typing bool) {
		switch {
		case typing:
		case keys.ControlPressed(ebiten.KeyE):
			exporter.Open()
		case keys.ControlPressed(ebiten.KeyG):
			charter.Open()
		}
	})
	if snapshot.Links {
		shown.OnLink = viewer.openLink
		charter.View().OnLink = viewer.openLink
		viewer.showLinks()
	}
	viewer.Status.Left = fmt.Sprintf("%d rows, as they were when undocked", len(rows))
	if snapshot.Chart != nil {
		charter.SetLast(snapshot.Chart)
		charter.Open()
	}
	return nil
}

// buildChart makes a chart snapshot's window.
func buildChart(viewer *Viewer, snapshot chartSnapshot) error {
	made := snapshot.Chart
	for index, written := range snapshot.Colours {
		if written == "" || index >= len(made.Series) {
			continue
		}
		colour, err := look.ParseColour(written)
		if err != nil {
			return fmt.Errorf("reading series %d's colour: %w", index, err)
		}
		made.Series[index].Colour = colour
	}
	if snapshot.Format != "" {
		format, ok := viewer.options.Formats[snapshot.Format]
		if !ok {
			return fmt.Errorf("no format is named %q: give it in ServeOptions.Formats", snapshot.Format)
		}
		made.Format = format
	}
	view := chart.New(viewer.Kit)
	view.Zoom = true // a window of its own: nothing else wants the wheel
	view.SetChart(made)
	for _, series := range snapshot.Hidden {
		view.SetHidden(series, true)
	}
	view.Register(viewer.Window)
	viewer.SetContent(view)
	if snapshot.Links {
		view.OnLink = viewer.openLink
		viewer.showLinks()
	}
	viewer.Status.Left = "As it was when undocked"
	return nil
}

// askDetail is a row's Detail in a snapshot: it asks the app the first
// time the row opens, says so meanwhile, and opens the row again with
// the answer.
func (viewer *Viewer) askDetail(shown *table.Table, row int) func() []detail.Field {
	var answer []detail.Field
	asked := false
	return func() []detail.Field {
		if answer != nil {
			return answer
		}
		if !asked {
			asked = true
			Ask(viewer, detailAsk, row, func(fields []detail.Field, err error) {
				switch {
				case err != nil:
					answer = []detail.Field{{Label: "Detail", Value: "not given: " + err.Error()}}
				case fields == nil:
					answer = []detail.Field{}
				default:
					answer = fields
				}
				if shown.Expanded(row) {
					shown.Expand(row, true)
				}
			})
		}
		return []detail.Field{{Label: "Detail", Value: "asking the app…"}}
	}
}

// showLinks makes the stack links open in, over all the window has: a
// builder calls it last.
func (viewer *Viewer) showLinks() {
	if viewer.details != nil {
		return
	}
	viewer.details = detail.New(viewer.Kit)
	viewer.details.OnLink = viewer.openLink
	viewer.details.Register(viewer.Window)
}

// openLink asks the app what a link opens, and shows it.
func (viewer *Viewer) openLink(link detail.Link) {
	Ask(viewer, linkAsk, link, func(shown detail.Detail, err error) {
		if err != nil {
			viewer.Window.Notices.Notify("Not opened: " + err.Error())
			return
		}
		viewer.details.Show(shown)
	})
}
