package widgets

import (
	stdimage "image"
	"image/color"
	"math"

	"github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/look"
)

// FixedHeight wraps a container, reporting a fixed preferred height,
// Height: a list otherwise asks for room for every entry and pushes what
// is under it off screen. A resizable one (NewResizable) is a pane at the
// bottom whose top edge can be dragged.
type FixedHeight struct {
	*widget.Container
	Height int

	resizable bool
	// grab is how far down from the top edge a drag can start; minimum is
	// the lowest it can be made.
	grab    int
	minimum int
	// keepAbove is how much of the window above is never covered.
	keepAbove   int
	dragging    bool
	dragStart   int
	heightStart int
	hovering    bool
	// scale sizes the grip; theme colours it, the app's own, so it follows
	// a change.
	scale float64
	theme *look.Theme
}

// NewResizable is a pane at the bottom with a draggable top edge. Its
// height lasts while the app runs, so closing and opening it keeps it.
func NewResizable(container *widget.Container, height int, scale float64, theme *look.Theme) *FixedHeight {
	return &FixedHeight{
		Container: container,
		Height:    height,
		resizable: true,
		scale:     scale,
		theme:     theme,
		grab:      int(6 * scale),
		minimum:   int(80 * scale),
		keepAbove: int(160 * scale),
	}
}

// Rescale puts the pane right at a new scale: its height, as dragged, and
// its grip keep their size in points. Follow a kit's scale with
// Keep(kit, pane, func(target *FixedHeight, scale float64) { target.Rescale(scale) }).
func (wrapper *FixedHeight) Rescale(scale float64) {
	ratio := scale / max(wrapper.scale, 1e-9)
	wrapper.Height = int(math.Round(float64(wrapper.Height) * ratio))
	wrapper.scale = scale
	wrapper.grab = int(6 * scale)
	wrapper.minimum = int(80 * scale)
	wrapper.keepAbove = int(160 * scale)
}

func (wrapper *FixedHeight) PreferredSize() (int, int) {
	width, _ := wrapper.Container.PreferredSize()
	return width, wrapper.Height
}

// Update drags the top edge before the panel's own widgets see the mouse.
func (wrapper *FixedHeight) Update(updateObject *widget.UpdateObject) {
	if wrapper.resizable {
		wrapper.resize(updateObject)
	}
	wrapper.Container.Update(updateObject)
}

func (wrapper *FixedHeight) resize(updateObject *widget.UpdateObject) {
	rect := wrapper.GetWidget().Rect
	cursorX, cursorY := ebiten.CursorPosition()
	onEdge := cursorX >= rect.Min.X && cursorX < rect.Max.X && cursorY >= rect.Min.Y && cursorY < rect.Min.Y+wrapper.grab
	if onEdge && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		wrapper.dragging, wrapper.dragStart, wrapper.heightStart = true, cursorY, wrapper.Height
	}
	if wrapper.dragging {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			wrapper.dragging = false
		} else {
			height := wrapper.within(wrapper.heightStart + wrapper.dragStart - cursorY)
			if height != wrapper.Height {
				wrapper.Height = height
				updateObject.RelayoutRequested = true
			}
		}
	}
	// Every tick: the UI puts the cursor back to the arrow on each update.
	wrapper.hovering = onEdge || wrapper.dragging
	if wrapper.hovering {
		input.SetCursorShape(input.CURSOR_NSRESIZE)
	}
}

// within is a height kept within the pane's limits. The room is the
// window's, above the pane's bottom edge, not its parent's: a container
// that holds only the pane is no higher than it, and would shrink it at
// every step of a drag.
func (wrapper *FixedHeight) within(height int) int {
	top := wrapper.GetWidget().Parent()
	for top != nil && top.Parent() != nil {
		top = top.Parent()
	}
	if top != nil {
		height = min(height, wrapper.GetWidget().Rect.Max.Y-top.Rect.Min.Y-wrapper.keepAbove)
	}
	return max(height, wrapper.minimum)
}

// Render draws a grip on the top edge of a resizable panel, brighter while
// the mouse is on it.
func (wrapper *FixedHeight) Render(screen *ebiten.Image) {
	wrapper.Container.Render(screen)
	if !wrapper.resizable {
		return
	}
	rect := wrapper.GetWidget().Rect
	shade := wrapper.theme.Border
	if wrapper.hovering {
		shade = wrapper.theme.Dim
	}
	width, thickness := gripSize(wrapper.grab, wrapper.scale)
	x := float32(rect.Min.X) + (float32(rect.Dx())-width)/2
	y := float32(rect.Min.Y) + (float32(wrapper.grab)-thickness)/2
	vector.DrawFilledRect(screen, x, y, width, thickness, shade, false)
}

// SideWidth wraps a column on the left, reporting a width set by dragging
// the gap to its right. The gap belongs to no widget, so a drag there
// takes nothing from the column's scrollbar or what is beside it.
type SideWidth struct {
	*widget.Container
	width int
	// gap is the space to the right where a drag starts; minimum the
	// narrowest it gets; keepBeside how much of the window it leaves.
	gap        int
	minimum    int
	keepBeside int
	dragging   bool
	dragStart  int
	widthStart int
	hovering   bool
	// Gap fills the gap from top to bottom, so the column reads apart from
	// what is beside it; nil leaves it the window's background, with only
	// the grip.
	Gap color.Color
	// scale sizes the grip; theme colours it, the app's own, so it follows
	// a change.
	scale float64
	theme *look.Theme
}

// NewSideWidth is a column width wide, with a gap to its right to drag.
func NewSideWidth(container *widget.Container, width int, gap int, scale float64, theme *look.Theme) *SideWidth {
	return &SideWidth{
		Container:  container,
		width:      width,
		gap:        gap,
		scale:      scale,
		theme:      theme,
		minimum:    int(160 * scale),
		keepBeside: int(400 * scale),
	}
}

// Rescale puts the column right at a new scale: its width, as dragged,
// and its gap keep their size in points. Follow a kit's scale with
// Keep(kit, column, func(target *SideWidth, scale float64) { target.Rescale(scale) }).
func (wrapper *SideWidth) Rescale(scale float64) {
	ratio := scale / max(wrapper.scale, 1e-9)
	wrapper.width = int(math.Round(float64(wrapper.width) * ratio))
	wrapper.gap = int(math.Round(float64(wrapper.gap) * ratio))
	wrapper.scale = scale
	wrapper.minimum = int(160 * scale)
	wrapper.keepBeside = int(400 * scale)
}

func (wrapper *SideWidth) PreferredSize() (int, int) {
	_, height := wrapper.Container.PreferredSize()
	return wrapper.width, height
}

// Update drags the right edge before the column's own widgets see the
// mouse.
func (wrapper *SideWidth) Update(updateObject *widget.UpdateObject) {
	rect := wrapper.GetWidget().Rect
	cursorX, cursorY := ebiten.CursorPosition()
	onEdge := cursorY >= rect.Min.Y && cursorY < rect.Max.Y && cursorX >= rect.Max.X && cursorX < rect.Max.X+wrapper.gap
	if onEdge && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		wrapper.dragging, wrapper.dragStart, wrapper.widthStart = true, cursorX, wrapper.width
	}
	if wrapper.dragging {
		if !ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			wrapper.dragging = false
		} else {
			width := wrapper.widthStart + cursorX - wrapper.dragStart
			if parent := wrapper.GetWidget().Parent(); parent != nil {
				width = min(width, parent.Rect.Dx()-wrapper.keepBeside)
			}
			width = max(width, wrapper.minimum)
			if width != wrapper.width {
				wrapper.width = width
				updateObject.RelayoutRequested = true
			}
		}
	}
	wrapper.hovering = onEdge || wrapper.dragging
	if wrapper.hovering {
		input.SetCursorShape(input.CURSOR_EWRESIZE)
	}
	if !wrapper.dragging {
		wrapper.Container.Update(updateObject)
	}
}

// Render draws a grip in the gap, brighter while the mouse is on it.
func (wrapper *SideWidth) Render(screen *ebiten.Image) {
	wrapper.Container.Render(screen)
	rect := wrapper.GetWidget().Rect
	if wrapper.Gap != nil {
		gap := gapRect(rect, wrapper.gap)
		vector.DrawFilledRect(screen, float32(gap.Min.X), float32(gap.Min.Y), float32(gap.Dx()), float32(gap.Dy()), wrapper.Gap, false)
	}
	shade := wrapper.theme.Border
	if wrapper.hovering {
		shade = wrapper.theme.Dim
	}
	height, thickness := gripSize(wrapper.gap, wrapper.scale)
	x := float32(rect.Max.X) + (float32(wrapper.gap)-thickness)/2
	y := float32(rect.Min.Y) + (float32(rect.Dy())-height)/2
	vector.DrawFilledRect(screen, x, y, thickness, height, shade, false)
}

// gapRect is the gap to the right of a column, as high as it.
func gapRect(column stdimage.Rectangle, gap int) stdimage.Rectangle {
	return stdimage.Rect(column.Max.X, column.Min.Y, column.Max.X+gap, column.Max.Y)
}

// gripSize is how long and thick a drag grip is drawn, for an edge where a
// drag starts within reach pixels: long along the edge, thin across it.
func gripSize(reach int, scale float64) (float32, float32) {
	pixel := max(1, int(scale))
	return float32(reach*8 + 4*pixel), float32(max(2, reach/3) + pixel)
}
