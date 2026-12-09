// Command example is the smallest app on the framework: a window in the
// house style, with a list and a button. It shows how an app starts, and
// building it shows the framework stands alone.
package main

import (
	"fmt"
	"log"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

func main() {
	example, err := newExample(look.Dark, ebiten.Monitor().DeviceScaleFactor())
	if err != nil {
		log.Fatal(err)
	}
	ebiten.SetWindowSize(800, 500)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)
	if err := ebiten.RunGame(example); err != nil {
		log.Fatal(err)
	}
}

// example is the app: a list of fruit on the left, and beside it a button
// and how often it was pressed.
type example struct {
	ui      *ebitenui.UI
	scale   float64
	theme   look.Theme
	list    *widget.List
	button  *widget.Button
	count   *widget.Text
	presses int
}

// newExample builds the window from a theme, at a scale.
func newExample(palette look.Theme, scale float64) (*example, error) {
	result := &example{scale: scale}
	// A live theme, so widgets follow if the palette changes in place.
	result.theme = look.Live(&palette)
	kit := widgets.Kit{Theme: &result.theme, Scale: scale}

	plain, err := fonts.Face(0, 14*scale)
	if err != nil {
		return nil, fmt.Errorf("making the window's face: %w", err)
	}
	face := text.Face(plain)

	result.list = kit.List(&face, int(200*scale),
		func(entry any) string { return entry.(string) },
		func(entry any) {},
	)
	result.list.SetEntries([]any{"apple", "banana", "cherry", "damson"})

	label := &widget.ButtonTextColor{Idle: result.theme.Text, Hover: result.theme.Text, Pressed: result.theme.Text}
	result.button = widget.NewButton(
		widget.ButtonOpts.Image(kit.ToggleImage(false)),
		widget.ButtonOpts.Text("Press", &face, label),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: int(12 * scale), Right: int(12 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.ButtonOpts.WidgetOpts(widget.WidgetOpts.ToolTip(kit.Tooltip(&face, "Counts how often it is pressed"))),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { result.press() }),
	)

	side := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
	)))
	side.AddChild(result.list)
	result.count = widget.NewText(widget.TextOpts.Text("Pressed 0 times", &face, result.theme.Dim))
	beside := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		widget.RowLayoutOpts.Padding(widget.NewInsetsSimple(int(16*scale))),
		widget.RowLayoutOpts.Spacing(int(8*scale)),
	)))
	beside.AddChild(result.button, result.count)

	root := widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(result.theme.Background)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(2),
			widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
			widget.GridLayoutOpts.Spacing(int(6*scale), 0),
		)),
	)
	root.AddChild(widgets.NewSideWidth(side, int(200*scale), int(6*scale), scale, &result.theme), beside)
	result.ui = &ebitenui.UI{Container: root}
	return result, nil
}

// press counts a press, and says so under the button.
func (example *example) press() {
	example.presses++
	example.count.Label = fmt.Sprintf("Pressed %d times", example.presses)
}

func (example *example) Update() error {
	example.ui.Update()
	return nil
}

func (example *example) Draw(screen *ebiten.Image) {
	example.ui.Draw(screen)
}

func (example *example) Layout(outsideWidth int, outsideHeight int) (int, int) {
	return int(float64(outsideWidth) * example.scale), int(float64(outsideHeight) * example.scale)
}
