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
	"github.com/hajimehoshi/ebiten/v2/vector"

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
}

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
	kit    widgets.Kit
	face   *text.Face
	menus  []Menu
	// open is the menu open, -1 for none; levels are its list and the
	// submenus opened from it, outermost first.
	open   int
	levels []level
	// pressed is the item the mouse went down on, so a click is a press
	// and release on the same item; -1 levels for none.
	pressed place
	// pointer is where the mouse was last: only a move picks by hovering,
	// so a mouse at rest doesn't undo what the keys picked.
	pointer stdimage.Point
	// armed is the bar lit by a tap of Alt, lit the menu lit on it.
	armed   bool
	lit     int
	alt     altTap
	options text.DrawOptions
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

// level is a list of items on show: the open menu's, or a submenu's.
type level struct {
	items []Item
	// selected is the item picked, -1 for none.
	selected int
	// box is where the list is drawn, set when its place is worked out.
	box stdimage.Rectangle
}

// place is an item of a level.
type place struct {
	level int
	item  int
}

// none is no place.
var none = place{level: -1, item: -1}

// New makes the bar, its menus closed.
func New(kit widgets.Kit, menus []Menu) *Bar {
	face := kit.TextFace()
	return &Bar{widget: widget.NewWidget(), kit: kit, face: face, menus: menus, open: -1, pressed: none}
}

// Register adds the bar's open menu to the window as an overlay, and its
// keys as an opener.
func (bar *Bar) Register(window *pixframe.Window) {
	window.AddOverlay(pixframe.Overlay{Open: bar.takesInput, Update: bar.update, Draw: bar.draw, Cursor: bar.CursorAt})
	window.AddOpener(bar.watchKeys)
	window.AddCursor(bar.CursorAt)
}

// CursorAt is the hand over a menu's name and over an item, separators
// left out.
func (bar *Bar) CursorAt(point stdimage.Point) pixframe.Cursor {
	if bar.titleAt(point) >= 0 {
		return pixframe.CursorPointer
	}
	if at := bar.itemAt(point); at != none && bar.levels[at.level].items[at.item].Name != "" {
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
// submenu's by its name and theirs, "Theme: Dark"; separators left out.
func Actions(menus []Menu) []pixframe.Action {
	var actions []pixframe.Action
	var walk func(prefix string, items []Item)
	walk = func(prefix string, items []Item) {
		for _, item := range items {
			switch {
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

// label is a name as shown, without its &.
func label(name string) string {
	return strings.Replace(name, "&", "", 1)
}

// watchKeys opens a menu on Alt and its letter, or the first on F10,
// while the window takes input. Alt and a letter waits while a box takes
// the keys, where it may type a character.
func (bar *Bar) watchKeys(typing bool) {
	alt := ebiten.IsKeyPressed(ebiten.KeyAlt)
	tapped := bar.alt.update(alt, otherInput())
	if inpututil.IsKeyJustPressed(ebiten.KeyF10) {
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
	innermost := &bar.levels[len(bar.levels)-1]
	var matching []int
	for index, item := range innermost.items {
		if item.Name != "" && Letter(item.Name) == letter {
			matching = append(matching, index)
		}
	}
	switch len(matching) {
	case 0:
	case 1:
		innermost.selected = matching[0]
		bar.choose()
	default:
		next := matching[0]
		for _, index := range matching {
			if index > innermost.selected {
				next = index
				break
			}
		}
		innermost.selected = next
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
	innermost := bar.levels[len(bar.levels)-1]
	sub := level{items: innermost.items[innermost.selected].Items, selected: -1}
	if byKeyboard {
		sub.selected = nextItem(sub.items, -1, 1)
	}
	bar.levels = append(bar.levels, sub)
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
	at := bar.itemAt(point)
	if at == none {
		if pressed {
			bar.Close()
		}
		return
	}
	// Hovering a list closes the submenus beyond it, and picks the item.
	if at.level < len(bar.levels)-1 && bar.levels[at.level].selected != at.item {
		bar.levels = bar.levels[:at.level+1]
	}
	current := &bar.levels[at.level]
	item := current.items[at.item]
	if item.Name == "" {
		return // a separator
	}
	current.selected = at.item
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
// passing separators, or -1 when the list has none to pick.
func nextItem(items []Item, from int, direction int) int {
	count := len(items)
	index := from
	if from < 0 && direction < 0 {
		index = count // so the first step back is the last item
	}
	for range count {
		index = ((index+direction)%count + count) % count
		if items[index].Name != "" {
			return index
		}
	}
	return -1
}

// geometry -----------------------------------------------------------

func (bar *Bar) scale() float64 { return bar.kit.Factor() }

// lineHeight is the height of a line of text.
func (bar *Bar) lineHeight() float64 {
	metrics := (*bar.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

// padding is the room either side of a title, and round a list's text.
func (bar *Bar) padding() float64 { return 10 * bar.scale() }

// rowHeight is an item's height; a separator is half that.
func (bar *Bar) rowHeight() float64 { return math.Ceil(bar.lineHeight() * 1.5) }

func (bar *Bar) separatorHeight() float64 { return math.Ceil(bar.rowHeight() / 2) }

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

// listSize is a list's width and height.
func (bar *Bar) listSize(items []Item) (float64, float64) {
	nameWidth, keyWidth := 0.0, 0.0
	height := 0.0
	for _, item := range items {
		if item.Name == "" {
			height += bar.separatorHeight()
			continue
		}
		height += bar.rowHeight()
		nameWidth = max(nameWidth, text.Advance(label(item.Name), *bar.face))
		side := item.Key
		if item.Items != nil {
			side = "►"
		}
		keyWidth = max(keyWidth, text.Advance(side, *bar.face))
	}
	gap := 0.0
	if keyWidth > 0 {
		gap = 3 * bar.padding()
	}
	return nameWidth + gap + keyWidth + 2*bar.padding(), height
}

// place works out where each list on show is: the menu's under its name,
// each submenu beside the item it opened from, kept inside the window.
func (bar *Bar) place() {
	if !bar.IsOpen() {
		return
	}
	right := float64(bar.widget.Rect.Max.X)
	title := bar.titles()[bar.open]
	x, y := float64(title.Min.X), float64(title.Max.Y)
	for depth := range bar.levels {
		current := &bar.levels[depth]
		width, height := bar.listSize(current.items)
		if depth > 0 {
			parent := bar.levels[depth-1]
			x = float64(parent.box.Max.X)
			y = float64(parent.box.Min.Y) + bar.itemTop(parent.items, parent.selected)
			if x+width > right {
				x = float64(parent.box.Min.X) - width // no room on the right
			}
		}
		x = max(0, min(x, right-width))
		current.box = stdimage.Rect(int(x), int(y), int(x+width), int(y+height))
	}
}

// itemTop is how far down its list an item starts.
func (bar *Bar) itemTop(items []Item, index int) float64 {
	top := 0.0
	for _, item := range items[:max(0, index)] {
		if item.Name == "" {
			top += bar.separatorHeight()
		} else {
			top += bar.rowHeight()
		}
	}
	return top
}

// itemAt is the item at a point in the lists on show, innermost first, or
// none.
func (bar *Bar) itemAt(point stdimage.Point) place {
	for depth := len(bar.levels) - 1; depth >= 0; depth-- {
		current := bar.levels[depth]
		if !point.In(current.box) {
			continue
		}
		offset := float64(point.Y - current.box.Min.Y)
		for index, item := range current.items {
			height := bar.rowHeight()
			if item.Name == "" {
				height = bar.separatorHeight()
			}
			if offset < height {
				return place{level: depth, item: index}
			}
			offset -= height
		}
	}
	return none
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

// underline draws a line under the letter a menu or item is picked by.
func (bar *Bar) underline(screen *ebiten.Image, name string, left float64, top float64, colour color.Color) {
	shown := label(name)
	at := strings.IndexRune(name, '&')
	if at < 0 {
		at = 0
	}
	if at >= len(shown) {
		return
	}
	before := text.Advance(shown[:at], *bar.face)
	letter := string([]rune(shown[at:])[0])
	width := text.Advance(letter, *bar.face)
	thickness := max(1, math.Round(bar.scale()))
	y := top + bar.lineHeight()
	vector.FillRect(screen, float32(left+before), float32(y), float32(width), float32(thickness), colour, false)
}

// draw draws the lists on show, outermost first.
func (bar *Bar) draw(screen *ebiten.Image) {
	bar.place()
	theme := bar.kit.Theme
	border := float64(max(1, math.Round(bar.scale())))
	for _, current := range bar.levels {
		box := current.box
		fill(screen, box.Inset(-int(border)), theme.Border)
		fill(screen, box, theme.Raised)
		top := float64(box.Min.Y)
		for index, item := range current.items {
			if item.Name == "" {
				middle := top + bar.separatorHeight()/2
				vector.FillRect(screen, float32(box.Min.X)+float32(bar.padding()/2), float32(middle), float32(box.Dx())-float32(bar.padding()), float32(border), theme.Border, false)
				top += bar.separatorHeight()
				continue
			}
			if index == current.selected {
				fill(screen, stdimage.Rect(box.Min.X, int(top), box.Max.X, int(top+bar.rowHeight())), theme.ListSelected)
			}
			textTop := top + (bar.rowHeight()-bar.lineHeight())/2
			bar.drawText(screen, label(item.Name), float64(box.Min.X)+bar.padding(), textTop, theme.Text)
			bar.underline(screen, item.Name, float64(box.Min.X)+bar.padding(), textTop, theme.Dim)
			side := item.Key
			if item.Items != nil {
				side = "►"
			}
			if side != "" {
				width := text.Advance(side, *bar.face)
				bar.drawText(screen, side, float64(box.Max.X)-bar.padding()-width, textTop, theme.Dim)
			}
			top += bar.rowHeight()
		}
	}
}

func (bar *Bar) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	options := &bar.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *bar.face, options)
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
