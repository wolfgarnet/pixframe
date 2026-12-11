// Package status is a bar along the bottom of a window, for what an app
// always shows: on the left its state, on the right more about it. With
// notices, a problem or a fresh notice takes the left's place.
package status

import (
	stdimage "image"
	"image/color"
	"math"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/goreview/coreframe/notice"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

// Bar is the status bar, a widget for the bottom of the app's layout.
type Bar struct {
	// Left and Right are the texts at either end.
	Left, Right string
	// Notices, when set, are shown on the left over Left: a problem until
	// it is cleared, a notice for its time. The bar ticks them, so a
	// notice waits out its time where it is seen.
	Notices *notice.Board
	// Alert draws the bar in the theme's problem colour, for a mode that
	// must not be missed, such as one that changes data.
	Alert bool
	// Background and Text colour the bar and its texts; nil is the theme's
	// header background, text and dim text, as on every other panel. An
	// app sets them for a bar in a colour of its own, as its brand's. On
	// such a bar a notice is in the bar's text colour, and a problem turns
	// the whole bar the problem colour, as an alert does: the theme's
	// notice and problem colours needn't read on the app's.
	Background color.Color
	Text       color.Color

	widget  *widget.Widget
	kit     widgets.Kit
	face    *text.Face
	options text.DrawOptions
}

// New makes an empty bar.
func New(kit widgets.Kit, face *text.Face) *Bar {
	return &Bar{widget: widget.NewWidget(), kit: kit, face: face}
}

// Shown is the left text on show, and its colour's role: "problem",
// "notice" or "".
func (bar *Bar) Shown() (string, string) {
	switch {
	case bar.Notices != nil && bar.Notices.Problem() != "":
		return bar.Notices.Problem(), "problem"
	case bar.Notices != nil && bar.Notices.Fresh():
		return bar.Notices.Notice(), "notice"
	}
	return bar.Left, ""
}

func (bar *Bar) lineHeight() float64 {
	metrics := (*bar.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

// GetWidget is part of ebitenui's widget interface.
func (bar *Bar) GetWidget() *widget.Widget { return bar.widget }

// SetLocation is part of ebitenui's widget interface.
func (bar *Bar) SetLocation(rect stdimage.Rectangle) { bar.widget.Rect = rect }

// PreferredSize is part of ebitenui's widget interface: a line high, as
// wide as the layout makes it.
func (bar *Bar) PreferredSize() (int, int) {
	return 0, int(math.Ceil(bar.lineHeight() + 10*bar.kit.Scale))
}

// Validate is part of ebitenui's widget interface.
func (bar *Bar) Validate() {}

// Update is part of ebitenui's widget interface.
func (bar *Bar) Update(updateObject *widget.UpdateObject) {
	bar.widget.Update(updateObject)
	if bar.Notices != nil {
		bar.Notices.Tick()
	}
}

// Render is part of ebitenui's widget interface. The right text is drawn
// first, so a long left text runs under it rather than over.
func (bar *Bar) Render(screen *ebiten.Image) {
	bar.widget.Render(screen)
	rect := bar.widget.Rect
	background, left, right := bar.colours()
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), background, false)
	padding := 12 * bar.kit.Scale
	top := float64(rect.Min.Y) + (float64(rect.Dy())-bar.lineHeight())/2
	canvas := screen.SubImage(rect).(*ebiten.Image)
	shown, _ := bar.Shown()
	bar.draw(canvas, shown, float64(rect.Min.X)+padding, top, left, text.AlignStart)
	if bar.Right != "" {
		bar.draw(canvas, bar.Right, float64(rect.Max.X)-padding, top, right, text.AlignEnd)
	}
}

// colours are the bar's background and its left and right texts' colours.
// On an alert every text is in the background colour, which reads on the
// problem colour.
func (bar *Bar) colours() (color.Color, color.Color, color.Color) {
	theme := bar.kit.Theme
	if bar.Alert {
		return theme.Problem, theme.Background, theme.Background
	}
	_, role := bar.Shown()
	if bar.Background != nil || bar.Text != nil {
		background, ink := theme.HeaderBackground, theme.Text
		if bar.Background != nil {
			background = bar.Background
		}
		if bar.Text != nil {
			ink = bar.Text
		}
		if role == "problem" {
			return theme.Problem, theme.Background, theme.Background
		}
		return background, ink, ink
	}
	left := theme.Text
	switch role {
	case "problem":
		left = theme.Problem
	case "notice":
		left = theme.Notice
	}
	return theme.HeaderBackground, left, theme.Dim
}

func (bar *Bar) draw(screen *ebiten.Image, value string, x float64, top float64, colour color.Color, align text.Align) {
	options := &bar.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(x), math.Round(top))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	options.PrimaryAlign = align
	text.Draw(screen, value, *bar.face, options)
}
