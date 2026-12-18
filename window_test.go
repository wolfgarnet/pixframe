package pixframe

import (
	"errors"
	stdimage "image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/widgets"
)

// switchOverlay is an overlay opened and closed by hand, counting its
// updates.
type switchOverlay struct {
	open    bool
	updates int
}

func (overlay *switchOverlay) overlay() Overlay {
	return Overlay{
		Open:   func() bool { return overlay.open },
		Update: func() { overlay.updates++ },
		Draw:   func(*ebiten.Image) {},
	}
}

func TestBlocksWaitInLine(t *testing.T) {
	var window Window
	var cancelled []string
	first := window.Block("Fetching #7", BlockOptions{Cancel: func() { cancelled = append(cancelled, "first") }})
	second := window.Block("Fetching #8", BlockOptions{Cancel: func() { cancelled = append(cancelled, "second") }})
	assert.Equal(t, "Fetching #7", window.BlockedMessage(), "the oldest shows")

	window.CancelBlock()
	assert.Equal(t, []string{"first"}, cancelled, "Escape acts on the one on show")
	assert.Equal(t, "Fetching #8", window.BlockedMessage(), "then the next shows")

	window.EndBlock(first)
	assert.Equal(t, "Fetching #8", window.BlockedMessage(), "ending one already down changes nothing")
	window.EndBlock(second)
	assert.Empty(t, window.BlockedMessage())
	assert.Nil(t, window.ShownBlock())
}

func TestABlockEndsOnlyByItsHandle(t *testing.T) {
	var window Window
	fetch := window.Block("Fetching #7", BlockOptions{})
	send := window.Block("Sending", BlockOptions{})

	window.EndBlock(send)
	assert.Equal(t, "Fetching #7", window.BlockedMessage(), "the send's end leaves the fetch up")
	window.CancelBlock()
	window.AsideBlock()
	assert.Equal(t, "Fetching #7", window.BlockedMessage(), "with neither cancel nor aside, Escape and Enter do nothing")
	window.EndBlock(fetch)
	assert.Empty(t, window.BlockedMessage())
}

func TestAsideLetsTheWorkGoOn(t *testing.T) {
	var window Window
	aside := false
	window.Block("Grouping", BlockOptions{Aside: func() { aside = true }})
	window.AsideBlock()
	assert.True(t, aside)
	assert.Nil(t, window.ShownBlock())
}

func TestRunBlocked(t *testing.T) {
	var window Window
	release := make(chan struct{})
	var finished error
	other := window.Block("Fetching #7", BlockOptions{})
	window.RunBlocked("Sending", func() error {
		<-release
		return errors.New("refused")
	}, func(err error) { finished = err })
	assert.True(t, window.Working())

	window.RunBlocked("Sending again", func() error { return nil }, func(error) {})
	assert.Equal(t, "Still busy", window.Notices.Notice(), "a second is turned down")

	close(release)
	deadline := time.Now().Add(10 * time.Second)
	for window.Working() {
		require.True(t, time.Now().Before(deadline), "the work did not finish")
		require.NoError(t, window.Update())
		time.Sleep(time.Millisecond)
	}
	assert.EqualError(t, finished, "refused", "done runs with the task's error")
	assert.Equal(t, "Fetching #7", window.BlockedMessage(), "the work ends its own block, not the fetch's")
	window.EndBlock(other)
}

func TestPollsRunInEveryState(t *testing.T) {
	tests := []struct {
		name  string
		setup func(window *Window, overlay *switchOverlay)
	}{
		{"window", func(*Window, *switchOverlay) {}},
		{"blocked", func(window *Window, _ *switchOverlay) { window.Block("Fetching #7", BlockOptions{}) }},
		{"overlay open", func(_ *Window, overlay *switchOverlay) { overlay.open = true }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var window Window
			overlay := &switchOverlay{}
			window.AddOverlay(overlay.overlay())
			var ran []string
			window.AddPoll(func() { ran = append(ran, "first") })
			window.AddPoll(func() { ran = append(ran, "second") })
			test.setup(&window, overlay)
			require.NoError(t, window.Update())
			assert.Equal(t, []string{"first", "second"}, ran, "once a tick, in order")
		})
	}
}

func TestTheTopOverlayTakesTheInput(t *testing.T) {
	var window Window
	lower, upper := &switchOverlay{}, &switchOverlay{}
	window.AddOverlay(lower.overlay())
	window.AddOverlay(upper.overlay())
	updated := 0
	window.OnUpdate = func(bool) { updated++ }

	require.NoError(t, window.Update())
	assert.Equal(t, 1, updated, "none open: the app updates")
	assert.False(t, window.TakesKeys())

	lower.open, upper.open = true, true
	require.NoError(t, window.Update())
	assert.Equal(t, 1, upper.updates, "the one added later lies on top")
	assert.Equal(t, 0, lower.updates)
	assert.Equal(t, 1, updated, "and the app waits")
	assert.True(t, window.TakesKeys())

	upper.open = false
	require.NoError(t, window.Update())
	assert.Equal(t, 1, lower.updates)

	window.Block("Fetching #7", BlockOptions{})
	require.NoError(t, window.Update())
	assert.Equal(t, 1, lower.updates, "blocked: no overlay takes input either")
}

func TestOpenersRunBeforeTheOverlays(t *testing.T) {
	var window Window
	box := &switchOverlay{}
	window.AddOverlay(box.overlay())
	window.AddOpener(func(typing bool) { box.open = !typing })
	require.NoError(t, window.Update())
	assert.Equal(t, 1, box.updates, "opened and updated in the same tick")
}

func TestEscapeClosesOneThingAtATime(t *testing.T) {
	var window Window
	menu, panel := true, true
	window.AddEscape(Closes(func() bool { return menu }, func() { menu = false }))
	window.AddEscape(Closes(func() bool { return panel }, func() { panel = false }))

	assert.True(t, window.Escape())
	assert.False(t, menu, "the first added goes first")
	assert.True(t, panel)
	assert.True(t, window.Escape())
	assert.False(t, panel)
	assert.False(t, window.Escape(), "nothing left to close")
}

func TestEscapeTwiceQuits(t *testing.T) {
	tests := []struct {
		name  string
		stays bool
		quits bool
	}{
		{name: "by default", quits: true},
		{name: "unless it stays", stays: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			window := Window{EscapeStays: test.stays}
			assert.False(t, window.escaped(true), "the first press only warns")
			assert.Equal(t, test.quits, window.escaped(true))
			if test.stays {
				assert.Empty(t, window.Notices.Notice(), "nothing to warn of")
			}
		})
	}
}

func TestOnDrawIsUnderTheOverlays(t *testing.T) {
	var window Window
	var drawn []string
	window.OnDraw = func(*ebiten.Image) { drawn = append(drawn, "app") }
	window.AddOverlay(Overlay{
		Open:   func() bool { return true },
		Update: func() {},
		Draw:   func(*ebiten.Image) { drawn = append(drawn, "overlay") },
	})
	window.Draw(ebiten.NewImage(40, 30))
	assert.Equal(t, []string{"app", "overlay"}, drawn)
}

func TestLayout(t *testing.T) {
	window := Window{Scale: 2}
	width, height := window.Layout(400, 300)
	assert.Equal(t, []int{800, 600}, []int{width, height}, "the window's size times the scale")
	width, height = window.LayoutScreen(1000, 700)
	assert.Equal(t, []int{1000, 700}, []int{width, height}, "the screen as given")
	assert.Equal(t, stdimage.Rect(0, 0, 1000, 700), window.Bounds())
}

func TestTheCloseButtonIsHandedBack(t *testing.T) {
	window := Window{Unsaved: func() []string { return nil }}
	require.NoError(t, window.Update())
	assert.True(t, window.closingHandled, "taken while unsaved work may be")
	window.Quit()
	assert.ErrorIs(t, window.Update(), ebiten.Termination)
	assert.False(t, window.closingHandled, "given back on the way out")
}

func TestQuit(t *testing.T) {
	var window Window
	require.NoError(t, window.Update())
	window.Quit()
	assert.True(t, window.Quitting())
	assert.ErrorIs(t, window.Update(), ebiten.Termination)
}

func TestCursorAt(t *testing.T) {
	hand := func(stdimage.Point) Cursor { return CursorPointer }
	arrow := func(stdimage.Point) Cursor { return CursorDefault }
	text := func(stdimage.Point) bool { return true }
	open := func() bool { return true }
	tests := []struct {
		name     string
		overlay  *Overlay
		cursors  []func(stdimage.Point) Cursor
		expected Cursor
	}{
		{"nothing says", nil, nil, CursorDefault},
		{"the first that says wins", nil, []func(stdimage.Point) Cursor{arrow, hand}, CursorPointer},
		{"an overlay's own", &Overlay{Open: open, Cursor: hand}, nil, CursorPointer},
		{"an overlay's text box", &Overlay{Open: open, Cursor: arrow, TextBox: text}, nil, CursorText},
		{"an overlay hides what is under it", &Overlay{Open: open}, []func(stdimage.Point) Cursor{hand}, CursorDefault},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var window Window
			if test.overlay != nil {
				window.AddOverlay(*test.overlay)
			}
			for _, cursor := range test.cursors {
				window.AddCursor(cursor)
			}
			assert.Equal(t, test.expected, window.CursorAt(stdimage.Pt(1, 1)))
		})
	}
}

func TestTheWindowFollowsTheMonitorsDensity(t *testing.T) {
	density := 1.0
	scaling := widgets.NewScaling(1, nil)
	window := Window{Scale: 1, density: func() float64 { return density }}
	window.Follow(scaling)
	told := 0
	scaling.OnRescale(func() { told++ })

	width, height := window.Layout(400, 300)
	assert.Equal(t, []int{400, 300}, []int{width, height})
	assert.Zero(t, told, "the same density")

	density = 2
	width, height = window.Layout(400, 300)
	assert.Equal(t, []int{800, 600}, []int{width, height}, "the same size, in twice the pixels")
	assert.Equal(t, 2.0, window.Scale)
	assert.Equal(t, 2.0, scaling.Scale())
	assert.Equal(t, 1, told)

	density = 0
	window.Layout(400, 300)
	assert.Equal(t, 2.0, window.Scale, "no monitor to ask: as it was")

	unfollowed := Window{Scale: 1.5, density: func() float64 { return 3 }}
	unfollowed.Layout(400, 300)
	assert.Equal(t, 1.5, unfollowed.Scale, "without Follow the scale stays the app's")
}
