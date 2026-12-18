package widgets

import (
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
)

// A side pane is the frame of a tool's left column: a header with its
// title, a count beside it and actions at its right, the body under it,
// and an optional footer. Every pane wears the same frame, so a list, a
// tool's settings and a file's parts read as parts of one window. In its
// body, sections fold, each a heading over its rows, and a property row
// is a name in a fixed column beside what sets it.

// Sizes before scaling: the room inside a pane and between its rows; a
// section's gap under its heading; a property row's name column and the
// gap after it.
const (
	panePadding       = 8
	paneGap           = 8
	sectionGap        = 6
	PropertyNameWidth = 92
	propertyGap       = 8
)

// SidePane is a pane's frame. Make it with kit.SidePane, give it a body,
// and put Container() where the column goes.
type SidePane struct {
	kit       Kit
	container *widget.Container
	header    *widget.Container
	title     *widget.Text
	count     *widget.Text
	actions   *widget.Container
	body      widget.PreferredSizeLocateableWidget
	footer    widget.PreferredSizeLocateableWidget
	buttons   []*widget.Button
}

// SidePane is an empty pane titled title.
func (kit Kit) SidePane(title string) *SidePane {
	scale := kit.Factor()
	pane := &SidePane{kit: kit}
	pane.container = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(kit.Theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
	)
	// Title, count and actions: the middle column stretches, so the count
	// sits beside the title and the actions at the right edge.
	pane.header = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(3),
		widget.GridLayoutOpts.Stretch([]bool{false, true, false}, []bool{false}),
		widget.GridLayoutOpts.Spacing(int(paneGap*scale), 0),
	)))
	centred := widget.GridLayoutData{VerticalPosition: widget.GridLayoutPositionCenter}
	pane.title = widget.NewText(
		widget.TextOpts.Text(title, kit.TextFace(), kit.Theme.Strong),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(centred)),
	)
	pane.count = widget.NewText(
		widget.TextOpts.Text("", kit.TextFace(), kit.Theme.Dim),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(centred)),
	)
	pane.actions = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(widget.RowLayoutOpts.Spacing(int(2*scale)))),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.GridLayoutData{
			HorizontalPosition: widget.GridLayoutPositionEnd,
			VerticalPosition:   widget.GridLayoutPositionCenter,
		})),
	)
	pane.header.AddChild(pane.title, pane.count, pane.actions)
	pane.layOut()
	return pane
}

// layOut puts the header, the body and the footer in the frame, the body
// taking what height is left. Only rows with something in them are put
// in: a widget left out of a grid takes no room, a hidden one does.
func (pane *SidePane) layOut() {
	scale := pane.kit.Factor()
	rows := []widget.PreferredSizeLocateableWidget{pane.header}
	stretch := []bool{false}
	if pane.body != nil {
		rows = append(rows, pane.body)
		stretch = append(stretch, true)
	}
	if pane.footer != nil {
		rows = append(rows, pane.footer)
		stretch = append(stretch, false)
	}
	// A container's layout is fixed once made, and which rows stretch
	// depends on which are there: the rows go in a grid made again.
	grid := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, stretch),
			widget.GridLayoutOpts.Spacing(0, int(paneGap*scale)),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(int(panePadding*scale))),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			StretchHorizontal: true,
			StretchVertical:   true,
		})),
	)
	grid.AddChild(rows...)
	pane.container.RemoveChildren()
	pane.container.AddChild(grid)
	pane.container.RequestRelayout()
}

// Container is the pane, to put where the column goes.
func (pane *SidePane) Container() *widget.Container { return pane.container }

// Title is the pane's title.
func (pane *SidePane) Title() string { return pane.title.Label }

// SetTitle changes the pane's title.
func (pane *SidePane) SetTitle(title string) { pane.title.Label = title }

// Count is the text beside the title.
func (pane *SidePane) Count() string { return pane.count.Label }

// SetCount shows text beside the title, dim: how many things the pane
// holds. Empty shows nothing.
func (pane *SidePane) SetCount(count string) { pane.count.Label = count }

// AddAction puts a flat button at the header's right, after those added
// before, and gives it back.
func (pane *SidePane) AddAction(label string, tip string, run func()) *widget.Button {
	button := pane.kit.FlatButton(label, tip, run)
	pane.actions.AddChild(button)
	pane.buttons = append(pane.buttons, button)
	pane.header.RequestRelayout()
	return button
}

// Actions are the header's buttons, in the order added.
func (pane *SidePane) Actions() []*widget.Button { return pane.buttons }

// SetBody makes content the pane's body, under the header, given what
// height the frame leaves. A body that is longer than that scrolls
// itself: a list does, and ScrollingBody makes a column that does.
func (pane *SidePane) SetBody(content widget.PreferredSizeLocateableWidget) {
	pane.body = content
	pane.layOut()
}

// Body is the pane's body, or nil.
func (pane *SidePane) Body() widget.PreferredSizeLocateableWidget { return pane.body }

// ScrollingBody makes the body a column that scrolls when it is longer
// than the pane, and gives the column back to be filled: sections,
// property rows, anything.
func (pane *SidePane) ScrollingBody() *widget.Container {
	column := pane.kit.Column()
	pane.SetBody(pane.kit.Scroll(column))
	return column
}

// SetFooter puts content at the pane's foot, as a short status; nil takes
// it away.
func (pane *SidePane) SetFooter(content widget.PreferredSizeLocateableWidget) {
	pane.footer = content
	pane.layOut()
}

// Footer is what the pane's foot holds, or nil.
func (pane *SidePane) Footer() widget.PreferredSizeLocateableWidget { return pane.footer }

// Column is a column of widgets one under the other, each as wide as it,
// with the pane's gap between them.
func (kit Kit) Column() *widget.Container {
	return widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(int(paneGap*kit.Factor())),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
}

// Section is a titled block of a pane: a heading that folds it, a line
// under the heading, and the body beneath. The heading is the title in
// capitals, dim, with a marker saying which way it is folded and a count
// at its right ("PLANTS · 3" reads as "PLANTS" and "3"). Folded, the body
// is taken out, so the section takes only its heading's height.
type Section struct {
	kit       Kit
	title     string
	container *widget.Container
	heading   *widget.Button
	count     *widget.Text
	body      *widget.Container
	folded    bool
	onFold    []func(folded bool)
}

// Section is an unfolded section with an empty body; fill Body().
func (kit Kit) Section(title string) *Section {
	scale := kit.Factor()
	section := &Section{kit: kit, title: title}
	section.container = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(int(sectionGap*scale)),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	section.heading = widget.NewButton(
		widget.ButtonOpts.Text(section.headingText(), kit.TextFace(), &widget.ButtonTextColor{
			Idle: kit.Theme.Dim, Hover: kit.Theme.Text, Pressed: kit.Theme.Text,
		}),
		widget.ButtonOpts.TextPosition(widget.TextPositionStart, widget.TextPositionCenter),
		widget.ButtonOpts.TextPadding(&widget.Insets{Top: int(2 * scale), Bottom: int(2 * scale)}),
		widget.ButtonOpts.Image(ButtonImage(nil, nil, nil)),
		widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			StretchHorizontal: true,
			StretchVertical:   true,
		})),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { section.Toggle() }),
	)
	section.count = widget.NewText(
		widget.TextOpts.Text("", kit.TextFace(), kit.Theme.Dim),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.AnchorLayoutData{
			HorizontalPosition: widget.AnchorLayoutPositionEnd,
			VerticalPosition:   widget.AnchorLayoutPositionCenter,
		})),
	)
	// The count lies over the heading's right end, so the whole heading
	// folds the section.
	heading := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewAnchorLayout()),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	heading.AddChild(section.heading, section.count)
	line := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(kit.Theme.Border)),
		widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(0, max(1, int(scale))),
			widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true}),
		),
	)
	section.body = kit.Column()
	section.container.AddChild(heading, line, section.body)
	return section
}

// Fold markers before a section's title.
const (
	openMarker   = "▼ "
	foldedMarker = "► "
)

// headingText is the heading as drawn: the marker, and the title in
// capitals.
func (section *Section) headingText() string {
	marker := openMarker
	if section.folded {
		marker = foldedMarker
	}
	return marker + strings.ToUpper(section.title)
}

// Container is the section, to add to a pane's column.
func (section *Section) Container() *widget.Container { return section.container }

// Body is the column under the heading. It keeps its children while
// folded.
func (section *Section) Body() *widget.Container { return section.body }

// Title is the section's title as given.
func (section *Section) Title() string { return section.title }

// Count is the text at the heading's right.
func (section *Section) Count() string { return section.count.Label }

// SetCount shows text at the heading's right, as how many things the
// section holds. Empty shows nothing.
func (section *Section) SetCount(count string) { section.count.Label = count }

// Folded says whether the body is folded away.
func (section *Section) Folded() bool { return section.folded }

// Toggle folds an open section and opens a folded one, as a click on its
// heading does.
func (section *Section) Toggle() { section.SetFolded(!section.folded) }

// SetFolded folds or opens the section, telling OnFold when it changes.
func (section *Section) SetFolded(folded bool) {
	if folded == section.folded {
		return
	}
	section.folded = folded
	section.heading.SetText(section.headingText())
	if folded {
		section.container.RemoveChild(section.body)
	} else {
		section.container.AddChild(section.body)
	}
	section.container.RequestRelayout()
	for _, hear := range section.onFold {
		hear(folded)
	}
}

// OnFold hears each change of fold, for a pane that keeps them.
func (section *Section) OnFold(hear func(folded bool)) {
	section.onFold = append(section.onFold, hear)
}

// SetTooltip sets what the heading says under the mouse.
func (section *Section) SetTooltip(tip string) {
	section.heading.GetWidget().ToolTips = []*widget.ToolTip{section.kit.Tooltip(tip)}
}

// PropertyRow is one setting in a pane: its name, dim, in a column of
// PropertyNameWidth, and what sets it filling the rest. The column is
// fixed, not as wide as the longest name, so the controls of the rows
// under each other start at one edge; a longer name wraps.
type PropertyRow struct {
	kit       Kit
	container *widget.Container
	name      *widget.Text
	control   widget.PreferredSizeLocateableWidget
}

// PropertyRow is a row naming control. The control is as wide as the row
// leaves it when it stretches, as a field or a switch does.
func (kit Kit) PropertyRow(name string, control widget.PreferredSizeLocateableWidget) *PropertyRow {
	scale := kit.Factor()
	row := &PropertyRow{kit: kit}
	row.container = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{false}),
			widget.GridLayoutOpts.Spacing(int(propertyGap*scale), 0),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	width := int(PropertyNameWidth * scale)
	row.name = widget.NewText(
		widget.TextOpts.Text(name, kit.TextFace(), kit.Theme.Dim),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
		widget.TextOpts.MaxWidth(float64(width)),
		widget.TextOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(width, 0),
			widget.WidgetOpts.LayoutData(widget.GridLayoutData{VerticalPosition: widget.GridLayoutPositionCenter}),
		),
	)
	row.container.AddChild(row.name)
	row.SetControl(control)
	return row
}

// PropertyValue is a value shown, not set: text in the text colour, for a
// row that only says.
func (kit Kit) PropertyValue(value string) *widget.Text {
	return widget.NewText(
		widget.TextOpts.Text(value, kit.TextFace(), kit.Theme.Text),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	)
}

// Container is the row, to add to a section's body.
func (row *PropertyRow) Container() *widget.Container { return row.container }

// Name is the row's name.
func (row *PropertyRow) Name() string { return row.name.Label }

// Control is what the row holds beside its name.
func (row *PropertyRow) Control() widget.PreferredSizeLocateableWidget { return row.control }

// SetControl replaces what the row holds, as for a value made again.
func (row *PropertyRow) SetControl(control widget.PreferredSizeLocateableWidget) {
	if row.control != nil {
		row.container.RemoveChild(row.control)
	}
	row.control = control
	if control == nil {
		return
	}
	control.GetWidget().LayoutData = widget.GridLayoutData{VerticalPosition: widget.GridLayoutPositionCenter}
	row.container.AddChild(control)
	row.container.RequestRelayout()
}

// SetTooltip sets what the name says under the mouse: what the setting
// does.
func (row *PropertyRow) SetTooltip(tip string) {
	row.name.GetWidget().ToolTips = []*widget.ToolTip{row.kit.Tooltip(tip)}
}
