package recipe

import (
	"fmt"
	stdimage "image"
	"strconv"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe/widgets"
)

// place is a widget the layout places.
type place = widget.PreferredSizeLocateableWidget

// content is the window's content: the recipe's layout, or with none the
// only part with a widget.
func (app *App) content() (place, error) {
	layout := app.Recipe.Layout
	if layout == nil {
		var placed []string
		for _, part := range app.parts {
			if part.part.Widget() != nil {
				placed = append(placed, part.entry.ID)
			}
		}
		switch len(placed) {
		case 0:
			return widget.NewContainer(), nil
		case 1:
			layout = &Layout{Part: placed[0]}
		default:
			return nil, fmt.Errorf("layout: missing, and %d parts have a place: %v", len(placed), placed)
		}
	}
	return app.place(*layout, "layout")
}

// place makes the widget of a place in the layout; where is its path, as
// "layout.tabs[1]", which names what is kept of it.
func (app *App) place(layout Layout, where string) (place, error) {
	switch {
	case layout.Part != "":
		shown := app.byID[layout.Part].Widget()
		if shown == nil {
			return nil, fmt.Errorf("%s.part: %s has no place: it lies over the window", where, layout.Part)
		}
		return shown, nil
	case layout.Split != "":
		return app.split(layout, where)
	case layout.Tabs != nil:
		return app.tabs(layout, where)
	default:
		return app.switched(layout, where)
	}
}

// children are the widgets of places under a place.
func (app *App) children(places []Layout, where string) ([]place, error) {
	made := make([]place, len(places))
	for index, child := range places {
		shown, err := app.place(child, fmt.Sprintf("%s[%d]", where, index))
		if err != nil {
			return nil, err
		}
		made[index] = shown
	}
	return made, nil
}

// label is what a place is called on its tab or switch.
func (app *App) label(layout Layout, index int) string {
	if layout.Name != "" {
		return layout.Name
	}
	if layout.Part != "" {
		for _, part := range app.parts {
			if part.entry.ID == layout.Part {
				return part.entry.Title()
			}
		}
	}
	return strconv.Itoa(index + 1)
}

// split puts places side by side, or one over another. In a row with a
// Size, the first is that wide and its edge drags.
func (app *App) split(layout Layout, where string) (place, error) {
	children, err := app.children(layout.Parts, where+".parts")
	if err != nil {
		return nil, err
	}
	stretch := make([]bool, len(children))
	for index := range stretch {
		stretch[index] = true
	}
	options := []widget.GridLayoutOpt{}
	if layout.Split == "row" {
		if layout.Size > 0 {
			stretch[0] = false
			holder := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
				widget.GridLayoutOpts.Columns(1),
				widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			)))
			holder.AddChild(children[0])
			factor := app.Kit.Factor()
			column := widgets.NewSideWidth(holder, int(float64(layout.Size)*factor), int(6*factor), factor, app.Kit.Theme)
			widgets.Keep(app.Kit, column, func(target *widgets.SideWidth, scale float64) { target.Rescale(scale) })
			children[0] = column
		}
		options = append(options, widget.GridLayoutOpts.Columns(len(children)), widget.GridLayoutOpts.Stretch(stretch, []bool{true}))
	} else {
		options = append(options, widget.GridLayoutOpts.Columns(1), widget.GridLayoutOpts.Stretch([]bool{true}, stretch))
	}
	container := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(options...)))
	for _, child := range children {
		container.AddChild(child)
	}
	return container, nil
}

// tabs shows one place at a time, by tabs; the one shown is kept.
func (app *App) tabs(layout Layout, where string) (place, error) {
	children, err := app.children(layout.Tabs, where+".tabs")
	if err != nil {
		return nil, err
	}
	// A page not shown keeps its place unless told: with none, it takes
	// no keys, no Escape and no mouse.
	hideOthers := func(value string) {
		for index, child := range children {
			if strconv.Itoa(index) != value {
				child.SetLocation(stdimage.Rectangle{})
			}
		}
		app.shown[where] = value
	}
	tabs := app.Kit.Tabs(hideOthers)
	for index, child := range children {
		tabs.Add(widgets.Tab{Label: app.label(layout.Tabs[index], index), Value: strconv.Itoa(index), Page: child})
	}
	app.choosers = append(app.choosers, chooser{where: where, show: func(value string) {
		if index, err := strconv.Atoi(value); err == nil && index >= 0 && index < len(children) {
			tabs.Show(value)
			hideOthers(value)
		}
	}})
	return tabs.Container(), nil
}

// switched shows one place at a time, picked by a switch over it; the
// one shown is kept.
func (app *App) switched(layout Layout, where string) (place, error) {
	children, err := app.children(layout.Switch, where+".switch")
	if err != nil {
		return nil, err
	}
	page := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
	)))
	page.AddChild(children[0])
	shown := 0
	put := func(index int) {
		if index == shown || index < 0 || index >= len(children) {
			return
		}
		// A widget hidden still takes its place: one takes another's.
		page.RemoveChild(children[shown])
		// Taken out, it keeps its place unless told: with none, it takes
		// no Escape and no mouse.
		children[shown].SetLocation(stdimage.Rectangle{})
		page.AddChild(children[index])
		shown = index
		app.shown[where] = strconv.Itoa(index)
	}
	var choices []widgets.Choice
	for index := range children {
		choices = append(choices, widgets.Choice{Label: app.label(layout.Switch[index], index), Value: strconv.Itoa(index)})
	}
	segmented := app.Kit.Segmented(choices, "0", func(value string) {
		index, _ := strconv.Atoi(value)
		put(index)
	})
	app.choosers = append(app.choosers, chooser{where: where, show: func(value string) {
		if index, err := strconv.Atoi(value); err == nil && index >= 0 && index < len(children) {
			put(index)
			segmented.Show(value)
		}
	}})
	bar := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Padding(app.Kit.Insets(8, 8, 6, 6)),
	)))
	bar.AddChild(segmented.Container())
	container := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, true}),
	)))
	container.AddChild(bar, page)
	return container, nil
}

// chooser is a tabs or a switch, by its path, and how to show one of its
// places.
type chooser struct {
	where string
	show  func(value string)
}

// Show shows the place at index of the tabs or switch at a path in the
// layout, as "layout.tabs[0]"'s parent "layout": as a click would.
func (app *App) Show(where string, index int) {
	for _, found := range app.choosers {
		if found.where == where {
			found.show(strconv.Itoa(index))
		}
	}
}

// Shown is the index of the place shown of the tabs or switch at a path.
func (app *App) Shown(where string) int {
	index, err := strconv.Atoi(app.shown[where])
	if err != nil {
		return 0
	}
	return index
}
