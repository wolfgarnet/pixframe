package recipe

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/clip"
	"github.com/wolfgarnet/pixframe/crash"
)

// Run makes the app from a recipe and runs it until it quits; then its
// state is kept. Options left out take the system's: its clipboard, the
// monitor's scale.
func Run(recipe Recipe, options Options) error {
	if options.Clipboard == nil {
		options.Clipboard = clip.Open()
	}
	if options.Scale <= 0 {
		options.Scale = ebiten.Monitor().DeviceScaleFactor()
	}
	app, err := Build(recipe, options)
	if err != nil {
		return err
	}
	// A crash puts up the crash screen, its report kept with the app's
	// cache.
	if cache, err := os.UserCacheDir(); err == nil {
		crash.SetDirectory(filepath.Join(cache, recipe.ID, "crashes"))
	}
	app.Window.GuardCrashes()
	width, height := recipe.Window.Width, recipe.Window.Height
	if width == 0 {
		width = 1200
	}
	if height == 0 {
		height = 800
	}
	ebiten.SetWindowSize(width, height)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if app.Icon != nil {
		pixframe.SetIcon(app.Icon)
	}
	// The class is what a Linux desktop matches the window to its
	// launcher by.
	ran := ebiten.RunGameWithOptions(app.Window, &ebiten.RunGameOptions{X11ClassName: recipe.ID})
	return errors.Join(ran, app.Close())
}
