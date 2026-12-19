package widgets

import (
	stdimage "image"
	"math"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Tip is a tooltip for a widget drawn by hand, as a table's column names
// are, which ebitenui's tooltips can't hang on: the widget says each tick
// what the mouse is on and its tip, and Draw shows it once the mouse has
// rested on that for TooltipDelay, looking as Kit.Tooltip's do.
type Tip struct {
	// on is what the mouse is on, as the widget names it; label its tip;
	// since when the mouse came onto it; at where the mouse is.
	on    string
	label string
	since time.Time
	at    stdimage.Point
}

// Hover says what the mouse is on at a point this tick: a name of the
// widget's own for the thing ("column 3"), and its tip; "" for nothing
// with a tip. Moving onto something else starts the wait again.
func (tip *Tip) Hover(on string, label string, point stdimage.Point, now time.Time) {
	if label == "" {
		on = ""
	}
	if on != tip.on {
		tip.since = now
	}
	tip.on, tip.label, tip.at = on, label, point
}

// Shown is the tip to show now, "" for none: the mouse has rested long
// enough on something with one.
func (tip *Tip) Shown(now time.Time) string {
	if tip.on == "" || now.Sub(tip.since) < TooltipDelay {
		return ""
	}
	return tip.label
}

// Draw shows the tip, when it is due, over everything else on the screen:
// a card under the mouse, its text wrapped at TooltipWidth, kept on the
// screen. Call it from the widget's Render.
func (tip *Tip) Draw(kit Kit, now time.Time) {
	label := tip.Shown(now)
	if label == "" {
		return
	}
	at := tip.at
	widget.AppendToDeferredRenderQueue(func(screen *ebiten.Image) { kit.drawTip(screen, label, at) })
}

// drawTip draws a tip's card below point, inside the screen.
func (kit Kit) drawTip(screen *ebiten.Image, label string, point stdimage.Point) {
	scale := kit.Factor()
	face := *kit.TextFace()
	lines := strings.Split(WrapWords(label, TooltipWidth*scale, face), "\n")
	width := 0.0
	for _, line := range lines {
		width = max(width, text.Advance(line, face))
	}
	metrics := face.Metrics()
	lineHeight := math.Ceil(metrics.HAscent + metrics.HDescent + metrics.HLineGap)
	padX, padY := 10*scale, 5*scale
	cardWidth, cardHeight := math.Ceil(width+2*padX), math.Ceil(float64(len(lines))*lineHeight+2*padY)
	bounds := screen.Bounds()
	left := math.Max(float64(bounds.Min.X), math.Min(float64(point.X), float64(bounds.Max.X)-cardWidth))
	top := float64(point.Y) + 20*scale
	if top+cardHeight > float64(bounds.Max.Y) {
		top = math.Max(float64(bounds.Min.Y), float64(point.Y)-cardHeight-4*scale) // above the mouse
	}
	border := float32(max(1, int(scale)))
	vector.FillRect(screen, float32(left), float32(top), float32(cardWidth), float32(cardHeight), kit.Theme.Border, false)
	vector.FillRect(screen, float32(left)+border, float32(top)+border, float32(cardWidth)-2*border, float32(cardHeight)-2*border, kit.Theme.TooltipBackground, false)
	options := &text.DrawOptions{}
	options.ColorScale.ScaleWithColor(kit.Theme.Text)
	options.LineSpacing = lineHeight
	options.GeoM.Translate(math.Round(left+padX), math.Round(top+padY))
	text.Draw(screen, strings.Join(lines, "\n"), face, options)
}
