// Package widgets are the window's widgets in its house style: lists,
// sliders, buttons, tooltips, a modal over the window, columns and panes
// resized by dragging, tabs, cards and chips, a layout that wraps, strips
// of controls over a canvas, and the text cursor over text boxes. They are
// ebitenui's widgets, styled from a look.Theme.
package widgets

import (
	"fmt"
	"image/color"
	"sync"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
)

// Kit makes widgets in the house style. Theme is read each time a widget
// is made; a live theme (look.Live) has what is made follow a change.
// Scale is the window's: sizes are given before it. Scaling, when set,
// is a scale that can change, and overrides Scale: parts read the scale
// with Factor. Clipboard is what
// every part made with the kit copies to and pastes from; nil for none.
//
// Text is the face the parts draw their text with, and may be
// proportional. Mono is a monospaced face for what lines up by
// characters: the text editor, a form's text fields, keys in a column,
// figures. Left unset, each is Go Mono, Text at TextSize and Mono at
// Text's size. A part that wants another face is made with a copy of the
// kit that has it.
type Kit struct {
	Theme     *look.Theme
	Scale     float64
	Scaling   *Scaling
	Clipboard Clipboard
	Text      *text.Face
	Mono      *text.Face
}

// TextSize is the size of the text face a kit falls back to, before
// scaling.
const TextSize = 14

// TextFace is the face parts draw their text with.
func (kit Kit) TextFace() *text.Face {
	if kit.Text != nil {
		return kit.Text
	}
	if kit.Scaling != nil && kit.Scaling.Text != nil {
		return kit.Scaling.Text
	}
	return goMono(TextSize * max(kit.Factor(), 1))
}

// MonoFace is the monospaced face, at the text face's size when it falls
// back to Go Mono.
func (kit Kit) MonoFace() *text.Face {
	if kit.Mono != nil {
		return kit.Mono
	}
	if kit.Scaling != nil && kit.Scaling.Mono != nil {
		return kit.Scaling.Mono
	}
	size := TextSize * max(kit.Factor(), 1)
	if face, ok := (*kit.TextFace()).(*text.GoTextFace); ok {
		size = face.Size
	}
	return goMono(size)
}

// goMonoFaces are the fallback faces made, by size, so every part made
// with a kit draws with the same one.
var (
	goMonoFaces = map[float64]*text.Face{}
	goMonoLock  sync.Mutex
)

// goMono is plain Go Mono at a size. The font is built in, so failing to
// read it is a broken build.
func goMono(size float64) *text.Face {
	goMonoLock.Lock()
	defer goMonoLock.Unlock()
	if face, ok := goMonoFaces[size]; ok {
		return face
	}
	plain, err := fonts.Face(0, size)
	if err != nil {
		panic(fmt.Errorf("the built-in Go Mono: %w", err))
	}
	face := text.Face(plain)
	goMonoFaces[size] = &face
	return &face
}

// EntryPadding is the space left of a list entry's text, before scaling.
const EntryPadding = 10

// SliderParams styles a scrollbar the house way.
func (kit Kit) SliderParams() *widget.SliderParams {
	theme := kit.Theme
	track := image.NewNineSliceColor(theme.HeaderBackground)
	return &widget.SliderParams{
		TrackImage: &widget.SliderTrackImage{Idle: track, Hover: track},
		HandleImage: &widget.ButtonImage{
			Idle:    image.NewNineSliceColor(theme.ScrollHandle),
			Hover:   image.NewNineSliceColor(theme.ScrollHandleHover),
			Pressed: image.NewNineSliceColor(theme.ScrollHandlePressed),
		},
		MinHandleSize: kit.Pixels(12),
		TrackPadding:  kit.InsetsSimple(2),
	}
}

// List makes a list in the house style. A nonzero minimumWidth fixes its
// narrowest; selected fires when an entry is picked, and with reselect
// set, again when the selected one is.
func (kit Kit) List(minimumWidth int, label func(entry any) string, selected func(entry any), extra ...widget.ListOpt) *widget.List {
	theme := kit.Theme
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
		widget.ListOpts.EntryFontFace(kit.TextFace()),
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
		// Relayout makes the entries again, with these put right.
		widget.ListOpts.EntryTextPadding(kit.Insets(EntryPadding, EntryPadding, 4, 4)),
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
	ui := &ebitenui.UI{Container: root, DisableDefaultFocus: true}
	// Laid out again after what is in it was put right, made before it.
	Keep(kit, ui, func(target *ebitenui.UI, _ float64) { RelayoutUI(target) })
	return ui
}
