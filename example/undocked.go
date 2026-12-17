package main

import (
	"bytes"
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"

	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/undock"
)

// undockKinds are the example's kinds of undocked window, made in one
// place so the app and its viewers know the same.
func undockKinds() *undock.Kinds {
	kinds := undock.NewKinds()
	undock.Register(kinds, "sales", buildSales)
	return kinds
}

// serveOptions are what a viewer takes from the example's code: its face,
// and how its charts write their values.
var serveOptions = undock.ServeOptions{Text: regularFace, Formats: map[string]func(float64) string{"sold": formatSold}}

// formatSold writes a number of sales.
func formatSold(value float64) string { return chart.FormatValue(value) + " sold" }

// regularFace is Go's proportional face at a scale, the example's text.
func regularFace(scale float64) (*text.Face, error) {
	source, err := text.NewGoTextFaceSource(bytes.NewReader(goregular.TTF))
	if err != nil {
		return nil, fmt.Errorf("reading the window's face: %w", err)
	}
	face := text.Face(&text.GoTextFace{Source: source, Size: 14 * scale})
	return &face, nil
}

// salesWindow is what an undocked window of sales is sent: a recipe, not
// the rows. It asks the app for them, as an app with one connection to
// its database would.
type salesWindow struct {
	// Filter is the table's filter when it was undocked.
	Filter string
}

// salesAsk asks the app for every sale.
type salesAsk struct{}

// buildSales makes an undocked window of sales: a table, empty until the
// app answers.
func buildSales(viewer *undock.Viewer, payload salesWindow) error {
	sales := table.New(viewer.Kit, salesColumns)
	sales.Register(viewer.Window)
	viewer.SetContent(sales)
	viewer.Status.Left = "Asking the app for the sales…"
	undock.Ask(viewer, "sales", salesAsk{}, func(rows []table.Row, err error) {
		if err != nil {
			viewer.Window.Notices.SetProblem("No sales: " + err.Error())
			viewer.Status.Left = ""
			return
		}
		sales.SetRows(rows)
		sales.SetFilter(payload.Filter)
		viewer.Status.Left = fmt.Sprintf("%d sales, as the app had them at %s", len(rows), time.Now().Format("15:04:05"))
	})
	return nil
}

// answerSales answers a viewer's ask for the sales. Their details are
// functions, and stay behind.
func (example *example) answerSales(salesAsk) ([]table.Row, error) {
	return example.allSales, nil
}

// answerLink answers what a link in an undocked window opens.
func answerLink(link detail.Link) (detail.Detail, error) {
	shown, ok := detailOf(link)
	if !ok {
		return detail.Detail{}, fmt.Errorf("nothing to show for a %s", link.Kind)
	}
	return shown, nil
}

// undockSales opens the sales in a window of their own, which asks the
// app for them.
func (example *example) undockSales() {
	title := undockTitle("Sales")
	example.undocked(title, example.undocks.Open("sales", salesWindow{Filter: example.sales.Filter()}, undock.Options{Title: title}))
}

// undockCopy opens a copy of the sales table as it is, in a window of its
// own.
func (example *example) undockCopy() {
	title := undockTitle("Sales")
	example.undocked(title, example.undocks.OpenTable(example.sales, undock.TableOptions{Options: undock.Options{Title: title}}))
}

// undockAsChart opens a copy of the sales table, shown as the chart the
// chart dialog would show, the table under it.
func (example *example) undockAsChart() {
	setup := example.charter.Last()
	if setup == nil {
		setup = &chart.Setup{Kind: chart.StackedBars, X: "Day", Period: chart.Month, Values: []string{"Sales"}, Split: "Market"}
	}
	title := undockTitle("Sales chart")
	example.undocked(title, example.undocks.OpenTable(example.sales, undock.TableOptions{Options: undock.Options{Title: title}, Chart: setup}))
}

// undockChart opens a copy of the chart shown in place of the table.
func (example *example) undockChart() {
	if example.showing != "chart" {
		example.window.Notices.Notify("Show a chart first: Chart, then one of its kinds")
		return
	}
	options := undock.ChartOptions{Options: undock.Options{Title: undockTitle(example.sold.Chart().Title)}}
	if example.sold.Chart().Format != nil {
		options.Format = "sold"
	}
	example.undocked(options.Title, example.undocks.OpenChart(example.sold, options))
}

// undockTitle is an undocked window's title: what it shows, and when.
func undockTitle(what string) string {
	return what + " · " + time.Now().Format("15:04:05")
}

// undocked says how opening an undocked window went.
func (example *example) undocked(title string, err error) {
	if err != nil {
		example.window.Notices.Notify("Not undocked: " + err.Error())
		return
	}
	example.window.Notices.Notify("Opening " + title)
}

// switchTheme switches between the dark theme and the light one. The
// window's colours read the palette, so all follows; the undocked windows
// follow at the host's next look.
func (example *example) switchTheme() {
	if look.Format(example.palette.Background) == look.Format(look.Dark.Background) {
		*example.palette = look.Light
		example.window.Notices.Notify("Theme: light")
		return
	}
	*example.palette = look.Dark
	example.window.Notices.Notify("Theme: dark")
}
