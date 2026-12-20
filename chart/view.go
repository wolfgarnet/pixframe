package chart

import (
	stdimage "image"
	"image/color"
	"math"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/detail"
	"github.com/wolfgarnet/pixframe/table"
	"github.com/wolfgarnet/pixframe/widgets"
)

// View is the widget that draws a chart. Make it with New, give it a chart
// with SetChart, and register it on the window. It follows the mouse:
// a tooltip on what is under it, and a click on a legend entry hides or
// shows that series.
type View struct {
	// Colours gives the series' colours; nil takes those that suit the
	// theme's background. An app with colours of its own sets it to read
	// them, so they follow a theme changed in place.
	Colours func() []color.Color
	// Still shows a new chart at once, rather than growing its marks in.
	Still bool
	// OnLink opens a point's link: one clicked, or picked and Enter.
	OnLink func(link detail.Link)
	// IgnoreKeys leaves the keys to others: for a chart shown beside a
	// table, which takes the same keys.
	IgnoreKeys bool
	// OnDoubleClick, when set, is a double click on the chart, off its
	// legend: to open it larger, or in a window of its own. The first
	// click does what a click does.
	OnDoubleClick func()
	// Zoom lets the wheel zoom along X about the mouse, a drag pan what is
	// zoomed to, and Escape show it all again: off, as a chart in a pane
	// that scrolls leaves the wheel to the pane.
	Zoom bool
	// full is the whole chart's frame; data is what is shown of it, all
	// of it unless zoomed: from and to are the numbers shown on a line
	// chart, or the categories, from and up to. panned is a drag's part
	// of a category not yet moved by.
	full     frame
	zoomed   bool
	from, to float64
	panned   float64
	// pressing says the button went down on the chart, at pressedAt;
	// dragging that it moved since, panning, last at dragFrom.
	pressing, dragging  bool
	pressedAt, dragFrom stdimage.Point
	// lastClick is when and where the last click was, for a double click.
	lastClick   time.Time
	lastClickAt stdimage.Point
	// keyed says the pick was made by keys, so the mouse keeps it until
	// it moves.
	keyed bool
	// tableShown shows the numbers as grid, a table made from the chart
	// for gridVersion, in the chart's place.
	tableShown  bool
	grid        *table.Table
	gridVersion int
	// now is the time, for the marks growing in; nil is the clock's.
	// shownAt is when the chart was given.
	now     func() time.Time
	shownAt time.Time

	window  *pixframe.Window
	widget  *widget.Widget
	kit     widgets.Kit
	face    *text.Face
	chart   Chart
	data    frame
	hidden  map[int]bool
	hovered hover
	// legendHovered is the series whose legend entry the mouse is on, -1
	// for none.
	legendHovered int
	// mouse is where the mouse was last, inside the chart or not.
	mouse stdimage.Point
	// laid is the layout for laidFor, the area it was worked out for, and
	// laidVersion, the data and hidden series it was worked out from.
	laid        layout
	laidFor     stdimage.Rectangle
	laidVersion int
	version     int

	path    vector.Path
	options text.DrawOptions
	// vertices and indices are an area's triangles, kept to draw the next
	// without making them again; blank is white, which they are coloured
	// over.
	vertices []ebiten.Vertex
	indices  []uint16
	blank    *ebiten.Image
}

// white is a white image to draw triangles in a colour of their own.
func (view *View) white() *ebiten.Image {
	if view.blank == nil {
		whole := ebiten.NewImage(3, 3)
		whole.Fill(color.White)
		// The middle pixel, so its edges don't bleed in.
		view.blank = whole.SubImage(stdimage.Rect(1, 1, 2, 2)).(*ebiten.Image)
	}
	return view.blank
}

// New makes a chart's view, with nothing to show yet.
func New(kit widgets.Kit) *View {
	face := kit.TextFace()
	return &View{
		widget:        widget.NewWidget(),
		kit:           kit,
		face:          face,
		hidden:        map[int]bool{},
		hovered:       noHover,
		legendHovered: -1,
		laidVersion:   -1,
	}
}

// SetChart shows a chart, its series past the colours folded into one
// (see Fold); a donut's or pie's are its slices, six at most. Series
// hidden before show again. Its marks grow in, unless Still.
func (view *View) SetChart(chart Chart) {
	if chart.Kind.Slices() {
		chart = slicesOf(chart)
	} else {
		chart = Fold(chart)
	}
	view.chart = chart
	view.shownAt = view.clock()
	view.full = frameOf(chart)
	view.data, view.zoomed = view.full, false
	view.hidden = map[int]bool{}
	view.hovered, view.keyed = noHover, false
	view.version++
}

// Chart is the chart shown.
func (view *View) Chart() Chart { return view.chart }

// SetHidden hides a series, or shows it again, as a click on its legend
// entry does. Its colour stays its own either way.
func (view *View) SetHidden(series int, hidden bool) {
	if hidden {
		view.hidden[series] = true
	} else {
		delete(view.hidden, series)
	}
	view.version++
}

// Hidden says whether a series is hidden.
func (view *View) Hidden(series int) bool { return view.hidden[series] }

// Register has the window show the hand over the legend and links, and
// gives the chart Escape: from its table back to it, and from a pick
// made by keys to none.
func (view *View) Register(window *pixframe.Window) {
	view.window = window
	window.AddKeyTaker(view.Typing)
	window.AddCursor(view.CursorAt)
	window.AddEscape(view.Escape)
}

// Typing says whether a filter is being typed in the chart's table, so
// the window's shortcuts leave the keys to it.
func (view *View) Typing() bool {
	return view.tableShown && view.grid != nil && view.grid.Filtering()
}

// CursorAt is the hand over a legend entry, which a click hides or shows,
// and over a point with a link.
func (view *View) CursorAt(point stdimage.Point) pixframe.Cursor {
	if !point.In(view.widget.Rect) {
		return pixframe.CursorDefault
	}
	if view.tableShown {
		return view.Table().CursorAt(point)
	}
	laid := view.layout()
	x, y := float64(point.X), float64(point.Y)
	if laid.legendAt(x, y) >= 0 || view.linkOf(laid.hoverAt(view.data, x, y, view.reach())) != nil {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

// GetWidget is part of ebitenui's widget interface.
func (view *View) GetWidget() *widget.Widget { return view.widget }

// SetLocation is part of ebitenui's widget interface.
func (view *View) SetLocation(rect stdimage.Rectangle) { view.widget.Rect = rect }

// PreferredSize is part of ebitenui's widget interface: as large as the
// layout makes it.
func (view *View) PreferredSize() (int, int) { return 0, 0 }

// Validate is part of ebitenui's widget interface.
func (view *View) Validate() {}

// Update is part of ebitenui's widget interface. While an overlay has the
// keys, the mouse is its too, and nothing is hovered. With the numbers
// shown, the table has the mouse and the keys, but t.
func (view *View) Update(updateObject *widget.UpdateObject) {
	view.widget.Update(updateObject)
	if view.window != nil && view.window.TakesKeys() && !view.Typing() {
		view.hovered, view.legendHovered = noHover, -1
		return
	}
	if view.tableShown {
		grid := view.Table()
		grid.SetLocation(view.widget.Rect)
		grid.Update(updateObject)
		if !grid.Filtering() && !view.IgnoreKeys {
			for _, character := range ebiten.AppendInputChars(nil) {
				if character == 't' || character == 'T' {
					view.ShowTable(false)
				}
			}
		}
		return
	}
	point := stdimage.Pt(ebiten.CursorPosition())
	released := inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft)
	if view.window.Covered(point) {
		// Under something floating over it: as if the mouse were away.
		point = stdimage.Pt(view.widget.Rect.Min.X-1, view.widget.Rect.Min.Y-1)
	}
	if view.Zoom {
		_, wheel := ebiten.Wheel()
		if !point.In(view.widget.Rect) {
			wheel = 0
		}
		if view.watchZoom(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft), ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), wheel) || view.dragging {
			released = false // the end of a drag, not a click
		}
	}
	// A pick made by keys stays until the mouse moves or clicks.
	if !view.keyed || point != view.mouse || released {
		view.Pointer(point, released)
	}
	if !view.IgnoreKeys && !view.widget.Rect.Empty() {
		view.watchKeys()
	}
}

// Pointer acts on the mouse at a point: what is under it is hovered, a
// click released on a legend entry hides or shows its series, and one on
// a point with a link opens it.
func (view *View) Pointer(point stdimage.Point, released bool) {
	view.mouse, view.keyed = point, false
	if !point.In(view.widget.Rect) {
		view.hovered, view.legendHovered = noHover, -1
		return
	}
	laid := view.layout()
	x, y := float64(point.X), float64(point.Y)
	view.legendHovered = laid.legendAt(x, y)
	if released && view.legendHovered >= 0 {
		view.SetHidden(view.legendHovered, !view.hidden[view.legendHovered])
		laid = view.layout()
	}
	view.hovered = laid.hoverAt(view.data, x, y, view.reach())
	if released && view.legendHovered < 0 {
		view.open(view.hovered)
		view.clicked(point)
	}
}

// doubleClick is the longest between the clicks of a double click, and
// doubleClickReach how far apart they may be, in pixels at scale 1.
const (
	doubleClick      = 500 * time.Millisecond
	doubleClickReach = 4
)

// clicked calls OnDoubleClick when a click follows one near it soon.
func (view *View) clicked(point stdimage.Point) {
	if view.OnDoubleClick == nil {
		return
	}
	now := view.clock()
	reach := int(doubleClickReach*view.kit.Factor()) + 1
	near := abs(point.X-view.lastClickAt.X) <= reach && abs(point.Y-view.lastClickAt.Y) <= reach
	if !view.lastClick.IsZero() && near && now.Sub(view.lastClick) <= doubleClick {
		view.lastClick = time.Time{} // a third click starts again
		view.OnDoubleClick()
		return
	}
	view.lastClick, view.lastClickAt = now, point
}

func abs(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// Hovered is the place along X and the series the mouse is on, -1 for
// none.
func (view *View) Hovered() (int, int) { return view.hovered.index, view.hovered.series }

// LegendHovered is the series whose legend entry the mouse is on, -1 for
// none: for a host to say more of the series than its name.
func (view *View) LegendHovered() int { return view.legendHovered }

// reach is how near the mouse must come to a mark to be on it.
func (view *View) reach() float64 { return 8 * view.kit.Factor() }

// layout is the chart laid out in the widget's area, worked out again
// only when the area, the data or the series hidden change.
func (view *View) layout() *layout {
	rect := view.widget.Rect
	if rect != view.laidFor || view.version != view.laidVersion {
		area := box{float64(rect.Min.X), float64(rect.Min.Y), float64(rect.Max.X), float64(rect.Max.Y)}
		shown := view.chart
		if view.zoomed {
			shown.Title += " · zoomed: esc shows all"
		}
		view.laid = lay(shown, view.data, view.hidden, area, view.metrics())
		view.laidFor, view.laidVersion = rect, view.version
	}
	return &view.laid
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

// palette is the series' colours.
func (view *View) palette() []color.Color {
	if view.Colours != nil {
		if colours := view.Colours(); len(colours) > 0 {
			return colours
		}
	}
	return DefaultPalette(view.kit.Theme.Background)
}

// seriesColour is a series' colour: the quiet text colour for the rest
// folded into one, so it doesn't read as one more series.
func (view *View) seriesColour(series int, palette []color.Color) color.Color {
	if view.chart.Series[series].Rest {
		return view.kit.Theme.Dim
	}
	return Colour(view.chart.Series[series], series, palette)
}

func (view *View) clock() time.Time {
	if view.now != nil {
		return view.now()
	}
	return time.Now()
}

// growTime is how long a new chart's marks take to grow in.
const growTime = 350 * time.Millisecond

// growth is how far a new chart's marks have grown, 0 to 1: quick at
// first, settling gently.
func (view *View) growth() float64 {
	if view.Still {
		return 1
	}
	done := float64(view.clock().Sub(view.shownAt)) / float64(growTime)
	if done >= 1 {
		return 1
	}
	rest := 1 - max(0, done)
	return 1 - rest*rest*rest
}

// format writes a value as the chart asks.
func (view *View) format(value float64) string {
	if view.chart.Format != nil {
		return view.chart.Format(value)
	}
	return FormatValue(value)
}
