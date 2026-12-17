package undock

import (
	"encoding/binary"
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

// streamKind is a window of frames alone; clickAsk a click on frames, by
// the frame's pixels.
const (
	streamKind = reserved + "stream"
	clickAsk   = reserved + "click"
)

// The frames' memory: a header, then three frames, each a tag of 8 bytes
// and width × height RGBA pixels. Three, so the app always has one to
// write while the viewer reads another, and the one between is the
// latest: the app never waits, and a slow viewer skips frames rather than
// falling behind.
const (
	// framesHeader holds the state word: which frame is between, and
	// whether it is fresh, not yet taken.
	framesHeader = 64
	tagSize      = 8
	frameSlots   = 3
	slotMask     = 3
	freshBit     = 4
)

// ErrStreamClosed is a frame sent to a window that has closed.
var ErrStreamClosed = errors.New("the stream's window is closed")

// ErrNoFrames is asking for frames in a window opened without them.
var ErrNoFrames = errors.New("the window was opened without frames: open it with OpenStreaming")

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
	// OnClick, when set, gets a click on the frames, at the frame's pixel
	// it fell on, on the UI's goroutine. Each takes a trip between the
	// processes: fine to pick something, not to play.
	OnClick func(point stdimage.Point)
	// Tag goes with each frame sent: a number of the app's, as the
	// frame's number or its time, which the window reads with the frame
	// (FrameView.Tag), so its controls follow without asking.
	Tag uint64

	host   *Host
	viewer *remote
	memory []byte
	width  int
	height int
	// back is the frame the app writes next.
	back   uint32
	closed bool
}

// frames is a viewer's frames as the host opens it: their memory and
// size.
type frames struct {
	file   *os.File
	width  int
	height int
}

// framesSize is the memory frames of a size take.
func framesSize(width int, height int) int {
	return framesHeader + frameSlots*(tagSize+width*height*4)
}

// state is the frames' state word, which both processes change only
// atomically.
func state(memory []byte) *atomic.Uint32 {
	return (*atomic.Uint32)(unsafe.Pointer(&memory[0]))
}

// slotStart is where a frame's tag is in the memory; its pixels follow.
func slotStart(index uint32, width int, height int) int {
	return framesHeader + int(index)*(tagSize+width*height*4)
}

// slot is a frame's pixels in the memory.
func slot(memory []byte, index uint32, width int, height int) []byte {
	start := slotStart(index, width, height) + tagSize
	return memory[start : start+width*height*4]
}

// tagOf is a frame's tag in the memory.
func tagOf(memory []byte, index uint32, width int, height int) uint64 {
	start := slotStart(index, width, height)
	return binary.LittleEndian.Uint64(memory[start : start+tagSize])
}

// OpenStream opens a window of the frames the app sends it alone, fit to
// the window.
func (host *Host) OpenStream(options StreamOptions) (*Stream, error) {
	return host.OpenStreaming(streamKind, struct{}{}, options)
}

// OpenStreaming opens a window of a kind, as Open does, with frames: its
// builder places them, with viewer.Frames, among controls of its own.
func (host *Host) OpenStreaming(kindName string, payload any, options StreamOptions) (*Stream, error) {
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
	opened, err := host.open(kindName, payload, options.Options, &frames{file: file, width: options.FrameWidth, height: options.FrameHeight})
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

// Send sends an image as the next frame, with Tag: its pixels are read
// back from the GPU, which is what a frame costs. The image is the
// frames' size. Call it while the game runs, as from Update or Draw.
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

// SendPixels sends pixels as the next frame, with Tag: RGBA with alpha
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

// publish tags the frame written and makes it the one between, fresh,
// and takes the one that was between to write next.
func (stream *Stream) publish() {
	start := slotStart(stream.back, stream.width, stream.height)
	binary.LittleEndian.PutUint64(stream.memory[start:start+tagSize], stream.Tag)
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

// Frames are the frames the app sends, in a window opened with
// OpenStreaming, as a widget to lay out with the builder's own; the same
// each time. A click on them goes to the app's Stream.OnClick.
func (viewer *Viewer) Frames() (*FrameView, error) {
	if viewer.frames != nil {
		return viewer.frames, nil
	}
	if viewer.frameWidth <= 0 || viewer.frameHeight <= 0 || viewer.memory == nil {
		return nil, ErrNoFrames
	}
	memory, err := viewer.memory(framesSize(viewer.frameWidth, viewer.frameHeight))
	if err != nil {
		return nil, err
	}
	view := &FrameView{
		widget: widget.NewWidget(), memory: memory, width: viewer.frameWidth, height: viewer.frameHeight, front: 2,
		image:      ebiten.NewImage(viewer.frameWidth, viewer.frameHeight),
		background: viewer.live.Background,
	}
	view.OnClick = func(point stdimage.Point) {
		Ask(viewer, clickAsk, point, func(struct{}, error) {})
	}
	viewer.frames = view
	return view, nil
}

// buildStream makes a window of frames alone.
func buildStream(viewer *Viewer, _ struct{}) error {
	view, err := viewer.Frames()
	if err != nil {
		return err
	}
	viewer.SetContent(view)
	viewer.Status.Left = fmt.Sprintf("Frames from the app, %d×%d", view.width, view.height)
	return nil
}

// FrameView shows the latest frame the app sent, as large as fits, kept
// in proportion and centred. Get it from Viewer.Frames.
type FrameView struct {
	// OnClick gets a click on the frame, at its pixel: the app's
	// Stream.OnClick unless the builder sets its own; nil ignores clicks.
	OnClick func(point stdimage.Point)
	// OnFrame, when set, is told of each frame taken, with its tag.
	OnFrame func(tag uint64)

	widget     *widget.Widget
	memory     []byte
	width      int
	height     int
	front      uint32
	tag        uint64
	image      *ebiten.Image
	background color.Color
	// frames counts the frames taken.
	frames int
}

// Size is the frames' size in pixels.
func (view *FrameView) Size() (int, int) { return view.width, view.height }

// Tag is the tag of the frame shown, 0 before the first.
func (view *FrameView) Tag() uint64 { return view.tag }

// Frames is how many frames have been shown: those skipped aren't.
func (view *FrameView) Frames() int { return view.frames }

// take takes the latest frame when there is a fresh one.
func (view *FrameView) take() {
	words := state(view.memory)
	if words.Load()&freshBit == 0 {
		return
	}
	previous := words.Swap(view.front)
	view.front = previous & slotMask
	view.image.WritePixels(slot(view.memory, view.front, view.width, view.height))
	view.tag = tagOf(view.memory, view.front, view.width, view.height)
	view.frames++
	if view.OnFrame != nil {
		view.OnFrame(view.tag)
	}
}

// placed is where the frame is drawn: as large as fits, kept in
// proportion, centred.
func (view *FrameView) placed() stdimage.Rectangle {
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

// PixelAt is the frame's pixel under a point on screen, and whether the
// point is on the frame.
func (view *FrameView) PixelAt(point stdimage.Point) (stdimage.Point, bool) {
	placed := view.placed()
	if !point.In(placed) {
		return stdimage.Point{}, false
	}
	return stdimage.Pt(
		(point.X-placed.Min.X)*view.width/placed.Dx(),
		(point.Y-placed.Min.Y)*view.height/placed.Dy(),
	), true
}

// GetWidget is part of ebitenui's widget interface.
func (view *FrameView) GetWidget() *widget.Widget { return view.widget }

// SetLocation is part of ebitenui's widget interface.
func (view *FrameView) SetLocation(rect stdimage.Rectangle) { view.widget.Rect = rect }

// PreferredSize is part of ebitenui's widget interface: the frames take
// the room they are given.
func (view *FrameView) PreferredSize() (int, int) { return 0, 0 }

// Validate is part of ebitenui's widget interface.
func (view *FrameView) Validate() {}

// Update is part of ebitenui's widget interface: it takes a fresh frame,
// and clicks.
func (view *FrameView) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	view.take()
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if pixel, ok := view.PixelAt(stdimage.Pt(ebiten.CursorPosition())); ok && view.OnClick != nil {
			view.OnClick(pixel)
		}
	}
}

// Render is part of ebitenui's widget interface.
func (view *FrameView) Render(screen *ebiten.Image) {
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
