package pixframe

import (
	"image"

	"github.com/hajimehoshi/ebiten/v2"
	"golang.org/x/image/draw"
)

// iconSizes are the sizes desktops ask a window's icon in: a title bar's,
// a taskbar's, a window switcher's.
var iconSizes = []int{16, 24, 32, 48, 64, 128, 256}

// SetIcon gives the window its icon, as the taskbar, the dock and the
// window switcher show it, in place of the system's. Give one square
// image, 256 pixels or more, as one embedded from a PNG: the smaller sizes
// are made from it, each scaled smoothly, so none is left to a desktop's
// rough scaling. Call it before ebiten.RunGame, or any time after. macOS
// has no window icons: there the app bundle's icon shows.
func SetIcon(icon image.Image) {
	appIcon = icon
	ebiten.SetWindowIcon(IconSizes(icon))
}

// appIcon is the image last given to SetIcon.
var appIcon image.Image

// Icon is the image last given to SetIcon, or nil: for what shows the app
// elsewhere, as its undocked windows.
func Icon() image.Image { return appIcon }

// IconSizes are an icon at each size a desktop asks for, no larger than
// the icon itself, and the icon as it is.
func IconSizes(icon image.Image) []image.Image {
	if icon == nil {
		return nil
	}
	bounds := icon.Bounds()
	largest := max(bounds.Dx(), bounds.Dy())
	var made []image.Image
	for _, size := range iconSizes {
		if size >= largest {
			break
		}
		scaled := image.NewRGBA(image.Rect(0, 0, size, size))
		draw.CatmullRom.Scale(scaled, scaled.Bounds(), icon, bounds, draw.Src, nil)
		made = append(made, scaled)
	}
	return append(made, icon)
}
