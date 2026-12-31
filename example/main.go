// Command example is the smallest app on the framework: a window in the
// house style, with a menu bar and a status bar, tabs in groups beside,
// a list, a card and chips, a button that counts, a segmented switch, a
// dropdown, a colour picker, an overlay, a table of sales and a chart of
// them, a live graph of made-up visits with a strip over it, a panel of
// totals floating over the table and put away in a dock, sales undocked
// into a window of their own, and work that blocks the window. It shows how an app starts, and building it
// shows the framework stands alone.
package main

import (
	"context"
	"fmt"
	stdimage "image"
	"image/color"
	"log"
	"math"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/clip"
	"github.com/wolfgarnet/pixframe/code"
	codebrowser "github.com/wolfgarnet/pixframe/code/browser"
	"github.com/wolfgarnet/pixframe/columns"
	"github.com/wolfgarnet/pixframe/command"
	"github.com/wolfgarnet/pixframe/crash"
	"github.com/wolfgarnet/pixframe/datepicker"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/dropdown"
	"github.com/wolfgarnet/pixframe/export"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/filter"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/graph"
	"github.com/wolfgarnet/pixframe/help"
	"github.com/wolfgarnet/pixframe/history"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/imagefs/browser"
	"github.com/wolfgarnet/pixframe/keys"
	"github.com/wolfgarnet/pixframe/live"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/markdown/document"
	"github.com/wolfgarnet/pixframe/menu"
	"github.com/wolfgarnet/pixframe/panel"
	"github.com/wolfgarnet/pixframe/sequence"
	"github.com/wolfgarnet/pixframe/sequence/mermaid"
	"github.com/wolfgarnet/pixframe/sheet"
	"github.com/wolfgarnet/pixframe/status"
	"github.com/wolfgarnet/pixframe/syntax"
	"github.com/wolfgarnet/pixframe/syntax/units"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/textedit/editor"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/undock"
	"github.com/wolfgarnet/pixframe/widgets"
)

func main() {
	// First: a viewer runs this binary too, and must not start the app.
	if undock.Serve(undockKinds(), serveOptions) {
		return
	}
	example, err := newExample(look.Dark, ebiten.Monitor().DeviceScaleFactor(), clip.Open())
	if err != nil {
		log.Fatal(err)
	}
	// A crash puts up the crash screen, its report kept with the user's
	// cache; with no cache, the report goes to stderr.
	if cache, err := os.UserCacheDir(); err == nil {
		crash.SetDirectory(filepath.Join(cache, "pixframe-example", "crashes"))
	}
	example.window.GuardCrashes()
	ebiten.SetWindowSize(800, 500)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	pixframe.SetIcon(appleIcon())
	// The class is what a Linux desktop matches the window to its
	// launcher by: without one, every ebiten app shares one.
	if err := ebiten.RunGameWithOptions(example.window, &ebiten.RunGameOptions{X11ClassName: "pixframe-example"}); err != nil {
		log.Fatal(err)
	}
}

// example is the app: a list of fruit on the left, and beside it buttons
// to count, to open an overlay about the fruit picked, and to work.
type example struct {
	window *pixframe.Window
	theme  look.Theme
	list   *widget.List
	count  *widget.Text
	menus  *menu.Bar
	status *status.Bar
	help   *help.Page
	// commands is the command line: Shift Shift or Ctrl+P.
	commands *command.Line
	// baskets are the basket each fruit was moved to, from the command
	// line.
	baskets map[string]string
	details *detail.Stack
	sales   *table.Table
	// seller is the seller the sales are filtered by, "" for none.
	seller string
	// sold charts the sales shown, and events graphs events as they
	// come, each in place of the table; showing says which is shown,
	// and beside holds it.
	sold *chart.View
	// menuTree shows the menus as a tree.
	menuTree *tree.Tree
	// images browses a container image: the example's own.
	images  *browser.Browser
	events  *live.View
	showing string
	beside  *widget.Container
	// overEvents is the live graph with a strip over it, and kinds the
	// strip's switch of how it draws.
	overEvents *widget.Container
	kinds      *widgets.Segmented
	// sides are the side pane's tabs, in groups; card shows the fruit
	// picked on one of them.
	sides *widgets.Tabs
	card  *widget.Container
	// trade is where the fruit goes, from the garden to the buyers, as a
	// graph on its own tab beside the garden's.
	trade *graph.View
	// marketDay is a morning at the market, as a sequence diagram.
	marketDay *sequence.View
	// harvest is the season's harvest as a Markdown report, its numbers
	// drawn as charts from Mermaid.
	harvest *document.Document
	// script is how the garden counts its harvest, as code to read.
	script *code.View
	// scriptZoom zooms it, and trail is where its reader has been.
	scriptZoom *widgets.Zoom
	trail      code.Trail[code.Place]
	// changed is what the script's last change did.
	changed *code.View
	// scripts are all the scripts and what was last changed in them, as files.
	scripts *codebrowser.Browser
	// ticked are the changes ticked off in it.
	ticked map[int]bool
	// notesZoom and harvestZoom zoom the Notes and Harvest tabs' text,
	// each alone, by Ctrl+wheel and Ctrl+= − 0 over it; notesPage is
	// the Notes tab's page, for where the mouse is.
	notesZoom, harvestZoom *widgets.Zoom
	notesPage              *widget.Container
	kit                    widgets.Kit
	// totals floats over the table with the sums of the sales shown;
	// totalsText says them, and totalsOf what they were last made from.
	totals     *panel.Panel
	totalsText *widget.Text
	totalsOf   []int
	// soldShown is what the sales shown sold, for the totals' chip when
	// they are put away in dock, along the bottom of the right side.
	soldShown float64
	dock      *panel.Dock
	// totalsLeft is how the user left the totals: an app keeps it in its
	// settings and gives it to Restore at the next start.
	totalsLeft panel.State
	// allSales are every sale; the table shows those found.
	allSales []table.Row
	finder   *form.Modal
	exporter *export.Dialog
	picker   *files.Dialog
	// columnPicker asks which of the sales' columns show; the example
	// only says what was picked.
	columnPicker *columns.Dialog
	// datePicker asks for a day, a range or days; delivery, holiday and
	// marketDays are what was picked last, which it opens on next time.
	datePicker *datepicker.Picker
	delivery   datepicker.Date
	holiday    [2]datepicker.Date
	marketDays []datepicker.Date
	// planted is when the plants went in, picked beneath plantedButton in
	// the side pane's Care section.
	planted       datepicker.Date
	plantedButton *widget.Button
	// shop is the shop's settings, a sheet shown in the table's place,
	// made from shopSettings and writing to them.
	shop         *sheet.Sheet
	shopSettings shopSettings
	// shopHistory undoes and redoes changes to the shop's settings, and
	// shopKept is the settings as they were after the last.
	shopHistory history.History
	shopKept    shopSettings
	// side is the side pane: the fruit and the garden in tabs.
	side *widgets.SidePane
	// notes are written in the Notes tab and kept in notesPath; notesSaved
	// is what the file holds, and recent the files opened or saved.
	notes      *editor.Editor
	notesPath  string
	notesSaved string
	recent     files.Recent
	// charter shows the sales shown, or marked, as a chart over the window.
	charter *chart.Dialog
	// lastFind is what was asked last, so Find starts from it.
	lastFind form.Values
	presses  int
	// about is the overlay, open while aboutOpen.
	about     *ebitenui.UI
	aboutText *widget.Text
	aboutOpen bool
	// view switches the table and the chart; fruit picks a fruit, as the
	// list does; colour picks a colour in a modal, open while colourOpen.
	view  *widgets.Segmented
	popup *dropdown.Popup
	// context is the sales' context menu, a right click on a sale's row.
	context    *menu.Popup
	fruit      *dropdown.Dropdown
	colour     *widgets.ColourPicker
	colourUI   *ebitenui.UI
	colourOpen bool
	// working delivers the work's result; block is the window waiting
	// for it, and cancel stops it.
	working chan string
	block   *pixframe.Block
	cancel  context.CancelFunc
	// undocks opens the sales in windows of their own, and answers them.
	undocks *undock.Host
	// palette is the colours theme reads: switching it switches the
	// window's, and the undocked windows follow.
	palette *look.Theme
	// scaling is the scale, following the monitor's density while View →
	// Follow the monitor's density is ticked.
	scaling *widgets.Scaling
	// turning is the apple streamed to a window of its own, when it is.
	turning *turning
}

// newExample builds the window from a theme, at a scale, copying to and
// pasting from a clipboard: the system's, or a test's.
func newExample(palette look.Theme, scale float64, clipboard widgets.Clipboard) (*example, error) {
	result := &example{}
	// A live theme, so widgets follow if the palette changes in place.
	result.theme = look.Live(&palette)
	result.palette = &palette

	// Text in Go's proportional face; what lines up by characters (the
	// table, typed fields, keys) stays in Go Mono, the kit's fallback.
	// The scale follows the monitor's density, the face made again at it.
	if _, err := regularFace(scale); err != nil {
		return nil, err
	}
	result.scaling = widgets.NewScaling(scale, func(at float64) (text.Face, text.Face) {
		made, err := regularFace(at)
		if err != nil {
			// Read once already: it can't fail now.
			panic(fmt.Errorf("the window's face: %w", err))
		}
		return *made, nil
	})
	kit := widgets.Kit{Theme: &result.theme, Scale: scale, Scaling: result.scaling, Clipboard: clipboard}
	face := kit.TextFace()
	result.window = &pixframe.Window{Theme: &result.theme, Face: face, Scale: scale}
	result.window.Follow(result.scaling)
	result.kit = kit

	result.list = kit.List(int(200*kit.Factor()),
		func(entry any) string { return entry.(string) },
		func(entry any) {
			result.showPicked()
			// The list says so a tick later when the example picks a
			// fruit itself; only a click or Enter opens the details.
			if pickedByHand() {
				result.openLink(detail.Link{Kind: "fruit", ID: entry.(string)})
			}
		},
		widget.ListOpts.AllowReselect(),
	)
	widgets.Keep(kit, result.list.GetWidget(), func(target *widget.Widget, scale float64) { target.MinWidth = int(200 * scale) })
	result.list.SetEntries([]any{"apple", "banana", "cherry", "damson"})
	result.list.SetSelectedEntry("apple")

	button := func(label string, tip string, clicked func()) *widget.Button {
		colours := &widget.ButtonTextColor{Idle: result.theme.Text, Hover: result.theme.Text, Pressed: result.theme.Text}
		return widget.NewButton(
			widget.ButtonOpts.Image(kit.ToggleImage(false)),
			widget.ButtonOpts.Text(label, face, colours),
			widget.ButtonOpts.TextPadding(kit.Insets(12, 12, 6, 6)),
			widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.ToolTip(kit.Tooltip(tip))),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { clicked() }),
		)
	}

	// The side pane: its title and count, an action, the tabs as its body
	// and a line at its foot.
	side := kit.SidePane("Market")
	side.SetCount(fmt.Sprintf("%d fruit", len(result.list.Entries())))
	side.AddAction("About", "A page about the fruit picked", result.openAbout)
	result.sides = result.sideTabs(kit)
	side.SetBody(result.sides.Container())
	side.SetFooter(widget.NewText(widget.TextOpts.Text("Drag the edge to make it wider", kit.TextFace(), result.theme.Dim)))
	result.side = side
	result.count = widget.NewText(widget.TextOpts.Text("Pressed 0 times", face, result.theme.Dim))
	buttons := widget.NewContainer(widget.ContainerOpts.Layout(kit.RowLayout(8,
		widget.RowLayoutOpts.Padding(kit.InsetsSimple(8)),
	)))
	buttons.AddChild(
		button("Press", "Counts how often it is pressed", result.press),
		result.count,
		button("About", "Opens a page about the fruit picked; Escape closes it", result.openAbout),
		button("Work", "Blocks the window until Escape or a click outside cancels it", result.startWork),
	)
	// A few choices seen at once are a segmented switch; more are a
	// dropdown.
	result.view = kit.Segmented([]widgets.Choice{{Label: "Table", Value: "table"}, {Label: "Chart", Value: "chart"}, {Label: "Live", Value: "live"}, {Label: "Shop", Value: "shop"}, {Label: "Menus", Value: "menus"}, {Label: "Image", Value: "image"}}, "table",
		func(value string) {
			switch value {
			case "chart":
				result.showChart(chart.Bars, false)
			case "live", "shop", "menus", "image":
				result.put(value)
			default:
				result.showTable()
			}
		})
	result.popup = dropdown.New(kit)
	var fruits []widgets.Choice
	for _, entry := range result.list.Entries() {
		fruits = append(fruits, widgets.Choice{Label: entry.(string), Value: entry.(string)})
	}
	result.fruit = result.popup.Dropdown("Fruit", fruits, "apple", func(value string) {
		// Picked in code, the list says nothing: say it here.
		result.list.SetSelectedEntry(value)
		result.showPicked()
	})
	result.fruit.SetTooltip("Picks a fruit, as the list does")
	result.colour = kit.ColourPicker(func() {
		result.status.Left = "Colour: " + result.colour.Expression()
	})
	buttons.AddChild(result.view.Container(), result.fruit.Button(),
		button("Colour", "Picks a colour; the theme's colours are swatches to start from", result.openColour))
	result.shopSettings = newShop()
	shop, err := sheet.From(kit, &result.shopSettings)
	if err != nil {
		return nil, fmt.Errorf("making the shop's sheet: %w", err)
	}
	result.shop = shop
	result.shop.Inherit("VAT", &sheet.Inherited{From: "Country", Value: countryVAT})
	result.shop.OnChange = func(path string, value string) {
		result.status.Left = "Shop: " + path + " is " + value
		result.shopChanged(path)
	}
	result.shopKept = result.shopSettings.clone()
	// A sheet has the keys on a marked row too: only its fields type.
	result.shopHistory.Typing = result.typing
	result.sales = table.New(kit, salesColumns)
	result.allSales = salesRows(2000)
	result.sales.SetRows(result.allSales)
	result.sales.OnLink = func(link detail.Link) { result.openLink(link) }
	result.context = menu.NewPopup(kit)
	result.sales.OnContext = func(row int, point stdimage.Point) {
		fruit := result.sales.Rows()[row].Cells[1].Text
		result.context.Open([]menu.Item{
			{Name: "Show " + fruit, Run: func() { result.openLink(detail.Link{Kind: "fruit", ID: fruit}) }},
			menu.Separator,
			{Name: "Copy", Key: "ctrl+c", Run: result.sales.Copy},
		}, point, result.window.Bounds(), false)
	}
	result.sold = chart.New(kit)
	result.sold.Zoom = true
	result.sold.OnLink = func(link detail.Link) { result.openLink(link) }
	// Events are counted as they come, by the second for an hour; the
	// graph shows the last five minutes.
	visits := live.NewCounts(live.CountsOptions{Bucket: time.Second, Keep: time.Hour})
	visits.Declare("orders", nil)
	result.events = live.New(kit, visits, live.Options{Span: 5 * time.Minute, Kind: live.Area, Title: "Shop visits"})
	go makeVisits(visits)
	// How the graph draws changes the view, not what is counted: a strip
	// over the graph, in its corner of old times, rather than a button
	// above it.
	result.kinds = kit.Segmented([]widgets.Choice{{Label: "Lines", Value: "lines"}, {Label: "Area", Value: "area"}, {Label: "Bars", Value: "bars"}}, "area",
		func(value string) {
			result.events.SetKind(map[string]live.Kind{"lines": live.Lines, "area": live.Area, "bars": live.Bars}[value])
		})
	result.kinds.SetTooltip("bars", "Each stretch of time as a bar")
	result.overEvents = kit.Over(result.events, kit.Strip(widgets.BottomLeft, result.kinds.Container()))
	result.events.Covered = func(point stdimage.Point) bool { return widgets.OnStrip(result.overEvents, point) }
	result.showing = "table"
	beside := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
	)))
	beside.AddChild(buttons, result.sales)
	result.beside = beside

	content := widget.NewContainer(
		widget.ContainerOpts.Layout(kit.GridLayout(6, 0,
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
		)),
	)
	column := widgets.NewSideWidth(side.Container(), int(220*kit.Factor()), int(6*kit.Factor()), kit.Factor(), &result.theme)
	widgets.Keep(kit, column, func(target *widgets.SideWidth, scale float64) { target.Rescale(scale) })
	content.AddChild(column, beside)

	result.help = help.New(kit, keySections)
	// Open from Docker… lists the local images; with no Docker, it says so.
	result.images = browser.New(kit, browser.Options{Engine: browser.Engine{Enabled: true}})
	result.menus = menu.New(kit, result.menuList())
	result.menus.Register(result.window)
	result.menuTree = result.newMenuTree(kit)
	result.status = status.New(kit)
	result.status.Notices = &result.window.Notices
	result.status.Right = "Escape twice quits"
	result.showPicked()

	// The menu bar, the content, the status bar.
	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(result.theme.Background)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true, false}),
		)),
	)
	root.AddChild(result.menus, content, result.status)
	result.window.UI = &ebitenui.UI{Container: root}

	panel := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(result.theme.HeaderBackground)),
		widget.ContainerOpts.Layout(kit.RowLayout(8,
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Padding(kit.InsetsSimple(16)),
		)),
	)
	result.aboutText = widget.NewText(widget.TextOpts.Text("", face, result.theme.Text))
	panel.AddChild(result.aboutText, widget.NewText(widget.TextOpts.Text("Escape closes this", face, result.theme.Dim)))
	result.about = kit.WindowModal(panel)
	result.window.AddOverlay(pixframe.Overlay{
		Open:   func() bool { return result.aboutOpen },
		Update: result.updateAbout,
		Draw:   func(screen *ebiten.Image) { result.about.Draw(screen) },
	})
	result.help.Register(result.window)
	result.sales.Register(result.window)
	result.menuTree.Register(result.window)
	result.script.Register(result.window)
	result.changed.Register(result.window)
	result.scripts.Register(result.window)
	result.images.OnImage = func(*imagefs.Image) { result.status.Left = result.images.Summary() }
	result.images.Register(result.window)
	result.shop.Register(result.window)
	result.trade.Register(result.window)
	result.marketDay.Register(result.window)
	result.shopHistory.OnChange = func() { result.menus.SetMenus(result.menuList()) }
	result.shopHistory.Register(result.window)
	result.sold.Register(result.window)
	result.events.Register(result.window)
	result.finder = form.New(kit)
	result.finder.Register(result.window)
	// f filters the sales by their columns, and by their seller, who is in
	// no column: the app's own field and row filter. w is a key of the
	// app's own on the table, opening the same.
	filters := filter.NewDialog(result.finder, result.sales)
	filters.Extras = []filter.Extra{{
		Field: func() form.Field {
			// Escape may have cleared the filter since.
			seller := ""
			if result.sales.RowFilter().Keep != nil {
				seller = result.seller
			}
			return form.Field{Label: "Seller", Kind: form.Text, Value: seller,
				Description: "Whose sales to keep; empty keeps everyone's."}
		},
		Apply: result.filterBySeller,
	}}
	result.sales.OnFilterForm = filters.Open
	result.sales.OnTyped = func(character rune) {
		if character == 'w' {
			filters.Open()
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	// Over the forms, as Export's File field opens it.
	result.picker = files.New(kit)
	result.picker.Places = []files.Place{{Name: "Temporary", Path: os.TempDir()}}
	result.picker.Register(result.window)
	// The browser was registered first, so the dialog opens over its viewer.
	result.images.Files = result.picker
	result.columnPicker = columns.New(kit)
	result.columnPicker.Register(result.window)
	result.datePicker = datepicker.New(kit)
	result.datePicker.Register(result.window)
	result.sales.OnColumns = result.pickColumns
	// The export asks in the same modal as Find; one form shows at a time.
	result.exporter = export.NewDialog(kit, result.finder, result.sales, export.Options{
		Title:     "Export sales",
		Name:      "sales",
		Directory: home,
		Files:     result.picker,
		Done: func(message string, err error) {
			// A failed export can be tried again: a passing notice, as a
			// problem would stay and hide every notice after it.
			if err != nil {
				message = "Not exported: " + err.Error()
			}
			result.window.Notices.Notify(message)
		},
	})
	result.charter = chart.NewDialog(kit, result.sales, chart.DialogOptions{
		Done: func(message string, err error) {
			if err != nil {
				message = err.Error()
			}
			result.window.Notices.Notify(message)
		},
	})
	// What a data source would say suits its rows, until someone answers
	// otherwise.
	result.charter.SetInitial(&chart.Setup{Kind: chart.StackedBars, X: "Day", Period: chart.Month, Values: []string{"Sales"}, Split: "Market"})
	result.charter.View().OnLink = func(link detail.Link) { result.openLink(link) }
	result.charter.Register(result.window)
	result.window.AddOpener(func(typing bool) {
		switch {
		case typing:
		case keys.ControlPressed(ebiten.KeyF):
			result.openFind()
		case keys.ControlPressed(ebiten.KeyE):
			result.exporter.Open()
		case keys.ControlPressed(ebiten.KeyG):
			result.charter.Open()
		case keys.ControlPressed(ebiten.KeyS):
			result.saveNotes()
		}
	})
	// The details lie over the help, so a link followed from a page of
	// keys would show; added last, they lie over everything.
	colourPanel := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(result.theme.HeaderBackground)),
		widget.ContainerOpts.Layout(kit.GridLayout(0, 8,
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, nil),
			widget.GridLayoutOpts.Padding(kit.InsetsSimple(16)),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.MinSize(int(560*kit.Factor()), 0)),
	)
	widgets.Keep(kit, colourPanel.GetWidget(), func(target *widget.Widget, scale float64) { target.MinWidth = int(560 * scale) })
	colourPanel.AddChild(result.colour, widget.NewText(widget.TextOpts.Text("Escape closes this", face, result.theme.Dim)))
	result.colourUI = kit.WindowModal(colourPanel)
	result.window.AddOverlay(pixframe.Overlay{
		Open:   func() bool { return result.colourOpen },
		Update: result.updateColour,
		Draw:   func(screen *ebiten.Image) { result.colourUI.Draw(screen) },
	})
	result.popup.Register(result.window)
	result.context.Register(result.window)
	result.details = detail.New(kit)
	result.details.OnLink = result.openLink
	result.details.Register(result.window)
	result.makeCommands(kit)
	result.images.Commands = result.commands
	result.window.AddPoll(result.pollWork)
	result.undocks = undock.NewHost(undockKinds(), result.window, undock.HostOptions{Class: "pixframe-example"})
	undock.Handle(result.undocks, "sales", result.answerSales)
	undock.HandleLinks(result.undocks, answerLink)
	result.window.AddPoll(result.turnApple)
	result.window.AddPoll(result.zoomTabs)
	undock.Handle(result.undocks, "apple.pause", result.pauseApple)
	undock.Handle(result.undocks, "apple.reverse", result.reverseApple)
	result.makeTotals(kit)
	return result, nil
}

// pickedByHand says whether the list's pick this tick came from the
// mouse or Enter, not from the example.
func pickedByHand() bool {
	return inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) ||
		inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) ||
		inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter)
}

// salesColumns are the example's table: a day's sales of a fruit at a
// market.
var salesColumns = []table.Column{
	{Name: "Day", Kind: table.Date},
	{Name: "Fruit", Kind: table.Text, Link: "fruit"},
	{Name: "Market", Kind: table.Text},
	{Name: "Kilos", Kind: table.Decimal, Sum: true, Tip: "Weighed at the stall, before the bag"},
	{Name: "Price", Kind: table.Decimal},
	{Name: "Sales", Kind: table.Integer, Sum: true},
	{Name: "Sale", Kind: table.ID, Copy: true},
}

// sellers sell the sales in turn.
var sellers = []string{"Ada Holm", "Bo Lund", "Cai Dahl"}

// filterBySeller keeps the sales of a seller, or every sale for "", by a
// row filter: the seller is in no column.
func (example *example) filterBySeller(seller string) {
	example.seller = strings.TrimSpace(seller)
	if example.seller == "" {
		example.sales.SetRowFilter(table.RowFilter{})
		return
	}
	example.sales.SetRowFilter(table.RowFilter{
		Name: "Sold by " + example.seller,
		Keep: func(row int) bool { return strings.EqualFold(sellers[row%len(sellers)], example.seller) },
	})
}

// salesRows makes count rows of sales, the same every time.
func salesRows(count int) []table.Row {
	fruit := []string{"apple", "banana", "cherry", "damson"}
	markets := []string{"North", "Harbour", "Old Town"}
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	rows := make([]table.Row, 0, count)
	for index := range count {
		name := fruit[(index*7)%len(fruit)]
		market := markets[(index*5)%len(markets)]
		kilos := float64((index*37)%400+5) / 4
		price := float64((index*13)%90+20) / 10
		sales := (index*11)%40 + 1
		id := fmt.Sprintf("S-%05d", index+1)
		rows = append(rows, table.Row{
			Cells: []table.Cell{
				table.DateCell(start.AddDate(0, 0, index/8)),
				table.TextCell(name),
				table.TextCell(market),
				table.DecimalCell(fmt.Sprintf("%.2f", kilos), kilos),
				table.DecimalCell(fmt.Sprintf("%.2f", price), price),
				table.IntegerCell(int64(sales)),
				table.TextCell(id),
			},
			Detail: func() []detail.Field {
				return []detail.Field{
					{Label: "Sale", Value: id},
					{Label: "Takings", Value: fmt.Sprintf("%.2f", kilos*price), Tip: "Kilos times the price, before the market's cut"},
					// Read in full here; copied masked.
					{Label: "Seller", Value: sellers[index%len(sellers)], Out: "*****"},
					{Label: "Grows on", Value: fruitFacts[name][1], Link: &detail.Link{Kind: "plant", ID: fruitFacts[name][1]}},
				}
			},
		})
	}
	return rows
}

// findForm asks which sales to show, starting from what was asked last.
func (example *example) findForm() form.Form {
	fruit := []string{"any", "apple", "banana", "cherry", "damson"}
	markets := []string{"any", "North", "Harbour", "Old Town"}
	last := example.lastFind
	return form.Form{
		Title:  "Find sales",
		Text:   "Every field may be left empty: an empty field finds them all.",
		Submit: "Find",
		Fields: []form.Field{
			{Name: "fruit", Label: "Fruit", Kind: form.Choice, Choices: fruit, Value: last["fruit"], Description: "Show the sales of this fruit only, or of any."},
			{Name: "market", Label: "Market", Kind: form.Choice, Choices: markets, Value: last["market"], Description: "Show the sales at this market only, or at any."},
			{Name: "from", Label: "From", Kind: form.Date, Hint: "2026-01-01", Value: last["from"], Description: "Show the sales on this day and after; empty is from the first."},
			{Name: "to", Label: "To", Kind: form.Date, Hint: "2026-12-31", Value: last["to"]},
			{Name: "kilos", Label: "At least kilos", Kind: form.Decimal, Hint: "12.50", Value: last["kilos"]},
			{Name: "sale", Label: "Sale", Kind: form.ID, Hint: "S-00042", Value: last["sale"]},
		},
		Check: func(values form.Values) (string, string) {
			if values["from"] != "" && values["to"] != "" && values["to"] < values["from"] {
				return "to", "Before From"
			}
			return "", ""
		},
	}
}

// pickColumns asks which of the sales' columns show, every one at first,
// and says what was picked.
func (example *example) pickColumns() {
	var entries []columns.Entry
	for _, column := range salesColumns {
		entries = append(entries, columns.Entry{Name: column.Name, Shown: true})
	}
	example.columnPicker.Open(columns.Request{Title: "Sales columns", Entries: entries, Default: entries}, func(picked []columns.Entry) {
		var shown []string
		for _, entry := range picked {
			if entry.Shown {
				shown = append(shown, entry.Name)
			}
		}
		example.window.Notices.Notify("Columns: " + strings.Join(shown, ", "))
	})
}

// openFind opens the form that finds sales.
func (example *example) openFind() {
	example.finder.Open(example.findForm(), example.find)
}

// find shows the sales that match a find's values. A real app would run
// its query here, perhaps in the background.
func (example *example) find(values form.Values) {
	example.lastFind = values
	from, hasFrom := values.Date("from")
	to, hasTo := values.Date("to")
	kilos, hasKilos := values.Float("kilos")
	var found []table.Row
	for _, row := range example.allSales {
		cells := row.Cells
		switch {
		case values["fruit"] != "any" && cells[1].Text != values["fruit"]:
		case values["market"] != "any" && cells[2].Text != values["market"]:
		case hasFrom && cells[0].Time.Before(from):
		case hasTo && cells[0].Time.After(to):
		case hasKilos && cells[3].Number < kilos:
		case values["sale"] != "" && !strings.EqualFold(cells[6].Text, values["sale"]):
		default:
			found = append(found, row)
		}
	}
	example.sales.SetRows(found)
	example.window.Notices.Notify(fmt.Sprintf("Found %d of %d sales", len(found), len(example.allSales)))
}

// showAll shows every sale again.
func (example *example) showAll() {
	example.lastFind = nil
	example.sales.SetRows(example.allSales)
}

// fruitFacts are what the example knows of its fruit: the colour, and the
// plant it grows on.
var fruitFacts = map[string][2]string{
	"apple":  {"red or green", "apple tree"},
	"banana": {"yellow", "banana plant"},
	"cherry": {"dark red", "cherry tree"},
	"damson": {"purple", "plum tree"},
}

// openLink shows what a link points to: a fruit, with a link to the plant
// it grows on, or a plant, with links to its fruit. A real app would ask
// its data, perhaps in the background, and show it when it came.
func (example *example) openLink(link detail.Link) {
	if shown, ok := detailOf(link); ok {
		example.details.Show(shown)
	}
}

// detailOf is what a link opens, and whether it opens anything: in the
// window, or in an undocked one that asks.
func detailOf(link detail.Link) (detail.Detail, bool) {
	switch link.Kind {
	case "fruit":
		facts := fruitFacts[link.ID]
		return detail.Detail{Title: "Fruit: " + link.ID, Sections: []detail.Section{
			{Fields: []detail.Field{
				{Label: "Name", Value: link.ID},
				{Label: "Colour", Value: facts[0]},
				{Label: "Grows on", Value: facts[1], Link: &detail.Link{Kind: "plant", ID: facts[1]}},
			}},
		}}, true
	case "plant":
		var fruit []detail.Field
		for name, facts := range fruitFacts {
			if facts[1] == link.ID {
				fruit = append(fruit, detail.Field{Label: "Fruit", Value: name, Link: &detail.Link{Kind: "fruit", ID: name}})
			}
		}
		return detail.Detail{Title: "Plant: " + link.ID, Sections: []detail.Section{
			{Fields: []detail.Field{{Label: "Name", Value: link.ID, Copy: true}}},
			{Name: "What grows on it", Fields: fruit},
		}}, true
	}
	return detail.Detail{}, false
}

// keySections are the example's keys, for the help page.
var keySections = []help.Section{
	{Name: "Anywhere", Keys: []help.Key{
		{Key: "? or F1", Does: "this help"},
		{Key: "alt+letter, F10", Does: "open a menu"},
		{Key: "shift shift, ctrl+p", Does: "the command line: find an action or a fruit, and run it"},
		{Key: "alt", Does: "light the menu bar; then a menu's letter opens it"},
		{Key: "esc esc", Does: "quit"},
		{Key: "ctrl+q", Does: "quit; with unsaved notes, it asks first"},
		{Key: "ctrl+s", Does: "save the notes"},
		{Key: "ctrl+wheel; ctrl+= ctrl+− ctrl+0", Does: "over the Notes or the Harvest tab: its text larger, smaller, or as it was; the rest stays"},
	}},
	{Name: "Fruit", Keys: []help.Key{
		{Key: "click", Does: "show a fruit's details; links open more, on top"},
		{Key: "↑ ↓, enter", Does: "in the details: pick a field, open its link"},
		{Key: "ctrl+c", Does: "in the details: copy the field picked"},
		{Key: "esc", Does: "close the top details"},
	}},
	{Name: "Shop", Keys: []help.Key{
		{Key: "click", Does: "edit a value: type it, pick it, or flip it"},
		{Key: "↑ ↓, pgup pgdn, home end", Does: "mark a setting"},
		{Key: "enter", Does: "edit the setting marked, fold a group, or add a market; in a field, keep what was typed"},
		{Key: "a character", Does: "type a new value in the setting marked"},
		{Key: "tab, shift+tab", Does: "keep what was typed and edit the next setting typed in"},
		{Key: "space", Does: "flip a yes or no; open a list; in a list, pick"},
		{Key: "← →", Does: "fold or open a group; go to the group a setting is in, or into one"},
		{Key: "← → on a slider", Does: "move it a step; with shift, ten"},
		{Key: "delete", Does: "remove the market marked; reset a setting to what it inherits, or unset it"},
		{Key: "ctrl+f", Does: "find a setting by name"},
		{Key: "ctrl+z; ctrl+y, ctrl+shift+z", Does: "undo a change to the settings; redo it"},
		{Key: "esc", Does: "put back what was there; clear the find; again, leave the sheet"},
	}},
	{Name: "Sales", Keys: []help.Key{
		{Key: "↑ ↓, pgup pgdn, home end", Does: "move"},
		{Key: "← →", Does: "pick a column; left of the first, the whole row"},
		{Key: "enter", Does: "open the link picked, the row's details, or a group"},
		{Key: "click", Does: "pick a cell, or in the margin the whole row; open a link, a group, or ►"},
		{Key: "s, click a name", Does: "sort by the column picked: up, down, then not"},
		{Key: "S, shift+click a name", Does: "sort next by the column picked, for rows equal so far: up, down, then out"},
		{Key: "drag a name's edge", Does: "make the column wider or narrower"},
		{Key: "g", Does: "group by the column picked, or ungroup"},
		{Key: "+ -", Does: "open and close every group"},
		{Key: "/", Does: "filter: rows containing the text, * for any text, or name:text for one column"},
		{Key: "f, w", Does: "filter by columns, and by seller"},
		{Key: "space", Does: "mark the row and move on; on a group's header, mark the group"},
		{Key: "click ●, drag", Does: "mark the row, and those dragged over"},
		{Key: "shift+click, shift+↑ ↓", Does: "mark from the last row clicked or marked"},
		{Key: "ctrl+click, ctrl+drag", Does: "mark or unmark rows anywhere on them, or a group"},
		{Key: "=", Does: "mark every row with the picked cell's value"},
		{Key: "ctrl+a, i, m", Does: "mark all shown, invert the marks, show only marked"},
		{Key: "ctrl+c", Does: "copy the cell picked, or the row"},
		{Key: "esc", Does: "clear the filter, then the filters by columns and seller"},
	}},
	{Name: "Chart", Keys: []help.Key{
		{Key: "Chart menu", Does: "chart the sales shown, by market and month, in place of the table"},
		{Key: "ctrl+g", Does: "show the sales shown, or marked, as a chart over the window"},
		{Key: "c, esc", Does: "over the window: change what is charted, or go back"},
		{Key: "mouse, ← → ↑ ↓", Does: "pick a place, point or slice: its numbers in a tooltip"},
		{Key: "click, enter", Does: "open the fruit picked"},
		{Key: "click a name", Does: "in the legend: hide or show it"},
		{Key: "t", Does: "the chart's numbers as a table, to sort, copy or export; t again, the chart"},
		{Key: "esc", Does: "from the numbers back to the chart; a pick made by keys goes"},
	}},
	{Name: "Live", Keys: []help.Key{
		{Key: "Live on the switch", Does: "made-up shop visits as they come, in place of the table"},
		{Key: "+ -", Does: "a shorter or longer span of time, about the mouse"},
		{Key: "ctrl+wheel", Does: "zoom in or out smoothly, about the mouse"},
		{Key: "← →, wheel, drag", Does: "look back and forth: the graph pauses"},
		{Key: "home", Does: "the oldest kept"},
		{Key: "end, esc", Does: "follow the clock again"},
		{Key: "click a name", Does: "in the legend: hide or show it"},
	}},
	{Name: "Menus", Keys: []help.Key{
		{Key: "Menus on the switch", Does: "the menus as a tree, in place of the table"},
		{Key: "→ ←", Does: "open or fold, or go to the first item or back up"},
		{Key: "enter, double click", Does: "run the action, or open the menu"},
		{Key: "* -", Does: "open all under the row; fold every row"},
		{Key: "a letter", Does: "jump to the next name starting with it"},
		{Key: "/", Does: "filter by text; esc clears it"},
		{Key: "click a column's name", Does: "sort by it: up, down, then not"},
	}},
	{Name: "Image", Keys: []help.Key{
		{Key: "View › Browse an image", Does: "the example's own image, in place of the table"},
		{Key: "a layer, on the left", Does: "its own files, marked + ~ −; All layers: the image"},
		{Key: "View › Image", Does: "open another, its details, the image up to the layer"},
		{Key: "→ ← * / and a letter", Does: "in the files, as in the menus' tree"},
		{Key: "enter on a file", Does: "its contents: text by lines, or hex"},
		{Key: "h, ctrl+s, ctrl+c", Does: "in a file: hex or text, save as, copy its path"},
	}},
	{Name: "Find", Keys: []help.Key{
		{Key: "ctrl+f", Does: "find sales: by fruit, market, days, kilos or sale"},
		{Key: "tab, ↑ ↓", Does: "next or previous field"},
		{Key: "space, click", Does: "in a choice: open its list; ↑ ↓ and enter pick"},
		{Key: "← → or a letter", Does: "in a choice: pick another without the list"},
		{Key: "alt+↓, ctrl+o", Does: "in a date: open its calendar"},
		{Key: "enter, esc", Does: "find, or cancel"},
		{Key: "ctrl+e", Does: "export the marked sales, or all shown: CSV, JSON, Markdown or text"},
	}},
	{Name: "Dates", Keys: []help.Key{
		{Key: "← → ↑ ↓", Does: "a day or a week"},
		{Key: "page up, page down", Does: "a month; with shift, a year"},
		{Key: "home, end", Does: "the start or end of the week"},
		{Key: "t", Does: "today"},
		{Key: "enter, space", Does: "pick the day marked: a range's first or last, or add it to the days"},
		{Key: "ctrl+enter", Does: "confirm a range or days"},
		{Key: "click the month or year", Does: "pick one from a grid"},
		{Key: "esc", Does: "back to the days, let go of a range's first day, or cancel"},
	}},
	{Name: "Menus", Keys: []help.Key{
		{Key: "↑ ↓", Does: "pick an item"},
		{Key: "← →", Does: "another menu, or out of and into a submenu"},
		{Key: "letter", Does: "run the item with that letter underlined"},
		{Key: "enter", Does: "run the item picked"},
		{Key: "esc", Does: "close a level"},
	}},
}

// menuList is the menu bar's menus. Fruit is a submenu, picking from the
// list.
func (example *example) menuList() []menu.Menu {
	var fruit []menu.Item
	for _, entry := range example.list.Entries() {
		name := entry.(string)
		fruit = append(fruit, menu.Item{Name: name, Run: func() {
			// Picked in code, the list says nothing: say it here.
			example.list.SetSelectedEntry(name)
			example.showPicked()
		}})
	}
	return []menu.Menu{
		{Name: "&File", Items: []menu.Item{
			menu.Action(pixframe.Action{Name: "New notes", Run: example.newNotes}),
			menu.Action(pixframe.Action{Name: "Open notes…", Run: example.openNotes}),
			{Name: "Open recent", Items: example.recent.Items(example.openRecent)},
			menu.Action(pixframe.Action{Name: "Save notes", Key: "ctrl+s", Run: example.saveNotes}),
			menu.Action(pixframe.Action{Name: "Save notes as…", Run: example.saveNotesAs}),
			menu.Action(pixframe.Action{Name: "Save shop settings", Run: example.saveShop}),
			menu.Separator,
			menu.Action(pixframe.Action{Name: "Press", Run: example.press}),
			menu.Action(pixframe.Action{Name: "Work", Run: example.startWork}),
			menu.Action(pixframe.Action{Name: "Pick a folder…", Run: example.pickFolder}),
			menu.Separator,
			menu.Action(pixframe.Action{Name: "Quit", Key: "ctrl+q", Run: example.window.Quit}),
		}},
		{Name: "&Edit", Items: example.shopHistory.Items()},
		{Name: "&View", Items: []menu.Item{
			menu.Action(pixframe.Action{Name: "About the fruit picked", Run: example.openAbout}),
			menu.Action(pixframe.Action{Name: "Details of the fruit picked", Run: func() {
				picked, _ := example.list.SelectedEntry().(string)
				example.openLink(detail.Link{Kind: "fruit", ID: picked})
			}}),
			{Name: "Fruit", Items: fruit},
			menu.Action(pixframe.Action{Name: "Find an action…", Key: "ctrl+p", Run: func() { example.commands.Open() }}),
			menu.Action(pixframe.Action{Name: "Alert", Run: func() { example.status.Alert = !example.status.Alert }}),
			menu.Action(pixframe.Action{Name: "Switch theme", Run: example.switchTheme}),
			menu.Action(pixframe.Action{Name: "Browse an image", Run: example.browseImage}),
			{Name: "Image", Items: imageItems(example.images.Actions())},
			{Name: "Script", Items: imageItems([]pixframe.Action{
				{Name: "Back", Run: example.scriptBack, Applies: func() bool { back, _ := example.trail.Ways(); return back }},
				{Name: "Forward", Run: example.scriptForward, Applies: func() bool { _, forward := example.trail.Ways(); return forward }},
			})},
			{Name: "Script changes", Items: imageItems(example.changed.Actions())},
			menu.Action(pixframe.Action{Name: "Stream a turning apple", Run: example.streamApple}),
			menu.Action(pixframe.Action{Name: "Close undocked windows", Run: func() { example.undocks.CloseAll() }}),
			menu.Action(pixframe.Action{Name: "Follow the monitor's density", Run: example.toggleFollowing}),
			// To see the crash screen, and the report it names.
			menu.Action(pixframe.Action{Name: "Crash on purpose", Run: func() { panic("crashed on purpose, from the View menu") }}),
		}},
		{Name: "&Sales", Items: []menu.Item{
			menu.Action(pixframe.Action{Name: "Find…", Key: "ctrl+f", Run: func() { example.openFind() }}),
			menu.Action(pixframe.Action{Name: "Show all", Run: func() { example.showAll() }}),
			menu.Action(pixframe.Action{Name: "Export…", Key: "ctrl+e", Run: func() { example.exporter.Open() }}),
			menu.Action(pixframe.Action{Name: "Undock a copy", Run: example.undockCopy}),
			menu.Action(pixframe.Action{Name: "Undock as a chart", Run: example.undockAsChart}),
			menu.Action(pixframe.Action{Name: "Undock, asking the app", Run: example.undockSales}),
			menu.Action(pixframe.Action{Name: "Show as chart", Key: "ctrl+g", Run: func() { example.charter.Open() }}),
			menu.Action(pixframe.Action{Name: "Change the chart…", Run: func() { example.charter.OpenForm() }}),
			menu.Separator,
			menu.Action(pixframe.Action{Name: "Mark all shown", Key: "ctrl+a", Run: func() { example.sales.MarkShown() }}),
			menu.Action(pixframe.Action{Name: "Mark the same value", Key: "=", Run: func() { example.sales.MarkSame() }}),
			menu.Action(pixframe.Action{Name: "Invert marks", Key: "i", Run: func() { example.sales.InvertMarks() }}),
			menu.Action(pixframe.Action{Name: "Clear marks", Run: func() { example.sales.ClearMarks() }}),
			menu.Action(pixframe.Action{Name: "Show only marked", Key: "m", Run: func() {
				example.sales.ShowOnlyMarked(!example.sales.OnlyMarked())
			}}),
			menu.Separator,
			menu.Action(pixframe.Action{Name: "Wrap rows", Run: func() { example.sales.SetWrap(!example.sales.Wrapped()) }}),
		}},
		{Name: "&Chart", Items: []menu.Item{
			menu.Action(pixframe.Action{Name: "Bars", Run: func() { example.showChart(chart.Bars, false) }}),
			menu.Action(pixframe.Action{Name: "Stacked bars", Run: func() { example.showChart(chart.StackedBars, false) }}),
			menu.Action(pixframe.Action{Name: "Bars laid along", Run: func() { example.showChart(chart.Bars, true) }}),
			menu.Action(pixframe.Action{Name: "Lines", Run: func() { example.showChart(chart.Lines, false) }}),
			menu.Action(pixframe.Action{Name: "Area", Run: func() { example.showChart(chart.Area, false) }}),
			menu.Action(pixframe.Action{Name: "Kilos against sales", Run: func() {
				example.showSetup(chart.Setup{Kind: chart.Scatter, X: "Kilos", Values: []string{"Sales"}})
			}}),
			menu.Action(pixframe.Action{Name: "Sales per fruit, a donut", Run: func() {
				example.showSetup(chart.Setup{Kind: chart.Donut, X: "Fruit", Values: []string{"Sales"}})
			}}),
			menu.Action(pixframe.Action{Name: "Sales per market, a pie", Run: func() {
				example.showSetup(chart.Setup{Kind: chart.Pie, X: "Market", Values: []string{"Sales"}})
			}}),
			menu.Action(pixframe.Action{Name: "Prices per fruit", Run: func() {
				example.showSetup(chart.Setup{Kind: chart.Box, X: "Fruit", Values: []string{"Price"}, Split: "Market"})
			}}),
			menu.Separator,
			menu.Action(pixframe.Action{Name: "Table", Run: example.showTable}),
			menu.Action(pixframe.Action{Name: "Undock the chart shown", Run: example.undockChart}),
		}},
		{Name: "&Dates", Items: []menu.Item{
			menu.Action(pixframe.Action{Name: "Pick a date…", Run: example.pickDate}),
			menu.Action(pixframe.Action{Name: "Pick a delivery day…", Run: example.pickDelivery}),
			menu.Action(pixframe.Action{Name: "Pick a holiday…", Run: example.pickHoliday}),
			menu.Action(pixframe.Action{Name: "Pick market days…", Run: example.pickMarketDays}),
			menu.Action(pixframe.Action{Name: "Plan a market…", Run: example.planMarket}),
		}},
		{Name: "&Help", Items: []menu.Item{
			menu.Action(pixframe.Action{Name: "Keys", Key: "F1", Run: example.help.Open}),
		}},
	}
}

// pickDate asks for any day and says which was picked.
func (example *example) pickDate() {
	example.datePicker.Open(datepicker.Options{}, func(selection datepicker.Selection) {
		example.window.Notices.Notify("Picked " + selection.Date.Words())
	})
}

// pickDelivery asks for a delivery day: a weekday from today, not
// Christmas Day, with the weeks numbered.
func (example *example) pickDelivery() {
	today := datepicker.Today()
	example.datePicker.Open(datepicker.Options{
		Title:            "Pick a delivery day",
		Value:            example.delivery,
		Min:              today,
		DisabledWeekdays: []datepicker.Weekday{datepicker.Saturday, datepicker.Sunday},
		Disabled:         func(date datepicker.Date) bool { return date.Month == time.December && date.Day == 25 },
		WeekNumbers:      true,
	}, func(selection datepicker.Selection) {
		example.delivery = selection.Date
		example.window.Notices.Notify("Delivery on " + selection.Date.Words())
	})
}

// pickHoliday asks for a range of up to two weeks.
func (example *example) pickHoliday() {
	example.datePicker.Open(datepicker.Options{
		Mode:    datepicker.Range,
		Title:   "Pick a holiday",
		First:   example.holiday[0],
		Last:    example.holiday[1],
		MaxDays: 14,
	}, func(selection datepicker.Selection) {
		example.holiday = [2]datepicker.Date{selection.First, selection.Last}
		example.window.Notices.Notify("Holiday: " + datepicker.RangeWords(selection.First, selection.Last))
	})
}

// pickMarketDays asks for any number of days, none on a Sunday.
func (example *example) pickMarketDays() {
	example.datePicker.Open(datepicker.Options{
		Mode:             datepicker.Multiple,
		Title:            "Pick market days",
		Dates:            example.marketDays,
		DisabledWeekdays: []datepicker.Weekday{datepicker.Sunday},
	}, func(selection datepicker.Selection) {
		example.marketDays = selection.Dates
		example.window.Notices.Notify(fmt.Sprintf("%d market days", len(selection.Dates)))
	})
}

// planMarket asks in a form for a market's season, a range, and its
// stall days, a set; each field opens its calendar with alt+↓ or the
// button at its end.
func (example *example) planMarket() {
	today := datepicker.Today()
	example.finder.Open(form.Form{
		Title:  "Plan a market",
		Submit: "Plan",
		Fields: []form.Field{
			{Name: "market", Label: "Market", Kind: form.Choice, Choices: []string{"North", "Harbour", "Old Town"}},
			{Name: "season", Label: "Season", Kind: form.DateRange, Required: true, Hint: "2027-05-01..2027-08-31",
				Description: "The first and last day of the season.", Calendar: &datepicker.Options{MaxDays: 92}},
			{Name: "days", Label: "Stall days", Kind: form.Dates, Hint: "2027-05-01, 2027-05-08",
				Description: "The days the stall stands; never a Sunday.",
				Calendar:    &datepicker.Options{Min: today, DisabledWeekdays: []datepicker.Weekday{datepicker.Sunday}}},
		},
	}, func(values form.Values) {
		first, last, _ := values.DateRange("season")
		example.window.Notices.Notify(fmt.Sprintf("%s: %s, %d stall days", values.Text("market"),
			datepicker.RangeWords(datepicker.Of(first), datepicker.Of(last)), len(values.Dates("days"))))
	})
}

// pickPlanted asks when the plants went in, beneath the button that
// says it: a day up to today.
func (example *example) pickPlanted() {
	button := example.plantedButton
	example.datePicker.Open(datepicker.Options{
		Show:  datepicker.Beneath,
		Under: func() stdimage.Rectangle { return button.GetWidget().Rect },
		Value: example.planted,
		Max:   datepicker.Today(),
	}, func(selection datepicker.Selection) {
		example.planted = selection.Date
		button.SetText(plantedLabel(selection.Date))
		example.window.Notices.Notify("Planted on " + selection.Date.Words())
	})
}

// plantedLabel is what the Planted button reads: the day, and the arrow
// that says it opens beneath.
func plantedLabel(date datepicker.Date) string { return date.Short() + " ▼" }

// pickFolder asks for a folder and says which was picked.
func (example *example) pickFolder() {
	example.picker.Open(files.Request{Kind: files.PickFolder}, func(path string) {
		example.window.Notices.Notify("Picked " + path)
	})
}

// showChart shows the sales the table shows as a chart of a kind, in
// place of the table: each market's sales by month.
func (example *example) showChart(kind chart.Kind, along bool) {
	byMarket := map[string][]chart.Point{}
	var markets []string
	rows := example.sales.Rows()
	for _, index := range example.sales.Shown() {
		cells := rows[index].Cells
		market := cells[2].Text
		if _, ok := byMarket[market]; !ok {
			markets = append(markets, market)
		}
		byMarket[market] = append(byMarket[market], chart.Point{Time: cells[0].Time, Y: cells[5].Number})
	}
	slices.Sort(markets)
	shown := chart.Chart{
		Kind: kind, Title: "Sales per market by month", YLabel: "Sales", X: chart.Times, Period: chart.Month,
		Horizontal: along, Smooth: true,
		Format: formatSold,
	}
	var average []chart.Point
	for _, market := range markets {
		shown.Series = append(shown.Series, chart.Series{Name: market, Points: byMarket[market]})
		for _, point := range byMarket[market] {
			// Points at one month add up: each a share of the average.
			point.Y /= float64(len(markets))
			average = append(average, point)
		}
	}
	if (kind == chart.Bars || kind == chart.StackedBars) && len(markets) > 1 {
		shown.Series = append(shown.Series, chart.Series{Name: "Average per market", Points: average, Line: true})
	}
	example.putChart(shown)
}

// showSetup charts the sales shown by a setup, in place of the table.
func (example *example) showSetup(setup chart.Setup) {
	shown, err := chart.FromTable(example.sales.Columns(), example.sales.Rows(), example.sales.Shown(), setup)
	if err != nil {
		example.window.Notices.Notify(err.Error())
		return
	}
	example.putChart(shown)
}

// putChart shows a chart in place of the table.
func (example *example) putChart(shown chart.Chart) {
	example.sold.SetChart(shown)
	example.put("chart")
}

// showTable shows the sales table again.
func (example *example) showTable() { example.put("table") }

// put shows the table, the chart or the live graph, by name, in the
// others' place.
func (example *example) put(name string) {
	places := map[string]interface {
		widget.PreferredSizeLocateableWidget
		SetLocation(stdimage.Rectangle)
	}{"table": example.sales, "chart": example.sold, "live": example.overEvents, "shop": example.shop, "menus": example.menuTree, "image": example.images.Container}
	if name != example.showing {
		// A widget hidden still takes its place, so one takes another's.
		shown := places[example.showing]
		example.beside.RemoveChild(shown)
		// Taken out, it keeps its place unless told: with none, it takes
		// no Escape and no mouse.
		shown.SetLocation(stdimage.Rectangle{})
		example.beside.AddChild(places[name])
		example.showing = name
	}
	// The totals are the table's: they go with it.
	if name == "table" {
		example.totals.Show()
	} else {
		example.totals.Hide()
	}
	example.view.Show(name)
}

// makeVisits makes up a shop's visits, as a server's log would give
// them: from their own goroutine, busier and quieter by turns, so the
// graph's scale moves both ways.
func makeVisits(visits *live.Counts) {
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for now := range tick.C {
		// A busy spell every two minutes.
		busy := 1 + 3*math.Max(0, math.Sin(float64(now.Unix())*math.Pi/60))
		for range rand.IntN(int(4 * busy)) {
			visits.Record("views", now)
		}
		if rand.Float64() < 0.15*busy {
			visits.Record("orders", now)
		}
		if rand.Float64() < 0.02 {
			visits.Record("errors", now)
		}
	}
}

// showPicked says in the status bar which fruit is picked.
func (example *example) showPicked() {
	if example.status == nil {
		return
	}
	picked, _ := example.list.SelectedEntry().(string)
	example.status.Left = "Picked: " + picked
	example.fruit.Show(picked)
	example.showCard(picked)
}

// press counts a press, and says so under the button.
func (example *example) press() {
	example.presses++
	example.count.Label = fmt.Sprintf("Pressed %d times", example.presses)
}

// openAbout opens the overlay about the fruit picked.
func (example *example) openAbout() {
	picked, _ := example.list.SelectedEntry().(string)
	example.aboutText.Label = fmt.Sprintf("You picked %s.", picked)
	example.aboutOpen = true
}

// updateAbout runs while the overlay is on top: Escape closes it.
func (example *example) updateAbout() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		example.aboutOpen = false
		return
	}
	example.about.Update()
}

// openColour opens the colour picker on the accent colour, the theme's
// other colours offered to start from.
func (example *example) openColour() {
	theme := example.theme
	example.colour.Begin(theme.Accent, "", nil,
		[]color.Color{theme.Text, theme.Dim, theme.Strong, theme.Link, theme.Highlight, theme.Border, theme.HeaderBackground, theme.Background})
	example.colourOpen = true
}

// updateColour runs while the picker is on top: Escape closes it.
func (example *example) updateColour() {
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		example.colourOpen = false
		return
	}
	example.colourUI.Update()
}

// startWork runs the work in the background, the window blocked until
// Escape or a click outside cancels it: work that never ends alone, to
// watch the blocked screen by.
func (example *example) startWork() {
	if example.working != nil {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	results := make(chan string, 1)
	example.working, example.cancel = results, cancel
	example.block = example.window.Block("Working", pixframe.BlockOptions{Cancel: func() {
		cancel()
		example.window.Notices.Notify("Cancelled")
	}})
	go func() {
		<-ctx.Done()
		results <- "Stopped"
	}()
}

// pollWork takes the work's result on the UI's goroutine and ends its
// block.
func (example *example) pollWork() {
	if example.working == nil {
		return
	}
	select {
	case result := <-example.working:
		example.working = nil
		example.cancel()
		example.window.EndBlock(example.block)
		example.count.Label = result
	default:
	}
}

// sideTabs are the side pane's pages, in two groups: the fruit, as a list
// or the one picked as a card, and the plants they grow on, as chips that
// wrap as the pane is dragged narrower.
func (example *example) sideTabs(kit widgets.Kit) *widgets.Tabs {
	tabs := kit.Tabs(nil)
	example.card = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		widget.RowLayoutOpts.Padding(kit.InsetsSimple(6)),
	)))
	// The garden in sections: the plants the fruit grow on, as chips, and
	// how they are grown, in property rows. The column scrolls when the
	// pane is too short for it.
	plants := kit.Column()
	growing := kit.Section("Plants")
	growing.SetTooltip("What the fruit grow on")
	care := kit.Section("Care")
	water := kit.Segmented([]widgets.Choice{{Label: "Low", Value: "low"}, {Label: "Some", Value: "some"}, {Label: "Lots", Value: "lots"}}, "some",
		func(value string) { example.status.Left = "Water: " + value })
	watering := kit.PropertyRow("Water", water.Container())
	watering.SetTooltip("How much the plants are watered")
	example.planted = datepicker.On(2026, time.March, 21)
	example.plantedButton = kit.FlatButton(plantedLabel(example.planted), "When the plants went in", example.pickPlanted)
	care.Body().AddChild(
		kit.PropertyRow("Season", kit.PropertyValue("Spring to autumn")).Container(),
		watering.Container(),
		kit.PropertyRow("Planted", example.plantedButton).Container(),
		kit.PropertyRow("Sun", kit.PropertyValue("Full sun")).Container(),
	)
	plants.AddChild(growing.Container(), care.Container())
	var chips []widget.PreferredSizeLocateableWidget
	seen := map[string]bool{}
	for _, name := range []string{"apple", "banana", "cherry", "damson"} {
		if plant := fruitFacts[name][1]; !seen[plant] {
			seen[plant] = true
			chips = append(chips, kit.Chip(plant, nil))
		}
	}
	// Wrapped onto more lines, the chips need more height: the whole
	// window is laid out again for it.
	growing.SetCount(fmt.Sprintf("%d", len(chips)))
	growing.Body().AddChild(kit.Chips(func() {
		if example.window.UI != nil {
			example.window.UI.Container.RequestRelayout()
		}
	}, chips...))
	tabs.Add(widgets.Tab{Label: "List", Value: "list", Group: "Fruit", Page: example.list})
	tabs.Add(widgets.Tab{Label: "Card", Value: "card", Group: "Fruit", Page: example.card})
	page := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(kit.InsetsSimple(6)),
		)),
	)
	page.AddChild(kit.Scroll(plants))
	tabs.Add(widgets.Tab{Label: "Plants", Value: "plants", Group: "Garden", Page: page})
	example.notesZoom = example.newZoom(kit, "Notes")
	example.notesPage = example.makeNotes(example.notesZoom.Kit())
	example.notesZoom.Part(example.notesPage)
	tabs.Add(widgets.Tab{Label: "Notes", Value: "notes", Group: "Garden", Page: example.notesPage})
	example.trade = graph.New(kit)
	example.trade.SetGraph(tradeGraph())
	example.trade.OnClick = func(node string) { example.status.Left = "Trade: " + node }
	tabs.Add(widgets.Tab{Label: "Trade", Value: "trade", Group: "Garden", Page: example.trade})
	tabs.SetTooltip("trade", "Where the fruit goes, as a graph")
	example.marketDay = sequence.New(kit)
	if day, err := mermaid.Parse(marketDay); err == nil {
		example.marketDay.SetDiagram(day)
	}
	example.marketDay.OnClick = func(participant string) { example.status.Left = "Market day: " + participant }
	tabs.Add(widgets.Tab{Label: "Market day", Value: "market-day", Group: "Garden", Page: example.marketDay})
	tabs.SetTooltip("market-day", "A morning at the market, as a sequence diagram")
	example.harvestZoom = example.newZoom(kit, "Harvest")
	example.harvest = document.New(example.harvestZoom.Kit())
	example.harvestZoom.Part(example.harvest)
	example.harvest.SetText(harvestReport)
	tabs.Add(widgets.Tab{Label: "Harvest", Value: "harvest", Group: "Garden", Page: example.harvest})
	tabs.SetTooltip("harvest", "The season's harvest, a report with charts in Mermaid")
	example.makeScript(kit)
	example.script.OnPick = func(first int, _ int) {
		if unit, ok := units.Enclosing("harvest.go", harvestScript, first, code.DefaultTabWidth); ok {
			example.status.Left = "Script: " + unit.Name
		}
	}
	tabs.Add(widgets.Tab{Label: "Script", Value: "script", Group: "Garden", Page: example.script})
	tabs.SetTooltip("script", "How the harvest is counted, as code: click a line to see what it is in, Ctrl+click a name to go to it")
	example.changed = code.New(kit)
	example.changed.SetSplit(true)
	example.changed.SetDiff(diff.Between("harvest.go", harvestBefore, harvestScript), code.DiffOptions{MinFold: 3})
	example.changed.OnPick = func(first int, last int) {
		example.status.Left = fmt.Sprintf("Script changes: lines %d to %d", first+1, last+1)
	}
	example.changed.OnPickOld = func(first int, last int) {
		example.status.Left = fmt.Sprintf("Script changes: lines %d to %d as they were", first+1, last+1)
	}
	example.explainChanges()
	example.scripts = codebrowser.New(kit, codebrowser.Layout{Width: 240})
	example.scripts.Files.Tree.PressOpens = true
	example.scripts.OnShow = func(path string) { example.status.Left = "All scripts: " + path }
	example.scripts.Open(codebrowser.Diff{
		diff.Between("scripts/count/harvest.go", harvestBefore, harvestScript),
		diff.Between("scripts/count/baskets.go", "", "package harvest\n\n// Basket is what is carried in from the rows.\ntype Basket struct {\n\tKilos float64\n}\n"),
		diff.Between("scripts/weigh.py", weighBefore, weighScript),
		diff.Between("scripts/old.go", "package old\n", ""),
	})
	tabs.Add(widgets.Tab{Label: "All scripts", Value: "all-scripts", Group: "Garden", Page: example.scripts.Container})
	tabs.SetTooltip("all-scripts", "Every script last changed, as files: open one to its functions, click to read what changed")
	tabs.Add(widgets.Tab{Label: "Script changes", Value: "script-changes", Group: "Garden", Page: example.changed})
	tabs.SetTooltip("script-changes", "What was last changed in the script: click a fold to open it; side by side when the window is wide enough")
	tabs.SetTooltip("card", "The fruit picked, as a card")
	return tabs
}

// tradeGraph is where the fruit goes: picked in the garden, sorted, then
// sold at the markets or pressed into juice, and on to the buyers. Its
// groups colour the garden, the selling and the buyers alike; boxes hold
// the garden and the markets.
func tradeGraph() graph.Graph {
	node := func(id string, detail string, group int) graph.Node {
		return graph.Node{ID: id, Label: id, Detail: detail, Group: group}
	}
	edge := func(from string, to string, label string) graph.Edge {
		return graph.Edge{From: from, To: to, Label: label}
	}
	return graph.Graph{
		Centre: "Sorting",
		Nodes: []graph.Node{
			node("Orchard", "apple, cherry, damson", 0), node("Greenhouse", "banana", 0),
			node("Sorting", "by size and ripeness", 1), node("North market", "Saturdays", 2),
			node("South market", "Wednesdays", 2), node("Press", "the bruised fruit", 1),
			node("Shops", "", 3), node("Cafés", "", 3),
		},
		Edges: []graph.Edge{
			edge("Orchard", "Sorting", ""), edge("Greenhouse", "Sorting", ""),
			edge("Sorting", "North market", "best"), edge("Sorting", "South market", "best"),
			edge("Sorting", "Press", "bruised"), edge("Press", "Cafés", "juice"),
			edge("North market", "Shops", ""), edge("South market", "Shops", ""),
			{From: "North market", To: "Cafés", Dashed: true, Label: "now and then"},
		},
		Clusters: []graph.Cluster{
			{ID: "garden", Label: "The garden", Nodes: []string{"Orchard", "Greenhouse"}},
			{ID: "markets", Label: "Markets", Nodes: []string{"North market", "South market"}},
		},
	}
}

// marketDay is a morning at the market, written as a sequence diagram
// is in Markdown.
// newZoom is a tab's own zoom, which says its size as it changes.
func (example *example) newZoom(kit widgets.Kit, name string) *widgets.Zoom {
	zoom := widgets.NewZoom(kit)
	zoom.OnChange = func(factor float64) {
		example.window.Notices.Notify(fmt.Sprintf("%s %.0f%%", name, factor*100))
	}
	return zoom
}

// explainChanges puts notes on what changed in the script, and a tick box of
// the example's own beside each change: what is ticked off fades.
func (example *example) explainChanges() {
	view := example.changed
	example.ticked = map[int]bool{}
	total := 0
	for line, text := range strings.Split(harvestScript, "\n") {
		if strings.HasPrefix(text, "func Total") {
			total = line
		}
	}
	view.SetNotes([]code.Note{
		{Key: "what", Line: -1, Label: "note", Body: "What was last changed in how the harvest is counted. View > Script changes > Next note goes through it."},
		{Key: "total", Line: total, Scope: true, First: total - 1, Label: "why", Tone: code.ToneTalk, Open: true,
			Summary: "How the baskets are added up", Body: "Every basket counts here, whatever is in it.\nPress this note to close it."},
		{Key: "scales", Line: total + 4, Label: "warn", Tone: code.ToneWarning, Summary: "The scales were off in June", Body: "The kilos of June are a tenth too high."},
	})
	view.OnNote = func(note code.Note) { example.status.Left = "Script changes: the note " + note.Key }
	tick := func(change int) { example.ticked[change] = !example.ticked[change] }
	view.Decoration = &code.Decoration{
		Room:  3,
		Fades: func(line code.Drawn) bool { return line.Change >= 0 && example.ticked[line.Change] },
		Beside: func(canvas *ebiten.Image, line code.Drawn) {
			if !line.Begins {
				return
			}
			side := float32(line.Rect.Dy()) * 0.55
			x, y := float32(line.Rect.Max.X)-side-2, float32(line.Rect.Min.Y)+(float32(line.Rect.Dy())-side)/2
			if example.ticked[line.Change] {
				vector.FillRect(canvas, x, y, side, side, example.kit.Theme.Accent, false)
			}
			vector.StrokeRect(canvas, x, y, side, side, 1, example.kit.Theme.Dim, false)
		},
	}
	view.TakePress = func(spot code.Spot, _ stdimage.Point) bool {
		if !spot.Beside || spot.Change < 0 {
			return false
		}
		tick(spot.Change)
		return true
	}
	view.TakeKey = func(key ebiten.Key, _ bool, _ bool) bool {
		if key != ebiten.KeyRight || view.Change() < 0 {
			return false
		}
		tick(view.Change()) // → ticks the change in focus off, or on
		return true
	}
	view.OnMenuAt = func(spot code.Spot, _ stdimage.Point) {
		switch {
		case spot.Note != "":
			example.status.Left = "Script changes: a right press on the note " + spot.Note
		case spot.Named:
			example.status.Left = "Script changes: a right press on " + spot.Name.Text
		}
	}
}

// makeScript is the script to read: text selected by letter, who wrote what
// beside it, and names that lead to where they are declared.
func (example *example) makeScript(kit widgets.Kit) {
	example.scriptZoom = example.newZoom(kit, "Script")
	script := code.New(example.scriptZoom.Kit())
	example.script = script
	example.scriptZoom.Part(script)
	script.SetText("harvest.go", harvestScript)
	script.Selecting = code.ByText
	script.Style = func(kind syntax.Kind, _ syntax.Kind) look.Style {
		switch kind {
		case syntax.Keyword:
			return look.Bold
		case syntax.Comment:
			return look.Italic
		}
		return 0
	}
	beside := make([]code.MarginLine, script.Lines())
	for line := range beside {
		beside[line] = code.MarginLine{Text: "May, the orchard", Key: "orchard", Dim: true}
		if line >= 9 {
			beside[line] = code.MarginLine{Text: "June, the scales", Key: "scales"}
		}
	}
	script.SetMargin(&code.Margin{Lines: beside})
	script.OnMarginClick = func(key string, line int) {
		example.status.Left = fmt.Sprintf("Script: line %d is from the %s", line+1, key)
	}
	script.OnHover = func(name code.Name) (int, int, bool) {
		_, ok := declared(name.Text)
		return name.Start, name.End, ok
	}
	script.OnNavigate = func(name code.Name) {
		if to, ok := declared(name.Text); ok {
			example.trail.Push(script.Place())
			script.Mark(to)
		}
	}
	script.OnBack, script.OnForward = example.scriptBack, example.scriptForward
}

func (example *example) scriptBack() {
	if place, ok := example.trail.Back(example.script.Place()); ok {
		example.script.Restore(place)
	}
}

func (example *example) scriptForward() {
	if place, ok := example.trail.Forward(example.script.Place()); ok {
		example.script.Restore(place)
	}
}

// declared is where the script declares a name.
func declared(name string) (code.Piece, bool) {
	unit, ok := units.FindGoSymbol(harvestScript, name)
	if !ok {
		return code.Piece{}, false
	}
	lines := strings.Split(harvestScript, "\n")
	for line := unit.First; line <= unit.Last; line++ {
		for _, word := range []string{"func ", "type "} {
			if strings.HasPrefix(lines[line], word+name) {
				return code.Piece{Line: line, Start: len(word), End: len(word) + len(name)}, true
			}
		}
	}
	return code.Piece{}, false
}

// zoomTabs zooms the tab under the mouse: Notes, Script or Harvest, the other
// tabs staying as they are. Over a diagram in the harvest, Ctrl+wheel
// is the diagram's.
func (example *example) zoomTabs() {
	point := stdimage.Pt(ebiten.CursorPosition())
	switch {
	case example.sides.Value() == "notes" && point.In(example.notesPage.GetWidget().Rect):
		example.notesZoom.Keys()
		example.notesZoom.Wheel()
	case example.sides.Value() == "script" && point.In(example.script.GetWidget().Rect):
		example.scriptZoom.Keys()
		example.scriptZoom.Wheel()
	case example.sides.Value() == "harvest" && point.In(example.harvest.GetWidget().Rect):
		example.harvestZoom.Keys()
		if !example.harvest.DiagramAt(point) {
			example.harvestZoom.Wheel()
		}
	}
}

// weighBefore and weighScript are a script in Python, before and after.
const weighBefore = `"""Weighs the baskets."""

class Scale:
    def weigh(self, basket):
        return basket.kilos
`

const weighScript = `"""Weighs the baskets."""

EMPTY = 0.4  # kilos

class Scale:
    def weigh(self, basket):
        return max(basket.kilos - EMPTY, 0)

    @property
    def label(self) -> str:
        return f"less {EMPTY:.1f} kg for the basket"
`

// harvestScript is shown as code.
const harvestScript = `package harvest

// Basket is what was picked of one fruit.
type Basket struct {
	Fruit string
	Kilos float64
}

// Total is the kilos of every basket.
func Total(baskets []Basket) float64 {
	total := 0.0
	for _, basket := range baskets {
		total += basket.Kilos
	}
	return total
}
`

// harvestBefore is the script before its last change.
const harvestBefore = `package harvest

// Basket is what was picked of one fruit.
type Basket struct {
	Fruit string
	Kilos float64
}

// Total is the weight of every basket.
func Total(baskets []Basket) float64 {
	sum := 0.0
	for _, basket := range baskets {
		sum += basket.Kilos
	}
	return sum
}
`

// harvestReport is the season's harvest in Markdown: a pie, bars with a
// line over them on an axis fixed to a range, and bars laid along.
const harvestReport = "# Harvest\n\n" +
	"The season's fruit, as the garden book has it. Hover a chart for its numbers; " +
	"a click on a legend entry hides or shows it.\n\n" +
	"## What was picked\n\n" +
	"```mermaid\n" + `pie showData title Kilos picked
    "Apples" : 420
    "Pears" : 180
    "Plums" : 95
    "Cherries" : 60
    "Damsons" : 25
` + "```\n\n" +
	"## Month by month\n\n" +
	"The bars are each year's kilos, the line the five-year average; " +
	"the axis starts at 20, so the small months still show.\n\n" +
	"```mermaid\n" + `xychart-beta
    title "Kilos a month"
    x-axis "Month" [Jun, Jul, Aug, Sep, Oct]
    y-axis "Kilos" 20 --> 260
    bar "2025" [40, 90, 210, 240, 120]
    bar "2026" [55, 110, 190, 250, 130]
    line "Average" [45, 95, 200, 230, 110]
` + "```\n\n" +
	"## Where it went\n\n" +
	"```mermaid\n" + `xychart-beta horizontal
    title "Kilos by buyer"
    x-axis [Harbour market, Hill market, Juice press, Neighbours]
    bar [310, 190, 210, 70]
` + "```\n\n" +
	"Anything not a chart Mermaid knows shows as its code, with the reason:\n\n" +
	"```mermaid\ngantt\n    title Next season\n```\n"

const marketDay = `sequenceDiagram
    autonumber
    actor Buyer
    participant Stall
    participant Van as The van
    Buyer->>+Stall: A kilo of cherries?
    alt in the crates
        Stall-->>Buyer: Here you are
    else sold out
        Stall-)Van: Bring more cherries
        Note right of Van: Back from the orchard<br>in an hour
        Van-->>Stall: Two crates
        Stall-->>Buyer: Come back at ten
    end
    loop every Saturday
        Buyer->>Stall: The usual
    end
    Stall->>Stall: Count the takings
    Stall-->>-Buyer: Receipt
`

// fruitColours are the colours of the fruit's chips.
var fruitColours = map[string]color.Color{
	"apple":  color.RGBA{R: 200, G: 40, B: 40, A: 255},
	"banana": color.RGBA{R: 230, G: 200, B: 50, A: 255},
	"cherry": color.RGBA{R: 140, G: 20, B: 40, A: 255},
	"damson": color.RGBA{R: 90, G: 50, B: 120, A: 255},
}

// showCard puts the fruit picked on the card: its name, a button to open
// its details, and its colour and plant as chips.
func (example *example) showCard(picked string) {
	if example.card == nil || picked == "" {
		return
	}
	kit := example.kit
	open := kit.FlatButton("Open", "Opens its details", func() {
		example.openLink(detail.Link{Kind: "fruit", ID: picked})
	})
	card := kit.Card()
	facts := fruitFacts[picked]
	card.AddChild(kit.CardTitle(picked, open), kit.Chips(nil, kit.Chip(facts[0], fruitColours[picked]), kit.Chip(facts[1], nil)))
	counted := code.NewSnippet(kit, code.ExcerptOf("harvest.go", harvestScript, 11, 13))
	counted.GetWidget().LayoutData = widget.RowLayoutData{Stretch: true}
	card.AddChild(counted)
	example.card.RemoveChildren()
	example.card.AddChild(kit.Entering(card, time.Now(), 180*time.Millisecond))
}

// makeTotals makes the panel of totals over the table: what the sales
// shown come to, following the filter. It floats, so the user can drag
// it off what they want to read.
func (example *example) makeTotals(kit widgets.Kit) {
	example.totals = panel.New(kit, example.window, panel.Options{Title: "Totals", Width: 220, Resizable: true})
	example.totalsText = widget.NewText(widget.TextOpts.Text("", kit.TextFace(), kit.Theme.Text))
	example.totals.Content().AddChild(example.totalsText)
	example.dock = panel.NewDock(kit, example.window, func() stdimage.Rectangle { return example.beside.GetWidget().Rect })
	example.totals.SetDock(example.dock)
	// Put away, the totals still say what was sold.
	example.totals.SetChipLabel(func() string { return "Totals · " + chart.FormatValue(example.soldShown) + " sold" })
	example.totals.Restore(example.totalsLeft)
	example.totals.OnChange = func(state panel.State) { example.totalsLeft = state }
	example.window.AddPoll(example.pollTotals)
	example.totals.Show()
}

// pollTotals sums the sales shown when they change, and puts the panel
// at the table's top right once the table has its place.
func (example *example) pollTotals() {
	shown := example.sales.Shown()
	if example.totalsText.Label == "" || !slices.Equal(shown, example.totalsOf) {
		example.totalsOf = slices.Clone(shown)
		var kilos, sales float64
		for _, index := range shown {
			cells := example.sales.Rows()[index].Cells
			kilos += cells[3].Number
			sales += cells[5].Number
		}
		example.soldShown = sales
		example.totalsText.Label = fmt.Sprintf("%s sales shown\n%s kilos\n%s sold",
			chart.FormatValue(float64(len(shown))), chart.FormatValue(kilos), chart.FormatValue(sales))
		example.totals.Fit()
	}
	area := example.sales.GetWidget().Rect
	if !example.totals.Placed() && !area.Empty() {
		margin := int(24 * example.kit.Factor())
		example.totals.Place(stdimage.Pt(area.Max.X-example.totals.Width()-margin, area.Min.Y+2*margin))
	}
}

// toggleFollowing has the window follow the monitor's density, or stay at
// the scale it has, and says which.
func (example *example) toggleFollowing() {
	if example.window.Following() {
		example.window.Follow(nil)
		example.window.Notices.Notify(fmt.Sprintf("The scale stays at %g", example.scaling.Scale()))
		return
	}
	example.window.Follow(example.scaling)
	example.window.Notices.Notify("Following the monitor's density")
}
