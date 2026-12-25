// Package menu is a menu bar along the top of a window: menus of actions,
// with submenus, by mouse or keyboard.
//
// The bar is a widget the app puts at the top of its layout. An open menu
// is an overlay over the window, so it takes every key and click until it
// closes. Alt and a menu's underlined letter opens it, as does F10 for the
// first; the arrow keys move, Enter runs an item, and Escape closes a level.
// In an open menu, an item's underlined letter runs it. Alt pressed and
// let go on its own lights the bar: then a menu's letter, or the arrows
// and Enter, open a menu, and Escape or Alt again put the bar out.
package menu

import (
	stdimage "image"
	"image/color"
	"math"
	"strings"
	"unicode"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Menu is a menu on the bar: its name and items. An & in the name marks
// the letter Alt opens it by, as in "&View"; without one it is the first.
type Menu struct {
	Name  string
	Items []Item
}

// Item is an entry of a menu: an action to run, a submenu when Items is
// set, or a separator line when Name is empty.
type Item struct {
	Name string
	// Key is the action's key, shown on the right, as the help writes it.
	Key   string
	Run   func()
	Items []Item
	// Off shows the item dim, and it can't be picked: for one that is
	// always looked for in its place, as Undo with nothing to undo.
	Off bool
}

// pickable says whether the item can be picked: a separator can't, nor
// one that is off.
func (item Item) pickable() bool { return item.Name != "" && !item.Off }

// Action is an item that runs an action, its key shown beside it.
func Action(action pixframe.Action) Item {
	return Item{Name: action.Name, Key: action.Key, Run: action.Run}
}

// Separator is a line between groups of items.
var Separator = Item{}

// Bar is the menu bar. Make it with New and register it on the window.
type Bar struct {
	// Background and Text colour the bar and the menus' names on it; nil
	// is the theme's header background and text, as on every other panel.
	// An app sets them for a bar in a colour of its own, as its brand's.
	Background color.Color
	Text       color.Color

	widget *widget.Widget
	menus  []Menu
	// open is the menu open, -1 for none; its list and the submenus
	// opened from it are the lists'.
	open int
	lists
	// armed is the bar lit by a tap of Alt, lit the menu lit on it.
	armed bool
	lit   int
	alt   altTap
}

// altTap tells Alt pressed and let go on its own from Alt held for a
// shortcut or a click.
type altTap struct {
	down bool
	// clean says nothing else was held or pressed while Alt was down.
	clean bool
}

// update takes whether Alt is down this tick, and whether anything else
// is, and reports a tap: Alt let go with nothing else on the way.
func (tap *altTap) update(alt bool, other bool) bool {
	switch {
	case alt && !tap.down:
		tap.down, tap.clean = true, !other
	case alt && other:
		tap.clean = false
	case !alt && tap.down:
		tap.down = false
		return tap.clean && !other
	}
	return false
}

// New makes the bar, its menus closed.
func New(kit widgets.Kit, menus []Menu) *Bar {
	face := kit.TextFace()
	return &Bar{widget: widget.NewWidget(), lists: lists{kit: kit, face: face, pressed: none}, menus: menus, open: -1}
}

// Register adds the bar's open menu to the window as an overlay, and its
// keys as an opener.
func (bar *Bar) Register(window *pixframe.Window) {
	window.AddOverlay(pixframe.Overlay{Open: bar.takesInput, Update: bar.update, Draw: bar.draw, Cursor: bar.CursorAt})
	window.AddOpener(bar.watchKeys)
	window.AddCursor(bar.CursorAt)
}

// CursorAt is the hand over a menu's name and over an item that can be
// picked.
func (bar *Bar) CursorAt(point stdimage.Point) pixframe.Cursor {
	if bar.titleAt(point) >= 0 {
		return pixframe.CursorPointer
	}
	if at := bar.itemAt(point); at != none && bar.levels[at.level].items[at.item].pickable() {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

// SetMenus replaces the menus, closing any open.
func (bar *Bar) SetMenus(menus []Menu) {
	bar.Close()
	bar.menus = menus
}

// IsOpen says whether a menu is open.
func (bar *Bar) IsOpen() bool {
	return bar.open >= 0
}

// Armed says whether the bar is lit by a tap of Alt, waiting for a menu's
// letter.
func (bar *Bar) Armed() bool {
	return bar.armed
}

// Arm lights the bar, its first menu lit, as a tap of Alt does.
func (bar *Bar) Arm() {
	if len(bar.menus) == 0 {
		return
	}
	bar.armed, bar.lit = true, 0
}

// takesInput says whether the bar has the input: a menu open, or the bar
// lit.
func (bar *Bar) takesInput() bool {
	return bar.IsOpen() || bar.armed
}

// OpenMenu opens a menu by its place on the bar. byKeyboard picks its
// first item, as a menu opened by a key does; a click picks none.
func (bar *Bar) OpenMenu(index int, byKeyboard bool) {
	if index < 0 || index >= len(bar.menus) {
		return
	}
	bar.armed = false
	bar.open = index
	bar.levels = []level{{items: bar.menus[index].Items, selected: -1}}
	if byKeyboard {
		bar.levels[0].selected = nextItem(bar.levels[0].items, -1, 1)
	}
}

// Close closes every menu.
func (bar *Bar) Close() {
	bar.open = -1
	bar.levels = nil
	bar.pressed = none
	bar.armed = false
}

// Selected is the name of the item picked in the innermost list, or "".
func (bar *Bar) Selected() string {
	if len(bar.levels) == 0 {
		return ""
	}
	innermost := bar.levels[len(bar.levels)-1]
	if innermost.selected < 0 {
		return ""
	}
	return label(innermost.items[innermost.selected].Name)
}

// Actions are the menus' items that run, for a command line: a
// submenu's by its name and theirs, "Theme: Dark"; separators and items
// that are off left out.
func Actions(menus []Menu) []pixframe.Action {
	var actions []pixframe.Action
	var walk func(prefix string, items []Item)
	walk = func(prefix string, items []Item) {
		for _, item := range items {
			switch {
			case item.Off:
			case item.Items != nil:
				walk(prefix+label(item.Name)+": ", item.Items)
			case item.Run != nil:
				actions = append(actions, pixframe.Action{Name: prefix + label(item.Name), Key: item.Key, Run: item.Run})
			}
		}
	}
	for _, menu := range menus {
		walk("", menu.Items)
	}
	return actions
}

// Letter is the letter a menu or an item is picked by: the one after &,
// else the first, in lower case.
func Letter(name string) rune {
	if at := strings.IndexRune(name, '&'); at >= 0 && at+1 < len(name) {
		return []rune(strings.ToLower(name[at+1:]))[0]
	}
	for _, character := range strings.ToLower(name) {
		return character
	}
	return 0
}

// watchKeys opens a menu on Alt and its letter, or the first on F10
// without Shift,
// while the window takes input. Alt and a letter waits while a box takes
// the keys, where it may type a character.
func (bar *Bar) watchKeys(typing bool) {
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt)
	tapped := bar.alt.update(alt, otherInput())
	// Shift+F10 is a context menu's, not the bar's.
	if inpututil.IsKeyJustPressed(ebiten.KeyF10) && !ebiten.IsKeyPressed(ebiten.KeyShift) {
		bar.OpenMenu(0, true)
		return
	}
	if typing {
		return
	}
	if alt {
		if index := bar.menuByLetter(); index >= 0 {
			bar.OpenMenu(index, true)
		}
		return
	}
	if tapped {
		bar.Arm()
	}
}

// otherInput says whether a key other than Alt, or a mouse button, is held
// or was just pressed.
func otherInput() bool {
	for _, key := range inpututil.AppendPressedKeys(nil) {
		if key != ebiten.KeyAlt && key != ebiten.KeyAltLeft && key != ebiten.KeyAltRight {
			return true
		}
	}
	for _, button := range []ebiten.MouseButton{ebiten.MouseButtonLeft, ebiten.MouseButtonRight, ebiten.MouseButtonMiddle} {
		if ebiten.IsMouseButtonPressed(button) {
			return true
		}
	}
	return false
}

// menuByLetter is the menu whose letter was just pressed, or -1.
func (bar *Bar) menuByLetter() int {
	for key := ebiten.KeyA; key <= ebiten.KeyZ; key++ {
		if !inpututil.IsKeyJustPressed(key) {
			continue
		}
		letter := rune('a' + int(key-ebiten.KeyA))
		for index, menu := range bar.menus {
			if Letter(menu.Name) == letter {
				return index
			}
		}
	}
	return -1
}

// update runs while the bar has the input, as the top overlay.
func (bar *Bar) update() {
	if bar.alt.update(ebiten.IsKeyPressed(ebiten.KeyAlt), otherInput()) {
		bar.Close() // a tap of Alt puts the bar out, as Escape does
		return
	}
	if bar.armed {
		bar.updateArmed()
		return
	}
	bar.place()
	// With Alt held a letter picks a menu, by its key, even where the
	// system types the letter too.
	if ebiten.IsKeyPressed(ebiten.KeyAlt) {
		if index := bar.menuByLetter(); index >= 0 {
			bar.OpenMenu(index, true)
		}
		return
	}
	// A character arrives a tick after its key, so letters are matched as
	// typed, which also lets æ, ø and å be letters.
	for _, character := range ebiten.AppendInputChars(nil) {
		bar.Typed(character)
		return
	}
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyF10, ebiten.KeyArrowUp, ebiten.KeyArrowDown,
		ebiten.KeyArrowLeft, ebiten.KeyArrowRight, ebiten.KeyEnter, ebiten.KeyNumpadEnter} {
		if inpututil.IsKeyJustPressed(key) {
			bar.Key(key, pixframe.HeldModifiers())
			return
		}
	}
	point := stdimage.Pt(ebiten.CursorPosition())
	bar.Pointer(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft), inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft), pixframe.HeldModifiers())
}

// updateArmed runs while the bar is lit: a menu's letter, or Down or
// Enter on the menu lit, opens it; Left and Right light another; Escape
// puts the bar out, and so does a click anywhere but a menu's name, which
// opens that menu.
func (bar *Bar) updateArmed() {
	for _, character := range ebiten.AppendInputChars(nil) {
		bar.Typed(character)
		return
	}
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		bar.Close()
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft):
		bar.lit = (bar.lit - 1 + len(bar.menus)) % len(bar.menus)
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowRight):
		bar.lit = (bar.lit + 1) % len(bar.menus)
	case inpututil.IsKeyJustPressed(ebiten.KeyArrowDown), inpututil.IsKeyJustPressed(ebiten.KeyEnter), inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		bar.OpenMenu(bar.lit, true)
	case inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft):
		if title := bar.titleAt(stdimage.Pt(ebiten.CursorPosition())); title >= 0 {
			bar.OpenMenu(title, false)
			return
		}
		bar.Close()
	}
}

// Typed acts on a character typed while the bar has the input. Lit, it
// opens the menu with that letter, or puts the bar out when none has it.
// In an open menu it runs the item with that letter, or with several,
// picks the next of them.
func (bar *Bar) Typed(character rune) {
	letter := unicode.ToLower(character)
	if bar.armed {
		for index, menu := range bar.menus {
			if Letter(menu.Name) == letter {
				bar.OpenMenu(index, true)
				return
			}
		}
		bar.Close()
		return
	}
	if !bar.IsOpen() {
		return
	}
	if bar.pickLetter(letter) {
		bar.choose()
	}
}

// Key acts on a key while a menu is open.
func (bar *Bar) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if !bar.IsOpen() {
		return
	}
	innermost := &bar.levels[len(bar.levels)-1]
	switch key {
	case ebiten.KeyEscape:
		if len(bar.levels) > 1 {
			bar.levels = bar.levels[:len(bar.levels)-1]
			return
		}
		bar.Close()
	case ebiten.KeyF10:
		bar.Close()
	case ebiten.KeyArrowDown:
		innermost.selected = nextItem(innermost.items, innermost.selected, 1)
	case ebiten.KeyArrowUp:
		innermost.selected = nextItem(innermost.items, innermost.selected, -1)
	case ebiten.KeyArrowRight:
		if innermost.selected >= 0 && innermost.items[innermost.selected].Items != nil {
			bar.openSubmenu(true)
			return
		}
		bar.OpenMenu((bar.open+1)%len(bar.menus), true)
	case ebiten.KeyArrowLeft:
		if len(bar.levels) > 1 {
			bar.levels = bar.levels[:len(bar.levels)-1]
			return
		}
		bar.OpenMenu((bar.open-1+len(bar.menus))%len(bar.menus), true)
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		bar.choose()
	}
}

// choose runs the item picked in the innermost list, or opens its
// submenu.
func (bar *Bar) choose() {
	innermost := bar.levels[len(bar.levels)-1]
	if innermost.selected < 0 {
		return
	}
	item := innermost.items[innermost.selected]
	if item.Items != nil {
		bar.openSubmenu(true)
		return
	}
	bar.Close()
	if item.Run != nil {
		item.Run()
	}
}

// openSubmenu opens the submenu of the item picked in the innermost list.
func (bar *Bar) openSubmenu(byKeyboard bool) {
	bar.submenu(byKeyboard)
	bar.place()
}

// Pointer acts on the mouse while a menu is open: hovering picks, a click
// runs, and a press outside the bar and the lists closes them.
func (bar *Bar) Pointer(point stdimage.Point, pressed bool, released bool, modifiers pixframe.Modifiers) {
	if !bar.IsOpen() {
		return
	}
	moved := point != bar.pointer
	bar.pointer = point
	if !moved && !pressed && !released {
		return
	}
	bar.place()
	if title := bar.titleAt(point); title >= 0 {
		if pressed && title == bar.open {
			bar.Close()
		} else if title != bar.open {
			bar.OpenMenu(title, false)
		}
		return
	}
	// Hovering a list closes the submenus beyond it, and picks the item.
	at, item := bar.hover(point)
	if at == none {
		if pressed {
			bar.Close()
		}
		return
	}
	if !item.pickable() {
		bar.pressed = none
		return
	}
	if item.Items != nil && at.level == len(bar.levels)-1 {
		bar.openSubmenu(false)
	}
	if pressed {
		bar.pressed = at
	}
	if released && bar.pressed == at && item.Items == nil {
		bar.choose()
	}
	if released {
		bar.pressed = none
	}
}

// nextItem is the item after from in direction, wrapping round and
// passing separators and items that are off, or -1 when the list has none to pick.
func nextItem(items []Item, from int, direction int) int {
	count := len(items)
	index := from
	if from < 0 && direction < 0 {
		index = count // so the first step back is the last item
	}
	for range count {
		index = ((index+direction)%count + count) % count
		if items[index].pickable() {
			return index
		}
	}
	return -1
}

// geometry -----------------------------------------------------------

// titles are where the menus' names are on the bar.
func (bar *Bar) titles() []stdimage.Rectangle {
	rect := bar.widget.Rect
	x := float64(rect.Min.X) + bar.padding()/2
	var titles []stdimage.Rectangle
	for _, menu := range bar.menus {
		width := text.Advance(label(menu.Name), *bar.face) + 2*bar.padding()
		titles = append(titles, stdimage.Rect(int(x), rect.Min.Y, int(x+width), rect.Max.Y))
		x += width
	}
	return titles
}

// titleAt is the menu whose name is at a point, or -1.
func (bar *Bar) titleAt(point stdimage.Point) int {
	for index, title := range bar.titles() {
		if point.In(title) {
			return index
		}
	}
	return -1
}

// place works out where each list on show is: the menu's under its name,
// each submenu beside the item it opened from, kept inside the window.
func (bar *Bar) place() {
	if !bar.IsOpen() {
		return
	}
	right := bar.widget.Rect.Max.X
	title := bar.titles()[bar.open]
	width, height := bar.listSize(bar.levels[0].items)
	x := max(0, min(float64(title.Min.X), float64(right)-width))
	y := float64(title.Max.Y)
	bar.levels[0].box = stdimage.Rect(int(x), int(y), int(x+width), int(y+height))
	// The bar doesn't know the window's height: submenus go down freely.
	bar.placeSubmenus(stdimage.Rect(0, title.Max.Y, right, math.MaxInt32/2))
}

// widget ------------------------------------------------------------

// GetWidget is part of ebitenui's widget interface.
func (bar *Bar) GetWidget() *widget.Widget { return bar.widget }

// SetLocation is part of ebitenui's widget interface.
func (bar *Bar) SetLocation(rect stdimage.Rectangle) { bar.widget.Rect = rect }

// PreferredSize is part of ebitenui's widget interface: a line high, as
// wide as the layout makes it.
func (bar *Bar) PreferredSize() (int, int) {
	return 0, int(math.Ceil(bar.lineHeight() + 12*bar.scale()))
}

// Validate is part of ebitenui's widget interface.
func (bar *Bar) Validate() {}

// Update is part of ebitenui's widget interface: with every menu closed,
// a press on a name opens its menu.
func (bar *Bar) Update(updateObject *widget.UpdateObject) {
	bar.widget.Update(updateObject)
	if bar.IsOpen() || !inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		return
	}
	if title := bar.titleAt(stdimage.Pt(ebiten.CursorPosition())); title >= 0 {
		bar.OpenMenu(title, false)
	}
}

// Render is part of ebitenui's widget interface: the bar and the menus'
// names, the open one lit, each with its letter underlined.
func (bar *Bar) Render(screen *ebiten.Image) {
	bar.widget.Render(screen)
	theme := bar.kit.Theme
	background, ink, underline := bar.colours()
	fill(screen, bar.widget.Rect, background)
	for index, title := range bar.titles() {
		switch {
		case index == bar.open:
			fill(screen, title, theme.ListSelected)
		case bar.armed && index == bar.lit:
			fill(screen, title, theme.ListFocused)
		}
		name := label(bar.menus[index].Name)
		left := float64(title.Min.X) + bar.padding()
		top := float64(title.Min.Y) + (float64(title.Dy())-bar.lineHeight())/2
		bar.drawText(screen, name, left, top, ink)
		bar.underline(screen, bar.menus[index].Name, left, top, underline)
	}
}

// colours are the bar's background, its names' text, and the line under
// their letters: the theme's, unless the bar has colours of its own. The
// line is the dim text colour on the theme's panel, and the names' own on
// a bar of the app's colour, where dim text may not show.
func (bar *Bar) colours() (background color.Color, ink color.Color, underline color.Color) {
	theme := bar.kit.Theme
	background, ink, underline = theme.HeaderBackground, theme.Text, theme.Dim
	if bar.Background != nil {
		background = bar.Background
	}
	if bar.Text != nil {
		ink, underline = bar.Text, bar.Text
	}
	return background, ink, underline
}

// draw draws the lists on show, outermost first.
func (bar *Bar) draw(screen *ebiten.Image) {
	bar.place()
	bar.drawLists(screen)
}
