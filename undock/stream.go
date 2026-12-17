package undock

import (
	"errors"
	"fmt"
	stdimage "image"
	"image/color"
	"os"
	"slices"
	"sync/atomic"
	"unsafe"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// streamKind is a window of frames the app sends; clickAsk a click in it,
// by the frame's pixels.
const (
	streamKind = reserved + "stream"
	clickAsk   = reserved + "click"
)

// The frames' memory: a header, then three frames, each width × height
// RGBA pixels. Three, so the app always has one to write while the viewer
// reads another, and the one between is the latest: the app never waits,
// and a slow viewer skips frames rather than falling behind.
const (
	// framesHeader holds the state word: which frame is between, and
	// whether it is fresh, not yet taken.
	framesHeader = 64
	frameSlots   = 3
	slotMask     = 3
	freshBit     = 4
)

// ErrStreamClosed is a frame sent to a window that has closed.
var ErrStreamClosed = errors.New("the stream's window is closed")

// StreamOptions are a stream's window, and its frames' size in pixels.
type StreamOptions struct {
	Options
	FrameWidth  int
	FrameHeight int
}

// Stream sends frames the app makes to a window of their own, as a
// game's view in an editor: only the app can make them. The pixels go
// through memory both processes map, not the channel; the latest frame
// wins, so the app never waits for the window. Use it on the UI's
// goroutine.
type Stream struct {
	// OnClick, when set, gets a click in the window, at the frame's pixel
	// it fell on, on the UI's goroutine. Each takes a trip between the
	// processes: fine to pick something, not to play.
	OnClick func(point stdimage.Point)

	host   *Host
	viewer *remote
	memory []byte
	width  int
	height int
	// back is the frame the app writes next.
	back   uint32
	closed bool
}

// streamPayload is what a stream's window is sent: its frames' size. The
// frames come through memory.
type streamPayload struct {
	Width  int
	Height int
}

// framesSize is the memory frames of a size take.
func framesSize(width int, height int) int {
	return framesHeader + frameSlots*width*height*4
}

// state is the frames' state word, which both processes change only
// atomically.
func state(memory []byte) *atomic.Uint32 {
	return (*atomic.Uint32)(unsafe.Pointer(&memory[0]))
}

// slot is a frame's pixels in the memory.
func slot(memory []byte, index uint32, width int, height int) []byte {
	size := width * height * 4
	start := framesHeader + int(index)*size
	return memory[start : start+size]
}

// OpenStream opens a window that shows the frames the app sends it, fit
// to the window.
func (host *Host) OpenStream(options StreamOptions) (*Stream, error) {
	if options.FrameWidth <= 0 || options.FrameHeight <= 0 {
		return nil, fmt.Errorf("a stream's frames are %d×%d: give them a size", options.FrameWidth, options.FrameHeight)
	}
	file, memory, err := newMemory(framesSize(options.FrameWidth, options.FrameHeight))
	if err != nil {
		return nil, err
	}
	// The app writes frame 0 first, the viewer shows frame 2 first, and 1
	// is between, not fresh.
	state(memory).Store(1)
	stream := &Stream{host: host, memory: memory, width: options.FrameWidth, height: options.FrameHeight}
	opened, err := host.open(streamKind, streamPayload{Width: options.FrameWidth, Height: options.FrameHeight}, options.Options, []*os.File{file})
	// The viewer has its own; the app has its mapping.
	file.Close()
	if err != nil {
		unmapMemory(memory)
		return nil, err
	}
	stream.viewer = opened
	opened.gone = stream.release
	opened.handlers[clickAsk] = handlerOf(clickAsk, func(point stdimage.Point, answer func(struct{}, error)) {
		if stream.OnClick != nil {
			stream.OnClick(point)
		}
		answer(struct{}{}, nil)
	})
	return stream, nil
}

// Size is the frames' size in pixels.
func (stream *Stream) Size() (int, int) { return stream.width, stream.height }

// Open says whether the window is still there to send to.
func (stream *Stream) Open() bool { return !stream.closed }

// Send sends an image as the next frame: its pixels are read back from
// the GPU, which is what a frame costs. The image is the frames' size.
// Call it while the game runs, as from Update or Draw.
func (stream *Stream) Send(frame *ebiten.Image) error {
	if stream.closed {
		return ErrStreamClosed
	}
	bounds := frame.Bounds()
	if bounds.Dx() != stream.width || bounds.Dy() != stream.height {
		return fmt.Errorf("a frame of %d×%d for a stream of %d×%d", bounds.Dx(), bounds.Dy(), stream.width, stream.height)
	}
	frame.ReadPixels(slot(stream.memory, stream.back, stream.width, stream.height))
	stream.publish()
	return nil
}

// SendPixels sends pixels as the next frame: RGBA with alpha
// premultiplied, as ebiten's ReadPixels gives them, a row after another.
func (stream *Stream) SendPixels(pixels []byte) error {
	if stream.closed {
		return ErrStreamClosed
	}
	if want := stream.width * stream.height * 4; len(pixels) != want {
		return fmt.Errorf("%d bytes of pixels for frames of %d", len(pixels), want)
	}
	copy(slot(stream.memory, stream.back, stream.width, stream.height), pixels)
	stream.publish()
	return nil
}

// publish makes the frame written the one between, fresh, and takes the
// one that was between to write next.
func (stream *Stream) publish() {
	previous := state(stream.memory).Swap(stream.back | freshBit)
	stream.back = previous & slotMask
}

// Close closes the stream's window.
func (stream *Stream) Close() {
	if stream.closed {
		return
	}
	stream.host.close(stream.viewer)
	stream.host.viewers = slices.DeleteFunc(stream.host.viewers, func(viewer *remote) bool { return viewer == stream.viewer })
}

// release lets the memory go once the window has closed.
func (stream *Stream) release() {
	if stream.closed {
		return
	}
	stream.closed = true
	unmapMemory(stream.memory)
	stream.memory = nil
}

// buildStream makes a stream's window: the frames, fit to it.
func buildStream(viewer *Viewer, payload streamPayload) error {
	if payload.Width <= 0 || payload.Height <= 0 {
		return fmt.Errorf("frames of %d×%d", payload.Width, payload.Height)
	}
	if viewer.memory == nil {
		return errors.New("started with no frames' memory")
	}
	memory, err := viewer.memory(framesSize(payload.Width, payload.Height))
	if err != nil {
		return err
	}
	view := &frameView{
		widget: widget.NewWidget(), memory: memory, width: payload.Width, height: payload.Height, front: 2,
		image:      ebiten.NewImage(payload.Width, payload.Height),
		background: viewer.live.Background,
	}
	view.onClick = func(point stdimage.Point) {
		Ask(viewer, clickAsk, point, func(struct{}, error) {})
	}
	viewer.SetContent(view)
	viewer.Status.Left = fmt.Sprintf("Frames from the app, %d×%d", payload.Width, payload.Height)
	return nil
}

// frameView shows the latest frame, fit to its place and centred, and
// sends clicks on it back.
type frameView struct {
	widget     *widget.Widget
	memory     []byte
	width      int
	height     int
	front      uint32
	image      *ebiten.Image
	background color.Color
	onClick    func(point stdimage.Point)
	// frames counts the frames taken.
	frames int
}

// take takes the latest frame when there is a fresh one.
func (view *frameView) take() {
	words := state(view.memory)
	if words.Load()&freshBit == 0 {
		return
	}
	previous := words.Swap(view.front)
	view.front = previous & slotMask
	view.image.WritePixels(slot(view.memory, view.front, view.width, view.height))
	view.frames++
}

// placed is where the frame is drawn: as large as fits, kept in
// proportion, centred.
func (view *frameView) placed() stdimage.Rectangle {
	area := view.widget.Rect
	if area.Empty() {
		return stdimage.Rectangle{}
	}
	scale := min(float64(area.Dx())/float64(view.width), float64(area.Dy())/float64(view.height))
	width, height := int(float64(view.width)*scale), int(float64(view.height)*scale)
	left := area.Min.X + (area.Dx()-width)/2
	top := area.Min.Y + (area.Dy()-height)/2
	return stdimage.Rect(left, top, left+width, top+height)
}

// pixelAt is the frame's pixel under a point on screen, and whether the
// point is on the frame.
func (view *frameView) pixelAt(point stdimage.Point) (stdimage.Point, bool) {
	placed := view.placed()
	if !point.In(placed) {
		return stdimage.Point{}, false
	}
	return stdimage.Pt(
		(point.X-placed.Min.X)*view.width/placed.Dx(),
		(point.Y-placed.Min.Y)*view.height/placed.Dy(),
	), true
}

func (view *frameView) GetWidget() *widget.Widget { return view.widget }

func (view *frameView) SetLocation(rect stdimage.Rectangle) { view.widget.Rect = rect }

func (view *frameView) PreferredSize() (int, int) { return 0, 0 }

func (view *frameView) Validate() {}

func (view *frameView) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	view.take()
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if pixel, ok := view.pixelAt(stdimage.Pt(ebiten.CursorPosition())); ok && view.onClick != nil {
			view.onClick(pixel)
		}
	}
}

func (view *frameView) Render(screen *ebiten.Image) {
	area := view.widget.Rect
	vector.DrawFilledRect(screen, float32(area.Min.X), float32(area.Min.Y), float32(area.Dx()), float32(area.Dy()), view.background, false)
	placed := view.placed()
	if placed.Empty() {
		return
	}
	options := &ebiten.DrawImageOptions{}
	options.GeoM.Scale(float64(placed.Dx())/float64(view.width), float64(placed.Dy())/float64(view.height))
	options.GeoM.Translate(float64(placed.Min.X), float64(placed.Min.Y))
	options.Filter = ebiten.FilterLinear
	screen.DrawImage(view.image, options)
}
