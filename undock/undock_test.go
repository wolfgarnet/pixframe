package undock

import (
	"errors"
	"image"
	"math"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// sales is a payload: what a kind's window shows.
type sales struct {
	Market string
	Total  float64
	Day    time.Time
	Rows   []string
}

// rowsAsk asks the app for a market's rows.
type rowsAsk struct {
	Market string
}

// shown is what the test kind's builder got.
type shown struct {
	viewer  *Viewer
	payload sales
}

// testKinds are a kind that keeps what it was built with, and one that
// fails to build.
func testKinds(built *[]shown) *Kinds {
	kinds := NewKinds()
	Register(kinds, "sales", func(viewer *Viewer, payload sales) error {
		*built = append(*built, shown{viewer: viewer, payload: payload})
		return nil
	})
	Register(kinds, "broken", func(viewer *Viewer, payload sales) error {
		return errors.New("no market of that name")
	})
	return kinds
}

// app is a host in a window, opening viewers in a loop.
type app struct {
	theme  look.Theme
	window *pixframe.Window
	host   *Host
	loop   *Loop
	built  []shown
	// formats are the viewers' named formats, for a test to add to.
	formats map[string]func(float64) string
}

func newApp(t *testing.T) *app {
	t.Helper()
	return newAppWith(t, HostOptions{Class: "test", Icon: image.NewRGBA(image.Rect(0, 0, 16, 16))})
}

// newAppWith is an app whose host has options.
func newAppWith(t *testing.T, options HostOptions) *app {
	t.Helper()
	return buildApp(t, options, nil)
}

// newAppWithKinds is an app with kinds of the test's own.
func newAppWithKinds(t *testing.T, kinds *Kinds) *app {
	t.Helper()
	return buildApp(t, HostOptions{}, kinds)
}

// buildApp is an app whose host has options, with kinds, or the test kinds
// when nil.
func buildApp(t *testing.T, options HostOptions, kinds *Kinds) *app {
	t.Helper()
	result := &app{theme: look.Light, formats: map[string]func(float64) string{}}
	if kinds == nil {
		kinds = testKinds(&result.built)
	}
	result.window = &pixframe.Window{Theme: &result.theme, Scale: 2}
	result.host = NewHost(kinds, result.window, options)
	result.loop = NewLoop(kinds, ServeOptions{Formats: result.formats}, nil)
	result.host.UseLoop(result.loop)
	return result
}

// kit is a kit for the app's own parts.
func (test *app) kit() widgets.Kit {
	return widgets.Kit{Theme: &test.theme, Scale: 1}
}

// open opens a sales window and builds its viewer.
func (test *app) open(t *testing.T, payload sales) *Viewer {
	t.Helper()
	require.NoError(t, test.host.Open("sales", payload, Options{Title: "Sales"}))
	viewer, err := test.loop.Next()
	require.NoError(t, err)
	return viewer
}

// settle polls the app and the viewer until done says so.
func settle(t *testing.T, test *app, viewer *Viewer, done func() bool) {
	t.Helper()
	require.Eventually(t, func() bool {
		test.host.poll()
		if viewer != nil {
			viewer.poll()
		}
		return done()
	}, 2*time.Second, time.Millisecond)
}

func TestOpenBuildsTheKind(t *testing.T) {
	test := newApp(t)
	zone := time.FixedZone("CET", 3600)
	payload := sales{Market: "North", Total: math.NaN(), Day: time.Date(2026, 12, 17, 9, 0, 0, 0, zone)}
	viewer := test.open(t, payload)

	require.Len(t, test.built, 1)
	got := test.built[0].payload
	assert.Equal(t, "North", got.Market)
	assert.True(t, math.IsNaN(got.Total), "NaN crosses, as JSON wouldn't carry it")
	assert.True(t, payload.Day.Equal(got.Day))
	assert.Nil(t, got.Rows)
	assert.Same(t, viewer, test.built[0].viewer)
	assert.Equal(t, 1, test.host.Windows())
}

func TestTheViewerHasTheAppsLook(t *testing.T) {
	test := newApp(t)
	viewer := test.open(t, sales{})
	assert.Equal(t, look.Format(look.Light.Background), look.Format(viewer.Kit.Theme.Background))
	assert.Equal(t, look.Format(look.Light.Text), look.Format(viewer.Window.Theme.Text))
	assert.Equal(t, 2.0, viewer.Kit.Scale)
	assert.Equal(t, "Sales", viewer.Window.Title())
	assert.Equal(t, look.Format(look.Light.Accent), viewer.Theme.Colours["accent"], "the app's whole theme, for its own colours")
}

func TestHelloCarriesTheWindow(t *testing.T) {
	test := newApp(t)
	test.theme.Effect = look.Effect{Name: "grain", Strength: 0.2}
	test.window.Effect = func() look.Effect { return test.theme.Effect }
	header, err := test.host.hello(Options{Title: "Rows"})
	require.NoError(t, err)
	assert.Equal(t, version, header.Version)
	assert.Equal(t, defaultWidth, header.Width)
	assert.Equal(t, defaultHeight, header.Height)
	assert.Equal(t, "test", header.Class)
	assert.NotEmpty(t, header.Icon)
	require.NotNil(t, header.Theme.Effect)
	assert.Equal(t, "grain", header.Theme.Effect.Name, "a live theme's effect is the window's")
}

func TestAsks(t *testing.T) {
	tests := []struct {
		name    string
		ask     string
		market  string
		want    []string
		problem string
	}{
		{name: "answered", ask: "rows", market: "North", want: []string{"North 1", "North 2"}},
		{name: "answered later", ask: "later", market: "Harbour", want: []string{"Harbour"}},
		{name: "the handler's error", ask: "rows", market: "Nowhere", problem: "no market Nowhere"},
		{name: "no handler", ask: "columns", problem: `the app answers no ask named "columns"`},
	}
	for _, each := range tests {
		t.Run(each.name, func(t *testing.T) {
			test := newApp(t)
			Handle(test.host, "rows", func(request rowsAsk) ([]string, error) {
				if request.Market == "Nowhere" {
					return nil, errors.New("no market Nowhere")
				}
				return []string{request.Market + " 1", request.Market + " 2"}, nil
			})
			HandleLater(test.host, "later", func(request rowsAsk, answer func([]string, error)) {
				go answer([]string{request.Market}, nil)
			})
			viewer := test.open(t, sales{})
			var answered bool
			var got []string
			var err error
			Ask(viewer, each.ask, rowsAsk{Market: each.market}, func(rows []string, failed error) {
				answered, got, err = true, rows, failed
			})
			settle(t, test, viewer, func() bool { return answered })
			if each.problem != "" {
				assert.EqualError(t, err, each.problem)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, each.want, got)
		})
	}
}

func TestTheAppClosing(t *testing.T) {
	tests := []struct {
		name    string
		outlive bool
	}{
		{name: "the window closes with it"},
		{name: "the window outlives it", outlive: true},
	}
	for _, each := range tests {
		t.Run(each.name, func(t *testing.T) {
			test := newAppWith(t, HostOptions{Outlive: each.outlive})
			HandleLater(test.host, "never", func(request rowsAsk, answer func([]string, error)) {})
			viewer := test.open(t, sales{})
			var waiting error
			Ask(viewer, "never", rowsAsk{}, func(rows []string, err error) { waiting = err })
			settle(t, test, nil, func() bool { return true })

			test.host.viewers[0].channel.close()
			settle(t, test, viewer, viewer.AppClosed)
			assert.ErrorIs(t, waiting, ErrAppClosed, "an ask waiting fails")
			if !each.outlive {
				assert.Equal(t, ebiten.Termination, viewer.Window.Update())
				return
			}
			assert.NoError(t, viewer.Window.Update())
			assert.Equal(t, "The app has closed; what is shown stays", viewer.Window.Notices.Notice())
			var later error
			Ask(viewer, "never", rowsAsk{}, func(rows []string, err error) { later = err })
			assert.NoError(t, later, "an answer comes at a tick, not in Ask")
			viewer.poll()
			assert.ErrorIs(t, later, ErrAppClosed)
		})
	}
}

func TestCloseAll(t *testing.T) {
	test := newAppWith(t, HostOptions{Outlive: true})
	first := test.open(t, sales{})
	second := test.open(t, sales{})
	test.host.CloseAll()
	assert.Equal(t, 0, test.host.Windows())
	for _, viewer := range []*Viewer{first, second} {
		require.Eventually(t, func() bool {
			return viewer.Window.Update() == ebiten.Termination
		}, 2*time.Second, time.Millisecond, "closed, though it outlives the app")
	}
}

func TestTheThemeFollowsTheApps(t *testing.T) {
	test := newApp(t)
	viewer := test.open(t, sales{})
	followed := 0
	viewer.OnTheme = func() { followed++ }
	assert.Equal(t, look.Format(look.Light.Background), look.Format(viewer.Kit.Theme.Background))

	test.theme = look.Dark
	settle(t, test, viewer, func() bool { return followed > 0 })
	assert.Equal(t, look.Format(look.Dark.Background), look.Format(viewer.Kit.Theme.Background))
	assert.Equal(t, look.Format(look.Dark.Text), viewer.Theme.Colours["text"])
	for range 3 * themeTicks {
		test.host.poll()
		viewer.poll()
	}
	assert.Equal(t, 1, followed, "sent once, not each look")
}

func TestViewersCascade(t *testing.T) {
	test := newApp(t)
	test.host.position = func() (int, int) { return 100, 50 }
	var places []image.Point
	for range cascadeSteps + 1 {
		header, err := test.host.hello(Options{})
		require.NoError(t, err)
		places = append(places, image.Pt(header.X, header.Y))
	}
	assert.Equal(t, image.Pt(132, 82), places[0])
	assert.Equal(t, image.Pt(164, 114), places[1])
	assert.Equal(t, places[0], places[cascadeSteps], "and begin again")
}

func TestAViewerClosing(t *testing.T) {
	test := newApp(t)
	viewer := test.open(t, sales{})
	viewer.Close()
	settle(t, test, nil, func() bool { return test.host.Windows() == 0 })
}

func TestRefusals(t *testing.T) {
	type withChannel struct{ Feed chan int }
	tests := []struct {
		name    string
		kind    string
		payload any
		problem string
	}{
		{name: "no such kind", kind: "rows", payload: sales{}, problem: `no kind of window is named "rows"`},
		{name: "the wrong payload", kind: "sales", payload: rowsAsk{}, problem: "writing what the window is sent: a sales window is sent a undock.sales, not a undock.rowsAsk"},
		{name: "a pointer to the payload", kind: "sales", payload: &sales{}, problem: "writing what the window is sent: a sales window is sent a undock.sales, not a *undock.sales"},
	}
	for _, each := range tests {
		t.Run(each.name, func(t *testing.T) {
			test := newApp(t)
			assert.EqualError(t, test.host.Open(each.kind, each.payload, Options{}), each.problem)
			assert.Equal(t, 0, test.host.Windows(), "nothing started")
			_, err := test.loop.Next()
			assert.ErrorIs(t, err, errClosed)
		})
	}
	t.Run("a payload gob can't write", func(t *testing.T) {
		kinds := NewKinds()
		Register(kinds, "feed", func(viewer *Viewer, payload withChannel) error { return nil })
		window := &pixframe.Window{}
		host := NewHost(kinds, window, HostOptions{})
		host.UseLoop(NewLoop(kinds, ServeOptions{}, nil))
		assert.ErrorContains(t, host.Open("feed", withChannel{}, Options{}), "writing what the window is sent")
	})
}

func TestABuildThatFailsTellsTheApp(t *testing.T) {
	test := newApp(t)
	require.NoError(t, test.host.Open("broken", sales{}, Options{}))
	_, err := test.loop.Next()
	assert.EqualError(t, err, "making the broken window: no market of that name")
	settle(t, test, nil, func() bool { return test.window.Notices.Notice() != "" })
	assert.Equal(t, "Not undocked: making the broken window: no market of that name", test.window.Notices.Notice())
}

func TestAnotherVersionIsRefused(t *testing.T) {
	app, viewer := pair()
	greeting, err := encode(hello{Version: version + 1})
	require.NoError(t, err)
	require.NoError(t, app.send(message{Kind: helloMessage, Body: greeting}))
	_, _, err = open(NewKinds(), viewer, ServeOptions{}, nil, nil)
	assert.EqualError(t, err, "the app speaks version 2, the window 1: start the app again")
	told, err := app.next()
	require.NoError(t, err)
	assert.Equal(t, failedMessage, told.Kind)
}

func TestRegisterRefusesMistakes(t *testing.T) {
	kinds := NewKinds()
	build := func(viewer *Viewer, payload sales) error { return nil }
	assert.Panics(t, func() { Register(kinds, "pixframe.table", build) }, "the framework's names")
	Register(kinds, "sales", build)
	assert.Panics(t, func() { Register(kinds, "sales", build) }, "a name taken")

	host := NewHost(kinds, &pixframe.Window{}, HostOptions{})
	answer := func(request rowsAsk) (int, error) { return 0, nil }
	Handle(host, "rows", answer)
	assert.Panics(t, func() { Handle(host, "rows", answer) })
}

func TestAThemeIsSentAsText(t *testing.T) {
	_, err := themeOf(look.Source{Colours: map[string]any{"accent": 7}})
	assert.EqualError(t, err, "colours.accent is a int; a theme is sent as text, as look.SourceOf writes it")
	written, err := themeOf(look.Source{Colours: map[string]any{"accent": "#ff0000", "glow": "#00ff00"}})
	require.NoError(t, err)
	assert.Equal(t, map[string]any{"accent": "#ff0000"}, written.chrome().Colours, "a colour of the app's own is the builder's")
}

// TestAViewerFollowsItsMonitorWhenTheAppDoes: a viewer follows its own
// monitor's density when the app's window follows its, and keeps the
// scale it was given when not.
func TestAViewerFollowsItsMonitorWhenTheAppDoes(t *testing.T) {
	still := newApp(t)
	viewer := still.open(t, sales{Market: "North"})
	assert.False(t, viewer.Window.Following())
	assert.Nil(t, viewer.Kit.Scaling)

	following := newApp(t)
	following.window.Follow(widgets.NewScaling(2, nil))
	viewer = following.open(t, sales{Market: "North"})
	require.True(t, viewer.Window.Following(), "it follows its own")
	require.NotNil(t, viewer.Kit.Scaling)
	assert.Equal(t, 2.0, viewer.Kit.Factor(), "from the app's scale")
	viewer.Kit.Scaling.Set(1)
	assert.Equal(t, 1.0, viewer.Kit.Factor())
}
