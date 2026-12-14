package widgets

import (
	stdimage "image"
	"image/color"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// RoundedImage is an opaque fill with corners rounded by radius pixels,
// as a nine-slice that stretches to any size, and a stripe width pixels
// wide down its left edge when stripe isn't nil. A nil fill is clear: only
// the stripe shows. The colours are read when it is made, so it doesn't
// follow a theme changed in place. width is at most radius.
func RoundedImage(fill color.Color, stripe color.Color, radius int, width int) *image.NineSlice {
	radius = max(1, radius)
	size := 2*radius + 1
	made := ebiten.NewImage(size, size)
	right := stdimage.Rect(min(width, radius), 0, size, size)
	switch {
	case stripe != nil && fill != nil:
		drawRounded(made, stripe, radius)
		filled := ebiten.NewImage(size, size)
		drawRounded(filled, fill, radius)
		made.SubImage(right).(*ebiten.Image).Clear()
		options := &ebiten.DrawImageOptions{}
		options.GeoM.Translate(float64(right.Min.X), 0)
		made.DrawImage(filled.SubImage(right).(*ebiten.Image), options)
	case stripe != nil:
		drawRounded(made, stripe, radius)
		made.SubImage(right).(*ebiten.Image).Clear()
	case fill != nil:
		drawRounded(made, fill, radius)
	}
	return image.NewNineSlice(made, [3]int{radius, 1, radius}, [3]int{radius, 1, radius})
}

// drawRounded fills an image 2*radius+1 square with a square of rounded
// corners.
func drawRounded(onto *ebiten.Image, colour color.Color, radius int) {
	size := float32(2*radius + 1)
	corner := float32(radius)
	vector.DrawFilledRect(onto, corner, 0, size-2*corner, size, colour, false)
	vector.DrawFilledRect(onto, 0, corner, size, size-2*corner, colour, false)
	far := size - corner
	for _, centre := range [][2]float32{{corner, corner}, {far, corner}, {corner, far}, {far, far}} {
		vector.DrawFilledCircle(onto, centre[0], centre[1], corner, colour, true)
	}
	// The corners must land before the image is cut up or drawn in parts.
	Settle(onto)
}

// RoundedButtonImage is a button's look at rest, under the mouse and
// pressed, each with rounded corners and the same stripe down its left
// edge when stripe isn't nil. A nil idle is clear at rest, so a button
// reads as an entry of a list until the mouse is on it.
func RoundedButtonImage(idle color.Color, hover color.Color, pressed color.Color, stripe color.Color, radius int, width int) *widget.ButtonImage {
	return &widget.ButtonImage{
		Idle:    RoundedImage(idle, stripe, radius, width),
		Hover:   RoundedImage(hover, stripe, radius, width),
		Pressed: RoundedImage(pressed, stripe, radius, width),
	}
}

// EdgedImage is a fill with corners rounded by radius pixels inside an
// edge width pixels wide, as a nine-slice that stretches to any size: a
// card, a chip. The fill lies over the edge, so give an opaque one. The
// colours are read when it is made.
func EdgedImage(fill color.Color, edge color.Color, radius int, width int) *image.NineSlice {
	radius = max(1, radius, width+1)
	size := 2*radius + 1
	made := ebiten.NewImage(size, size)
	drawRounded(made, edge, radius)
	inner := radius - width
	filled := ebiten.NewImage(2*inner+1, 2*inner+1)
	drawRounded(filled, fill, inner)
	options := &ebiten.DrawImageOptions{}
	options.GeoM.Translate(float64(width), float64(width))
	made.DrawImage(filled, options)
	return image.NewNineSlice(made, [3]int{radius, 1, radius}, [3]int{radius, 1, radius})
}
