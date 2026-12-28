package code

import (
	stdimage "image"
	"math"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
)

// Register lets the view leave its keys and the mouse to what floats over
// the window or is typed in.
func (view *View) Register(window *pixframe.Window) { view.window = window }

// keys are the keys the view acts on.
var keys = []ebiten.Key{
	ebiten.KeyUp, ebiten.KeyDown, ebiten.KeyLeft, ebiten.KeyRight, ebiten.KeyPageUp, ebiten.KeyPageDown,
	ebiten.KeyHome, ebiten.KeyEnd, ebiten.KeyA, ebiten.KeyC,
}

// repeatDelay and repeatEvery are a held key's, in ticks.
const (
	repeatDelay = 24
	repeatEvery = 3
)

// Update takes the mouse, and the keys while they are the view's.
func (view *View) Update(update *widget.UpdateObject) {
	view.widget.Update(update)
	point := stdimage.Pt(ebiten.CursorPosition())
	pressed := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft)
	view.pointer(point, pressed, ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), ebiten.IsKeyPressed(ebiten.KeyShift))
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		view.Menu(point)
	}
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	if across, down := ebiten.Wheel(); (across != 0 || down != 0) && view.over(point) && !control {
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			across, down = down, 0
		}
		view.Scroll(-int(3*math.Copysign(math.Ceil(math.Abs(down)), down)), -4*across)
	}
	if !view.HasKeys() {
		return
	}
	for _, key := range keys {
		held := inpututil.KeyPressDuration(key)
		if held == 1 || held >= repeatDelay && (held-repeatDelay)%repeatEvery == 0 {
			view.Key(key, ebiten.IsKeyPressed(ebiten.KeyShift), control)
		}
	}
}

// over says a point is on the view and on nothing over it.
func (view *View) over(point stdimage.Point) bool {
	return point.In(view.widget.Rect) && (view.window == nil || !view.window.Covered(point))
}

// HasKeys says whether the keys are the view's now: see Keys.
func (view *View) HasKeys() bool {
	if view.window != nil && view.window.TakesKeys() {
		return false
	}
	if view.Keys != nil {
		return view.Keys()
	}
	return view.active
}

// pointer acts on the left button: pressed this tick, or held.
func (view *View) pointer(point stdimage.Point, pressed bool, held bool, extend bool) {
	if pressed {
		view.active = view.over(point)
		if view.active {
			view.Press(point, extend)
		}
		return
	}
	switch {
	case view.downBar.Dragging():
		view.top = int(math.Round(view.downBar.Drag(point, view.downSpan())))
	case view.acrossBar.Dragging():
		view.left = view.acrossBar.Drag(point, view.acrossSpan())
	case view.dragging && held:
		view.Drag(point)
	}
	if !held {
		view.downBar.Release()
		view.acrossBar.Release()
		if view.dragging {
			view.dragging = false
			view.picked()
		}
	}
	view.keepInRange()
}

// Press is a left press: on a bar it scrolls, on a line it picks it, extend
// keeping where the lines picked began.
func (view *View) Press(point stdimage.Point, extend bool) {
	if at, ok := view.downBar.Press(point, view.downSpan()); ok {
		view.top = int(math.Round(at))
		view.keepInRange()
		return
	}
	if at, ok := view.acrossBar.Press(point, view.acrossSpan()); ok {
		view.left = at
		view.keepInRange()
		return
	}
	line, ok := view.LineAt(point)
	if !ok {
		return
	}
	if !extend || view.anchor < 0 {
		view.anchor = line
	}
	view.cursor = line
	view.dragging = true
}

// Drag picks on to the line at a point, scrolling past the edges.
func (view *View) Drag(point stdimage.Point) {
	rect := view.widget.Rect
	switch {
	case point.Y < rect.Min.Y:
		view.top--
	case point.Y >= rect.Max.Y-view.barSize():
		view.top++
	}
	view.keepInRange()
	inside := min(max(point.Y, rect.Min.Y), rect.Max.Y-view.barSize()-1)
	view.cursor = view.within(view.top + int(float64(inside-rect.Min.Y)/view.lineHeight()))
}

// Menu is a right press at a point.
func (view *View) Menu(point stdimage.Point) {
	line, ok := view.LineAt(point)
	if !ok || !view.over(point) || view.OnMenu == nil {
		return
	}
	if first, last, some := view.Picked(); !some || line < first || line > last {
		view.anchor, view.cursor = line, line
		view.picked()
	}
	view.OnMenu(line, point)
}

// Scroll moves by lines and columns, down and right when positive.
func (view *View) Scroll(lines int, columns float64) {
	view.top += lines
	view.left += columns
	view.keepInRange()
}

// Key acts on a key: the arrows, Page Up and Down, Home and End move the line
// picked, or with shift pick on; ← → scroll across; Control with C copies
// the lines picked, with A picks all. It says whether the key was one.
func (view *View) Key(key ebiten.Key, shift bool, control bool) bool {
	if len(view.lines) == 0 {
		return false
	}
	move := func(line int) {
		view.cursor = view.within(line)
		if !shift || view.anchor < 0 {
			view.anchor = view.cursor
		}
		if view.cursor < view.top {
			view.top = view.cursor
		}
		view.top = max(view.top, view.cursor-view.shownLines()+1)
		view.keepInRange()
		view.picked()
	}
	at := view.cursor
	if at < 0 {
		at = view.top - 1
	}
	switch {
	case control && key == ebiten.KeyC:
		if picked := view.PickedText(); picked != "" {
			view.kit.Copy(picked, nil)
		}
	case control && key == ebiten.KeyA:
		view.anchor, view.cursor = 0, len(view.lines)-1
		view.picked()
	case key == ebiten.KeyA || key == ebiten.KeyC:
		return false
	case key == ebiten.KeyUp:
		move(at - 1)
	case key == ebiten.KeyDown:
		move(at + 1)
	case key == ebiten.KeyPageUp:
		move(at - view.shownLines())
	case key == ebiten.KeyPageDown:
		move(at + view.shownLines())
	case key == ebiten.KeyHome:
		move(0)
	case key == ebiten.KeyEnd:
		move(len(view.lines) - 1)
	case key == ebiten.KeyLeft:
		view.Scroll(0, -4)
	case key == ebiten.KeyRight:
		view.Scroll(0, 4)
	default:
		return false
	}
	return true
}
