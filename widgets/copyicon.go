package widgets

import (
	"image"
	"image/color"
	"math"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// CopyIconBox is where the copy icon goes for text of height textHeight
// starting at left, top: a square as tall as the text.
func CopyIconBox(left float64, top float64, textHeight float64) image.Rectangle {
	side := math.Round(textHeight)
	return image.Rect(int(math.Round(left)), int(math.Round(top)), int(math.Round(left+side)), int(math.Round(top+side)))
}

// DrawCopyIcon draws the copy icon in box: two pages, one over the other,
// drawn in ink on paper, the background they sit on.
func DrawCopyIcon(screen *ebiten.Image, box image.Rectangle, ink color.Color, paper color.Color, scale float64) {
	side := float32(box.Dx())
	page := side * 0.7
	stroke := float32(max(1, math.Round(scale)))
	x, y := float32(box.Min.X), float32(box.Min.Y)
	vector.StrokeRect(screen, x+stroke/2, y+stroke/2, page, page, stroke, ink, false)
	front := side - page
	vector.FillRect(screen, x+front, y+front, page, page, paper, false)
	vector.StrokeRect(screen, x+front-stroke/2, y+front-stroke/2, page, page, stroke, ink, false)
}
