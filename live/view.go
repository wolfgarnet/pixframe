package live

import (
	stdimage "image"
	"image/color"
	"math"
	"slices"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/chart"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Kind is how the counts are drawn.
type Kind int

const (
	// Lines draws each series as a line from zero.
	Lines Kind = iota
	// Area stacks the series, each filled on those before it.
	Area
	// Bars stacks the series in a bar a stretch.
	Bars
)

// Options say what a graph shows and how often it moves on.
type Options struct {
	// Span is how much time shows across; an hour when zero.
	Span time.Duration
	// Spans are the spans + and - step through; nil gives from a minute
	// to a day, those no longer than the counts keep. Span is among them.
	Spans []time.Duration
	// Interval is how often the counts are read again and the scale
	// settled; a second when zero. Between, the graph slides with the
	// clock unless Still.
	Interval time.Duration
	Kind     Kind
	// Title says what is counted; the total in the span follows it.
	Title string
}

// defaultSpans are the spans to zoom through when the app gives none.
var defaultSpans = []time.Duration{
	time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 6 * time.Hour, 24 * time.Hour,
}

// stretchesShown is about how many stretches a span is cut into.
const stretchesShown = 120

// Scale's timing: how long the counts must stay under half the top
// before it comes down, and how long it takes to move.
const (
	shrinkAfter = 10 * time.Second
	easeTime    = 400 * time.Millisecond
)

// leastTop is the lowest the top of the scale goes, so a quiet graph
// counts in whole events, not fractions of one.
const leastTop = 5

// View is the widget that graphs Counts. Make it with New, put it in the
// layout and register it on the window; it reads the counts each Interval
// on its own. It follows the clock until the user looks back, by keys,
// the wheel or a drag; then it is paused, until End or Escape.
type View struct {
	// Colours gives the series' colours; nil takes those that suit the
	// theme's background. A series declared with a colour keeps its own.
	Colours func() []color.Color
	// Still moves the graph on only each Interval, rather than sliding
	// with the clock, and changes its scale at once.
	Still bool
	// IgnoreKeys leaves the keys to others: for a graph shown beside a
	// table, which takes the same keys.
	IgnoreKeys bool
	// Covered says whether a point is under something lying over the
	// graph, as a strip of controls (widgets.OnStrip): the mouse there is
	// that thing's, unless a drag started on the graph.
	Covered func(point stdimage.Point) bool

	counts  *Counts
	options Options
	spans   []time.Duration
	window  *pixframe.Window
	widget  *widget.Widget
	kit     widgets.Kit
	face    *text.Face

	// paused says the graph stays at pausedEnd, the time at its right
	// edge, rather than following the clock.
	paused    bool
	pausedEnd time.Time
	// hidden are the series hidden from the legend, by name, so they
	// stay hidden as series come and fold.
	hidden map[string]bool

	// data are the stretches read last, at readAt, ending at readEnd;
	// totals their sums in the span, by series.
	data    Stretches
	read    bool
	readAt  time.Time
	readEnd time.Time
	totals  []float64
	// top is the scale's top, eased from easedFrom since changedAt;
	// lowSince is when the counts went under half of it, zero while
	// they are not.
	// rescale says the user changed what is shown, so the scale suits it
	// at once rather than slowly.
	rescale   bool
	top       float64
	easedFrom float64
	changedAt time.Time
	lowSince  time.Time

	pointer pointerState

	path    vector.Path
	drawing text.DrawOptions
}

// New makes a graph of counts.
func New(kit widgets.Kit, counts *Counts, options Options) *View {
	if options.Span <= 0 {
		options.Span = time.Hour
	}
	if options.Interval <= 0 {
		options.Interval = time.Second
	}
	spans := options.Spans
	if len(spans) == 0 {
		for _, span := range defaultSpans {
			if span <= counts.Keep() {
				spans = append(spans, span)
			}
		}
	}
	spans = append(slices.Clone(spans), options.Span)
	slices.Sort(spans)
	return &View{
		counts:  counts,
		options: options,
		spans:   slices.Compact(spans),
		widget:  widget.NewWidget(),
		kit:     kit,
		face:    kit.TextFace(),
		hidden:  map[string]bool{},
		top:     leastTop,
		pointer: pointerState{legend: -1},
	}
}

// SetSpan shows a span of time across, read again at once. The time at
// the right edge stays.
func (view *View) SetSpan(span time.Duration) {
	if span > 0 {
		view.options.Span = span
		view.keepInHistory()
		view.read, view.rescale = false, true
	}
}

// Span is the time shown across.
func (view *View) Span() time.Duration { return view.options.Span }

// Spans are the spans + and - step through, shortest first.
func (view *View) Spans() []time.Duration { return view.spans }

// SetKind draws the counts as lines, stacked areas or stacked bars. The
// scale is settled again, as stacking changes the top.
func (view *View) SetKind(kind Kind) {
	view.options.Kind = kind
	view.read, view.rescale = false, true
}

// Kind is how the counts are drawn.
func (view *View) Kind() Kind { return view.options.Kind }

// Paused says whether the graph stays at a time rather than following
// the clock, and the time at its right edge.
func (view *View) Paused() (bool, time.Time) { return view.paused, view.pausedEnd }

// ShowUntil pauses the graph with a time at its right edge, as moving
// back does; a time at or past now follows the clock again. Time before
// what the counts keep is moved up to it.
func (view *View) ShowUntil(end time.Time) {
	view.paused, view.pausedEnd = true, end
	view.keepInHistory()
	view.read = false
}

// Follow follows the clock again.
func (view *View) Follow() {
	view.paused = false
	view.read = false
}

// keepInHistory keeps a paused graph within what the counts keep, and
// follows the clock once it reaches now.
func (view *View) keepInHistory() {
	if !view.paused {
		return
	}
	now := view.counts.Now()
	if !view.pausedEnd.Before(now) {
		view.paused = false
		return
	}
	earliest := now.Add(-view.counts.Keep() + view.options.Span)
	if view.pausedEnd.Before(earliest) {
		view.pausedEnd = earliest
	}
}

// SetHidden hides a series by name, or shows it again, as a click on its
// legend entry does.
func (view *View) SetHidden(name string, hidden bool) {
	if hidden {
		view.hidden[name] = true
	} else {
		delete(view.hidden, name)
	}
	view.read, view.rescale = false, true
}

// Hidden says whether a series is hidden.
func (view *View) Hidden(name string) bool { return view.hidden[name] }

// GetWidget is part of ebitenui's widget interface.
func (view *View) GetWidget() *widget.Widget { return view.widget }

// SetLocation is part of ebitenui's widget interface.
func (view *View) SetLocation(rect stdimage.Rectangle) { view.widget.Rect = rect }

// PreferredSize is part of ebitenui's widget interface: as large as the
// layout makes it.
func (view *View) PreferredSize() (int, int) { return 0, 0 }

// Validate is part of ebitenui's widget interface.
func (view *View) Validate() {}

// Update is part of ebitenui's widget interface: the counts are read
// again each Interval, while the graph has a place on screen, and the
// keys and the mouse move it.
func (view *View) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	if view.widget.Rect.Empty() {
		return
	}
	if view.window == nil || !view.window.TakesKeys() {
		if !view.IgnoreKeys {
			view.watchKeys()
		}
		view.watchMouse()
	}
	view.refresh()
}

// end is the time at the right edge: where the graph is paused, else the
// clock, or with Still the time last read.
func (view *View) end(now time.Time) time.Time {
	switch {
	case view.paused:
		return view.pausedEnd
	case view.Still && view.read:
		return view.readAt
	}
	return now
}

// refresh reads the counts again when an Interval has passed, or the
// span, kind, place or series hidden changed.
func (view *View) refresh() {
	now := view.counts.Now()
	if view.read && now.Sub(view.readAt) < view.options.Interval && !now.Before(view.readAt) {
		return
	}
	view.keepInHistory()
	end := view.end(now)
	if view.Still && !view.paused {
		end = now
	}
	span := view.options.Span
	step := StepFor(span, view.counts.Bucket(), stretchesShown)
	// A stretch more than the span, so the left edge is drawn as it
	// slides.
	data := view.counts.Stretches(end, span+step, step)
	byName := view.counts.Totals(end.Add(-span), end.Add(view.counts.Bucket()))
	view.data = fold(data)
	view.totals = foldTotals(data.Series, byName)
	view.settle(peak(view.data, view.options.Kind, end.Add(-span), view.hiddenFlags()), now)
	view.read, view.readAt, view.readEnd = true, now, end
}

// hiddenFlags say which of the series read are hidden, in their order.
func (view *View) hiddenFlags() []bool {
	flags := make([]bool, len(view.data.Series))
	for index, each := range view.data.Series {
		flags[index] = view.hidden[each.Name]
	}
	return flags
}

// total is the count in the span of the series shown.
func (view *View) total() float64 {
	sum := 0.0
	for index, total := range view.totals {
		if index < len(view.data.Series) && !view.hidden[view.data.Series[index].Name] {
			sum += total
		}
	}
	return sum
}

// settle moves the scale's top to suit the highest count shown: up at
// once, past it; down only once the counts have stayed under half the
// top for a while, so a quiet moment doesn't make it jump.
func (view *View) settle(highest float64, now time.Time) {
	wanted := chart.Nice(0, max(highest, leastTop), 5).High
	rescale := view.rescale
	view.rescale = false
	switch {
	case rescale && wanted != view.top:
		view.moveTop(wanted, now)
		view.lowSince = time.Time{}
	case wanted > view.top:
		view.moveTop(wanted, now)
		view.lowSince = time.Time{}
	case highest >= view.top/2:
		view.lowSince = time.Time{}
	case view.lowSince.IsZero():
		view.lowSince = now
	case now.Sub(view.lowSince) >= shrinkAfter && wanted < view.top:
		view.moveTop(wanted, now)
		view.lowSince = time.Time{}
	}
}

// moveTop changes the top, easing from where it is shown now.
func (view *View) moveTop(top float64, now time.Time) {
	view.easedFrom, view.top, view.changedAt = view.shownTop(now), top, now
}

// shownTop is the top as drawn: on its way from the last top to the new.
func (view *View) shownTop(now time.Time) float64 {
	done := float64(now.Sub(view.changedAt)) / float64(easeTime)
	if view.Still || view.changedAt.IsZero() || done >= 1 {
		return view.top
	}
	rest := 1 - max(0, done)
	return view.top + (view.easedFrom-view.top)*rest*rest*rest
}

// peak is the highest value drawn in the stretches that end after from,
// of the series not hidden: a stack's height when the series stack.
func peak(data Stretches, kind Kind, from time.Time, hidden []bool) float64 {
	highest := 0.0
	for index := range data.Count {
		if !data.StretchStart(index + 1).After(from) {
			continue
		}
		sum := 0.0
		for series, each := range data.Series {
			switch {
			case series < len(hidden) && hidden[series]:
			case kind == Lines:
				highest = max(highest, each.Values[index])
			default:
				sum += each.Values[index]
			}
		}
		highest = max(highest, sum)
	}
	return highest
}

// otherName names the series past the colours, folded into one.
const otherName = "Other"

// fold keeps the stretches to as many series as there are colours: past
// them, the series first declared or recorded keep their own, and the
// rest add up into Other. By order, not size, so a series doesn't change
// colour as its counts change.
func fold(data Stretches) Stretches {
	if len(data.Series) <= chart.Slots {
		return data
	}
	kept := chart.Slots - 1
	rest := SeriesCounts{Name: otherName, Values: make([]float64, data.Count), rest: true}
	for _, each := range data.Series[kept:] {
		for index, value := range each.Values {
			rest.Values[index] += value
		}
		rest.Total += each.Total
	}
	folded := data
	folded.Series = append(append([]SeriesCounts(nil), data.Series[:kept]...), rest)
	return folded
}

// foldTotals are the totals by name in the order of the series, folded
// as fold folds them.
func foldTotals(series []SeriesCounts, byName map[string]float64) []float64 {
	totals := make([]float64, 0, min(len(series), chart.Slots))
	for index, each := range series {
		if len(series) > chart.Slots && index >= chart.Slots-1 {
			if index == chart.Slots-1 {
				totals = append(totals, 0)
			}
			totals[chart.Slots-1] += byName[each.Name]
			continue
		}
		totals = append(totals, byName[each.Name])
	}
	return totals
}

// scene is what the graph shows at a moment.
func (view *View) scene(now time.Time) scene {
	end := view.end(now)
	span := view.options.Span
	total := chart.FormatValue(view.total())
	title := total + " in the last " + spanWords(span)
	if view.paused {
		title = total + " from " + end.Add(-span).Format(rangeLayout(span)) + " to " + end.Format(rangeLayout(span))
	}
	if view.options.Title != "" {
		title = view.options.Title + " · " + title
	}
	result := scene{
		data:   view.data,
		hidden: view.hiddenFlags(),
		kind:   view.options.Kind,
		title:  title,
		yLabel: "per " + lengthWords(view.data.Step),
		end:    end,
		span:   span,
		top:    view.shownTop(now),
		mouse:  view.mouse(),
	}
	if view.paused {
		result.status = "Paused · End follows"
	}
	switch {
	case len(view.data.Series) == 0:
		result.message = "No events yet"
	case view.total() == 0 && view.paused:
		result.message = "No events then"
	case view.total() == 0:
		result.message = "No events in the last " + spanWords(span)
	}
	return result
}

// mouse is where the mouse is, nil when off the graph or dragging it.
func (view *View) mouse() *point {
	if !view.pointer.inside || view.pointer.dragging {
		return nil
	}
	return &point{float64(view.pointer.at.X), float64(view.pointer.at.Y)}
}

// rangeLayout writes the ends of a span looked back on: with the day when
// it is long, with seconds when it is short.
func rangeLayout(span time.Duration) string {
	switch {
	case span >= 6*time.Hour:
		return "Jan 2 15:04"
	case span < 5*time.Minute:
		return "15:04:05"
	}
	return "15:04"
}

// layout is the graph laid out in the widget's area at a moment.
func (view *View) layout(now time.Time) layout {
	rect := view.widget.Rect
	area := box{float64(rect.Min.X), float64(rect.Min.Y), float64(rect.Max.X), float64(rect.Max.Y)}
	return lay(view.scene(now), area, view.metrics())
}

func (view *View) metrics() metrics {
	return metrics{
		width: func(value string) float64 { return text.Advance(value, *view.face) },
		line:  view.lineHeight(),
		scale: view.kit.Factor(),
	}
}

func (view *View) lineHeight() float64 {
	metrics := (*view.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.5)
}

// seriesColour is a series' colour: its own, else its slot's; the quiet
// text colour for the rest folded into Other.
func (view *View) seriesColour(series int) color.Color {
	each := view.data.Series[series]
	if each.rest {
		return view.kit.Theme.Dim
	}
	return chart.Colour(chart.Series{Colour: each.Colour}, series, view.palette())
}

func (view *View) palette() []color.Color {
	if view.Colours != nil {
		if colours := view.Colours(); len(colours) > 0 {
			return colours
		}
	}
	return chart.DefaultPalette(view.kit.Theme.Background)
}
