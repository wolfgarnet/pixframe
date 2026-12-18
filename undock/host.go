package undock

import (
	"bytes"
	"cmp"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"reflect"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/look"
)

// Window sizes a viewer opens at, before scaling, when Options leaves
// them out.
const (
	defaultWidth  = 800
	defaultHeight = 500
)

// Host is the app's side: it opens viewers and answers what they ask.
// Make it with NewHost; it answers from the window's polls, on the UI's
// goroutine, under modals and blocked screens too.
type Host struct {
	kinds    *Kinds
	window   *pixframe.Window
	options  HostOptions
	handlers map[string]handler
	start    func(extra []*os.File) (connection, error)
	viewers  []*remote
	// position is where the app's window is on the desktop; opened
	// counts the viewers opened, to cascade them from it.
	position func() (int, int)
	opened   int
	// themeTick counts to the next look at the theme.
	themeTick int
}

// Viewers cascade from the app's window, a step further each, and after
// cascadeSteps begin again.
const (
	cascadeStep  = 32
	cascadeSteps = 8
)

// themeTicks is how often the host looks whether the app's theme changed:
// writing it out walks every colour, which needn't be sixty times a
// second.
const themeTicks = 20

// HostOptions are what viewers take from the app, besides their kind and
// payload.
type HostOptions struct {
	// Theme is the app's theme as look.SourceOf writes it, read at each
	// Open. Nil sends the window's Theme, with its Effect: enough for a
	// theme with no colours of its own.
	Theme func() look.Source
	// Icon is the viewers' icon; nil is the one given to pixframe.SetIcon.
	Icon image.Image
	// Class is the X11 class the app runs with, so the taskbar groups its
	// viewers with it.
	Class string
	// Outlive keeps viewers open when the app quits, or crashes, with what
	// they show; their asks fail. By default they close with it.
	Outlive bool
}

// Options are a viewer's window: its title, and its size before scaling,
// 800×500 when left out.
type Options struct {
	Title  string
	Width  int
	Height int
}

// handler answers an ask: the request as written, and where to send the
// answer, from any goroutine.
type handler func(body []byte, answer func(body []byte, err error))

// connection is a started viewer: what it sends, where to write to it,
// and how to wait for it to end.
type connection struct {
	reader io.Reader
	writer io.WriteCloser
	wait   func() error
}

// remote is a viewer the app opened, and the asks only it may make,
// as for the detail of the rows it was sent.
type remote struct {
	channel  *channel
	handlers map[string]handler
	// theme is the theme it was last sent.
	theme theme
	// gone, when set, is called once the viewer has closed.
	gone func()
}

// NewHost makes the app's side for its window.
func NewHost(kinds *Kinds, window *pixframe.Window, options HostOptions) *Host {
	host := &Host{kinds: kinds, window: window, options: options, handlers: map[string]handler{}, start: startProcess,
		position: ebiten.WindowPosition}
	window.AddPoll(host.poll)
	return host
}

// Handle answers the asks named name, on the UI's goroutine. A handler
// that works for long answers from the background with HandleLater, as it
// would hold the app up.
func Handle[Request any, Answer any](host *Host, name string, handle func(request Request) (Answer, error)) {
	HandleLater(host, name, func(request Request, answer func(answer Answer, err error)) {
		answer(handle(request))
	})
}

// HandleLater answers the asks named name: handle is called on the UI's
// goroutine, and calls answer once, from any goroutine, when it has the
// answer. A name taken is the app's mistake, and panics.
func HandleLater[Request any, Answer any](host *Host, name string, handle func(request Request, answer func(answer Answer, err error))) {
	if _, taken := host.handlers[name]; taken {
		panic(fmt.Sprintf("undock: asks named %q are answered already", name))
	}
	host.handlers[name] = handlerOf(name, handle)
}

// handlerOf reads an ask's request, and writes handle's answer.
func handlerOf[Request any, Answer any](name string, handle func(request Request, answer func(answer Answer, err error))) handler {
	return func(body []byte, reply func(body []byte, err error)) {
		var request box[Request]
		if err := decode(body, &request); err != nil {
			reply(nil, fmt.Errorf("reading the ask %s: %w", name, err))
			return
		}
		handle(request.Value, func(answer Answer, err error) {
			if err != nil {
				reply(nil, err)
				return
			}
			written, err := encode(box[Answer]{Value: answer})
			if err != nil {
				reply(nil, fmt.Errorf("writing the answer to %s: %w", name, err))
				return
			}
			reply(written, nil)
		})
	}
}

// Open starts a viewer of a kind and sends it the payload. The payload is
// checked and written before anything starts, so a payload of the wrong
// type, or one gob can't write, starts nothing.
func (host *Host) Open(kindName string, payload any, options Options) error {
	_, err := host.open(kindName, payload, options, nil)
	return err
}

// open starts a viewer, given its frames' memory when it has frames.
func (host *Host) open(kindName string, payload any, options Options, frames *frames) (*remote, error) {
	kind, ok := host.kinds.kinds[kindName]
	if !ok {
		return nil, fmt.Errorf("no kind of window is named %q", kindName)
	}
	body, err := kind.encode(payload)
	if err != nil {
		return nil, fmt.Errorf("writing what the window is sent: %w", err)
	}
	header, err := host.hello(options)
	if err != nil {
		return nil, err
	}
	var extra []*os.File
	if frames != nil {
		header.FrameWidth, header.FrameHeight = frames.width, frames.height
		extra = []*os.File{frames.file}
	}
	greeting, err := encode(header)
	if err != nil {
		return nil, fmt.Errorf("writing the window's look: %w", err)
	}
	started, err := host.start(extra)
	if err != nil {
		return nil, fmt.Errorf("starting the window: %w", err)
	}
	link := newChannel(started.reader, started.writer)
	// Neither fails: the channel is new.
	_ = link.send(message{Kind: helloMessage, Body: greeting})
	_ = link.send(message{Kind: payloadMessage, Name: kindName, Body: body})
	opened := &remote{channel: link, handlers: map[string]handler{}, theme: header.Theme}
	host.viewers = append(host.viewers, opened)
	// Reaped, so no process is left a zombie.
	go func() { _ = started.wait() }()
	return opened, nil
}

// Windows is how many viewers are open.
func (host *Host) Windows() int { return len(host.viewers) }

// hello is the window a viewer makes, in the app's look.
func (host *Host) hello(options Options) (hello, error) {
	header := hello{Version: version, Title: options.Title, Width: options.Width, Height: options.Height,
		Scale: host.window.Scale, Class: host.options.Class, Outlive: host.options.Outlive,
		Follow: host.window.Following()}
	left, top := host.position()
	step := cascadeStep * (host.opened%cascadeSteps + 1)
	header.X, header.Y = left+step, top+step
	host.opened++
	if header.Width <= 0 {
		header.Width = defaultWidth
	}
	if header.Height <= 0 {
		header.Height = defaultHeight
	}
	written, err := host.theme()
	if err != nil {
		return hello{}, err
	}
	header.Theme = written
	icon := host.options.Icon
	if icon == nil {
		icon = pixframe.Icon()
	}
	if icon != nil {
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, icon); err != nil {
			return hello{}, fmt.Errorf("writing the window's icon: %w", err)
		}
		header.Icon = buffer.Bytes()
	}
	return header, nil
}

// theme is the app's theme as it is now, written for the wire.
func (host *Host) theme() (theme, error) {
	var source look.Source
	switch {
	case host.options.Theme != nil:
		source = host.options.Theme()
	case host.window.Theme != nil:
		source = look.SourceOf(*host.window.Theme)
		// A live theme holds colours only: the effect is the window's.
		if host.window.Effect != nil {
			source.Effect = look.EffectSourceOf(host.window.Effect())
		}
	}
	written, err := themeOf(source)
	if err != nil {
		return theme{}, fmt.Errorf("writing the window's theme: %w", err)
	}
	return written, nil
}

// CloseAll closes every viewer the app opened.
func (host *Host) CloseAll() {
	for _, viewer := range host.viewers {
		host.close(viewer)
	}
	host.viewers = nil
}

// close closes a viewer: it is sent a close, and its channel ends.
func (host *Host) close(viewer *remote) {
	_ = viewer.channel.send(message{Kind: closeMessage})
	viewer.channel.close()
	if viewer.gone != nil {
		viewer.gone()
		viewer.gone = nil
	}
}

// syncTheme sends the app's theme to the viewers that have another, as
// when the user picked one: they follow.
func (host *Host) syncTheme() {
	written, err := host.theme()
	if err != nil {
		return
	}
	var body []byte
	for _, viewer := range host.viewers {
		if reflect.DeepEqual(viewer.theme, written) {
			continue
		}
		if body == nil {
			if body, err = encode(written); err != nil {
				return
			}
		}
		if viewer.channel.send(message{Kind: themeMessage, Body: body}) == nil {
			viewer.theme = written
		}
	}
}

// poll takes what viewers sent: asks to answer, and windows that failed
// or closed.
func (host *Host) poll() {
	// A handler may open another viewer while this goes through them.
	current := host.viewers
	host.viewers = nil
	var kept []*remote
	for _, viewer := range current {
		messages, gone := viewer.channel.received()
		for _, got := range messages {
			host.take(viewer, got)
		}
		if gone {
			viewer.channel.close()
			if viewer.gone != nil {
				viewer.gone()
			}
			continue
		}
		kept = append(kept, viewer)
	}
	host.viewers = append(kept, host.viewers...)
	if len(host.viewers) == 0 {
		return
	}
	host.themeTick++
	if host.themeTick >= themeTicks {
		host.themeTick = 0
		host.syncTheme()
	}
}

func (host *Host) take(viewer *remote, got message) {
	switch got.Kind {
	case askMessage:
		reply := func(body []byte, err error) {
			answer := message{Kind: answerMessage, ID: got.ID, Body: body}
			if err != nil {
				// An empty text would read as no error.
				answer.Error = cmp.Or(err.Error(), "failed")
			}
			// A viewer closed meanwhile wants no answer.
			_ = viewer.channel.send(answer)
		}
		handle, ok := viewer.handlers[got.Name]
		if !ok {
			handle, ok = host.handlers[got.Name]
		}
		if !ok {
			reply(nil, fmt.Errorf("the app answers no ask named %q", got.Name))
			return
		}
		handle(got.Body, reply)
	case failedMessage:
		host.window.Notices.Notify("Not undocked: " + got.Error)
	}
}
