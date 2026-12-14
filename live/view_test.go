package live

import (
	stdimage "image"
	"strconv"
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// testMetrics measure every character 8 pixels wide, on lines 20 high.
var testMetrics = metrics{
	width: func(value string) float64 { return 8 * float64(len([]rune(value))) },
	line:  20,
	scale: 1,
}

func TestClockTicks(t *testing.T) {
	ten := time.Date(2026, 12, 14, 10, 3, 0, 0, time.UTC)
	for _, test := range []struct {
		name  string
		from  time.Time
		span  time.Duration
		fits  int
		first string
		step  time.Duration
	}{
		{"an hour, room for seven", ten, time.Hour, 7, "10:10", 10 * time.Minute},
		{"an hour, room for many", ten, time.Hour, 70, "10:03", time.Minute},
		{"five minutes, a tick on the left edge", ten, 5 * time.Minute, 7, "10:03", time.Minute},
		{"a minute: seconds shown", ten.Add(5 * time.Second), time.Minute, 7, "10:03:10", 10 * time.Second},
		{"six hours, room for three", time.Date(2026, 12, 14, 18, 30, 0, 0, time.UTC), 6 * time.Hour, 2, "21:00", 3 * time.Hour},
	} {
		t.Run(test.name, func(t *testing.T) {
			ticks := clockTicks(test.from, test.from.Add(test.span), func(time.Duration) int { return test.fits })
			require.GreaterOrEqual(t, len(ticks), 2)
			assert.Equal(t, test.first, ticks[0].text)
			assert.Equal(t, test.step, ticks[1].at.Sub(ticks[0].at))
			assert.LessOrEqual(t, len(ticks), test.fits+1)
		})
	}
	ticks := clockTicks(time.Date(2026, 12, 14, 18, 0, 0, 0, time.UTC), time.Date(2026, 12, 15, 6, 0, 0, 0, time.UTC), func(time.Duration) int { return 5 })
	var texts []string
	for _, tick := range ticks {
		texts = append(texts, tick.text)
	}
	assert.Equal(t, []string{"18:00", "21:00", "Dec 15", "03:00", "06:00"}, texts)
}

func TestTicksFollowTheLocalClock(t *testing.T) {
	india := time.FixedZone("IST", 5*3600+1800)
	from := time.Date(2026, 12, 14, 1, 10, 0, 0, india)
	ticks := clockTicks(from, from.Add(6*time.Hour), func(time.Duration) int { return 2 })
	assert.Equal(t, "03:00", ticks[0].text, "three hours from local midnight, not from UTC's")
}

func TestLengthWords(t *testing.T) {
	for length, want := range map[time.Duration]string{
		time.Hour:               "hour",
		5 * time.Minute:         "5 minutes",
		90 * time.Minute:        "90 minutes",
		30 * time.Second:        "30 seconds",
		time.Second:             "second",
		6 * time.Hour:           "6 hours",
		24 * time.Hour:          "day",
		1500 * time.Millisecond: "1.5s",
	} {
		assert.Equal(t, want, lengthWords(length), length.String())
	}
}

// testScene is two series over a minute in stretches of ten seconds,
// the last still counting, now five seconds into it.
func testScene(kind Kind) scene {
	start := noon.Add(-50 * time.Second)
	return scene{
		data: Stretches{
			Start: start, Step: 10 * time.Second, Count: 6, Filling: true,
			Series: []SeriesCounts{
				{Name: "errors", Values: []float64{1, 2, 3, 4, 5, 1}},
				{Name: "info", Values: []float64{1, 1, 1, 1, 1, 0}},
			},
		},
		kind:   kind,
		title:  "Events",
		yLabel: "per 10 seconds",
		end:    noon.Add(5 * time.Second),
		span:   50 * time.Second,
		top:    10,
	}
}

func TestLayLines(t *testing.T) {
	laid := lay(testScene(Lines), box{0, 0, 600, 400}, testMetrics)
	require.NotNil(t, laid.title)
	assert.Len(t, laid.legend, 2)
	require.NotNil(t, laid.yLabel)
	assert.Equal(t, "per 10 seconds", laid.yLabel.text)
	require.Len(t, laid.lines, 2)
	plot := laid.plot
	errors := laid.lines[0]
	assert.True(t, errors.filling)
	last := errors.points[len(errors.points)-1]
	assert.InDelta(t, plot.right, last.x, 1e-9, "the stretch still counting is at now")
	secondLast := errors.points[len(errors.points)-2]
	assert.InDelta(t, plot.right-plot.width()*10/50, secondLast.x, 1e-9, "a done stretch is at its middle: 11:59:55")
	assert.InDelta(t, plot.bottom-plot.height()/2, secondLast.y, 1e-9, "5 of 10")
	assert.LessOrEqual(t, errors.points[0].x, plot.left, "the oldest stretch slides out on the left")
	assert.Nil(t, errors.lower)

	require.NotEmpty(t, laid.valueLabels)
	assert.Equal(t, "0", laid.valueLabels[0].text)
	assert.Equal(t, "10", laid.valueLabels[len(laid.valueLabels)-1].text)
	assert.InDelta(t, plot.top, laid.valueTicks[len(laid.valueTicks)-1], 1e-9)
	require.NotEmpty(t, laid.timeLabels)
	for _, placed := range laid.timeLabels {
		assert.GreaterOrEqual(t, placed.x-testMetrics.width(placed.text)/2, plot.left-1e-9, placed.text)
		assert.LessOrEqual(t, placed.x+testMetrics.width(placed.text)/2, plot.right+1e-9, placed.text)
	}
}

func TestLayStacks(t *testing.T) {
	area := lay(testScene(Area), box{0, 0, 600, 400}, testMetrics)
	require.Len(t, area.lines, 2)
	plot := area.plot
	info := area.lines[1]
	require.NotNil(t, info.lower)
	assert.Equal(t, area.lines[0].points, info.lower, "info sits on errors")
	assert.InDelta(t, plot.bottom-plot.height()*6/10, info.points[4].y, 1e-9, "5 and 1 stacked")

	bars := lay(testScene(Bars), box{0, 0, 600, 400}, testMetrics)
	assert.Len(t, bars.bars, 11, "one bar a value, none for the zero")
	lastBar := bars.bars[5]
	assert.True(t, lastBar.filling)
	assert.InDelta(t, plot.right-barGap, lastBar.area.right, 1e-9, "the stretch still counting reaches now")
	assert.False(t, bars.bars[4].filling)
}

func TestLayTooSmall(t *testing.T) {
	laid := lay(testScene(Lines), box{0, 0, 120, 70}, testMetrics)
	assert.Equal(t, "Too small to show", laid.message)
	assert.Empty(t, laid.lines)
}

func TestFold(t *testing.T) {
	data := Stretches{Count: 1}
	for index := range 10 {
		data.Series = append(data.Series, SeriesCounts{Name: strconv.Itoa(index), Values: []float64{1}, Total: 1})
	}
	folded := fold(data)
	require.Len(t, folded.Series, 8)
	assert.Equal(t, "6", folded.Series[6].Name, "the first keep theirs, by order")
	rest := folded.Series[7]
	assert.True(t, rest.rest)
	assert.Equal(t, []float64{3}, rest.Values)
	assert.InDelta(t, 3, rest.Total, 1e-9)
	assert.Len(t, data.Series, 10, "the stretches read are left as they were")
}

func TestPeak(t *testing.T) {
	data := testScene(Lines).data
	assert.InDelta(t, 5, peak(data, Lines, noon.Add(-50*time.Second), nil), 1e-9)
	assert.InDelta(t, 6, peak(data, Area, noon.Add(-50*time.Second), nil), 1e-9)
	assert.InDelta(t, 1, peak(data, Lines, noon, nil), 1e-9, "only the stretches that end after the span starts")
}

// testView is a graph of counts on a clock at noon, still, so the scale
// moves at once.
func testView(t *testing.T) (*View, *Counts, *clock) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	fake := &clock{at: noon}
	counts := NewCounts(CountsOptions{Keep: time.Hour, Now: fake.now})
	view := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face}, counts, Options{Span: 10 * time.Minute, Title: "Events"})
	view.Still = true
	view.SetLocation(stdimage.Rect(0, 0, 800, 400))
	return view, counts, fake
}

func TestTheViewReadsEachInterval(t *testing.T) {
	view, counts, fake := testView(t)
	view.refresh()
	scene := view.scene(fake.now())
	assert.Equal(t, "No events yet", scene.message)
	assert.Equal(t, "Events · 0 in the last 10 minutes", scene.title)
	assert.Equal(t, "per 5 seconds", scene.yLabel)

	counts.Record("errors", fake.now())
	view.refresh()
	assert.Empty(t, view.data.Series, "not read again within the interval")
	fake.move(time.Second)
	view.refresh()
	require.Len(t, view.data.Series, 1)
	assert.Equal(t, "Events · 1 in the last 10 minutes", view.scene(fake.now()).title)

	view.SetSpan(time.Hour)
	view.refresh()
	assert.Equal(t, 30*time.Second, view.data.Step, "a new span is read at once")
	assert.Equal(t, "per 30 seconds", view.scene(fake.now()).yLabel)
}

func TestTheScaleGrowsAtOnceAndShrinksSlowly(t *testing.T) {
	view, counts, fake := testView(t)
	view.refresh()
	assert.InDelta(t, leastTop, view.top, 1e-9)

	counts.RecordN("errors", fake.now(), 37)
	fake.move(time.Second)
	view.refresh()
	assert.InDelta(t, 40, view.top, 1e-9, "up at once, to a round top")

	// Quiet: the 37 slides out of the span after ten minutes.
	fake.move(10 * time.Minute)
	view.refresh()
	assert.InDelta(t, 40, view.top, 1e-9, "not yet: quiet only just now")
	fake.move(shrinkAfter / 2)
	view.refresh()
	assert.InDelta(t, 40, view.top, 1e-9)
	fake.move(shrinkAfter)
	view.refresh()
	assert.InDelta(t, leastTop, view.top, 1e-9, "down once quiet for a while")

	// A count over half the top keeps it.
	counts.RecordN("errors", fake.now(), 30)
	fake.move(time.Second)
	view.refresh()
	assert.InDelta(t, 30, view.top, 1e-9)
	fake.move(10*time.Minute + 10*time.Second)
	counts.RecordN("errors", fake.now(), 16)
	fake.move(time.Second)
	view.refresh()
	fake.move(2 * shrinkAfter)
	view.refresh()
	assert.InDelta(t, 30, view.top, 1e-9, "16 of 30 is more than half")
}

func TestTheTopEases(t *testing.T) {
	view, counts, fake := testView(t)
	view.Still = false
	view.refresh()
	counts.RecordN("errors", fake.now(), 95)
	fake.move(time.Second)
	view.refresh()
	assert.InDelta(t, leastTop, view.shownTop(fake.now()), 1e-9, "starts where it was")
	middle := view.shownTop(fake.now().Add(easeTime / 2))
	assert.Greater(t, middle, 50.0, "quick at first")
	assert.Less(t, middle, 100.0)
	assert.InDelta(t, 100, view.shownTop(fake.now().Add(easeTime)), 1e-9)
}

func TestTheTitleSaysWhenQuiet(t *testing.T) {
	view, counts, fake := testView(t)
	counts.Record("errors", fake.now())
	fake.move(time.Hour / 2)
	view.refresh()
	assert.Equal(t, "No events in the last 10 minutes", view.scene(fake.now()).message)
}

// Every kind draws, with no events, with some, and folded, sliding or
// still; and a view with no place draws nothing.
func TestRender(t *testing.T) {
	view, counts, fake := testView(t)
	screen := ebiten.NewImage(800, 400)
	view.refresh()
	view.Render(screen)
	for index := range 10 {
		counts.RecordN(strconv.Itoa(index), fake.now().Add(-time.Duration(index)*time.Minute), float64(index))
	}
	for _, kind := range []Kind{Lines, Area, Bars} {
		for _, still := range []bool{true, false} {
			view.SetKind(kind)
			view.Still = still
			fake.move(time.Second)
			view.refresh()
			view.Render(screen)
		}
	}
	require.Len(t, view.data.Series, 8)
	assert.Equal(t, view.kit.Theme.Dim, view.seriesColour(7), "Other in the quiet colour")
	view.SetLocation(stdimage.Rectangle{})
	view.Render(screen)
}
