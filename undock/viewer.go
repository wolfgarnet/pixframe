package undock

import (
	"bytes"
	"errors"
	"fmt"
	"image/png"
	"log"
	"maps"
	"os"
	"slices"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/clip"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/menu"
	"github.com/wolfgarnet/pixframe/status"
	"github.com/wolfgarnet/pixframe/widgets"
)

// environment marks a process started as a viewer. Not a flag: apps parse
// their own flags, and would refuse one of ours.
const environment = "PIXFRAME_UNDOCK"

// ErrAppClosed is an ask the app can't answer: it has quit, or crashed.
var ErrAppClosed = errors.New("the app is closed")

// ServeOptions are what a viewer takes from the app's code, not from the
// app's process.
type ServeOptions struct {
	// Text makes the face the window's text is in, at a scale, as the
	// app's own window has it; nil is the kit's Go Mono.
	Text func(scale float64) (*text.Face, error)
	// Formats write a chart's values, by the names the app gives
	// Host.OpenChart: a chart's Format is a function, and doesn't cross.
	Formats map[string]func(value float64) string
}

// Viewer is an undocked window, as a kind's builder gets it: the kit and
// the window to make the view with, the menu bar and status bar, and the
// app to ask. The builder puts its view in with SetContent.
type Viewer struct {
	Kit    widgets.Kit
	Window *pixframe.Window
	Status *status.Bar
	// Theme is the app's theme as sent: an app with colours of its own
	// makes its theme from it with look.Make. Kit's theme has the
	// window's colours of it, and follows when the app's changes.
	Theme look.Source
	// OnTheme, when set, is called when the app's theme changed, after
	// Theme and the kit's colours: for a builder's own colours.
	OnTheme func()

	// theme is the window's colours, and live reads them, so what is made
	// with the kit follows when they change.
	theme   look.Theme
	live    look.Theme
	menus   *menu.Bar
	content *widget.Container
	shown   widget.PreferredSizeLocateableWidget
	channel *channel
	// pending are the asks not answered, by ID; asked numbers them.
	pending map[uint64]func(body []byte, err error)
	asked   uint64
	// later are answers to give at the next poll: an ask that failed
	// before it was sent still answers on the UI's goroutine, after Ask.
	later []func()
	// appClosed says the app is gone: asks fail at once.
	appClosed bool
	options   ServeOptions
	// outlive keeps the window open when the app is gone.
	outlive bool
	// details show what links open, asked of the app; nil until a
	// snapshot with links makes them.
	details *detail.Stack
	// memory maps the frames' memory the app gave, for a stream.
	memory func(size int) ([]byte, error)
	// frameWidth and frameHeight are the frames' size, 0 for none;
	// frames their view, once made.
	frameWidth  int
	frameHeight int
	frames      *FrameView
}

// Serve runs this process as a viewer when the app started it as one,
// and says so: main then returns. Otherwise it returns false at once.
// Call it first in main, before the app opens its database, takes a lock,
// or reads or writes its settings: a viewer runs the app's binary, and
// would do all that again. What a viewer needs that only the app holds,
// it asks for.
func Serve(kinds *Kinds, options ServeOptions) bool {
	if os.Getenv(environment) != "1" {
		return false
	}
	// So nothing the viewer starts takes itself for one.
	_ = os.Unsetenv(environment)
	if err := serve(kinds, options); err != nil {
		log.Print("undocked window: " + err.Error())
	}
	return true
}

func serve(kinds *Kinds, options ServeOptions) error {
	reader, writer, err := viewerFiles()
	if err != nil {
		return err
	}
	link := newChannel(reader, writer)
	defer link.flushed()
	defer link.close()
	viewer, header, err := open(kinds, link, options, clip.Open(), viewerMemory)
	if err != nil {
		return err
	}
	ebiten.SetWindowSize(header.Width, header.Height)
	ebiten.SetWindowPosition(header.X, header.Y)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if len(header.Icon) > 0 {
		if icon, err := png.Decode(bytes.NewReader(header.Icon)); err == nil {
			pixframe.SetIcon(icon)
		}
	}
	if err := ebiten.RunGameWithOptions(viewer.Window, &ebiten.RunGameOptions{X11ClassName: header.Class}); err != nil {
		_ = link.send(message{Kind: failedMessage, Error: err.Error()})
		return fmt.Errorf("running the window: %w", err)
	}
	return nil
}

// open reads what the app sent and builds the viewer from it. When it
// can't, it tells the app why.
func open(kinds *Kinds, link *channel, options ServeOptions, clipboard widgets.Clipboard, memory func(size int) ([]byte, error)) (*Viewer, hello, error) {
	viewer, header, err := build(kinds, link, options, clipboard, memory)
	if err != nil {
		_ = link.send(message{Kind: failedMessage, Error: err.Error()})
		return nil, hello{}, err
	}
	return viewer, header, nil
}

func build(kinds *Kinds, link *channel, options ServeOptions, clipboard widgets.Clipboard, memory func(size int) ([]byte, error)) (*Viewer, hello, error) {
	first, err := link.next()
	if err != nil {
		return nil, hello{}, fmt.Errorf("waiting for the app: %w", err)
	}
	if first.Kind != helloMessage {
		return nil, hello{}, errors.New("the app sent no window to make")
	}
	var header hello
	if err := decode(first.Body, &header); err != nil {
		return nil, hello{}, fmt.Errorf("reading the window to make: %w", err)
	}
	if header.Version != version {
		return nil, hello{}, fmt.Errorf("the app speaks version %d, the window %d: start the app again", header.Version, version)
	}
	second, err := link.next()
	if err != nil {
		return nil, hello{}, fmt.Errorf("waiting for what to show: %w", err)
	}
	kind, ok := kinds.kinds[second.Name]
	if second.Kind != payloadMessage || !ok {
		return nil, hello{}, fmt.Errorf("no kind of window is named %q", second.Name)
	}
	viewer, err := newViewer(header, link, options, clipboard)
	if err != nil {
		return nil, hello{}, err
	}
	viewer.memory = memory
	viewer.frameWidth, viewer.frameHeight = header.FrameWidth, header.FrameHeight
	if err := kind.build(viewer, second.Body); err != nil {
		return nil, hello{}, fmt.Errorf("making the %s window: %w", second.Name, err)
	}
	return viewer, header, nil
}

// newViewer makes the window around the view: the menu bar, where the view
// goes, and the status bar, in the app's look.
func newViewer(header hello, link *channel, options ServeOptions, clipboard widgets.Clipboard) (*Viewer, error) {
	viewer := &Viewer{Theme: header.Theme.source(), channel: link, pending: map[uint64]func([]byte, error){}, options: options,
		outlive: header.Outlive}
	made, _, err := look.Make(look.Dark, header.Theme.chrome())
	if err != nil {
		return nil, fmt.Errorf("making the app's theme: %w", err)
	}
	viewer.theme = made
	viewer.live = look.Live(&viewer.theme)
	scale := header.Scale
	if scale <= 0 {
		scale = 1
	}
	kit := widgets.Kit{Theme: &viewer.live, Scale: scale, Clipboard: clipboard}
	if options.Text != nil {
		face, err := options.Text(scale)
		if err != nil {
			return nil, fmt.Errorf("making the window's face: %w", err)
		}
		kit.Text = face
	}
	if header.Follow {
		kit.Scaling = viewerScaling(scale, kit.Text, options)
		kit.Text = nil
	}
	viewer.Kit = kit
	window := &pixframe.Window{Theme: &viewer.live, Face: kit.TextFace(), Scale: scale}
	if kit.Scaling != nil {
		window.Follow(kit.Scaling)
	}
	window.Effect = func() look.Effect { return viewer.theme.Effect }
	viewer.Window = window

	viewer.menus = menu.New(kit, []menu.Menu{viewer.windowMenu()})
	viewer.menus.Register(window)
	viewer.Status = status.New(kit)
	viewer.Status.Notices = &window.Notices
	viewer.Status.Right = "Escape twice closes"
	viewer.content = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
	)))
	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(viewer.live.Background)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true, false}),
		)),
	)
	root.AddChild(viewer.menus, viewer.content, viewer.Status)
	window.UI = &ebitenui.UI{Container: root}
	window.AddPoll(viewer.poll)
	window.SetTitle(header.Title)
	return viewer, nil
}

// viewerScaling is a viewer's scale when it follows its monitor's
// density, the app's face made again at each; a face that fails keeps the
// one it had.
func viewerScaling(scale float64, face *text.Face, options ServeOptions) *widgets.Scaling {
	if options.Text == nil {
		return widgets.NewScaling(scale, nil)
	}
	held := *face
	return widgets.NewScaling(scale, func(at float64) (text.Face, text.Face) {
		made, err := options.Text(at)
		if err == nil {
			held = *made
		}
		return held, nil
	})
}

// windowMenu is the menu every viewer has, last on its bar.
func (viewer *Viewer) windowMenu() menu.Menu {
	return menu.Menu{Name: "&Window", Items: []menu.Item{
		menu.Action(pixframe.Action{Name: "Close", Key: "esc esc", Run: viewer.Window.Quit}),
	}}
}

// SetContent puts the view in the window, in place of what was there.
func (viewer *Viewer) SetContent(content widget.PreferredSizeLocateableWidget) {
	viewer.content.RemoveChildren()
	viewer.content.AddChild(content)
	viewer.shown = content
}

// Content is the view put in with SetContent, or nil.
func (viewer *Viewer) Content() widget.PreferredSizeLocateableWidget { return viewer.shown }

// SetMenus puts the view's menus on the bar, before the Window menu.
func (viewer *Viewer) SetMenus(menus []menu.Menu) {
	viewer.menus.SetMenus(append(slices.Clone(menus), viewer.windowMenu()))
}

// AppClosed says the app has gone: what the window holds stays, and asks
// fail with ErrAppClosed.
func (viewer *Viewer) AppClosed() bool { return viewer.appClosed }

// Close ends the window's link to the app, as closing the window does.
func (viewer *Viewer) Close() { viewer.channel.close() }

// Ask asks the app, which answers with the handler it gave the name to
// (see Handle). done gets the answer, or why there is none, on the UI's
// goroutine, at a later tick: the window goes on meanwhile. The request
// crosses by encoding/gob, as a payload does, and an error crosses as its
// text, but for ErrAppClosed.
func Ask[Request any, Answer any](viewer *Viewer, name string, request Request, done func(answer Answer, err error)) {
	fail := func(err error) {
		viewer.later = append(viewer.later, func() {
			var none Answer
			done(none, err)
		})
	}
	if viewer.appClosed {
		fail(ErrAppClosed)
		return
	}
	body, err := encode(box[Request]{Value: request})
	if err != nil {
		fail(fmt.Errorf("writing the ask %s: %w", name, err))
		return
	}
	viewer.asked++
	id := viewer.asked
	if err := viewer.channel.send(message{Kind: askMessage, ID: id, Name: name, Body: body}); err != nil {
		fail(ErrAppClosed)
		return
	}
	viewer.pending[id] = func(body []byte, err error) {
		var answer box[Answer]
		if err == nil {
			if failed := decode(body, &answer); failed != nil {
				err = fmt.Errorf("reading the answer to %s: %w", name, failed)
			}
		}
		done(answer.Value, err)
	}
}

// poll gives answers that came, and fails what waits once the app is
// gone.
func (viewer *Viewer) poll() {
	later := viewer.later
	viewer.later = nil
	for _, give := range later {
		give()
	}
	messages, gone := viewer.channel.received()
	for _, got := range messages {
		switch got.Kind {
		case closeMessage:
			viewer.Window.QuitNow()
			continue
		case themeMessage:
			viewer.takeTheme(got.Body)
			continue
		case answerMessage:
		default:
			continue
		}
		answer, ok := viewer.pending[got.ID]
		if !ok {
			continue
		}
		delete(viewer.pending, got.ID)
		var err error
		if got.Error != "" {
			err = errors.New(got.Error)
		}
		answer(got.Body, err)
	}
	if gone && !viewer.appClosed {
		viewer.appClosed = true
		if viewer.outlive {
			viewer.Window.Notices.Notify("The app has closed; what is shown stays")
		} else {
			viewer.Window.QuitNow()
		}
		for _, id := range slices.Sorted(maps.Keys(viewer.pending)) {
			answer := viewer.pending[id]
			delete(viewer.pending, id)
			answer(nil, ErrAppClosed)
		}
	}
}

// takeTheme follows the app's theme, changed: the kit's colours read the
// new ones, and the builder hears of it.
func (viewer *Viewer) takeTheme(body []byte) {
	var written theme
	if err := decode(body, &written); err != nil {
		return
	}
	made, _, err := look.Make(look.Dark, written.chrome())
	if err != nil {
		viewer.Window.Notices.Notify("The app's theme: " + err.Error())
		return
	}
	viewer.theme = made
	viewer.Theme = written.source()
	if viewer.OnTheme != nil {
		viewer.OnTheme()
	}
}
