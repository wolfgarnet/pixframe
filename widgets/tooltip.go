package widgets

import (
	stdimage "image"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// TooltipWidth is where a tooltip's text breaks onto the next line, before
// scaling: its text doesn't wrap by itself, so a sentence would run off
// the window.
const TooltipWidth = 440

// TooltipDelay is how long the mouse rests on a widget before its tooltip
// shows.
const TooltipDelay = 600 * time.Millisecond

// Tooltip is what a widget does, shown on a small card while the mouse
// rests on it. Padding and offset follow the window's scale.
func (kit Kit) Tooltip(label string) *widget.ToolTip {
	face := kit.TextFace()
	theme := kit.Theme
	border := func(scale float64) *image.NineSlice {
		return image.NewBorderedNineSliceColor(theme.TooltipBackground, theme.Border, max(1, int(scale)))
	}
	card := widget.NewContainer(
		widget.ContainerOpts.AutoDisableChildren(),
		widget.ContainerOpts.Layout(widget.NewAnchorLayout(widget.AnchorLayoutOpts.Padding(kit.Insets(10, 10, 5, 5)))),
	)
	kit.Background(card, border)
	words := widget.NewText(widget.TextOpts.Text(WrapWords(label, TooltipWidth*kit.Factor(), *face), face, theme.Text))
	card.AddChild(words)
	tip := widget.NewToolTip(
		widget.ToolTipOpts.Content(card),
		widget.ToolTipOpts.Delay(TooltipDelay),
		widget.ToolTipOpts.Offset(stdimage.Pt(0, int(20*kit.Factor()))),
		widget.ToolTipOpts.ContentOriginHorizontal(widget.TOOLTIP_ANCHOR_START),
		widget.ToolTipOpts.ContentOriginVertical(widget.TOOLTIP_ANCHOR_START),
	)
	// The card isn't in the window's tree: it is put right here.
	Keep(kit, words, func(target *widget.Text, scale float64) {
		target.Label = WrapWords(label, TooltipWidth*scale, *face)
	})
	Keep(kit, tip, func(target *widget.ToolTip, scale float64) {
		target.Offset = stdimage.Pt(0, int(20*scale))
	})
	Keep(kit, card, func(target *widget.Container, _ float64) { Relayout(target) })
	return tip
}

// WrapWords breaks text into lines no wider than width drawn in face,
// between words only: a word wider than that is left whole, as a broken
// name reads worse than a ragged edge.
func WrapWords(value string, width float64, face text.Face) string {
	var lines []string
	line := ""
	for _, word := range strings.Fields(value) {
		switch {
		case line == "":
			line = word
		case text.Advance(line+" "+word, face) > width:
			lines = append(lines, line)
			line = word
		default:
			line += " " + word
		}
	}
	if line != "" {
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}
