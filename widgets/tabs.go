package widgets

import (
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
)

// Tab is one page of a Tabs: what its button says, the value it is known
// by, the group it is in, if any, and the page.
type Tab struct {
	Label string
	Value string
	// Group is the group the tab is in; "" for none, so it shows
	// whatever group is shown.
	Group string
	Page  widget.PreferredSizeLocateableWidget
}

// Tabs is a row of tab buttons over one page at a time. Tabs in groups
// get a row of groups above them, and the tab row shows only the shown
// group's: many tabs in one row run off a small screen, and read as one
// long list. A group's button goes back to the tab last shown in it.
//
// Only the page shown is in the tree. A page left in it hidden would
// still take its place and be walked by Tab.
type Tabs struct {
	kit       Kit
	container *widget.Container
	bars      *widget.Container
	groupBar  *widget.Container
	tabBar    *widget.Container
	page      *widget.Container
	tabs      []Tab
	buttons   []*widget.Button
	groups    []string
	groupKeys []*widget.Button
	// last is the tab last shown in each group.
	last map[string]string
	// shownGroup is the group whose tabs are in the row.
	shownGroup string
	value      string
	onShow     func(value string)
}

// Tabs makes an empty set of tabs; Add gives them. onShow, when not nil,
// is told the value of a tab when a click or Pick shows it.
func (kit Kit) Tabs(onShow func(value string)) *Tabs {
	scale := kit.Factor()
	row := func() *widget.Container {
		return widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Spacing(int(2*scale)),
		)))
	}
	tabs := &Tabs{
		kit:      kit,
		groupBar: row(),
		tabBar:   row(),
		last:     map[string]string{},
		onShow:   onShow,
		bars: widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Spacing(int(2*scale)),
			widget.RowLayoutOpts.Padding(&widget.Insets{Left: int(4 * scale), Right: int(4 * scale), Top: int(4 * scale)}),
		))),
		page: widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
		))),
	}
	tabs.container = widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
			widget.GridLayoutOpts.Spacing(0, int(4*scale)),
		)),
	)
	tabs.bars.SetBackgroundImage(image.NewNineSliceColor(kit.Theme.HeaderBackground))
	tabs.bars.AddChild(tabs.tabBar)
	tabs.container.AddChild(tabs.bars, tabs.page)
	return tabs
}

// Container is the tabs and the page shown, to add where they go.
func (tabs *Tabs) Container() *widget.Container { return tabs.container }

// Add adds a tab. The first one added is shown, without telling onShow. A
// tab with a value already added is ignored.
func (tabs *Tabs) Add(tab Tab) {
	if tabs.index(tab.Value) >= 0 {
		return
	}
	scale := tabs.kit.Factor()
	theme := tabs.kit.Theme
	value := tab.Value
	tabs.tabs = append(tabs.tabs, tab)
	tabs.buttons = append(tabs.buttons, widget.NewButton(
		widget.ButtonOpts.Image(tabs.kit.ToggleImage(false)),
		widget.ButtonOpts.Text(tab.Label, tabs.kit.TextFace(), &widget.ButtonTextColor{Idle: theme.Text, Hover: theme.Text, Pressed: theme.Text, Disabled: theme.Dim}),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { tabs.Pick(value) }),
	))
	if tab.Group != "" && !tabs.hasGroup(tab.Group) {
		group := tab.Group
		tabs.groups = append(tabs.groups, group)
		tabs.last[group] = value
		tabs.groupKeys = append(tabs.groupKeys, widget.NewButton(
			widget.ButtonOpts.Image(tabs.kit.ToggleImage(false)),
			widget.ButtonOpts.Text(group, tabs.kit.TextFace(), &widget.ButtonTextColor{Idle: theme.Dim, Hover: theme.Text, Pressed: theme.Text, Disabled: theme.Dim}),
			widget.ButtonOpts.TextPadding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(2 * scale), Bottom: int(2 * scale)}),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { tabs.Pick(tabs.last[group]) }),
		))
		if len(tabs.groups) == 1 {
			// Above the tabs: the coarser choice is read first.
			tabs.bars.RemoveChildren()
			tabs.bars.AddChild(tabs.groupBar, tabs.tabBar)
		}
		tabs.groupBar.AddChild(tabs.groupKeys[len(tabs.groupKeys)-1])
	}
	if tabs.value == "" {
		tabs.Show(value)
		return
	}
	tabs.Show(tabs.value)
}

// Value is the value of the tab shown.
func (tabs *Tabs) Value() string { return tabs.value }

// Group is the group shown: that of the tab shown, or, for a tab in no
// group, the group shown before. "" with no groups.
func (tabs *Tabs) Group() string { return tabs.shownGroup }

// Shown says whether a tab's button is in the tab row now.
func (tabs *Tabs) Shown(value string) bool {
	index := tabs.index(value)
	if index < 0 {
		return false
	}
	for _, child := range tabs.tabBar.Children() {
		if child == tabs.buttons[index] {
			return true
		}
	}
	return false
}

// Pick shows the tab of value as a click does, telling onShow when that
// changes the tab shown. A value no tab has is ignored.
func (tabs *Tabs) Pick(value string) {
	if value == tabs.value || tabs.index(value) < 0 {
		return
	}
	tabs.Show(value)
	if tabs.onShow != nil {
		tabs.onShow(value)
	}
}

// Show shows the tab of value without telling onShow: for a tab shown
// some other way. A value no tab has is ignored.
func (tabs *Tabs) Show(value string) {
	index := tabs.index(value)
	if index < 0 {
		return
	}
	group := tabs.tabs[index].Group
	switch {
	case group != "":
		tabs.last[group] = value
	case tabs.shownGroup != "":
		// A tab in no group leaves the group shown as it was.
		group = tabs.shownGroup
	case len(tabs.groups) > 0:
		group = tabs.groups[0]
	}
	tabs.value = value
	tabs.shownGroup = group

	tabs.tabBar.RemoveChildren()
	for at, tab := range tabs.tabs {
		tabs.buttons[at].SetImage(tabs.kit.ToggleImage(at == index))
		if tab.Group == "" || tab.Group == group {
			tabs.tabBar.AddChild(tabs.buttons[at])
		}
	}
	for at, name := range tabs.groups {
		tabs.groupKeys[at].SetImage(tabs.kit.ToggleImage(name == group))
	}
	tabs.page.RemoveChildren()
	if page := tabs.tabs[index].Page; page != nil {
		tabs.page.AddChild(page)
	}
	tabs.container.RequestRelayout()
}

// Step shows the next tab (1) or the one before (-1), in the order added
// and across groups, wrapping round, as Ctrl+Tab does where the app gives
// it to it.
func (tabs *Tabs) Step(direction int) {
	count := len(tabs.tabs)
	if count == 0 {
		return
	}
	at := max(tabs.index(tabs.value), 0)
	tabs.Pick(tabs.tabs[((at+direction)%count+count)%count].Value)
}

// SetTooltip sets what hovering the tab of value says.
func (tabs *Tabs) SetTooltip(value string, label string) {
	if index := tabs.index(value); index >= 0 {
		tabs.buttons[index].GetWidget().ToolTips = []*widget.ToolTip{tabs.kit.Tooltip(label)}
	}
}

// index is the place of the tab of value, -1 for none.
func (tabs *Tabs) index(value string) int {
	for index, tab := range tabs.tabs {
		if tab.Value == value {
			return index
		}
	}
	return -1
}

// hasGroup says whether a group has a tab yet.
func (tabs *Tabs) hasGroup(group string) bool {
	for _, name := range tabs.groups {
		if name == group {
			return true
		}
	}
	return false
}
