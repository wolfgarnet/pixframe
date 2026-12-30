package main

import (
	"bytes"
	stdimage "image"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/crash"
	"github.com/wolfgarnet/pixframe/datepicker"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/live"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/sheet"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/undock"
	"github.com/wolfgarnet/pixframe/widgets"
)

// TestBuilds makes the example's window without opening it.
func TestBuilds(t *testing.T) {
	for name, theme := range map[string]look.Theme{"dark": look.Dark, "light": look.Light} {
		t.Run(name, func(t *testing.T) {
			example, err := newExample(theme, 1, &recorder{})
			require.NoError(t, err)
			assert.Len(t, example.list.Entries(), 4)
			example.press()
			assert.Equal(t, "Pressed 1 times", example.count.Label)
			assert.NoError(t, example.window.Update())
		})
	}
}

func TestMenuAndStatusBar(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	assert.Equal(t, "Picked: apple", example.status.Left)

	example.menus.OpenMenu(2, true)
	example.menus.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	example.menus.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	example.menus.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	example.menus.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	example.menus.Key(ebiten.KeyEnter, pixframe.Modifiers{}) // View, Fruit, banana
	assert.Equal(t, "banana", example.list.SelectedEntry())
	assert.Equal(t, "Picked: banana", example.status.Left)

	example.startWork()
	example.window.CancelBlock()
	text, role := example.status.Shown()
	assert.Equal(t, "Cancelled", text, "the window's notices show in the status bar")
	assert.Equal(t, "notice", role)
}

func TestHelpFromTheMenu(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.menus.OpenMenu(6, true)
	example.menus.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.True(t, example.help.IsOpen())
	assert.Contains(t, example.help.Shown(), "light the menu bar")
	require.NoError(t, example.window.Update())
	assert.True(t, example.help.IsOpen(), "the tick it opened doesn't close it")
}

func TestDetailsFollowLinks(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.openLink(detail.Link{Kind: "fruit", ID: "cherry"})
	assert.Equal(t, "Fruit: cherry", example.details.Title())
	example.details.Key(ebiten.KeyEnter, pixframe.Modifiers{}) // the first link: the plant
	assert.Equal(t, "Plant: cherry tree", example.details.Title())
	example.details.Key(ebiten.KeyEnter, pixframe.Modifiers{}) // and back to the fruit, on top
	assert.Equal(t, 3, example.details.Depth())
	example.details.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	example.details.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.Equal(t, "Fruit: cherry", example.details.Title(), "Escape goes back one at a time")
	assert.True(t, example.window.TakesKeys())
}

func TestSalesLinkToTheirFruit(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	assert.Len(t, example.sales.Shown(), 2000)
	example.sales.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	example.sales.Key(ebiten.KeyArrowRight, pixframe.Modifiers{}) // the fruit
	example.sales.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, "Fruit: apple", example.details.Title())
}

func TestASalesContextMenu(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	fruit := example.sales.Rows()[3].Cells[1].Text
	example.sales.OnContext(3, stdimage.Pt(200, 150))
	require.True(t, example.context.IsOpen())
	assert.NotNil(t, example.window.TopOverlay(), "an overlay while open")
	items := example.context.Items()
	require.Len(t, items, 3)
	assert.Equal(t, "Show "+fruit, items[0].Name)
	items[0].Run()
	assert.Equal(t, "Fruit: "+fruit, example.details.Title())
}

// w, a key of the app's own on the sales, opens their filters; the seller, in no column, filters by the
// app's own row filter, and Escape clears it.
func TestFilterSalesBySeller(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.sales.Typed('w')
	require.True(t, example.finder.IsOpen())
	for range len(salesColumns) {
		example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	}
	for _, character := range "bo lund" {
		example.finder.Typed(character)
	}
	require.True(t, example.finder.Submit())
	assert.Len(t, example.sales.Shown(), 667)
	assert.Equal(t, "Sold by bo lund", example.sales.RowFilter().Name)
	example.sales.SetLocation(stdimage.Rect(0, 0, 800, 400)) // on screen, it takes Escape
	assert.True(t, example.sales.Escape())
	assert.Len(t, example.sales.Shown(), 2000)
}

func TestAboutIsAnOverlay(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.openAbout()
	assert.Equal(t, "You picked apple.", example.aboutText.Label)
	assert.NotNil(t, example.window.TopOverlay())
	assert.True(t, example.window.TakesKeys())
}

func TestWorkBlocksUntilCancelled(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.startWork()
	assert.Equal(t, "Working", example.window.BlockedMessage())

	example.window.CancelBlock() // Escape
	assert.Empty(t, example.window.BlockedMessage(), "the window back at once")
	deadline := time.Now().Add(10 * time.Second)
	for example.working != nil {
		require.True(t, time.Now().Before(deadline), "the work did not stop")
		assert.NoError(t, example.window.Update())
		time.Sleep(time.Millisecond)
	}
	assert.Equal(t, "Stopped", example.count.Label)
	assert.Equal(t, "Cancelled", example.window.Notices.Notice())
}

func TestFindSales(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.openFind()
	require.True(t, example.finder.IsOpen())
	typeIn(example.finder, "c") // the fruit: cherry
	example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(example.finder, "n") // the market: North
	example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(example.finder, "2026-01-10")
	example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(example.finder, "2026-01-05")
	assert.False(t, example.finder.Submit(), "To before From")
	assert.Equal(t, "Before From", example.finder.Problem(3))
	for range 2 {
		example.finder.Key(ebiten.KeyBackspace, pixframe.Modifiers{})
	}
	typeIn(example.finder, "20")
	require.True(t, example.finder.Submit())
	for _, index := range example.sales.Shown() {
		cells := example.sales.Rows()[index].Cells
		assert.Equal(t, "cherry", cells[1].Text)
		assert.Equal(t, "North", cells[2].Text)
	}
	assert.NotEmpty(t, example.sales.Shown())
	assert.Contains(t, example.window.Notices.Notice(), "Found")

	example.openFind()
	assert.Equal(t, "cherry", example.finder.Text(0), "starts from what was asked last")
	example.finder.Close()
	example.showAll()
	assert.Len(t, example.sales.Shown(), 2000)
}

func TestExportSales(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	clipboard := &recorder{}
	example, err = newExample(look.Dark, 1, clipboard)
	require.NoError(t, err)
	example.sales.SetFilter("S-00001")
	example.exporter.Open()
	require.True(t, example.finder.Submit())
	assert.Equal(t, []string{"Day,Fruit,Market,Kilos,Price,Sales,Sale\n2026-01-01,apple,North,1.25,2.00,1,S-00001\n"}, clipboard.copies)
	assert.Equal(t, "Copied 1 row as CSV", example.window.Notices.Notice())
}

// The export writes the columns picked, every one at first, and offers the same pick next time.
func TestExportSomeColumns(t *testing.T) {
	clipboard := &recorder{}
	example, err := newExample(look.Dark, 1, clipboard)
	require.NoError(t, err)
	example.sales.SetFilter("S-00001")
	example.exporter.Open()
	assert.Equal(t, form.JoinPicked("Day", "Fruit", "Market", "Kilos", "Price", "Sales", "Sale"), example.finder.Text(2), "every column at first")
	example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(example.finder, " ")
	require.True(t, example.finder.ListOpen())
	for _, step := range []ebiten.Key{ebiten.KeyArrowDown, ebiten.KeyArrowDown, ebiten.KeyArrowDown, ebiten.KeyArrowDown, ebiten.KeyArrowDown} {
		typeIn(example.finder, " ") // leaves out Day, Fruit, Market, Kilos and Price
		example.finder.Key(step, pixframe.Modifiers{})
	}
	example.finder.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	require.False(t, example.finder.ListOpen(), "Enter closes the list")
	require.True(t, example.finder.Submit())
	assert.Equal(t, []string{"Sales,Sale\n1,S-00001\n"}, clipboard.copies)

	example.exporter.Open()
	assert.Equal(t, form.JoinPicked("Sales", "Sale"), example.finder.Text(2), "the pick is kept")
}

func TestNoDetailsOpenAtTheStart(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	for range 3 {
		assert.NoError(t, example.window.Update())
	}
	assert.False(t, example.details.IsOpen(), "the fruit the example picks itself opens nothing")
}

// typeIn types text into the finder's form, as typed.
func typeIn(modal *form.Modal, text string) {
	for _, character := range text {
		modal.Typed(character)
	}
}

// recorder is a clipboard that keeps what was copied, so tests never
// touch the system's.
type recorder struct{ copies []string }

func (clipboard *recorder) Write(value string) error {
	clipboard.copies = append(clipboard.copies, value)
	return nil
}

func (clipboard *recorder) Read() (string, error) { return "", nil }

func TestAFailedExportPasses(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	blocker := filepath.Join(t.TempDir(), "a file")
	require.NoError(t, os.WriteFile(blocker, nil, 0o644))
	example.exporter.Options.Directory = blocker // a folder that is a file
	example.exporter.Open()
	for range 3 {
		example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	}
	example.finder.Key(ebiten.KeyArrowRight, pixframe.Modifiers{}) // to a file
	require.True(t, example.finder.Submit())
	assert.Contains(t, example.window.Notices.Notice(), "Not exported: ")
	assert.Empty(t, example.window.Notices.Problem(), "no problem that stays")
}

func TestChartInPlaceOfTheTable(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.menus.OpenMenu(4, true)
	example.menus.Key(ebiten.KeyEnter, pixframe.Modifiers{}) // Chart, Bars
	require.Equal(t, "chart", example.showing)
	shown := example.sold.Chart()
	assert.Equal(t, chart.Bars, shown.Kind)
	require.Len(t, shown.Series, 4, "a series a market, and their average")
	assert.Equal(t, "Harbour", shown.Series[0].Name)
	total := 0
	for _, series := range shown.Series[:3] {
		assert.False(t, series.Line)
		total += len(series.Points)
	}
	assert.Equal(t, len(example.allSales), total, "every sale shown is charted")
	average := shown.Series[3]
	assert.True(t, average.Line, "the average a line over the bars")
	assert.Len(t, average.Points, total, "every sale its share of it")
	assert.Contains(t, example.beside.Children(), example.sold)
	assert.NotContains(t, example.beside.Children(), example.sales)
	assert.True(t, example.sales.GetWidget().Rect.Empty(), "the table taken out has no place to take keys or the mouse in")

	example.showChart(chart.Lines, false)
	assert.Equal(t, chart.Lines, example.sold.Chart().Kind)
	assert.Len(t, example.sold.Chart().Series, 3, "no average over lines")
	example.showSetup(chart.Setup{Kind: chart.Box, X: "Fruit", Values: []string{"Price"}, Split: "Market"})
	assert.Equal(t, chart.Box, example.sold.Chart().Kind)
	assert.Len(t, example.sold.Chart().Series, 3)
	example.showSetup(chart.Setup{Kind: chart.Donut, X: "Fruit", Values: []string{"Sales"}})
	assert.Len(t, example.sold.Chart().Series, 4, "a slice a fruit")
	example.sold.SetLocation(stdimage.Rect(0, 0, 640, 400)) // no layout runs in a test
	example.sold.Key(ebiten.KeyArrowRight)
	example.sold.Key(ebiten.KeyEnter)
	assert.Equal(t, "Fruit: apple", example.details.Title(), "a slice opens its fruit")
	example.details.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.Len(t, example.beside.Children(), 2, "the chart swaps for the table, not beside it")
	example.showTable()
	assert.Equal(t, "table", example.showing)
	assert.Contains(t, example.beside.Children(), example.sales)
	assert.True(t, example.sold.GetWidget().Rect.Empty())
	require.NoError(t, example.window.Update())
}

func TestShowAsChart(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.sales.Mark(0, true)
	example.charter.Open()
	require.True(t, example.charter.IsOpen(), "the data source's setup opens straight to the chart")
	shown := example.charter.View().Chart()
	assert.Equal(t, chart.StackedBars, shown.Kind)
	assert.Equal(t, "Sales per Market by month", shown.Title)
	require.Len(t, shown.Series, 1, "only the marked sale")
	assert.True(t, example.window.TakesKeys())
	require.NoError(t, example.window.Update())

	example.charter.OpenForm()
	assert.True(t, example.charter.Form().IsOpen())
	require.True(t, example.charter.Form().Submit())
	assert.True(t, example.charter.IsOpen(), "the form goes back to the chart")
	require.NotNil(t, example.charter.Last())
}

func TestChoicesAndColour(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.view.Pick("chart")
	assert.Equal(t, "chart", example.showing, "the switch shows the chart")
	example.showTable()
	assert.Equal(t, "table", example.view.Value(), "the switch follows the menu")

	example.view.Pick("live")
	assert.Equal(t, "live", example.showing, "the switch shows the live graph")
	assert.Contains(t, example.beside.Children(), example.overEvents)
	assert.NotContains(t, example.beside.Children(), example.sales)
	require.NoError(t, example.window.Update())
	// The test lays nothing out: give the graph its place by hand.
	example.events.SetLocation(stdimage.Rect(0, 0, 600, 400))
	example.events.Typed('-')
	assert.Equal(t, 15*time.Minute, example.events.Span())
	example.events.Typed('+')
	example.events.Key(ebiten.KeyArrowLeft)
	paused, _ := example.events.Paused()
	require.True(t, paused)
	assert.True(t, example.window.Escape(), "Escape follows the clock again")
	paused, _ = example.events.Paused()
	assert.False(t, paused)
	example.showTable()
	assert.Equal(t, "table", example.view.Value())
	assert.NotContains(t, example.beside.Children(), example.overEvents)

	example.fruit.Pick("cherry")
	assert.Equal(t, "cherry", example.list.SelectedEntry())
	assert.Equal(t, "Picked: cherry", example.status.Left)
	example.list.SetSelectedEntry("banana")
	example.showPicked()
	assert.Equal(t, "banana", example.fruit.Value(), "the dropdown follows the list")
	example.fruit.Open()
	assert.True(t, example.window.TakesKeys(), "the open list takes the keys")
	example.popup.Close()

	example.openColour()
	assert.True(t, example.colourOpen)
	assert.NotEmpty(t, example.colour.InUse())
	example.colour.Set(3, 0.5)
	assert.Contains(t, example.status.Left, "Colour: ")
	require.NoError(t, example.window.Update())
}

func TestSideTabsAndCard(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	assert.Equal(t, "list", example.sides.Value(), "the list at the start")
	assert.Equal(t, "Fruit", example.sides.Group())

	example.list.SetSelectedEntry("cherry")
	example.showPicked()
	example.sides.Pick("card")
	require.Len(t, example.card.Children(), 1, "one card, for the fruit picked")
	entering := example.card.Children()[0].(*widgets.Entering)
	card := entering.Children()[0].(*widget.Container)
	require.Len(t, card.Children(), 3, "its title, its chips, then how it is counted")
	title := card.Children()[0].(*widget.Container)
	open := title.Children()[1].(*widget.Button)
	open.Click()
	event.ExecuteDeferred() // ebitenui fires a click's handlers later
	assert.Equal(t, 1, example.details.Depth(), "Open shows the fruit's details")

	example.sides.Pick("plants")
	assert.Equal(t, "Garden", example.sides.Group())
	assert.False(t, example.sides.Shown("card"), "the other group's tabs are out of the row")
	require.NoError(t, example.window.Update())

	// Where the fruit goes, as a graph: a click on a step says it.
	example.sides.Pick("trade")
	require.NoError(t, example.window.Update())
	require.Empty(t, example.trade.Problem())
	assert.Len(t, example.trade.Graph().Nodes, 8)
	assert.Len(t, example.trade.Layout().Clusters, 2, "the garden and the markets in boxes")
	example.trade.SetLocation(stdimage.Rect(0, 0, 900, 500))
	example.trade.Fit()
	example.trade.Pick("Sorting")
	example.trade.Key(ebiten.KeyEnter)
	assert.Equal(t, "Trade: Sorting", example.status.Left)

	// A morning at the market, as a sequence diagram.
	example.sides.Pick("market-day")
	require.NoError(t, example.window.Update())
	require.Empty(t, example.marketDay.Problem())
	assert.Len(t, example.marketDay.Diagram().Participants, 3)
	assert.Len(t, example.marketDay.Layout().Bars, 1, "the stall busy with the buyer")

	// The script, code to read: a line picked says what it is in.
	example.sides.Pick("script")
	require.NoError(t, example.window.Update())
	example.script.Pick(12, 12)
	assert.Equal(t, "Script: func Total", example.status.Left)
	to, ok := declared("Basket")
	require.True(t, ok)
	example.script.OnNavigate(code.Name{Text: "Basket"})
	mark, _ := example.script.Marked()
	assert.Equal(t, to, mark, "a name leads to where it is declared")
	example.scriptBack()
	_, marked := example.script.Marked()
	assert.False(t, marked)
	example.scriptForward()
	_, marked = example.script.Marked()
	assert.True(t, marked)
	example.script.OnMarginClick("scales", 10)
	assert.Equal(t, "Script: line 11 is from the scales", example.status.Left)

	// Its last change: what is unchanged folded, each side's lines picked.
	example.sides.Pick("script-changes")
	require.NoError(t, example.window.Update())
	assert.True(t, example.changed.Folded())
	assert.True(t, example.changed.Split())
	assert.Equal(t, 1, example.changed.NextChange(1))
	example.changed.PickOn(diff.Old, 10, 10)
	assert.Equal(t, "\tsum := 0.0", example.changed.PickedText())
	assert.Equal(t, "Script changes: lines 11 to 11 as they were", example.status.Left)
	assert.Len(t, example.changed.Notes(), 3)
	assert.Equal(t, 1, example.changed.NextNote(1))
	assert.Equal(t, 2, example.changed.NextNote(1))
	assert.True(t, example.changed.TakePress(code.Spot{Beside: true, Change: 0}, stdimage.Point{}))
	assert.True(t, example.ticked[0], "the example's own tick box")
	assert.False(t, example.changed.TakePress(code.Spot{Change: 0}, stdimage.Point{}))
	assert.True(t, example.changed.Key(ebiten.KeyRight, false, false))
	assert.False(t, example.ticked[0])
	example.changed.OnMenuAt(code.Spot{Note: "scales"}, stdimage.Point{})
	assert.Equal(t, "Script changes: a right press on the note scales", example.status.Left)

	// The harvest, a report with its numbers as charts.
	example.sides.Pick("harvest")
	require.NoError(t, example.window.Update())
	charts := example.harvest.Charts()
	require.Len(t, charts, 3)
	assert.Equal(t, chart.Pie, charts[0].Chart().Kind)
	monthly := charts[1].Chart()
	assert.Equal(t, chart.Bars, monthly.Kind)
	assert.Equal(t, &chart.Range{Least: 20, Most: 260}, monthly.YRange)
	assert.True(t, monthly.Series[2].Line, "the average over the bars")
	assert.True(t, charts[2].Chart().Horizontal)
	assert.Contains(t, example.harvest.Shown(), "a gantt: not a flowchart, sequence diagram, pie or xychart", "a kind not known, as code")

	// Each tab zooms alone, and says its size.
	example.harvestZoom.Step(2)
	assert.Equal(t, "Harvest 120%", example.window.Notices.Notice())
	assert.InDelta(t, 1.2, example.harvestZoom.Kit().Factor()/example.kit.Factor(), 1e-9)
	assert.Equal(t, 1.0, example.notesZoom.Factor(), "the notes stay")
	require.NoError(t, example.window.Update())
	example.notesZoom.Step(-1)
	assert.Equal(t, "Notes 90%", example.window.Notices.Notice())
}

func TestStripOverTheLiveGraph(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.view.Pick("live")
	assert.Contains(t, example.beside.Children(), example.overEvents, "the graph comes with its strip")
	example.kinds.Pick("bars")
	assert.Equal(t, live.Bars, example.events.Kind())

	example.overEvents.SetLocation(stdimage.Rect(0, 0, 600, 400))
	example.overEvents.Render(ebiten.NewImage(10, 10)) // a container lays out as it draws
	strip := example.overEvents.Children()[1].GetWidget().Rect
	assert.False(t, strip.Empty())
	assert.True(t, example.events.Covered(strip.Min.Add(stdimage.Pt(2, 2))), "the strip has the mouse over it")
	assert.False(t, example.events.Covered(stdimage.Pt(300, 100)), "the graph has the rest")
}

// TestATabShownAgainPicksNothing: a list shown again on its tab is
// built again, and must not say its fruit was picked, or a click on the
// tab would open the fruit's details.
func TestATabShownAgainPicksNothing(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	screen := ebiten.NewImage(800, 500)
	frame := func() {
		assert.NoError(t, example.window.Update())
		example.window.Draw(screen)
	}
	frame()
	picked := 0
	example.list.EntrySelectedEvent.AddHandler(func(any) { picked++ })
	for _, value := range []string{"card", "list", "plants", "list"} {
		example.sides.Pick(value)
		frame()
		frame()
	}
	assert.Zero(t, picked)
}

func TestTotalsFloatOverTheTable(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	require.NoError(t, example.window.Update())
	assert.True(t, example.totals.Shown(), "with the table")
	assert.Contains(t, example.totalsText.Label, "2 000 sales shown")

	example.sales.SetFilter("cherry")
	require.NoError(t, example.window.Update())
	assert.Contains(t, example.totalsText.Label, "500 sales shown", "the totals follow the filter")

	example.sales.SetLocation(stdimage.Rect(200, 40, 800, 460))
	example.window.Layout(800, 500)
	require.NoError(t, example.window.Update())
	require.True(t, example.totals.Placed(), "put at the table once it has its place")
	at := example.totals.Rect()
	assert.True(t, at.In(stdimage.Rect(200, 40, 800, 460)), "over the table: %v", at)
	assert.True(t, example.window.Covered(at.Min.Add(stdimage.Pt(2, 2))))
	assert.Equal(t, pixframe.CursorResizeCornerRight, example.window.CursorAt(at.Max.Sub(stdimage.Pt(2, 2))), "its corner resizes it")

	example.view.Pick("chart")
	assert.False(t, example.totals.Shown(), "the chart has no use for them")
	example.showTable()
	assert.True(t, example.totals.Shown())
	example.totals.SetPutAway(true)
	assert.True(t, example.totalsLeft.PutAway, "kept, as an app keeps it in its settings")
	require.Len(t, example.dock.Chips(), 1)
	assert.Contains(t, example.dock.Chips()[0].Text().Label, "Totals · ", "put away, it still says what was sold")
	assert.Contains(t, example.dock.Chips()[0].Text().Label, " sold")
	example.view.Pick("chart")
	assert.Empty(t, example.dock.Chips(), "with the table gone, its chip goes too")
	example.showTable()
	assert.Len(t, example.dock.Chips(), 1)
}

func TestAppleIcon(t *testing.T) {
	icon := appleIcon()
	assert.Equal(t, iconSize, icon.Bounds().Dx())
	_, _, _, corner := icon.At(2, 2).RGBA()
	assert.Zero(t, corner, "clear round the apple")
	red, green, _, middle := icon.At(150, 170).RGBA()
	assert.Equal(t, uint32(0xffff), middle, "the body is solid")
	assert.Greater(t, red, green, "and red")
	_, leafGreen, _, _ := icon.At(172, 58).RGBA()
	assert.Greater(t, leafGreen, red/2, "with a green leaf")
	assert.Len(t, pixframe.IconSizes(icon), 7, "every size up to its own")
}

// Export's File field browses, over the form, and a folder is picked from the File menu.
func TestFilesDialog(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.exporter.Open()
	for range 4 {
		example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	}
	example.finder.Key(ebiten.KeyO, pixframe.Modifiers{Control: true})
	require.True(t, example.picker.IsOpen())
	assert.Equal(t, "sales", example.picker.Field())
	assert.True(t, example.finder.IsOpen(), "the form waits under it")
	example.picker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Contains(t, example.finder.Text(4), "sales", "the path goes in the field")
	example.finder.Close()

	example.pickFolder()
	require.True(t, example.picker.IsOpen())
	folder := example.picker.Folder()
	example.picker.Key(ebiten.KeyEnter, pixframe.Modifiers{Control: true})
	assert.Equal(t, "Picked "+folder, example.window.Notices.Notice())
}

// The notes mark the title while unsaved, ask before quitting or opening
// over them, and are saved and opened again from the recent files.
func TestNotes(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	assert.Equal(t, "pixframe example", example.window.Title())
	example.notes.SetText("buy apples")
	assert.Equal(t, pixframe.UnsavedMark+"pixframe example", example.window.Title())

	example.window.Quit()
	require.NoError(t, example.window.Update())
	require.NotNil(t, example.window.Asking(), "quitting asks")
	assert.Equal(t, "Notes has changes that are not saved. Quitting now loses them.", example.window.Asking().Text)
	example.window.Answer(false)

	path := filepath.Join(t.TempDir(), "list")
	example.saveNotes()
	require.True(t, example.picker.IsOpen(), "no file yet: it asks where")
	example.picker.Go(filepath.Dir(path))
	example.picker.Key(ebiten.KeyA, pixframe.Modifiers{Control: true})
	for _, character := range "list" {
		example.picker.Typed(character)
	}
	example.picker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	data, err := os.ReadFile(path + ".txt")
	require.NoError(t, err)
	assert.Equal(t, "buy apples", string(data))
	assert.Equal(t, "pixframe example — list.txt", example.window.Title())
	assert.Equal(t, []string{path + ".txt"}, example.recent.Paths())

	example.newNotes()
	assert.Nil(t, example.window.Asking(), "saved: nothing to ask")
	assert.Empty(t, example.notes.GetText())
	example.notes.SetText("pears")
	example.openRecent(path + ".txt")
	require.NotNil(t, example.window.Asking(), "opening over unsaved notes asks")
	example.window.Answer(true)
	assert.Equal(t, "buy apples", example.notes.GetText())
	assert.Equal(t, "pixframe example — list.txt", example.window.Title())

	require.NoError(t, os.Remove(path+".txt"))
	example.loadNotes(path + ".txt")
	assert.Empty(t, example.recent.Paths(), "a file that can't be read leaves the recent files")
	assert.Contains(t, example.window.Notices.Notice(), "Not opened")
}

// The notes are as wide as their page, so a line wraps at its edge, not
// every few characters.
func TestNotesFillTheirPage(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.sides.Show("notes")
	example.window.Layout(1200, 800)
	screen := ebiten.NewImage(1200, 800)
	example.window.UI.Update()
	example.window.Draw(screen)
	assert.Greater(t, example.notes.GetWidget().Rect.Dx(), 150)
	example.notes.Text().Type("a line that fits")
	assert.Len(t, example.notes.Text().Rows(), 1)
}

// The side pane has a title, a count and an About action; the garden is
// in sections of property rows.
func TestSidePane(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	assert.Equal(t, "Market", example.side.Title())
	assert.Equal(t, "4 fruit", example.side.Count())
	require.Len(t, example.side.Actions(), 1)
	example.side.Actions()[0].Click()
	event.ExecuteDeferred()
	assert.True(t, example.aboutOpen, "About opens the page about the fruit")
	assert.NotNil(t, example.side.Footer())
}

// The shop's settings are a sheet in the table's place; changed, they are
// asked about on quitting until saved.
func TestShopSheet(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.put("shop")
	assert.Equal(t, "shop", example.view.Value())
	example.shop.Mark("Open")
	example.shop.Activate()
	assert.Equal(t, "Shop: Open is false", example.status.Left)
	assert.False(t, example.shopSettings.Open, "written back to its struct")
	assert.Equal(t, []string{"Shop settings"}, example.unsaved())
	assert.Equal(t, pixframe.UnsavedMark+"pixframe example", example.window.Title())
	example.saveShop()
	assert.Empty(t, example.unsaved())
	assert.Equal(t, "Saved the shop settings", example.window.Notices.Notice())
	example.put("table")
}

// A change to the shop's settings is a step: undone, the settings and the
// sheet are as before, and as saved.
func TestShopUndo(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.shop.Mark("Open")
	example.shop.Activate()
	example.shop.Add("Markets")
	require.Len(t, example.shopSettings.Markets, 3)
	assert.Equal(t, "Change Markets", example.shopHistory.UndoName())

	example.shopHistory.Undo()
	assert.Len(t, example.shopSettings.Markets, 2)
	assert.Equal(t, "Markets", example.shop.Marked(), "what was undone is marked")
	assert.False(t, example.shopSettings.Open, "the step before stays")
	example.shopHistory.Undo()
	assert.True(t, example.shopSettings.Open)
	value, _ := example.shop.Value("Open")
	assert.Equal(t, sheet.Yes, value)
	assert.Empty(t, example.unsaved())

	example.shopHistory.Redo()
	example.shopHistory.Redo()
	assert.Len(t, example.shopSettings.Markets, 3)
	assert.Equal(t, []string{"Shop settings"}, example.unsaved())

	example.shop.Focus(true)
	assert.True(t, example.window.TakesKeys())
	assert.False(t, example.typing(), "a marked row types nothing")
	example.shop.Mark("Name")
	example.shop.Activate()
	assert.True(t, example.typing(), "an open field does")
}

// The shop's markets are a list: one added is unsaved work.
func TestShopMarkets(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.shop.Add("Markets")
	assert.Equal(t, "Shop: Markets is 3", example.status.Left)
	assert.Equal(t, []string{"Shop settings"}, example.unsaved())
	example.shop.Mark("Markets.0.City")
	value, _ := example.shop.Value("Markets.0.City")
	assert.Equal(t, "Aarhus", value)
	assert.True(t, example.shop.IsOpen("Markets.0"))
}

// The shop's VAT inherits from the country until overridden.
func TestShopInherits(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.shop.Override("VAT")
	assert.Equal(t, "VAT", example.shop.Editing())
	assert.Equal(t, "25", example.shop.Field())
	example.shop.Mark("Sign")
	example.shop.Activate()
	assert.Equal(t, "Sign", example.shop.Picking())
	assert.NotNil(t, example.window.TopOverlay())
	example.shop.Escape()
}

// TestUndockedSalesAskTheApp opens the sales in a window of their own, in
// this process: the window asks the app for the rows, and shows them with
// the filter they had.
func TestUndockedSalesAskTheApp(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	loop := undock.NewLoop(undockKinds(), serveOptions, &recorder{})
	example.undocks.UseLoop(loop)
	example.sales.SetFilter("banana")

	example.undockSales()
	assert.Contains(t, example.window.Notices.Notice(), "Opening Sales · ")
	viewer, err := loop.Next()
	require.NoError(t, err)
	sales, ok := viewer.Content().(*table.Table)
	require.True(t, ok, "the window shows a table")
	assert.Empty(t, sales.Rows(), "until the app answers")

	require.Eventually(t, func() bool {
		assert.NoError(t, example.window.Update())
		assert.NoError(t, viewer.Window.Update())
		return len(sales.Rows()) > 0
	}, 2*time.Second, time.Millisecond)
	assert.Len(t, sales.Rows(), len(example.allSales))
	assert.Equal(t, "banana", sales.Filter())
	assert.Contains(t, viewer.Status.Left, "2000 sales")
	assert.Equal(t, 1, example.undocks.Windows())
}

// TestUndockedSnapshots opens a copy of the sales, the sales as a chart,
// and the chart shown, each in a window of its own in this process. Links
// in them are the app's to answer.
func TestUndockedSnapshots(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	loop := undock.NewLoop(undockKinds(), serveOptions, &recorder{})
	example.undocks.UseLoop(loop)
	example.sales.SetFilter("cherry")

	example.undockCopy()
	viewer, err := loop.Next()
	require.NoError(t, err)
	sales, ok := viewer.Content().(*table.Table)
	require.True(t, ok)
	assert.Equal(t, example.sales.Shown(), sales.Shown(), "the rows as the app shows them")
	sales.OnLink(detail.Link{Kind: "fruit", ID: "cherry"})
	require.Eventually(t, func() bool {
		assert.NoError(t, example.window.Update())
		assert.NoError(t, viewer.Window.Update())
		return viewer.Window.TopOverlay() != nil
	}, 2*time.Second, time.Millisecond, "the app answers the link, and the window shows it")

	example.undockAsChart()
	asChart, err := loop.Next()
	require.NoError(t, err)
	assert.NotNil(t, asChart.Window.TopOverlay(), "the chart over the table")

	example.undockChart()
	assert.Equal(t, "Show a chart first: Chart, then one of its kinds", example.window.Notices.Notice())
	example.showChart(chart.Bars, false)
	example.undockChart()
	charted, err := loop.Next()
	require.NoError(t, err)
	view, ok := charted.Content().(*chart.View)
	require.True(t, ok)
	assert.Equal(t, "12 sold", view.Chart().Format(12), "the example's format, by its name")
	assert.Equal(t, 3, example.undocks.Windows())
}

// TestUndockedWindowsFollowAndClose switches the theme, which an undocked
// window follows, and closes the undocked windows from the app.
func TestUndockedWindowsFollowAndClose(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	loop := undock.NewLoop(undockKinds(), serveOptions, &recorder{})
	example.undocks.UseLoop(loop)
	example.undockCopy()
	viewer, err := loop.Next()
	require.NoError(t, err)

	example.switchTheme()
	assert.Equal(t, "Theme: light", example.window.Notices.Notice())
	assert.Equal(t, look.Format(look.Light.Background), look.Format(example.theme.Background))
	require.Eventually(t, func() bool {
		assert.NoError(t, example.window.Update())
		assert.NoError(t, viewer.Window.Update())
		return look.Format(viewer.Kit.Theme.Background) == look.Format(look.Light.Background)
	}, 2*time.Second, time.Millisecond, "the undocked window follows")

	example.undocks.CloseAll()
	assert.Equal(t, 0, example.undocks.Windows())
	require.Eventually(t, func() bool {
		return viewer.Window.Update() == ebiten.Termination
	}, 2*time.Second, time.Millisecond)
}

// TestTheTurningApple streams the apple to a window of the example's
// own, whose buttons pause it and turn it the other way, and whose status
// line follows the turns.
func TestTheTurningApple(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	loop := undock.NewLoop(undockKinds(), serveOptions, &recorder{})
	example.undocks.UseLoop(loop)

	example.streamApple()
	viewer, err := loop.Next()
	require.NoError(t, err)
	require.NotNil(t, example.turning)
	content, ok := viewer.Content().(*widget.Container)
	require.True(t, ok, "the frames and the controls")
	controls := content.Children()[1].(*widget.Container).Children()
	pause, reverse := controls[0].(*widget.Button), controls[1].(*widget.Button)

	require.NoError(t, example.window.Update())
	assert.InDelta(t, 0.03, example.turning.angle, 0.0001, "a step a tick")
	assert.Equal(t, uint64(1), example.turning.stream.Tag, "each frame tagged with its turn")
	assert.Contains(t, example.turning.pixels, byte(0xff), "the apple is drawn")
	require.NoError(t, viewer.Window.Update())
	assert.Equal(t, "Turn 1", viewer.Status.Left, "from the frame's tag")

	example.streamApple()
	assert.Equal(t, "The apple is turning already", example.window.Notices.Notice())
	example.turning.stream.OnClick(stdimage.Pt(64, 64))
	assert.Equal(t, "Clicked the apple at 64, 64", example.window.Notices.Notice())

	pause.Click()
	event.ExecuteDeferred()
	require.Eventually(t, func() bool {
		assert.NoError(t, example.window.Update())
		assert.NoError(t, viewer.Window.Update())
		return pause.Text().Label == "Play"
	}, 2*time.Second, time.Millisecond, "the app pauses, and says so")
	angle := example.turning.angle
	require.NoError(t, example.window.Update())
	assert.Equal(t, angle, example.turning.angle, "paused")

	reverse.Click()
	event.ExecuteDeferred()
	require.Eventually(t, func() bool {
		assert.NoError(t, example.window.Update())
		assert.NoError(t, viewer.Window.Update())
		return example.turning.step < 0
	}, 2*time.Second, time.Millisecond, "the other way")

	example.turning.stream.Close()
	require.NoError(t, example.window.Update())
	assert.Nil(t, example.turning, "a stream closed is let go")
}

// TestCrashOnPurpose runs View → Crash on purpose in a guarded window: the
// crash screen goes up in place of the app, naming the report.
func TestCrashOnPurpose(t *testing.T) {
	var stderr bytes.Buffer
	t.Cleanup(crash.Isolate(t.TempDir(), &stderr))
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.window.GuardCrashes()
	var run func()
	for _, bar := range example.menuList() {
		for _, item := range bar.Items {
			if bar.Name == "&View" && item.Name == "Crash on purpose" {
				run = item.Run
			}
		}
	}
	require.NotNil(t, run, "the View menu has it")
	example.window.OnUpdate = func(bool) { run() }

	require.NoError(t, example.window.Update())
	require.NoError(t, example.window.Update())
	require.True(t, example.window.Crashed())
	assert.Contains(t, example.window.CrashLines()[2], "crashed on purpose, from the View menu")
	assert.Contains(t, example.window.CrashLines()[4], "The report is in ")
}

// TestTheWholeExampleFollowsTheScale sets the example's scale to twice
// what it was built at, as a monitor of twice the density would: the
// window, its bars and its content grow to about twice their size, and
// the menu toggles following.
func TestTheWholeExampleFollowsTheScale(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	root := example.window.UI.Container
	width, height := root.PreferredSize()
	_, menuHeight := example.menus.PreferredSize()
	_, statusHeight := example.status.PreferredSize()
	require.True(t, example.window.Following(), "on by default")

	example.scaling.Set(2)
	widgets.RelayoutUI(example.window.UI)
	grownWidth, grownHeight := root.PreferredSize()
	assert.InDelta(t, 2, float64(grownWidth)/float64(width), 0.35, "the window's content, wider")
	assert.InDelta(t, 2, float64(grownHeight)/float64(height), 0.35, "and taller")
	_, grownMenuHeight := example.menus.PreferredSize()
	assert.InDelta(t, 2, float64(grownMenuHeight)/float64(menuHeight), 0.35, "the menu bar")
	_, grownStatusHeight := example.status.PreferredSize()
	assert.InDelta(t, 2, float64(grownStatusHeight)/float64(statusHeight), 0.35, "the status bar")

	example.toggleFollowing()
	assert.False(t, example.window.Following())
	assert.Equal(t, "The scale stays at 2", example.window.Notices.Notice())
	example.toggleFollowing()
	assert.True(t, example.window.Following())
}

// TestTheCommandLineFindsWhatTheMenusDo: the command line lists the menus'
// actions, and runs the one found.
func TestTheCommandLineFindsWhatTheMenusDo(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.commands.Open()
	require.True(t, example.commands.IsOpen())
	require.NotNil(t, example.window.TopOverlay())
	example.commands.SetQuery("alert")
	require.NoError(t, example.window.Update())
	assert.Equal(t, "Alert", example.commands.Selected())
	example.commands.RunSelected()
	assert.False(t, example.commands.IsOpen())
	assert.True(t, example.status.Alert)
}

// TestTheCommandLineFindsFruitAndMovesIt: a fruit typed is found in its
// own section and picked; then a basket is picked for it, a new one by
// the name typed.
func TestTheCommandLineFindsFruitAndMovesIt(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	line := example.commands
	line.Open()
	line.SetQuery("damson")
	assert.Equal(t, "damson", line.Selected())
	line.RunSelected()
	assert.Equal(t, "damson", example.list.SelectedEntry())

	line.Open()
	line.SetQuery("move the fruit")
	assert.Equal(t, "Move the fruit picked to a basket…", line.Selected())
	line.RunSelected()
	require.NotNil(t, line.Picking(), "it asks for a basket")
	assert.Equal(t, "Move the damson to…", line.Picking().Heading)
	line.SetQuery("Top shelf")
	assert.Equal(t, "New basket: Top shelf", line.Selected())
	line.RunSelected()
	assert.False(t, line.IsOpen())
	assert.Equal(t, "Top shelf", example.baskets["damson"])
	assert.Equal(t, "The damson is in the Top shelf", example.window.Notices.Notice())

	line.Open()
	line.SetQuery("")
	assert.Equal(t, "Move the fruit picked to a basket…", line.Selected(), "the last run first")
	line.Close()
	line.Open()
	line.SetQuery("dam")
	assert.Equal(t, "damson", line.Selected(), "the fruit run is recent, recalled from its source")
	line.SetQuery("Fruit: ")
	assert.Empty(t, line.Selected(), "not the Fruit submenu too")
}

// The Dates menu asks for a day and says which was picked; a delivery day
// is a weekday from today, and opens on the last one picked.
func TestPickADate(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.pickDate()
	require.True(t, example.datePicker.IsOpen())
	assert.Equal(t, example.datePicker.Cursor(), datepicker.Today(), "it opens on today")
	example.datePicker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.False(t, example.datePicker.IsOpen())
	assert.Equal(t, "Picked "+datepicker.Today().Words(), example.window.Notices.Notice())

	example.pickDelivery()
	require.True(t, example.datePicker.IsOpen())
	options := example.datePicker.Options()
	assert.False(t, options.Allowed(datepicker.Today().AddDays(-1)), "not before today")
	assert.True(t, options.WeekNumbers)
	for example.datePicker.Problem() == "" && example.datePicker.IsOpen() {
		example.datePicker.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
		if !options.Allowed(example.datePicker.Cursor()) {
			continue
		}
		example.datePicker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	}
	require.False(t, example.delivery.IsZero())
	assert.NotContains(t, []datepicker.Weekday{datepicker.Saturday, datepicker.Sunday}, example.delivery.Weekday())
	assert.Equal(t, "Delivery on "+example.delivery.Words(), example.window.Notices.Notice())

	example.pickDelivery()
	assert.Equal(t, example.delivery, example.datePicker.Cursor(), "it opens on the last day picked")
	example.datePicker.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.False(t, example.datePicker.IsOpen())
}

// A holiday is a range, confirmed, and opens on the one picked last;
// market days are a set.
func TestPickARangeAndDays(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	picker := example.datePicker
	example.pickHoliday()
	require.True(t, picker.IsOpen())
	first := picker.Cursor()
	picker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	picker.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	picker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	picker.Key(ebiten.KeyEnter, pixframe.Modifiers{Control: true})
	assert.False(t, picker.IsOpen())
	assert.Equal(t, [2]datepicker.Date{first, first.AddDays(7)}, example.holiday)
	assert.Equal(t, "Holiday: "+datepicker.RangeWords(first, first.AddDays(7)), example.window.Notices.Notice())

	example.pickHoliday()
	from, to := picker.Range()
	assert.Equal(t, first, from, "it opens on the holiday picked")
	assert.Equal(t, first.AddDays(7), to)
	picker.Key(ebiten.KeyEscape, pixframe.Modifiers{})

	example.pickMarketDays()
	monday := datepicker.Today()
	for monday.Weekday() != datepicker.Monday {
		monday = monday.AddDays(1)
	}
	picker.Pick(monday)
	picker.Pick(monday.AddDays(2))
	picker.Pick(monday.AddDays(-1))
	assert.Equal(t, "Sundays can't be picked", picker.Problem())
	picker.Confirm()
	assert.Equal(t, []datepicker.Date{monday, monday.AddDays(2)}, example.marketDays)
	assert.Equal(t, "2 market days", example.window.Notices.Notice())
}

// The Planted row's button opens the picker beneath it, on the day shown;
// a day picked becomes the button's text, and a press outside cancels.
func TestPlantedBeneathItsButton(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.sides.Show("plants")
	example.window.Layout(1200, 800)
	example.window.UI.Update()
	example.window.Draw(ebiten.NewImage(1200, 800))
	button := example.plantedButton
	require.False(t, button.GetWidget().Rect.Empty(), "the button is laid out")
	assert.Equal(t, "21 Mar 2026 ▼", button.Text().Label)

	example.pickPlanted()
	picker := example.datePicker
	require.True(t, picker.IsOpen())
	assert.True(t, picker.Beneath())
	assert.Equal(t, datepicker.On(2026, time.March, 21), picker.Cursor())
	picker.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	picker.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, datepicker.On(2026, time.March, 22), example.planted)
	assert.Equal(t, "22 Mar 2026 ▼", button.Text().Label)
	assert.Equal(t, "Planted on Sunday 22 March 2026", example.window.Notices.Notice())

	example.pickPlanted()
	picker.Pointer(stdimage.Pt(-50, -50), true, false)
	assert.False(t, picker.IsOpen(), "a press outside cancels")
	assert.Equal(t, datepicker.On(2026, time.March, 22), example.planted)
}

// The market plan's range and days fields open their calendars, and the
// Shop sheet's Opened row opens its own.
func TestCalendarsInFormsAndSheets(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.planMarket()
	require.True(t, example.finder.IsOpen())
	picker := example.finder.DatePicker()
	example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	example.finder.Key(ebiten.KeyArrowDown, pixframe.Modifiers{Alt: true})
	require.True(t, picker.IsOpen())
	assert.Equal(t, datepicker.Range, picker.Options().Mode)
	first := datepicker.On(2027, time.May, 1)
	picker.Pick(first)
	picker.Pick(first.AddDays(30))
	picker.Confirm()
	example.finder.Key(ebiten.KeyTab, pixframe.Modifiers{})
	example.finder.OpenCalendar(2)
	require.True(t, picker.IsOpen())
	assert.Equal(t, datepicker.Multiple, picker.Options().Mode)
	picker.Pick(datepicker.On(2027, time.May, 3))
	picker.Pick(datepicker.On(2027, time.May, 5))
	picker.Confirm()
	example.finder.Submit()
	assert.Equal(t, "North: 1 – 31 May 2027 · 31 days, 2 stall days", example.window.Notices.Notice())

	example.shop.OpenCalendar("Opened")
	require.True(t, example.shop.Calendar().IsOpen(), "the shop's Opened row has a calendar")
	example.shop.Calendar().Close()
}

// The menus show as a tree in the table's place: a menu's items are made
// when it opens, and an action activated runs.
func TestMenusAsATree(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.put("menus")
	assert.Equal(t, "menus", example.view.Value())
	roots := example.menuTree.Rows()
	require.Len(t, roots, len(example.menuList()))
	assert.Equal(t, "View", roots[2].Cells[0].Text)
	assert.True(t, roots[2].Lazy, "made when opened")

	alert := example.menuTree.Find([]string{"View", "Alert"})
	require.NotNil(t, alert)
	example.menuTree.SetCursor(alert)
	assert.True(t, example.menuTree.Opened(roots[2]))
	assert.Equal(t, alert, example.menuTree.Cursor())
	example.menuTree.OnActivate(alert)
	assert.True(t, example.status.Alert, "the action ran")

	save := example.menuTree.Find([]string{"File", "Save notes"})
	require.NotNil(t, save)
	assert.Equal(t, "ctrl+s", save.Cells[1].Text)
	assert.Equal(t, "●", save.Sign, "an action with a key is marked")
	recent := example.menuTree.Find([]string{"File", "Open recent"})
	require.NotNil(t, recent)
	assert.True(t, recent.Opens())
	example.put("table")
}

// The example's own image opens in the browser, in the table's place,
// and the status bar says what it is.
func TestBrowseTheExamplesImage(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.browseImage()
	assert.Equal(t, "image", example.view.Value())
	deadline := time.Now().Add(10 * time.Second)
	for example.images.Loading() {
		require.True(t, time.Now().Before(deadline), "still opening")
		require.NoError(t, example.window.Update())
		time.Sleep(time.Millisecond)
	}
	require.NotNil(t, example.images.Image())
	assert.Len(t, example.images.Image().Layers, 3)
	assert.Contains(t, example.status.Left, "fruit-shop:1.0")
	example.images.PickLayer(2)
	settings := example.images.FilesTree().Find([]string{"shop", "settings.toml"})
	require.NotNil(t, settings)
	assert.Equal(t, "~", settings.Sign)
	assert.NotNil(t, example.menuTree.Find([]string{"View", "Image", "Image details"}))
	assert.NotNil(t, example.menuTree.Find([]string{"View", "Image", "Open from Docker…"}))
	assert.Same(t, example.commands, example.images.Commands, "the local images are picked in the command line")
	example.images.Close()
	example.put("table")
}

// A file of the example's image shows in the viewer, over the browser,
// and Save as opens the files dialog over it.
func TestViewAFileOfTheImage(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	example.browseImage()
	deadline := time.Now().Add(10 * time.Second)
	for example.images.Busy() {
		require.True(t, time.Now().Before(deadline), "still opening")
		require.NoError(t, example.window.Update())
		time.Sleep(time.Millisecond)
	}
	csv := example.images.FilesTree().Find([]string{"shop", "fruit.csv"})
	require.NotNil(t, csv)
	example.images.FilesTree().SetCursor(csv)
	example.images.ViewFile()
	for example.images.Busy() {
		require.True(t, time.Now().Before(deadline), "still reading")
		require.NoError(t, example.window.Update())
		time.Sleep(time.Millisecond)
	}
	require.True(t, example.images.IsViewing())
	assert.Equal(t, "name,price", example.images.Viewed()[0])
	example.images.SaveFile()
	assert.True(t, example.picker.IsOpen())
	example.picker.Close()
	example.images.Close()
	example.put("table")
}

func TestScriptsAsFiles(t *testing.T) {
	example, err := newExample(look.Dark, 1, &recorder{})
	require.NoError(t, err)
	require.Eventually(t, func() bool {
		require.NoError(t, example.window.Update())
		return example.scripts.Files.Has("scripts/old.go")
	}, 5*time.Second, time.Millisecond)
	assert.True(t, example.scripts.Show("scripts/count/harvest.go"))
	assert.Positive(t, example.scripts.View.Changes())
	assert.Equal(t, "All scripts: scripts/count/harvest.go", example.status.Left)
}
