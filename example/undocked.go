package main

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"math"
	"time"

	"github.com/ebitenui/ebitenui/widget"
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
	undock.Register(kinds, "apple", buildApple)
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

// turnSize is the side of the turning apple's frames, in pixels.
const turnSize = 128

// turning is the apple streamed to a window of its own: only the app
// makes its frames, as a game's view in an editor.
type turning struct {
	stream *undock.Stream
	icon   image.Image
	// angle is the apple's turn, step how far it turns a tick; paused
	// stops it.
	angle  float64
	step   float64
	paused bool
	pixels []byte
}

// appleWindow is what the apple's window is sent: nothing, as the frames
// come through memory.
type appleWindow struct{}

// appleAsk asks the app to change how the apple turns.
type appleAsk struct{}

// buildApple makes the apple's window: the frames, and under them buttons
// that ask the app to pause the apple or turn it the other way. The
// status line follows the turns, from each frame's tag.
func buildApple(viewer *undock.Viewer, _ appleWindow) error {
	frames, err := viewer.Frames()
	if err != nil {
		return err
	}
	frames.OnFrame = func(tag uint64) { viewer.Status.Left = fmt.Sprintf("Turn %d", tag) }
	var pause *widget.Button
	pause = viewerButton(viewer, "Pause", func() {
		undock.Ask(viewer, "apple.pause", appleAsk{}, func(paused bool, err error) {
			if err != nil {
				viewer.Window.Notices.Notify("Not paused: " + err.Error())
				return
			}
			pause.Text().Label = map[bool]string{true: "Play", false: "Pause"}[paused]
		})
	})
	reverse := viewerButton(viewer, "Reverse", func() {
		undock.Ask(viewer, "apple.reverse", appleAsk{}, func(struct{}, error) {})
	})
	controls := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Padding(widget.NewInsetsSimple(int(8*viewer.Kit.Factor()))),
		widget.RowLayoutOpts.Spacing(int(8*viewer.Kit.Factor())),
	)))
	controls.AddChild(pause, reverse)
	content := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true, false}),
	)))
	content.AddChild(frames, controls)
	viewer.SetContent(content)
	return nil
}

// viewerButton is a button in an undocked window's house style.
func viewerButton(viewer *undock.Viewer, label string, clicked func()) *widget.Button {
	kit := viewer.Kit
	theme := kit.Theme
	colours := &widget.ButtonTextColor{Idle: theme.Text, Hover: theme.Text, Pressed: theme.Text}
	padding := int(12 * kit.Factor())
	return widget.NewButton(
		widget.ButtonOpts.Image(kit.ToggleImage(false)),
		widget.ButtonOpts.Text(label, kit.TextFace(), colours),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: padding, Right: padding, Top: padding / 2, Bottom: padding / 2}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { clicked() }),
	)
}

// streamApple opens the apple's window and streams the turning apple to
// it. A click on the apple says where it fell.
func (example *example) streamApple() {
	if example.turning != nil && example.turning.stream.Open() {
		example.window.Notices.Notify("The apple is turning already")
		return
	}
	title := undockTitle("Apple")
	stream, err := example.undocks.OpenStreaming("apple", appleWindow{}, undock.StreamOptions{
		Options:    undock.Options{Title: title, Width: 360, Height: 440},
		FrameWidth: turnSize, FrameHeight: turnSize,
	})
	if err != nil {
		example.undocked(title, err)
		return
	}
	spun := &turning{stream: stream, icon: appleIcon(), step: 0.03, pixels: make([]byte, turnSize*turnSize*4)}
	stream.OnClick = func(point image.Point) {
		example.window.Notices.Notify(fmt.Sprintf("Clicked the apple at %d, %d", point.X, point.Y))
	}
	example.turning = spun
	example.undocked(title, nil)
}

// pauseApple answers the apple's window: it pauses the apple, or lets it
// turn again, and says which.
func (example *example) pauseApple(appleAsk) (bool, error) {
	if example.turning == nil {
		return false, errors.New("the apple isn't turning")
	}
	example.turning.paused = !example.turning.paused
	return example.turning.paused, nil
}

// reverseApple answers the apple's window: the apple turns the other way.
func (example *example) reverseApple(appleAsk) (struct{}, error) {
	if example.turning == nil {
		return struct{}{}, errors.New("the apple isn't turning")
	}
	example.turning.step = -example.turning.step
	return struct{}{}, nil
}

// turnApple, a poll, draws the apple a step further and sends it.
func (example *example) turnApple() {
	spun := example.turning
	if spun == nil {
		return
	}
	if !spun.stream.Open() {
		example.turning = nil
		return
	}
	if spun.paused {
		return
	}
	spun.angle += spun.step
	spun.stream.Tag++
	spun.draw()
	if err := spun.stream.SendPixels(spun.pixels); err != nil {
		example.turning = nil
	}
}

// draw draws the apple turned by its angle into the pixels, each from the
// icon's nearest, with alpha premultiplied.
func (spun *turning) draw() {
	bounds := spun.icon.Bounds()
	scale := float64(bounds.Dx()) / turnSize
	cosine, sine := math.Cos(spun.angle), math.Sin(spun.angle)
	centre := float64(turnSize) / 2
	for y := range turnSize {
		for x := range turnSize {
			across, down := float64(x)-centre, float64(y)-centre
			sourceX := int((across*cosine+down*sine)*scale + float64(bounds.Dx())/2)
			sourceY := int((-across*sine+down*cosine)*scale + float64(bounds.Dy())/2)
			at := (y*turnSize + x) * 4
			if sourceX < 0 || sourceY < 0 || sourceX >= bounds.Dx() || sourceY >= bounds.Dy() {
				copy(spun.pixels[at:at+4], []byte{0, 0, 0, 0})
				continue
			}
			red, green, blue, alpha := spun.icon.At(bounds.Min.X+sourceX, bounds.Min.Y+sourceY).RGBA()
			spun.pixels[at], spun.pixels[at+1], spun.pixels[at+2], spun.pixels[at+3] = byte(red>>8), byte(green>>8), byte(blue>>8), byte(alpha>>8)
		}
	}
}
