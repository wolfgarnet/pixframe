// Package widgets are the window's widgets in its house style: lists,
// sliders, buttons, tooltips, a modal over the window, columns and panes
// resized by dragging, and the text cursor over text boxes. They are
// ebitenui's widgets, styled from a look.Theme.
package widgets

import (
	"image/color"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe/look"
)

// Kit makes widgets in the house style. Theme is read each time a widget
// is made; a live theme (look.Live) has what is made follow a change.
// Scale is the window's: sizes are given before it. Clipboard is what
// every part made with the kit copies to and pastes from; nil for none.
type Kit struct {
	Theme     *look.Theme
	Scale     float64
	Clipboard Clipboard
}

// EntryPadding is the space left of a list entry's text, before scaling.
const EntryPadding = 10

// SliderParams styles a scrollbar the house way.
func (kit Kit) SliderParams() *widget.SliderParams {
	theme := kit.Theme
	track := image.NewNineSliceColor(theme.HeaderBackground)
	minimumHandle := int(12 * kit.Scale)
	return &widget.SliderParams{
		TrackImage: &widget.SliderTrackImage{Idle: track, Hover: track},
		HandleImage: &widget.ButtonImage{
			Idle:    image.NewNineSliceColor(theme.ScrollHandle),
			Hover:   image.NewNineSliceColor(theme.ScrollHandleHover),
			Pressed: image.NewNineSliceColor(theme.ScrollHandlePressed),
		},
		MinHandleSize: &minimumHandle,
		TrackPadding:  widget.NewInsetsSimple(int(2 * kit.Scale)),
	}
}

// List makes a list in the house style. A nonzero minimumWidth fixes its
// narrowest; selected fires when an entry is picked, and with reselect
// set, again when the selected one is.
func (kit Kit) List(face *text.Face, minimumWidth int, label func(entry any) string, selected func(entry any), extra ...widget.ListOpt) *widget.List {
	theme := kit.Theme
	scale := kit.Scale
	panel := image.NewNineSliceColor(theme.HeaderBackground)

	options := []widget.ListOpt{
		widget.ListOpts.ContainerOpts(widget.ContainerOpts.WidgetOpts(
			widget.WidgetOpts.MinSize(minimumWidth, 0),
		)),
		widget.ListOpts.ScrollContainerImage(&widget.ScrollContainerImage{
			Idle: panel, Disabled: panel, Mask: panel,
		}),
		widget.ListOpts.SliderParams(kit.SliderParams()),
		widget.ListOpts.HideHorizontalSlider(),
		widget.ListOpts.DisableDefaultKeys(true),
		widget.ListOpts.EntryFontFace(face),
		widget.ListOpts.EntryColor(&widget.ListEntryColor{
			Selected:                   theme.Text,
			Unselected:                 theme.Dim,
			SelectedBackground:         theme.ListSelected,
			SelectingBackground:        theme.ListFocused,
			SelectingFocusedBackground: theme.ListFocused,
			SelectedFocusedBackground:  theme.ListSelected,
			FocusedBackground:          theme.ListFocused,
			DisabledUnselected:         theme.Dim,
			DisabledSelected:           theme.Dim,
			DisabledSelectedBackground: theme.HeaderBackground,
		}),
		widget.ListOpts.EntryLabelFunc(label),
		widget.ListOpts.EntryTextPadding(&widget.Insets{
			Left: int(EntryPadding * scale), Right: int(EntryPadding * scale), Top: int(4 * scale), Bottom: int(4 * scale),
		}),
		widget.ListOpts.EntryTextPosition(widget.TextPositionStart, widget.TextPositionCenter),
		widget.ListOpts.EntrySelectedHandler(func(args *widget.ListEntrySelectedEventArgs) {
			selected(args.Entry)
		}),
	}
	return widget.NewList(append(options, extra...)...)
}

// ButtonImage is a button's look at rest, under the mouse and pressed.
func ButtonImage(idle color.Color, hover color.Color, pressed color.Color) *widget.ButtonImage {
	return &widget.ButtonImage{
		Idle:    image.NewNineSliceColor(idle),
		Hover:   image.NewNineSliceColor(hover),
		Pressed: image.NewNineSliceColor(pressed),
	}
}

// ToggleImage is a button's look as one of a set: brighter when chosen,
// and every button's look at rest.
func (kit Kit) ToggleImage(active bool) *widget.ButtonImage {
	theme := kit.Theme
	if active {
		return ButtonImage(theme.ButtonOn, theme.ButtonOnHover, theme.ButtonOnPressed)
	}
	return ButtonImage(theme.Button, theme.ButtonHover, theme.ButtonPressed)
}

// ChoiceImage is a choice's look in a modal: picked, it stands out, so
// the value chosen is plain to see.
func (kit Kit) ChoiceImage(picked bool) *widget.ButtonImage {
	theme := kit.Theme
	if picked {
		return ButtonImage(theme.Picked, theme.PickedHover, theme.PickedPressed)
	}
	return kit.ToggleImage(false)
}

// WindowModal puts panel over the window, the window dimmed around it, as
// a widget tree of its own: while it is open nothing under it takes a key
// or a click.
func (kit Kit) WindowModal(panel *widget.Container) *ebitenui.UI {
	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(kit.Theme.Overlay)),
		widget.ContainerOpts.Layout(MarginLayout{Margin: ModalMargin}),
	)
	root.AddChild(panel)
	// Tab is the text boxes' own, not a move between widgets.
	return &ebitenui.UI{Container: root, DisableDefaultFocus: true}
}
