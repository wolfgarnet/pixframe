package main

import (
	"bytes"
	"fmt"
	"time"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"golang.org/x/image/font/gofont/goregular"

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

// serveOptions are what a viewer takes from the example's code: its face.
var serveOptions = undock.ServeOptions{Text: regularFace}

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

// undockSales opens the sales in a window of their own.
func (example *example) undockSales() {
	title := "Sales · " + time.Now().Format("15:04:05")
	if err := example.undocks.Open("sales", salesWindow{Filter: example.sales.Filter()}, undock.Options{Title: title}); err != nil {
		example.window.Notices.Notify("Not undocked: " + err.Error())
		return
	}
	example.window.Notices.Notify("Opening " + title)
}
