package widgets

import (
	"sync"

	"github.com/hajimehoshi/ebiten/v2"
)

var (
	nothingOnce sync.Once
	nothing     *ebiten.Image
)

// Settle makes what has been filled on an image with antialiasing land
// now. Ebiten keeps such fills back until the image is next used, and
// drawing a sub-image of it doesn't count: an image only ever drawn in
// parts, as a nine-slice is, would never get them. Drawing a clear pixel
// onto it uses it and changes nothing.
func Settle(onto *ebiten.Image) {
	nothingOnce.Do(func() { nothing = ebiten.NewImage(1, 1) })
	onto.DrawImage(nothing, nil)
}
