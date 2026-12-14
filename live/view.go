package live

import (
	stdimage "image"
	"image/color"
	"math"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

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
	// Interval is how often the counts are read again and the scale
	// settled; a second when zero. Between, the graph slides with the
	// clock unless Still.
	Interval time.Duration
	Kind     Kind
	// Title says what is counted; the total in the span follows it.
	Title string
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

// View is the widget that graphs Counts. Make it with New and put it in
// the layout; it reads the counts each Interval on its own.
type View struct {
	// Colours gives the series' colours; nil takes those that suit the
	// theme's background. A series declared with a colour keeps its own.
	Colours func() []color.Color
	// Still moves the graph on only each Interval, rather than sliding
	// with the clock, and changes its scale at once.
	Still bool

	counts  *Counts
	options Options
	widget  *widget.Widget
	kit     widgets.Kit
	face    *text.Face

	// data are the stretches read last, at readAt; total their sum in
	// the span.
	data   Stretches
	read   bool
	readAt time.Time
	total  float64
	// top is the scale's top, eased from easedFrom since changedAt;
	// lowSince is when the counts went under half of it, zero while
	// they are not.
	top       float64
	easedFrom float64
	changedAt time.Time
	lowSince  time.Time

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
	return &View{
		counts:  counts,
		options: options,
		widget:  widget.NewWidget(),
		kit:     kit,
		face:    kit.TextFace(),
		top:     leastTop,
	}
}

// SetSpan shows a span of time across, read again at once.
func (view *View) SetSpan(span time.Duration) {
	if span > 0 {
		view.options.Span = span
		view.read = false
	}
}

// Span is the time shown across.
func (view *View) Span() time.Duration { return view.options.Span }

// SetKind draws the counts as lines, stacked areas or stacked bars. The
// scale is settled again, as stacking changes the top.
func (view *View) SetKind(kind Kind) {
	view.options.Kind = kind
	view.read = false
}

// Kind is how the counts are drawn.
func (view *View) Kind() Kind { return view.options.Kind }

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
// again each Interval, while the graph has a place on screen.
func (view *View) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	if !view.widget.Rect.Empty() {
		view.refresh()
	}
}

// refresh reads the counts again when an Interval has passed, or the
// span or kind changed.
func (view *View) refresh() {
	now := view.counts.Now()
	if view.read && now.Sub(view.readAt) < view.options.Interval && !now.Before(view.readAt) {
		return
	}
	span := view.options.Span
	step := StepFor(span, view.counts.Bucket(), stretchesShown)
	// A stretch more than the span, so the left edge is drawn as it
	// slides.
	view.data = fold(view.counts.Stretches(now, span+step, step))
	view.total = 0
	for _, total := range view.counts.Totals(now.Add(-span), now.Add(view.counts.Bucket())) {
		view.total += total
	}
	view.settle(peak(view.data, view.options.Kind, now.Add(-span)), now)
	view.read, view.readAt = true, now
}

// settle moves the scale's top to suit the highest count shown: up at
// once, past it; down only once the counts have stayed under half the
// top for a while, so a quiet moment doesn't make it jump.
func (view *View) settle(highest float64, now time.Time) {
	wanted := chart.Nice(0, max(highest, leastTop), 5).High
	switch {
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

// peak is the highest value drawn in the stretches that end after from:
// a stack's height when the series stack.
func peak(data Stretches, kind Kind, from time.Time) float64 {
	highest := 0.0
	for index := range data.Count {
		if !data.StretchStart(index + 1).After(from) {
			continue
		}
		sum := 0.0
		for _, each := range data.Series {
			if kind == Lines {
				highest = max(highest, each.Values[index])
			} else {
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

// scene is what the graph shows at a moment.
func (view *View) scene(now time.Time) scene {
	end := now
	if view.Still {
		end = view.readAt
	}
	span := view.options.Span
	title := chart.FormatValue(view.total) + " in the last " + lengthWords(span)
	if view.options.Title != "" {
		title = view.options.Title + " · " + title
	}
	result := scene{
		data:   view.data,
		kind:   view.options.Kind,
		title:  title,
		yLabel: "per " + lengthWords(view.data.Step),
		end:    end,
		span:   span,
		top:    view.shownTop(now),
	}
	switch {
	case len(view.data.Series) == 0:
		result.message = "No events yet"
	case view.total == 0:
		result.message = "No events in the last " + lengthWords(span)
	}
	return result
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
		scale: view.kit.Scale,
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
