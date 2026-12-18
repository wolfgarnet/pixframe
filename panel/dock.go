package panel

import (
	stdimage "image"
	"slices"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Sizes before scaling: how far the dock keeps from its area's corner,
// the room between its chips, and theirs inside.
const (
	dockMargin = 8
	chipGap    = 4
	chipRadius = 4
)

// Dock is a strip along the bottom of an area that panels are put away
// in: a chip for each, saying what it is, or how things stand, which
// brings it back where it was. It is on screen only while it holds one.
type Dock struct {
	kit    widgets.Kit
	window *pixframe.Window
	area   func() stdimage.Rectangle
	panels []*Panel
	row    *widget.Container
	frame  *widget.Window
	shown  bool
	// labels are what the chips said when last made, so a tick that
	// changes nothing makes nothing; chips are their buttons.
	labels []string
	chips  []*widget.Button
	// docked are the panels with a chip, in the order of chips.
	docked []*Panel
}

// NewDock makes a dock for the window, kept at the bottom-left of area: the
// app's content, or a tab's page. Give it to panels with SetDock.
func NewDock(kit widgets.Kit, window *pixframe.Window, area func() stdimage.Rectangle) *Dock {
	dock := &Dock{kit: kit, window: window, area: area}
	dock.row = widget.NewContainer(widget.ContainerOpts.Layout(kit.RowLayout(chipGap,
		widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
	)))
	dock.frame = widget.NewWindow(
		widget.WindowOpts.CloseMode(widget.NONE),
		widget.WindowOpts.Contents(dock.row),
	)
	// Outside the window's tree, so laid out again here.
	widgets.Keep(kit, dock, func(target *Dock, _ float64) {
		widgets.Relayout(target.row)
		target.frame.RequestRelayout()
	})
	window.AddCover(pixframe.Cover{At: dock.Covers})
	window.AddPoll(dock.sync)
	return dock
}

// Docked are the panels whose chips are in the dock: wanted and put away.
func (dock *Dock) Docked() []*Panel {
	var docked []*Panel
	for _, panel := range dock.panels {
		if panel.wanted && panel.putAway {
			docked = append(docked, panel)
		}
	}
	return docked
}

// Chips are the dock's chips, in order, for tests and keys.
func (dock *Dock) Chips() []*widget.Button { return dock.chips }

// Rect is where the dock is on screen; empty while it isn't.
func (dock *Dock) Rect() stdimage.Rectangle {
	if !dock.shown {
		return stdimage.Rectangle{}
	}
	return dock.frame.GetContainer().GetWidget().Rect
}

// Covers says whether the dock is at a point: the window's cover.
func (dock *Dock) Covers(point stdimage.Point) bool { return point.In(dock.Rect()) }

// sync makes the chips for what is put away now, keeps the dock at its
// area's corner, and has it on screen while it holds a chip.
func (dock *Dock) sync() {
	docked := dock.Docked()
	labels := make([]string, 0, len(docked))
	for _, panel := range docked {
		labels = append(labels, panel.ChipLabel())
	}
	if !slices.Equal(labels, dock.labels) || !slices.Equal(docked, dock.docked) {
		dock.make(docked, labels)
	}
	dock.pin()
	wanted := len(docked) > 0 && dock.window.UI != nil
	if wanted == dock.shown {
		return
	}
	dock.shown = wanted
	if wanted {
		dock.window.UI.AddWindow(dock.frame)
		return
	}
	dock.frame.Close()
}

// make makes a chip for each panel put away.
func (dock *Dock) make(docked []*Panel, labels []string) {
	theme := dock.kit.Theme
	dock.row.RemoveChildren()
	dock.chips = dock.chips[:0]
	for index, panel := range docked {
		chip := widget.NewButton(
			widget.ButtonOpts.Text("▲ "+labels[index], dock.kit.TextFace(), &widget.ButtonTextColor{Idle: theme.Text, Hover: theme.Text, Pressed: theme.Text, Disabled: theme.Dim}),
			widget.ButtonOpts.TextPadding(dock.kit.Insets(8, 8, 3, 3)),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { panel.SetPutAway(false) }),
		)
		dock.kit.ButtonLook(chip, func(scale float64) *widget.ButtonImage {
			return widgets.RoundedButtonImage(theme.Raised, theme.ButtonHover, theme.ButtonPressed, nil, int(chipRadius*scale), 0)
		})
		chip.GetWidget().ToolTips = []*widget.ToolTip{dock.kit.Tooltip("Brings " + panel.Title() + " back where it was")}
		dock.chips = append(dock.chips, chip)
		dock.row.AddChild(chip)
	}
	dock.labels = labels
	dock.docked = docked
	dock.row.RequestRelayout()
}

// pin keeps the dock at the bottom-left of its area, a margin in, its
// size that of its chips.
func (dock *Dock) pin() {
	area := dock.area()
	width, height := dock.row.PreferredSize()
	margin := int(dockMargin * dock.kit.Factor())
	at := stdimage.Pt(area.Min.X+margin, area.Max.Y-margin-height)
	rect := stdimage.Rectangle{Min: at, Max: at.Add(stdimage.Pt(width, height))}
	if rect != dock.frame.GetContainer().GetWidget().Rect {
		dock.frame.SetLocation(rect)
		dock.frame.RequestRelayout()
	}
}
