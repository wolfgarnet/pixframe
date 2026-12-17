package undock

import (
	"bytes"
	"errors"
	stdimage "image"
	"testing"
	"time"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// openStream opens a stream of frames of a size, and its viewer, over
// memory both map.
func openStream(t *testing.T, test *app, width int, height int) (*Stream, *Viewer, *FrameView) {
	t.Helper()
	stream, err := test.host.OpenStream(StreamOptions{Options: Options{Title: "Preview"}, FrameWidth: width, FrameHeight: height})
	require.NoError(t, err)
	viewer, err := test.loop.Next()
	require.NoError(t, err)
	view, ok := viewer.Content().(*FrameView)
	require.True(t, ok)
	return stream, viewer, view
}

// filled is a frame's pixels, every byte one value.
func filled(width int, height int, value byte) []byte {
	return bytes.Repeat([]byte{value}, width*height*4)
}

func TestFramesCross(t *testing.T) {
	test := newApp(t)
	stream, viewer, view := openStream(t, test, 4, 3)
	assert.Equal(t, "Frames from the app, 4×3", viewer.Status.Left)

	view.take()
	assert.Equal(t, 0, view.frames, "nothing is sent yet")
	require.NoError(t, stream.SendPixels(filled(4, 3, 7)))
	view.take()
	assert.Equal(t, 1, view.frames)
	assert.Equal(t, filled(4, 3, 7), slot(view.memory, view.front, 4, 3))
	view.take()
	assert.Equal(t, 1, view.frames, "a frame is taken once")
}

func TestTheLatestFrameWins(t *testing.T) {
	test := newApp(t)
	stream, _, view := openStream(t, test, 2, 2)
	for value := range byte(10) {
		require.NoError(t, stream.SendPixels(filled(2, 2, value)), "the app never waits")
	}
	view.take()
	assert.Equal(t, 1, view.frames, "the frames between are skipped")
	assert.Equal(t, filled(2, 2, 9), slot(view.memory, view.front, 2, 2))

	// The app and the window go on in turn, each frame shown.
	for value := byte(20); value < 30; value++ {
		require.NoError(t, stream.SendPixels(filled(2, 2, value)))
		view.take()
		assert.Equal(t, filled(2, 2, value), slot(view.memory, view.front, 2, 2))
	}
}

func TestStreamRefusals(t *testing.T) {
	test := newApp(t)
	_, err := test.host.OpenStream(StreamOptions{})
	assert.EqualError(t, err, "a stream's frames are 0×0: give them a size")
	stream, _, _ := openStream(t, test, 2, 2)
	assert.EqualError(t, stream.SendPixels(filled(3, 2, 0)), "24 bytes of pixels for frames of 16")
	assert.EqualError(t, stream.Send(ebiten.NewImage(3, 3)), "a frame of 3×3 for a stream of 2×2")
}

func TestClicksAreTheApps(t *testing.T) {
	test := newApp(t)
	stream, viewer, view := openStream(t, test, 100, 100)
	var clicked []stdimage.Point
	stream.OnClick = func(point stdimage.Point) { clicked = append(clicked, point) }

	view.SetLocation(stdimage.Rect(0, 0, 200, 100))
	assert.Equal(t, stdimage.Rect(50, 0, 150, 100), view.placed(), "fit and centred")
	pixel, ok := view.PixelAt(stdimage.Pt(60, 10))
	assert.True(t, ok)
	assert.Equal(t, stdimage.Pt(10, 10), pixel)
	_, ok = view.PixelAt(stdimage.Pt(20, 10))
	assert.False(t, ok, "beside the frame")

	view.OnClick(pixel)
	settle(t, test, viewer, func() bool { return len(clicked) == 1 })
	assert.Equal(t, []stdimage.Point{{X: 10, Y: 10}}, clicked)
}

func TestAStreamsWindowClosing(t *testing.T) {
	t.Run("the window closes", func(t *testing.T) {
		test := newApp(t)
		stream, viewer, _ := openStream(t, test, 2, 2)
		viewer.Close()
		settle(t, test, nil, func() bool { return !stream.Open() })
		assert.ErrorIs(t, stream.SendPixels(filled(2, 2, 0)), ErrStreamClosed)
	})
	t.Run("the app closes it", func(t *testing.T) {
		test := newApp(t)
		stream, viewer, _ := openStream(t, test, 2, 2)
		stream.Close()
		assert.False(t, stream.Open())
		assert.Equal(t, 0, test.host.Windows())
		require.Eventually(t, func() bool {
			return viewer.Window.Update() == ebiten.Termination
		}, 2*time.Second, time.Millisecond)
	})
}

// preview is a kind of the app's own with frames: a play button beside
// them, which asks the app.
type preview struct {
	Asset string
}

func TestFramesInTheAppsOwnKind(t *testing.T) {
	built := []shown{}
	kinds := testKinds(&built)
	var frames *FrameView
	var play *widget.Button
	var tags []uint64
	Register(kinds, "preview", func(viewer *Viewer, payload preview) error {
		view, err := viewer.Frames()
		if err != nil {
			return err
		}
		again, err := viewer.Frames()
		if err != nil || again != view {
			return errors.New("the frames are the same each time")
		}
		frames = view
		frames.OnFrame = func(tag uint64) { tags = append(tags, tag) }
		play = widget.NewButton(widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
			Ask(viewer, "preview.play", payload.Asset, func(bool, error) {})
		}))
		layout := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout()))
		layout.AddChild(frames, play)
		viewer.SetContent(layout)
		return nil
	})
	test := newAppWithKinds(t, kinds)
	var played []string
	Handle(test.host, "preview.play", func(asset string) (bool, error) {
		played = append(played, asset)
		return true, nil
	})

	stream, err := test.host.OpenStreaming("preview", preview{Asset: "hero.anim"}, StreamOptions{FrameWidth: 2, FrameHeight: 2})
	require.NoError(t, err)
	viewer, err := test.loop.Next()
	require.NoError(t, err)
	require.NotNil(t, frames)
	assert.Equal(t, 2, len(viewer.Content().(*widget.Container).Children()), "the frames among the kind's own")

	stream.Tag = 41
	require.NoError(t, stream.SendPixels(filled(2, 2, 1)))
	stream.Tag = 42
	require.NoError(t, stream.SendPixels(filled(2, 2, 2)))
	frames.take()
	assert.Equal(t, uint64(42), frames.Tag(), "the tag goes with its frame")
	assert.Equal(t, []uint64{42}, tags)
	assert.Equal(t, filled(2, 2, 2), slot(frames.memory, frames.front, 2, 2))

	play.Click()
	event.ExecuteDeferred()
	settle(t, test, viewer, func() bool { return len(played) == 1 })
	assert.Equal(t, []string{"hero.anim"}, played)
}

func TestNoFramesWithoutAStream(t *testing.T) {
	test := newApp(t)
	viewer := test.open(t, sales{})
	_, err := viewer.Frames()
	assert.ErrorIs(t, err, ErrNoFrames)
	_, err = test.host.OpenStreaming("sales", sales{}, StreamOptions{})
	assert.EqualError(t, err, "a stream's frames are 0×0: give them a size")
	_, err = test.host.OpenStreaming("nothing", sales{}, StreamOptions{FrameWidth: 1, FrameHeight: 1})
	assert.EqualError(t, err, `no kind of window is named "nothing"`)
}
