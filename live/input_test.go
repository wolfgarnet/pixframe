package live

import (
	stdimage "image"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
)

func TestKeysMoveThroughTime(t *testing.T) {
	view, _, fake := testView(t)
	view.refresh()
	assert.False(t, view.Escape(), "following: nothing to undo")

	view.Key(ebiten.KeyArrowLeft)
	paused, end := view.Paused()
	require.True(t, paused)
	assert.Equal(t, noon.Add(-time.Minute), end, "a tenth of ten minutes back")
	view.refresh()
	assert.Equal(t, end, view.readEnd, "read where it is paused")
	scene := view.scene(fake.now())
	assert.Equal(t, "Events · 0 from 11:49 to 11:59", scene.title)
	assert.Equal(t, "Paused · End follows", scene.status)

	fake.move(time.Minute)
	paused, _ = view.Paused()
	assert.True(t, paused, "the clock goes on; the graph stays")

	view.Key(ebiten.KeyArrowRight)
	view.Key(ebiten.KeyArrowRight)
	paused, _ = view.Paused()
	assert.False(t, paused, "reaching now, it follows again")

	view.Key(ebiten.KeyHome)
	_, end = view.Paused()
	assert.Equal(t, fake.now().Add(-time.Hour+10*time.Minute), end, "the oldest kept, a span in")
	view.ShowUntil(noon.Add(-24 * time.Hour))
	_, end = view.Paused()
	assert.Equal(t, fake.now().Add(-time.Hour+10*time.Minute), end, "no further back than kept")

	view.Key(ebiten.KeyEnd)
	paused, _ = view.Paused()
	assert.False(t, paused)

	view.Key(ebiten.KeyArrowLeft)
	assert.True(t, view.Escape(), "Escape follows again")
	paused, _ = view.Paused()
	assert.False(t, paused)
	view.Key(ebiten.KeyArrowLeft)
	view.SetLocation(stdimage.Rectangle{})
	assert.False(t, view.Escape(), "with no place on screen, no Escape")
}

func TestZoom(t *testing.T) {
	view, _, _ := testView(t)
	assert.Equal(t, []time.Duration{time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, time.Hour}, view.Spans(),
		"the defaults the counts keep, and the span given")
	view.Typed('+')
	assert.Equal(t, 5*time.Minute, view.Span())
	view.Typed('+')
	view.Typed('+')
	assert.Equal(t, time.Minute, view.Span(), "no shorter than the shortest")
	view.Typed('-')
	assert.Equal(t, 5*time.Minute, view.Span())
	for range 5 {
		view.Typed('-')
	}
	assert.Equal(t, time.Hour, view.Span(), "no longer than the longest")

	view.SetSpan(20 * time.Minute)
	view.Typed('-')
	assert.Equal(t, time.Hour, view.Span(), "between two, - goes to the longer")
	view.SetSpan(20 * time.Minute)
	view.Typed('+')
	assert.Equal(t, 15*time.Minute, view.Span(), "and + to the shorter")

	given := New(view.kit, view.counts, Options{Span: time.Minute, Spans: []time.Duration{30 * time.Second, 2 * time.Minute}})
	assert.Equal(t, []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute}, given.Spans())
}

func TestZoomKeepsTheRightEdge(t *testing.T) {
	view, _, _ := testView(t)
	view.ShowUntil(noon.Add(-20 * time.Minute))
	view.Typed('-')
	paused, end := view.Paused()
	assert.True(t, paused)
	assert.Equal(t, noon.Add(-20*time.Minute), end)
	assert.Equal(t, 15*time.Minute, view.Span())
}

func TestWheel(t *testing.T) {
	view, _, _ := testView(t)
	view.Wheel(0, 1, false)
	_, end := view.Paused()
	assert.Equal(t, noon.Add(-30*time.Second), end, "up goes back a twentieth of the span")
	view.Wheel(-2, 0, false)
	_, end = view.Paused()
	assert.Equal(t, noon.Add(-90*time.Second), end, "left goes back")
	view.Follow()

	view.Wheel(0, 1, true)
	assert.Equal(t, 500*time.Second, view.Span(), "with Control, up shows a fifth less")
	view.Wheel(0, -1, true)
	assert.Equal(t, 10*time.Minute, view.Span(), "down as much more")
	view.Wheel(0, 0.1, true)
	assert.Equal(t, 589*time.Second, view.Span(), "a touchpad's small move, a small zoom")
	for range 50 {
		view.Wheel(0, 1, true)
	}
	assert.Equal(t, time.Minute, view.Span(), "no shorter than the shortest span")
	for range 50 {
		view.Wheel(0, -1, true)
	}
	assert.Equal(t, time.Hour, view.Span(), "no longer than the longest")
	paused, _ := view.Paused()
	assert.False(t, paused, "the mouse off the graph: the right edge stays")
}

func TestSpanWords(t *testing.T) {
	for span, want := range map[time.Duration]string{
		time.Hour:                     "hour",
		90 * time.Minute:              "90 minutes",
		500 * time.Second:             "8 minutes",
		85 * time.Second:              "85 seconds",
		7*time.Hour + 20*time.Minute:  "7 hours",
		24 * time.Hour:                "day",
		60*time.Hour + 10*time.Minute: "3 days",
		1500 * time.Millisecond:       "2 seconds",
	} {
		assert.Equal(t, want, spanWords(span), span.String())
	}
}

func TestDragThroughTime(t *testing.T) {
	view, counts, fake := testView(t)
	counts.Record("views", fake.now())
	counts.Record("orders", fake.now())
	fake.move(time.Second)
	view.refresh()
	laid := view.layout(fake.now())
	middle := stdimage.Pt(int((laid.plot.left+laid.plot.right)/2), int((laid.plot.top+laid.plot.bottom)/2))

	view.Pointer(middle, true, false)
	view.Pointer(middle.Add(stdimage.Pt(2, 0)), false, true)
	paused, _ := view.Paused()
	assert.False(t, paused, "a click doesn't pause")

	view.Pointer(middle, true, false)
	view.Pointer(middle.Add(stdimage.Pt(100, 0)), false, false)
	paused, end := view.Paused()
	require.True(t, paused)
	back := time.Duration(100 / laid.plot.width() * float64(10*time.Minute))
	assert.Equal(t, fake.now().Add(-back), end, "dragged right, earlier times come in")
	assert.Nil(t, view.mouse(), "no tooltip while dragging")
	view.Pointer(middle.Add(stdimage.Pt(-200, 0)), false, true)
	paused, _ = view.Paused()
	assert.False(t, paused, "dragged back past now, it follows")
	assert.False(t, view.pointer.pressed)
}

func TestLegendHidesSeries(t *testing.T) {
	view, counts, fake := testView(t)
	counts.RecordN("views", fake.now(), 30)
	counts.RecordN("orders", fake.now(), 3)
	fake.move(time.Second)
	view.refresh()
	laid := view.layout(fake.now())
	require.Len(t, laid.legend, 2)
	views := laid.legend[0].area
	point := stdimage.Pt(int(views.left)+2, int(views.top)+2)
	assert.Equal(t, pixframe.CursorPointer, view.CursorAt(point))
	view.Covered = func(at stdimage.Point) bool { return at == point }
	assert.Equal(t, pixframe.CursorDefault, view.CursorAt(point), "covered, the legend is out of reach")
	view.Covered = nil
	window := &pixframe.Window{}
	window.AddCover(pixframe.Cover{At: func(at stdimage.Point) bool { return at == point }})
	view.window = window
	assert.True(t, view.covered(point), "what floats over the window covers the graph too")
	view.window = nil

	view.Pointer(point, true, false)
	view.Pointer(point, false, true)
	require.True(t, view.Hidden("views"))
	view.refresh()
	assert.Equal(t, "Events · 3 in the last 10 minutes", view.scene(fake.now()).title, "the total of those shown")
	laid = view.layout(fake.now())
	assert.True(t, laid.legend[0].hidden)
	require.Len(t, laid.lines, 1, "only orders drawn")
	assert.Equal(t, 1, laid.lines[0].series)
	assert.InDelta(t, leastTop, view.top, 1e-9, "the scale is for those shown")

	view.Pointer(point, true, false)
	view.Pointer(point, false, true)
	assert.False(t, view.Hidden("views"), "a click again shows it")
}

func TestTooltip(t *testing.T) {
	view, counts, fake := testView(t)
	view.SetKind(Area)
	counts.RecordN("views", noon.Add(-12*time.Second), 4)
	counts.RecordN("orders", noon.Add(-11*time.Second), 1)
	counts.RecordN("orders", noon, 2)
	fake.move(3 * time.Second)
	view.refresh()
	laid := view.layout(fake.now())
	plot := laid.plot
	at := func(moment time.Time) stdimage.Point {
		x := plot.right - float64(fake.now().Sub(moment))/float64(10*time.Minute)*plot.width()
		return stdimage.Pt(int(x)+1, int(plot.top+plot.height()/2))
	}
	view.Pointer(at(noon.Add(-12*time.Second)), false, false)
	laid = view.layout(fake.now())
	require.GreaterOrEqual(t, laid.hovered, 0)
	title, rows := view.tooltip(&laid)
	assert.Equal(t, "11:59:45 – 11:59:50", title)
	require.Len(t, rows, 3)
	assert.Equal(t, tooltipRow{colour: view.seriesColour(0), name: "views", value: "4"}, rows[0])
	assert.Equal(t, "1", rows[1].value)
	assert.Equal(t, tooltipRow{name: "Total", value: "5"}, rows[2], "stacked: their total")

	view.Pointer(at(noon.Add(time.Second)), false, false)
	laid = view.layout(fake.now())
	title, rows = view.tooltip(&laid)
	assert.Equal(t, "12:00:00 – 12:00:05, still counting", title)
	assert.Equal(t, "2", rows[1].value)

	view.Pointer(stdimage.Pt(0, 0), false, false)
	laid = view.layout(fake.now())
	assert.Equal(t, -1, laid.hovered, "off the plot: nothing")
}

func TestPausedGraphKeepsReading(t *testing.T) {
	view, counts, fake := testView(t)
	view.ShowUntil(noon.Add(-time.Minute))
	counts.RecordN("views", noon.Add(-2*time.Minute), 7)
	fake.move(time.Second)
	view.refresh()
	assert.Equal(t, "Events · 7 from 11:49 to 11:59", view.scene(fake.now()).title)
	assert.Equal(t, noon.Add(-time.Minute), view.readEnd)
	assert.False(t, view.data.Filling, "looking back, nothing is still counting")

	// Time goes on past what is kept: the graph moves up with it.
	fake.move(time.Hour)
	view.refresh()
	_, end := view.Paused()
	assert.Equal(t, fake.now().Add(-time.Hour+10*time.Minute), end)
}

// The time under the mouse stays under it as the span changes.
func TestZoomAroundTheMouse(t *testing.T) {
	view, _, fake := testView(t)
	view.refresh()
	plot := view.layout(fake.now()).plot
	timeUnder := func(x float64) time.Time {
		_, end := view.Paused()
		if paused, _ := view.Paused(); !paused {
			end = fake.now()
		}
		return end.Add(-time.Duration((plot.right - x) / plot.width() * float64(view.Span())))
	}
	middle := stdimage.Pt(int((plot.left+plot.right)/2), int((plot.top+plot.bottom)/2))
	view.Pointer(middle, false, false)
	before := timeUnder(float64(middle.X))

	view.Typed('+')
	assert.Equal(t, 5*time.Minute, view.Span())
	paused, _ := view.Paused()
	assert.True(t, paused, "zoomed in left of now: the edge is in the past")
	assert.WithinDuration(t, before, timeUnder(float64(middle.X)), time.Millisecond)

	view.Wheel(0, 2, true)
	assert.Equal(t, 208*time.Second, view.Span(), "5 minutes over 1.2 twice, to the second")
	assert.WithinDuration(t, before, timeUnder(float64(middle.X)), time.Second, "and by Ctrl+wheel")
	view.Wheel(0, -2, true)
	assert.WithinDuration(t, before, timeUnder(float64(middle.X)), time.Second)

	view.Wheel(0, -1.5, true)
	paused, _ = view.Paused()
	assert.True(t, paused, "zoomed out, still short of now: paused")
	assert.WithinDuration(t, before, timeUnder(float64(middle.X)), time.Second)
	view.Wheel(0, -3, true)
	paused, _ = view.Paused()
	assert.False(t, paused, "zoomed out past now: it stops at now and follows")
	view.Pointer(stdimage.Pt(-10, -10), false, false)
	view.Follow()
	view.Typed('+')
	paused, _ = view.Paused()
	assert.False(t, paused, "the mouse off the graph: the right edge stays")
}
