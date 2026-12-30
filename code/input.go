package code

import (
	stdimage "image"
	"math"

	"github.com/ebitenui/ebitenui/input"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/diff"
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
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	if pressed && (view.taken(point) || control && view.Follow(point, shift)) {
		view.active, pressed = true, false
	}
	view.pointer(point, pressed, ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft), shift)
	if view.Hover(point, control, shift) {
		input.SetCursorShape(input.CURSOR_POINTER) // each tick: the window puts it back
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButton3) && view.OnBack != nil && view.over(point) {
		view.OnBack()
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButton4) && view.OnForward != nil && view.over(point) {
		view.OnForward()
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
		view.Menu(point)
	}
	if across, down := ebiten.Wheel(); (across != 0 || down != 0) && view.over(point) && !control {
		if shift {
			across, down = down, 0
		}
		view.scrollBy(-3*down, -4*across)
	}
	view.glide()
	if !view.HasKeys() {
		return
	}
	for _, key := range keys {
		held := inpututil.KeyPressDuration(key)
		if held == 1 || held >= repeatDelay && (held-repeatDelay)%repeatEvery == 0 {
			view.Key(key, shift, control)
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
		view.scrollTo(view.downBar.Drag(point, view.downSpan()), true)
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
		view.scrollTo(at, true)
		return
	}
	if at, ok := view.acrossBar.Press(point, view.acrossSpan()); ok {
		view.left = at
		view.keepInRange()
		return
	}
	if line, beside, ok := view.marginAt(point); ok && view.OnMarginClick != nil {
		view.OnMarginClick(beside.Key, line)
		return
	}
	view.marked = false
	if note := view.noteAt(view.rowAt(point.Y)); note >= 0 && point.In(view.widget.Rect) {
		view.pressNote(note)
		return
	}
	side, line, ok := view.LineOn(point)
	if !ok {
		if at := view.rowAt(point.Y); point.In(view.widget.Rect) && at >= 0 && at < len(view.rows) && view.rows[at].fold {
			view.openFold(at)
			view.keepInRange()
		}
		return
	}
	if change := view.changeAt(view.sides[side][line]); change >= 0 {
		view.focus = change
	}
	if !extend || view.anchor < 0 || !view.lines[view.sides[side][line]].On(view.pickSide) {
		view.pickSide, view.anchor = side, line
	} else {
		line = view.places[view.pickSide][view.sides[side][line]]
	}
	view.cursor, view.letters = line, false
	view.byLetter = view.Selecting == ByText && !extend && point.X >= int(view.paneAt(point).left)
	if view.byLetter {
		view.anchorAt = view.caretAt(view.lines[view.sides[side][line]].Text, view.columnAt(point, view.paneAt(point)))
	}
	view.dragging = true
	view.scrollTo(view.top, true) // else the lines glide on under the mouse
}

// Drag picks on to the line at a point, scrolling past the edges. It stays
// on the side it began on.
func (view *View) Drag(point stdimage.Point) {
	rect := view.widget.Rect
	switch {
	case point.Y < rect.Min.Y:
		view.scrollTo(view.top-1, true)
	case point.Y >= rect.Max.Y-view.barSize():
		view.scrollTo(view.top+1, true)
	}
	inside := min(max(point.Y, rect.Min.Y), rect.Max.Y-view.barSize()-1)
	if view.byLetter {
		view.dragLetters(point, view.rowAt(inside))
		return
	}
	view.pickTo(view.rowAt(inside))
}

// pickTo moves the end of what is picked to a row, or the nearest before it,
// else after, that has a line of the side picked. It says which way that was:
// -1, 1, or 0 for the row itself.
func (view *View) pickTo(at int) int {
	at = min(max(at, 0), len(view.rows)-1)
	for _, step := range []int{-1, 1} {
		for row := at; row >= 0 && row < len(view.rows); row += step {
			if each := view.rows[row]; !each.fold && each.on(view.pickSide) >= 0 {
				view.cursor = view.places[view.pickSide][each.on(view.pickSide)]
				if row == at {
					return 0
				}
				return step
			}
		}
	}
	return 0
}

// Menu is a right press at a point.
func (view *View) Menu(point stdimage.Point) {
	if !view.over(point) || view.OnMenu == nil && view.OnMenuAt == nil {
		return
	}
	side, line, ok := view.LineOn(point)
	if ok {
		view.pickForMenu(side, line)
	}
	if spot, some := view.SpotAt(point); some && view.OnMenuAt != nil {
		if spot.Change >= 0 {
			view.focus = spot.Change
		}
		view.OnMenuAt(spot, point)
	}
	if line, ok := view.LineAt(point); ok && view.OnMenu != nil {
		view.OnMenu(line, point)
	}
}

// pickForMenu picks a line unless it is among those picked.
func (view *View) pickForMenu(side diff.Side, line int) {
	if on, first, last, some := view.PickedOn(); !some || on != side || line < first || line > last {
		view.pickSide, view.anchor, view.cursor, view.letters = side, line, line, false
		view.picked()
	}
}

// Scroll moves by rows and columns, down and right when positive.
func (view *View) Scroll(lines int, columns float64) { view.scrollBy(float64(lines), columns) }

func (view *View) scrollBy(rows float64, columns float64) {
	view.left += columns
	view.scrollTo(view.goal+rows, false)
}

// Key acts on a key: the arrows, Page Up and Down, Home and End move the line
// picked, or with shift pick on; ← → scroll across; Control with C copies
// what is selected or picked, with A picks all. It says whether the key was one.
func (view *View) Key(key ebiten.Key, shift bool, control bool) bool {
	if view.TakeKey != nil && view.TakeKey(key, shift, control) {
		return true
	}
	if len(view.rows) == 0 {
		return false
	}
	// move goes to a row, or on past folds, and past lines of the other
	// side while picking on, or side by side.
	move := func(to int, step int) {
		to = min(max(to, 0), len(view.rows)-1)
		fits := func(each row) bool {
			return each.code() && (each.on(view.pickSide) >= 0 || !view.paired && (!shift || view.anchor < 0))
		}
		found := false
		for _, way := range []int{step, -step} { // back, with nothing further on
			for row := to; row >= 0 && row < len(view.rows) && !found; row += way {
				if fits(view.rows[row]) {
					to, found = row, true
				}
			}
		}
		if !found {
			return
		}
		at := view.lineIn(view.rows[to], view.paneOf(view.pickSide))
		if !shift || view.anchor < 0 {
			view.pickSide, view.cursor = view.told(at, view.paneOf(view.pickSide))
			view.anchor = view.cursor
			if change := view.changeAt(at); change >= 0 {
				view.focus = change
			}
		}
		view.cursor, view.letters = view.places[view.pickSide][at], false
		view.scrollTo(max(min(view.goal, float64(to)), float64(to-view.shownRows()+1)), false)
		view.picked()
	}
	at := int(math.Ceil(view.goal)) - 1
	if view.cursor >= 0 {
		at = view.rowOf(view.sides[view.pickSide][view.cursor])
	}
	switch {
	case control && key == ebiten.KeyC:
		if picked := view.PickedText(); picked != "" {
			view.kit.Copy(picked, nil)
		}
	case control && key == ebiten.KeyA:
		if !view.paired {
			view.pickSide = diff.New
		}
		if count := len(view.sides[view.pickSide]); count > 0 {
			view.anchor, view.cursor, view.letters = 0, count-1, false
			view.picked()
		}
	case key == ebiten.KeyA || key == ebiten.KeyC:
		return false
	case key == ebiten.KeyUp:
		move(at-1, -1)
	case key == ebiten.KeyDown:
		move(at+1, 1)
	case key == ebiten.KeyPageUp:
		move(at-view.shownRows(), -1)
	case key == ebiten.KeyPageDown:
		move(at+view.shownRows(), 1)
	case key == ebiten.KeyHome:
		move(0, 1)
	case key == ebiten.KeyEnd:
		move(len(view.rows)-1, -1)
	case key == ebiten.KeyLeft:
		view.Scroll(0, -4)
	case key == ebiten.KeyRight:
		view.Scroll(0, 4)
	default:
		return false
	}
	return true
}
