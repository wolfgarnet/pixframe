// Package panel is small windows that float over the app without
// blocking it: a status or a preview the user wants in view while
// working. The user drags a panel by its title bar; the app says whether
// it has anything to show.
package panel

import (
	stdimage "image"
	"math"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Options are a panel's: its Title, and its Width before scaling; the
// height follows what is in it. A Resizable panel the user can size by
// dragging its sides and bottom; its body scrolls when smaller than what
// is in it.
type Options struct {
	Title     string
	Width     int
	Resizable bool
}

// State is how the user left a panel, for the app to keep between runs:
// put away or not; when Moved, where they dragged its top-left; and when
// Sized, the size they gave it. In window units before scaling, so a
// change of scale keeps them.
type State struct {
	PutAway       bool
	Moved         bool
	X, Y          int
	Sized         bool
	Width, Height int
}

// Sizes before scaling: the room inside a panel, between its parts, and
// its title bar's.
const (
	padding      = 6
	gap          = 4
	titlePadding = 6
	radius       = 4
)

// Panel is a small window floating over the app's widgets: a title bar the
// mouse drags it by, and a body the app fills. It takes the clicks on it
// before what is under it, and the window's Covered says so to the parts
// that read the mouse themselves. While an overlay is open it waits, as
// the rest of the window does.
type Panel struct {
	kit     widgets.Kit
	window  *pixframe.Window
	options Options
	content *widget.Container
	title   *widget.Container
	heading *widget.Text
	frame   *widget.Window
	// edge holds the body inside the panel's edge; plain and lit are its
	// looks, lit while an edge of a resizable panel is under the mouse.
	edge *widget.Container
	// edgeLayout lays the edge out, its padding the insets at the scale.
	edgeLayout *widget.GridLayout
	// scaledAt is the scale the panel's sizes in pixels are at.
	scaledAt float64
	plain    *image.NineSlice
	lit      *image.NineSlice
	lighted  bool
	// scroll and slider scroll the body of a resizable panel; body holds
	// them, the slider only while there is something to scroll.
	body        *widget.Container
	scroll      *widget.ScrollContainer
	slider      *widget.Slider
	sliderShown bool
	// sized says the user has sized the panel: its size is theirs, and
	// Fit leaves it. resize is a drag of its edges.
	sized  bool
	resize resizeState
	// wanted is the app's say, set by Show and Hide: whether the panel has
	// anything to show. putAway is the user's: the panel is in its dock.
	// On screen is wanted and not put away; a chip in the dock is wanted
	// and put away. shown is whether it is in the window's UI.
	wanted  bool
	putAway bool
	shown   bool
	// dock is where the panel is put away, nil for nowhere; chipLabel
	// what its chip says there, when not only the title.
	dock      *Dock
	chipLabel func() string
	// placed says Place, a drag or Restore has put it somewhere; moved
	// that the user did, so the place is theirs and not the app's
	// default. at is where it was last put, so a drag that ends where it
	// began moves nothing.
	placed bool
	moved  bool
	at     stdimage.Point
	// OnChange, when set, is told the panel's State when the user puts it
	// away, brings it back or ends a drag: for the app to keep.
	OnChange func(state State)
}

// New makes a panel, hidden, for the window: Show puts it up. It adds
// itself to the window as a cover, and a poll that keeps it inside the
// window.
func New(kit widgets.Kit, window *pixframe.Window, options Options) *Panel {
	theme := kit.Theme
	panel := &Panel{kit: kit, window: window, options: options, scaledAt: kit.Factor()}
	panel.content = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(kit.RowLayout(gap,
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Padding(kit.InsetsSimple(padding)),
		)),
	)
	panel.title = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.Raised)),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout(
			widget.AnchorLayoutOpts.Padding(kit.Insets(titlePadding, titlePadding, 0, 0)),
		)),
	)
	panel.heading = widget.NewText(
		widget.TextOpts.Text(options.Title, kit.TextFace(), theme.Text),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			VerticalPosition: widget.AnchorLayoutPositionCenter,
		})),
	)
	panel.title.AddChild(panel.heading)
	// An edge round the body, so it reads as apart from what is under it;
	// the title bar's own colour sets off the top. A resizable panel's
	// edge is as wide as what the mouse takes it by.
	panel.makeEdges()
	panel.edgeLayout = widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
		widget.GridLayoutOpts.Padding(panel.insets()),
	)
	panel.edge = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(panel.plain),
		widget.ContainerOpts.Layout(panel.edgeLayout),
	)
	if options.Resizable {
		panel.makeScrolling()
		panel.edge.AddChild(panel.body)
	} else {
		panel.edge.AddChild(panel.content)
	}
	panel.frame = widget.NewWindow(
		widget.WindowOpts.CloseMode(widget.NONE),
		widget.WindowOpts.TitleBar(panel.title, panel.titleHeight()),
		widget.WindowOpts.Draggable(),
		widget.WindowOpts.Contents(panel.edge),
		widget.WindowOpts.MoveHandler(func(*widget.WindowChangedEventArgs) { panel.dragged() }),
	)
	panel.frame.SetLocation(stdimage.Rect(0, 0, panel.Width(), panel.titleHeight()))
	widgets.Keep(kit, panel, func(target *Panel, scale float64) { target.rescale(scale) })
	window.AddCover(pixframe.Cover{At: panel.Covers, Cursor: panel.CursorAt})
	window.AddPoll(panel.poll)
	return panel
}

// makeEdges makes the edge's looks at the scale: plain, and lit while the
// mouse is on a band of it.
func (panel *Panel) makeEdges() {
	theme := panel.kit.Theme
	scale := panel.kit.Factor()
	panel.plain = widgets.EdgedImage(theme.HeaderBackground, theme.Border, int(radius*scale), max(1, int(scale)))
	panel.lit = widgets.EdgedImage(theme.HeaderBackground, theme.Accent, int(radius*scale), max(1, int(scale)))
}

// rescale puts the panel right at a new scale: its edge, its title bar,
// and its place and size, which keep where they were in points.
func (panel *Panel) rescale(scale float64) {
	ratio := scale / max(panel.scaledAt, 1e-9)
	panel.scaledAt = scale
	panel.makeEdges()
	if panel.lighted {
		panel.edge.SetBackgroundImage(panel.lit)
	} else {
		panel.edge.SetBackgroundImage(panel.plain)
	}
	widget.GridLayoutOpts.Padding(panel.insets())(panel.edgeLayout)
	height := panel.titleHeight()
	widget.WindowOpts.TitleBar(panel.title, height)(panel.frame)
	panel.title.GetWidget().MinHeight = height
	panel.title.GetWidget().LayoutData = widget.GridLayoutData{MaxHeight: height}
	times := func(point stdimage.Point) stdimage.Point {
		return stdimage.Pt(int(math.Round(float64(point.X)*ratio)), int(math.Round(float64(point.Y)*ratio)))
	}
	rect := panel.frame.GetContainer().GetWidget().Rect
	at := times(rect.Min)
	panel.at = times(panel.at)
	panel.frame.SetLocation(stdimage.Rectangle{Min: at, Max: at.Add(times(rect.Size()))})
	widgets.Relayout(panel.edge)
	widgets.Relayout(panel.title)
	// Not sized by the user, its size is its content's.
	panel.Fit()
}

// titleHeight is the title bar's height: a line of text and its room.
func (panel *Panel) titleHeight() int {
	metrics := (*panel.kit.TextFace()).Metrics()
	return int(metrics.HAscent+metrics.HDescent) + int(2*titlePadding*panel.kit.Factor())
}

// Content is the panel's body, for the app to fill. Call Fit after
// changing what is in it.
func (panel *Panel) Content() *widget.Container { return panel.content }

// Title is what the title bar says.
func (panel *Panel) Title() string { return panel.options.Title }

// SetTitle changes what the title bar says.
func (panel *Panel) SetTitle(title string) {
	panel.options.Title = title
	panel.heading.Label = title
}

// Width is the panel's width in the screen's pixels: as the user sized
// it, or Options.Width scaled.
func (panel *Panel) Width() int {
	if panel.sized {
		return panel.frame.GetContainer().GetWidget().Rect.Dx()
	}
	return int(float64(panel.options.Width) * panel.kit.Factor())
}

// TextWidth is the width text in the body wraps at, in the screen's
// pixels.
func (panel *Panel) TextWidth() int {
	insets := panel.insets()
	width := panel.Width() - 2*int(padding*panel.kit.Factor()) - insets.Left - insets.Right
	if panel.sliderShown {
		width -= panel.sliderWidth()
	}
	return width
}

// insets are the room the edge takes round the body: its line, or for a
// resizable panel, the band the mouse takes its sides and bottom by.
func (panel *Panel) insets() *widget.Insets {
	line := max(1, int(panel.kit.Factor()))
	if !panel.options.Resizable {
		return widget.NewInsetsSimple(line)
	}
	band := panel.band()
	return &widget.Insets{Top: line, Left: band, Right: band, Bottom: band}
}

// Show says the panel has something to show: it goes up where it was, or
// where Place put it; or, put away, its chip goes in the dock.
func (panel *Panel) Show() {
	panel.wanted = true
	panel.sync()
}

// Hide says the panel has nothing to show: it goes, and its chip from the
// dock, keeping its place for when it comes back.
func (panel *Panel) Hide() {
	panel.wanted = false
	panel.sync()
}

// SetDock gives the panel a dock to be put away in, and its title bar
// the "–" that does it. A panel with no dock is never put away.
func (panel *Panel) SetDock(dock *Dock) {
	if panel.dock != nil || dock == nil {
		return
	}
	panel.dock = dock
	dock.panels = append(dock.panels, panel)
	away := panel.kit.FlatButton("–", "Puts this away in the dock below; its chip there brings it back", func() {
		panel.SetPutAway(true)
	})
	away.GetWidget().LayoutData = widget.AnchorLayoutData{
		HorizontalPosition: widget.AnchorLayoutPositionEnd,
		VerticalPosition:   widget.AnchorLayoutPositionCenter,
	}
	panel.title.AddChild(away)
}

// SetPutAway puts the panel in its dock, or brings it back where it was.
// With no dock, it stays as it is.
func (panel *Panel) SetPutAway(away bool) {
	if panel.dock == nil || away == panel.putAway {
		return
	}
	panel.putAway = away
	panel.sync()
	panel.changed()
}

// PutAway says whether the user has the panel in its dock.
func (panel *Panel) PutAway() bool { return panel.putAway }

// SetChipLabel has the panel's chip say what label gives, as "Check ·
// fine", so a panel put away still says how things stand. "" falls back
// to the title.
func (panel *Panel) SetChipLabel(label func() string) { panel.chipLabel = label }

// ChipLabel is what the panel's chip in the dock says.
func (panel *Panel) ChipLabel() string {
	if panel.chipLabel != nil {
		if label := panel.chipLabel(); label != "" {
			return label
		}
	}
	return panel.options.Title
}

// Wanted says whether the app has the panel showing.
func (panel *Panel) Wanted() bool { return panel.wanted }

// Shown says whether the panel is on screen.
func (panel *Panel) Shown() bool { return panel.shown }

// Placed says whether Place or a drag has put the panel somewhere yet.
func (panel *Panel) Placed() bool { return panel.placed }

// Place puts the panel's top-left at a point: the app's default, once it
// knows where its content is. A place the user dragged it to, now or in
// a run before (Restore), goes first: Place leaves it.
func (panel *Panel) Place(topLeft stdimage.Point) {
	if panel.moved {
		return
	}
	panel.placed = true
	panel.moveTo(topLeft)
}

// moveTo puts the panel's top-left at a point, inside the window.
func (panel *Panel) moveTo(topLeft stdimage.Point) {
	size := panel.frame.GetContainer().GetWidget().Rect.Size()
	panel.frame.SetLocation(stdimage.Rectangle{Min: topLeft, Max: topLeft.Add(size)})
	panel.keepInside()
	panel.at = panel.frame.GetContainer().GetWidget().Rect.Min
}

// dragged is a drag of the title bar ended: a place moved to is the
// user's, and the app is told.
func (panel *Panel) dragged() {
	panel.keepInside()
	now := panel.frame.GetContainer().GetWidget().Rect.Min
	if now == panel.at {
		return
	}
	panel.at = now
	panel.placed = true
	panel.moved = true
	panel.changed()
}

// State is how the user has left the panel.
func (panel *Panel) State() State {
	state := State{PutAway: panel.putAway, Moved: panel.moved, Sized: panel.sized}
	scale := max(panel.kit.Factor(), 1e-9)
	if panel.moved {
		state.X = int(math.Round(float64(panel.at.X) / scale))
		state.Y = int(math.Round(float64(panel.at.Y) / scale))
	}
	if panel.sized {
		size := panel.frame.GetContainer().GetWidget().Rect.Size()
		state.Width = int(math.Round(float64(size.X) / scale))
		state.Height = int(math.Round(float64(size.Y) / scale))
	}
	return state
}

// Restore puts the panel as the user left it, from a State the app kept:
// put away or not, and, when Moved, where they dragged it, kept inside
// the window. Call it before the panel is first shown. It tells
// OnChange nothing.
func (panel *Panel) Restore(state State) {
	panel.putAway = state.PutAway
	if state.Moved {
		panel.placed = true
		panel.moved = true
		panel.moveTo(stdimage.Pt(int(math.Round(float64(state.X)*panel.kit.Factor())), int(math.Round(float64(state.Y)*panel.kit.Factor()))))
	}
	if state.Sized && panel.options.Resizable {
		panel.sized = true
		size := stdimage.Pt(int(math.Round(float64(state.Width)*panel.kit.Factor())), int(math.Round(float64(state.Height)*panel.kit.Factor())))
		at := panel.frame.GetContainer().GetWidget().Rect.Min
		panel.frame.SetLocation(panel.limit(stdimage.Rectangle{Min: at, Max: at.Add(size)}, rightEdge|bottomEdge))
		panel.frame.RequestRelayout()
		panel.keepInside()
	}
	panel.sync()
}

// changed tells OnChange the panel's state.
func (panel *Panel) changed() {
	if panel.OnChange != nil {
		panel.OnChange(panel.State())
	}
}

// Fit sizes the panel to its body, keeping its top-left where it is. A
// panel the user has sized keeps their size; its body scrolls.
func (panel *Panel) Fit() {
	if panel.sized {
		panel.frame.RequestRelayout()
		return
	}
	_, height := panel.content.PreferredSize()
	at := panel.frame.GetContainer().GetWidget().Rect.Min
	insets := panel.insets()
	size := stdimage.Pt(panel.Width(), panel.titleHeight()+height+insets.Top+insets.Bottom)
	panel.frame.SetLocation(stdimage.Rectangle{Min: at, Max: at.Add(size)})
	panel.frame.RequestRelayout()
	panel.keepInside()
}

// Rect is where the panel is on screen; empty while it isn't.
func (panel *Panel) Rect() stdimage.Rectangle {
	if !panel.shown {
		return stdimage.Rectangle{}
	}
	return panel.frame.GetContainer().GetWidget().Rect
}

// Covers says whether the panel is at a point: the window's cover.
func (panel *Panel) Covers(point stdimage.Point) bool {
	return point.In(panel.Rect())
}

// poll puts the panel up once the window has its UI, and keeps it inside
// the window as the window changes size.
func (panel *Panel) poll() {
	panel.sync()
	if panel.shown {
		panel.keepInside()
	}
	if panel.options.Resizable {
		panel.watchMouse()
		panel.syncSlider()
	}
}

// sync puts the panel in the window's UI, or takes it out, for what is
// wanted now, and has the dock catch up at once, so a chip and its panel
// never show together.
func (panel *Panel) sync() {
	if panel.dock != nil {
		panel.dock.sync()
	}
	// Put away with no dock, as restored before SetDock, it shows: it has
	// nowhere else to be.
	onScreen := panel.wanted && !(panel.putAway && panel.dock != nil)
	if panel.window.UI == nil || onScreen == panel.shown {
		return
	}
	panel.shown = onScreen
	if panel.shown {
		panel.window.UI.AddWindow(panel.frame)
		return
	}
	panel.frame.Close()
}

// keepInside moves the panel back inside the window: all of it where it
// fits, and always its title bar, so it can be dragged back.
func (panel *Panel) keepInside() {
	bounds := panel.window.Bounds()
	if bounds.Empty() {
		return
	}
	rect := panel.frame.GetContainer().GetWidget().Rect
	at := rect.Min
	at.X = min(max(at.X, bounds.Min.X), max(bounds.Max.X-rect.Dx(), bounds.Min.X))
	at.Y = min(max(at.Y, bounds.Min.Y), max(bounds.Max.Y-rect.Dy(), bounds.Min.Y))
	if at != rect.Min {
		panel.frame.SetLocation(rect.Add(at.Sub(rect.Min)))
		if panel.at == rect.Min {
			// Moved by the window, not the user: a drag ends from here.
			panel.at = at
		}
	}
}
