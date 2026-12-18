package pixframe

import (
	stdimage "image"
	"time"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/input"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe/crash"
	"github.com/wolfgarnet/pixframe/keys"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/notice"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Window runs an app: it is the ebiten game. Each tick it runs the polls,
// then gives the input to the blocked screen, the top overlay open, or
// the app and its UI, in that order. It draws the UI, the overlays over
// it, the blocked screen over them, and the theme's effect over all.
//
// Set the fields, add the parts, and run it with ebiten.RunGame.
type Window struct {
	// UI is the window's widgets, under the overlays.
	UI *ebitenui.UI
	// Theme colours the blocked screen. A live theme follows a switch.
	Theme *look.Theme
	// Face writes the blocked screen.
	Face *text.Face
	// Scale is the HiDPI scale: the screen's pixels per window unit.
	Scale float64
	// Effect is the effect drawn over the window, or nil for none.
	Effect func() look.Effect
	// OnUpdate runs each tick the window takes input, before its UI;
	// typing says whether a text box takes the keys.
	OnUpdate func(typing bool)
	// OnDraw draws what the app draws itself, under the UI: a scene, or
	// a UI of the app's own that runs in OnUpdate.
	OnDraw func(screen *ebiten.Image)
	// EscapeStays keeps the window open when Escape finds nothing to
	// close, for an app whose own parts take Escape: without it, Escape
	// twice quits.
	EscapeStays bool
	// Notices are the window's notice and problem. The app draws them.
	Notices notice.Board
	// Unsaved names what holds work not saved, as the user calls it
	// ("Notes", "report.csv"); none when all is saved. While it names
	// something the title is marked, and quitting, by a key or the close
	// button, asks first. Nil: nothing is ever unsaved.
	Unsaved func() []string

	overlays  []Overlay
	escapes   []func() bool
	keyTakers []func() bool
	// cursors give the mouse cursor over parts of the window that are not
	// overlays, as a table's links.
	cursors []func(point stdimage.Point) Cursor
	// covers say what floats over the window's widgets, as a panel.
	covers  []Cover
	openers []func(typing bool)
	polls   []func()
	blocks  []*Block
	working *work
	// pressedOutside says the mouse went down outside the blocked
	// screen's box, so letting it go there cancels.
	pressedOutside bool
	effects        effects
	// quitting ends the program at the next update.
	quitting bool
	// quitArmed is when Escape last found nothing to close: a second press
	// soon after quits, so a double tap to close one thing does not.
	quitArmed time.Time
	// size is the screen in pixels, as Layout last gave it.
	size stdimage.Point
	// quitNow ends the program at the next update, unsaved or not.
	quitNow bool
	// closingHandled says the window takes the close button itself.
	closingHandled bool
	// ask is the window's own question, as before quitting, and
	// askOverlay shows it over the overlays.
	ask        *widgets.Ask
	askOverlay *Overlay
	// title is the name given to SetTitle, shownTitle the title last given
	// to the window, and titleTick counts to the next look at it.
	title      string
	shownTitle string
	titleTick  int
	// guarded says the window puts up the crash screen on a crash, and
	// crashed that it has, with crashReport's report.
	guarded     bool
	crashed     bool
	crashReport crash.Report
	crashFace   text.Face
	// crashFaceScale is the scale crashFace was made at.
	crashFaceScale float64
	// following is the scale the window follows the monitor's density
	// with, nil when it doesn't; density reads the monitor's, nil for
	// ebiten's.
	following *widgets.Scaling
	density   func() float64
}

// AddPoll adds a poll: it takes what background work finished, on the
// UI's goroutine. Every poll runs once a tick, in the order added, whatever
// the window is doing: under an overlay and under the blocked screen too.
// So work that ends a block always gets to end it.
func (window *Window) AddPoll(poll func()) {
	window.polls = append(window.polls, poll)
}

// AddKeyTaker adds a question: does a text box of the app's have the keys?
// TakesKeys asks them all.
func (window *Window) AddKeyTaker(takes func() bool) {
	window.keyTakers = append(window.keyTakers, takes)
}

// AddCursor adds what says the mouse cursor at a point in the window
// while no overlay is open: the first that gives other than the arrow
// wins.
func (window *Window) AddCursor(cursor func(point stdimage.Point) Cursor) {
	window.cursors = append(window.cursors, cursor)
}

// AddOpener adds what runs each tick the window takes input, before the
// overlays: keys that open one, so it takes the input that same tick.
func (window *Window) AddOpener(opener func(typing bool)) {
	window.openers = append(window.openers, opener)
}

// Quit ends the program at the next update, once it has asked while
// something is unsaved (see Unsaved).
func (window *Window) Quit() {
	window.quitting = true
}

// Quitting says whether Quit was called.
func (window *Window) Quitting() bool {
	return window.quitting
}

// TakesKeys says whether typing goes somewhere other than the window's
// keys: an overlay, or a text box of the app's.
func (window *Window) TakesKeys() bool {
	if window.TopOverlay() != nil {
		return true
	}
	for _, takes := range window.keyTakers {
		if takes() {
			return true
		}
	}
	return false
}

// Update is ebiten's.
func (window *Window) Update() error {
	if !window.guarded {
		return window.update()
	}
	if window.noticeCrash() {
		return window.updateCrashed()
	}
	err := window.guardedUpdate()
	if window.noticeCrash() {
		// The crash screen from the next tick.
		return nil
	}
	return err
}

// update is the window's tick.
func (window *Window) update() error {
	// Blocked when the tick began: a key pressed then was pressed at the
	// blocked screen, even when a poll ends the block now.
	blocked := window.ShownBlock() != nil
	for _, poll := range window.polls {
		poll()
	}
	window.pollWork()
	if window.quitNow || window.watchClosing() {
		return window.end()
	}
	window.updateTitle()
	if blocked || window.ShownBlock() != nil {
		// The window takes no input, so nothing done meanwhile lands
		// when the work is done.
		window.updateBlocked()
		return nil
	}
	if window.TopOverlay() == nil {
		typing := window.TakesKeys()
		for _, opener := range window.openers {
			opener(typing)
		}
	}
	if top := window.TopOverlay(); top != nil {
		// The window waits, but the polls ran.
		top.Update()
		window.updateTextCursor()
		if window.quitNow {
			return window.end()
		}
		return nil
	}
	typing := window.TakesKeys()
	if window.quitting || !typing && keys.ControlPressed(ebiten.KeyQ) {
		if window.leave() {
			return window.end()
		}
		return nil
	}
	if window.handleEscape() && window.leave() {
		return window.end()
	}
	if window.OnUpdate != nil {
		window.OnUpdate(typing)
	}
	if window.UI != nil {
		window.UI.Update()
	}
	window.updateTextCursor()
	return nil
}

// Draw is ebiten's.
func (window *Window) Draw(screen *ebiten.Image) {
	if !window.guarded {
		window.draw(screen)
		return
	}
	if window.noticeCrash() {
		window.drawCrashed(screen)
		return
	}
	// A panic leaves a frame half drawn: the crash screen replaces it
	// from the next.
	window.guardedDraw(screen)
}

// draw draws the window.
func (window *Window) draw(screen *ebiten.Image) {
	var effect look.Effect
	if window.Effect != nil {
		effect = window.Effect()
	}
	frame := window.effects.target(screen, effect)
	if window.OnDraw != nil {
		window.OnDraw(frame)
	}
	if window.UI != nil {
		window.UI.Draw(frame)
	}
	window.drawOverlays(frame)
	// Pinned over the overlays: one opened while blocked shows when the
	// block ends.
	window.drawBlocked(frame)
	window.effects.finish(screen, frame, effect, window.Scale)
}

// Follow has the window follow the density of the monitor it is on: at
// each layout it reads the monitor's device factor and, when it changed,
// sets scaling to it, which makes the faces again and tells the parts.
// The window's Scale is the scaling's from then on. Give the kits of the
// window's parts the same scaling, and Face the scaling's Text, so they
// follow too. Sizes, in points, stay: a bigger window still shows more.
// Follow(nil) stops following: the scale stays where it is.
func (window *Window) Follow(scaling *widgets.Scaling) {
	window.following = scaling
	if scaling != nil {
		window.Scale = scaling.Scale()
	}
}

// follow takes the monitor's density, when the window follows it.
func (window *Window) follow() {
	if window.following == nil {
		return
	}
	density := window.density
	if density == nil {
		density = monitorDensity
	}
	before := window.following.Scale()
	window.following.Set(density())
	window.Scale = window.following.Scale()
	if window.Scale != before {
		// After every part has put its sizes right.
		widgets.RelayoutUI(window.UI)
	}
}

// Following says whether the window follows the monitor's density.
func (window *Window) Following() bool {
	return window.following != nil
}

// monitorDensity is the device factor of the monitor the window is on,
// or 0 when there is none to ask.
func monitorDensity() float64 {
	if monitor := ebiten.Monitor(); monitor != nil {
		return monitor.DeviceScaleFactor()
	}
	return 0
}

// Layout is ebiten's: the screen is the window's size times the scale.
func (window *Window) Layout(outsideWidth int, outsideHeight int) (int, int) {
	window.follow()
	window.size = stdimage.Pt(int(float64(outsideWidth)*window.Scale), int(float64(outsideHeight)*window.Scale))
	return window.size.X, window.size.Y
}

// LayoutScreen is Layout for a host that hands the window the screen's
// pixels rather than the window's size: the screen is the size given.
// Scale stays what the app's widgets are drawn at.
func (window *Window) LayoutScreen(width int, height int) (int, int) {
	window.follow()
	window.size = stdimage.Pt(width, height)
	return width, height
}

// Bounds is the window's area in the screen's pixels.
func (window *Window) Bounds() stdimage.Rectangle {
	if window.size != (stdimage.Point{}) {
		return stdimage.Rectangle{Max: window.size}
	}
	width, height := ebiten.WindowSize()
	return stdimage.Rect(0, 0, int(float64(width)*window.Scale), int(float64(height)*window.Scale))
}

// updateTextCursor asks for the text cursor over a box text is typed in,
// in the top overlay open, or else the window. The UI puts the cursor back
// to the arrow on each update and sets, when it draws, the shape last
// asked for: so this runs every tick, after the UI's update.
func (window *Window) updateTextCursor() {
	point := stdimage.Pt(ebiten.CursorPosition())
	if top := window.TopOverlay(); top != nil {
		// The UI's update, which puts the arrow back each tick, did not
		// run, so the overlay's shape is set whatever it is.
		input.SetCursorShape(shapeName(window.CursorAt(point)))
		return
	}
	// The UI has put the arrow back, or a widget its own shape: only a
	// shape found here replaces it.
	if cursor := window.CursorAt(point); cursor != CursorDefault {
		input.SetCursorShape(shapeName(cursor))
	}
}

// CursorAt is the mouse cursor at a point: the top overlay's, else the
// first given by AddCursor, else the text cursor over a text box.
func (window *Window) CursorAt(point stdimage.Point) Cursor {
	if top := window.TopOverlay(); top != nil {
		if top.Cursor != nil {
			if cursor := top.Cursor(point); cursor != CursorDefault {
				return cursor
			}
		}
		if top.TextBox != nil && top.TextBox(point) {
			return CursorText
		}
		return CursorDefault
	}
	for _, cover := range window.covers {
		if cover.At(point) {
			// What floats there has the mouse, not what lies under it.
			if cover.Cursor != nil {
				return cover.Cursor(point)
			}
			return CursorDefault
		}
	}
	for _, cursor := range window.cursors {
		if shape := cursor(point); shape != CursorDefault {
			return shape
		}
	}
	if window.UI != nil && widgets.TextBoxAt(window.UI.Container, point) {
		return CursorText
	}
	return CursorDefault
}

// Cover is something floating over the window's widgets, as a panel: At
// says whether a point is on it, and Cursor, when set, is the mouse
// cursor there, as a resize arrow over its edge.
type Cover struct {
	At     func(point stdimage.Point) bool
	Cursor func(point stdimage.Point) Cursor
}

// AddCover adds something floating over the window's widgets. Parts that
// read the mouse themselves leave a covered point alone (Covered), and
// the cursors given by AddCursor aren't asked there: the cover's is.
func (window *Window) AddCover(cover Cover) {
	window.covers = append(window.covers, cover)
}

// Covered says whether something floating over the window's widgets is
// at a point. A part that reads the mouse itself treats a covered point
// as outside it, unless a drag started on it. Nil-safe, for a part not
// registered on a window.
func (window *Window) Covered(point stdimage.Point) bool {
	if window == nil {
		return false
	}
	for _, cover := range window.covers {
		if cover.At(point) {
			return true
		}
	}
	return false
}

// shapeName is ebitenui's name for a cursor.
func shapeName(cursor Cursor) string {
	switch cursor {
	case CursorText:
		return input.CURSOR_TEXT
	case CursorPointer:
		return input.CURSOR_POINTER
	case CursorResize:
		return input.CURSOR_EWRESIZE
	case CursorResizeVertical:
		return input.CURSOR_NSRESIZE
	case CursorResizeCornerLeft:
		return input.CURSOR_NESWRESIZE
	case CursorResizeCornerRight:
		return input.CURSOR_NWSERESIZE
	}
	return input.CURSOR_DEFAULT
}

// AddEscape adds a handler for Escape: it closes one thing, if open, and
// says whether it did. Handlers run in the order added, by priority, not
// by what opened last: what is typed in before a panel, say.
func (window *Window) AddEscape(handler func() bool) {
	window.escapes = append(window.escapes, handler)
}

// Closes is an Escape handler that runs close when open says so.
func Closes(open func() bool, close func()) func() bool {
	return func() bool {
		if !open() {
			return false
		}
		close()
		return true
	}
}

// Escape runs the handlers in order until one takes the press, and says
// whether one did.
func (window *Window) Escape() bool {
	for _, handler := range window.escapes {
		if handler() {
			return true
		}
	}
	return false
}

// handleEscape gives Escape to the first handler that takes it, and with
// none, quits on a second press within QuitWindow, reported as true. It
// runs before the UI updates, so one press closes one thing: were a widget
// to handle it too, closing an editor would let the same press quit.
func (window *Window) handleEscape() bool {
	return window.escaped(inpututil.IsKeyJustPressed(ebiten.KeyEscape))
}

// escaped is handleEscape for a press or none.
func (window *Window) escaped(pressed bool) bool {
	if !pressed {
		return false
	}
	if window.Escape() {
		window.quitArmed = time.Time{}
		return false
	}
	if window.EscapeStays {
		return false
	}
	if time.Since(window.quitArmed) < QuitWindow {
		return true
	}
	window.quitArmed = time.Now()
	window.Notices.Notify("Press esc again to quit · ctrl+q quits at once")
	return false
}

// QuitWindow is how soon a second Escape must follow to quit.
const QuitWindow = 2 * time.Second
