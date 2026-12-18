package widgets

import (
	"image/color"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// A card and a chip are two ways of setting something off in a panel. A
// card is one thing shown as a whole, as the item picked, on a raised
// surface with an edge, so it reads as a thing rather than more rows. A
// chip is one short fact about it, as its kind or its colour, as a pill,
// led by a swatch when it has a colour.

// Sizes before scaling: the room inside a card and between its parts, its
// corners' radius; a chip's swatch.
const (
	cardPadding = 8
	cardGap     = 6
	cardRadius  = 6
	chipSwatch  = 8
	chipGap     = 4
)

// Card is an empty card: a column on the raised surface, edged and
// rounded, as wide as what holds it. Add a CardTitle, then its parts.
func (kit Kit) Card() *widget.Container {
	theme := kit.Theme
	card := widget.NewContainer(
		widget.ContainerOpts.Layout(kit.RowLayout(cardGap,
			widget.RowLayoutOpts.Direction(widget.DirectionVertical),
			widget.RowLayoutOpts.Padding(kit.InsetsSimple(cardPadding)),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	kit.Background(card, func(scale float64) *image.NineSlice {
		return EdgedImage(theme.Raised, theme.Border, int(cardRadius*scale), max(1, int(scale)))
	})
	return card
}

// CardTitle is a card's top line: its title at the left, in the strong
// colour, and action, a FlatButton or nil, at the right.
func (kit Kit) CardTitle(title string, action *widget.Button) *widget.Container {
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(kit.GridLayout(cardGap, 0,
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{true, false}, []bool{false}),
		)),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	row.AddChild(widget.NewText(
		widget.TextOpts.Text(title, kit.TextFace(), kit.Theme.Strong),
		widget.TextOpts.Position(widget.TextPositionStart, widget.TextPositionCenter),
	))
	if action != nil {
		action.GetWidget().LayoutData = widget.GridLayoutData{
			HorizontalPosition: widget.GridLayoutPositionEnd,
			VerticalPosition:   widget.GridLayoutPositionCenter,
		}
		row.AddChild(action)
	}
	return row
}

// FlatButton is a small button with no surface until the mouse is on it,
// its label dim until then: an action that belongs to what it sits on, as
// a card's Rename, rather than a command of its own. tip, when not empty,
// is its tooltip.
func (kit Kit) FlatButton(label string, tip string, onClick func()) *widget.Button {
	theme := kit.Theme
	look := func(scale float64) *widget.ButtonImage {
		return RoundedButtonImage(nil, theme.ButtonHover, theme.ButtonPressed, nil, int(4*scale), 0)
	}
	button := widget.NewButton(
		widget.ButtonOpts.Text(label, kit.TextFace(), &widget.ButtonTextColor{Idle: theme.Dim, Hover: theme.Text, Pressed: theme.Text, Disabled: theme.Dim}),
		widget.ButtonOpts.TextPadding(kit.Insets(6, 6, 2, 2)),
		widget.ButtonOpts.Image(look(kit.Factor())),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) {
			if onClick != nil {
				onClick()
			}
		}),
	)
	kit.ButtonLook(button, look)
	if tip != "" {
		button.GetWidget().ToolTips = []*widget.ToolTip{kit.Tooltip(tip)}
	}
	return button
}

// Chip is a pill reading label, led by a swatch of colour; with no colour,
// its label is dim, a detail rather than a kind.
func (kit Kit) Chip(label string, colour color.Color) *widget.Container {
	theme := kit.Theme
	chip := widget.NewContainer(
		widget.ContainerOpts.Layout(kit.RowLayout(5,
			widget.RowLayoutOpts.Direction(widget.DirectionHorizontal),
			widget.RowLayoutOpts.Padding(kit.Insets(8, 8, 2, 2)),
		)),
	)
	// The chip's height comes from the face, made again before this.
	kit.Background(chip, func(scale float64) *image.NineSlice {
		return EdgedImage(theme.Background, theme.Border, kit.chipHeight()/2, max(1, int(scale)))
	})
	ink := theme.Dim
	if colour != nil {
		ink = theme.Text
		swatch := widget.NewGraphic(
			widget.GraphicOpts.Image(swatchImage(colour, int(chipSwatch*kit.Factor()))),
			widget.GraphicOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Position: widget.RowLayoutPositionCenter})),
		)
		Keep(kit, swatch, func(target *widget.Graphic, scale float64) {
			target.Image = swatchImage(colour, int(chipSwatch*scale))
		})
		chip.AddChild(swatch)
	}
	chip.AddChild(widget.NewText(
		widget.TextOpts.Text(label, kit.TextFace(), ink),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Position: widget.RowLayoutPositionCenter})),
	))
	return chip
}

// chipHeight is how tall a chip is: its text's line and padding, so its
// ends are round.
func (kit Kit) chipHeight() int {
	metrics := (*kit.TextFace()).Metrics()
	return int(metrics.HAscent+metrics.HDescent) + int(4*kit.Factor())
}

// Chips lays chips out left to right, wrapping onto more lines when they
// don't fit. A chip row that wraps grows taller, which what holds it must
// make room for: relayout is called when its width changes, and is the
// window's root container's RequestRelayout, or nil to leave it.
func (kit Kit) Chips(relayout func(), chips ...widget.PreferredSizeLocateableWidget) *widget.Container {
	flow := NewFlowLayout(int(chipGap*kit.Factor()), relayout)
	Keep(kit, flow, func(target *FlowLayout, scale float64) { target.spacing = int(chipGap * scale) })
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(flow),
		widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	for _, chip := range chips {
		row.AddChild(chip)
	}
	return row
}

// swatchImage is a disc of colour size pixels across.
func swatchImage(colour color.Color, size int) *ebiten.Image {
	size = max(2, size)
	made := ebiten.NewImage(size, size)
	half := float32(size) / 2
	vector.FillCircle(made, half, half, half, colour, true)
	Settle(made)
	return made
}
