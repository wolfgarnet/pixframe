package menu

import (
	stdimage "image"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Popup is a menu opened at a point, as a right click opens one: a list
// of items, with submenus and separators, drawn and picked as the bar's
// menus are. Open, it is an overlay over the window and takes every key
// and click until it closes: an item run, Escape, or a click anywhere
// else, which does nothing more. Make it with NewPopup and register it
// on the window.
type Popup struct {
	lists
	open bool
	// at is the point it opened at, and area what it is kept inside.
	at   stdimage.Point
	area stdimage.Rectangle
}

// NewPopup makes a pop-up menu, closed.
func NewPopup(kit widgets.Kit) *Popup {
	return &Popup{lists: lists{kit: kit, face: kit.TextFace(), pressed: none}}
}

// Register adds the pop-up to the window as an overlay.
func (popup *Popup) Register(window *pixframe.Window) {
	window.AddOverlay(pixframe.Overlay{Open: popup.IsOpen, Update: popup.update, Draw: popup.draw, Cursor: popup.CursorAt})
}

// Open shows items at a point, below and right of it, or above or left
// where area has no room: area is the window's bounds. Separators at the
// ends, or two together, are left out; with no item left it doesn't
// open. Nothing is picked until the mouse or a key picks; byKeyboard
// picks the first item, as a menu opened by a key does.
func (popup *Popup) Open(items []Item, point stdimage.Point, area stdimage.Rectangle, byKeyboard bool) {
	items = tidy(items)
	if len(items) == 0 {
		popup.Close()
		return
	}
	popup.open, popup.at, popup.area = true, point, area
	popup.levels = []level{{items: items, selected: -1}}
	popup.pressed = none
	popup.pointer = point
	if byKeyboard {
		popup.levels[0].selected = nextItem(items, -1, 1)
	}
	popup.place()
}

// tidy is items without separators at their ends or two together.
func tidy(items []Item) []Item {
	var kept []Item
	for _, item := range items {
		if item.Name == "" && (len(kept) == 0 || kept[len(kept)-1].Name == "") {
			continue
		}
		kept = append(kept, item)
	}
	for len(kept) > 0 && kept[len(kept)-1].Name == "" {
		kept = kept[:len(kept)-1]
	}
	return kept
}

// Close closes it.
func (popup *Popup) Close() {
	popup.open = false
	popup.levels = nil
	popup.pressed = none
}

// IsOpen says whether it is open.
func (popup *Popup) IsOpen() bool { return popup.open }

// Items are the items on show at the first level, nil when closed.
func (popup *Popup) Items() []Item {
	if !popup.open {
		return nil
	}
	return popup.levels[0].items
}

// Selected is the name of the item picked in the innermost list, or "".
func (popup *Popup) Selected() string {
	if !popup.open {
		return ""
	}
	innermost := popup.innermost()
	if innermost.selected < 0 {
		return ""
	}
	return label(innermost.items[innermost.selected].Name)
}

// Box is where its first list is, nothing when closed.
func (popup *Popup) Box() stdimage.Rectangle {
	if !popup.open {
		return stdimage.Rectangle{}
	}
	return popup.levels[0].box
}

// place works out where each list is: the first by the point, inside the
// area, each submenu beside the item it opened from.
func (popup *Popup) place() {
	if !popup.open {
		return
	}
	area := popup.area
	width, height := popup.listSize(popup.levels[0].items)
	x, y := float64(popup.at.X), float64(popup.at.Y)
	if x+width > float64(area.Max.X) {
		x -= width
	}
	if y+height > float64(area.Max.Y) {
		y -= height
	}
	x = max(float64(area.Min.X), min(x, float64(area.Max.X)-width))
	y = max(float64(area.Min.Y), min(y, float64(area.Max.Y)-height))
	popup.levels[0].box = stdimage.Rect(int(x), int(y), int(x+width), int(y+height))
	popup.placeSubmenus(area)
}

// update runs while it is open, as the top overlay.
func (popup *Popup) update() {
	popup.place()
	for _, character := range ebiten.AppendInputChars(nil) {
		popup.Typed(character)
		return
	}
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyF10, ebiten.KeyContextMenu, ebiten.KeyArrowUp,
		ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight, ebiten.KeyEnter, ebiten.KeyNumpadEnter} {
		if inpututil.IsKeyJustPressed(key) {
			popup.Key(key, pixframe.HeldModifiers())
			return
		}
	}
	point := stdimage.Pt(ebiten.CursorPosition())
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) || inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonMiddle) {
		popup.Close()
		return
	}
	popup.Pointer(point, inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft), pixframe.HeldModifiers())
}

// Typed runs the item with a letter, or with several, picks the next.
func (popup *Popup) Typed(character rune) {
	if popup.open && popup.pickLetter(unicode.ToLower(character)) {
		popup.choose()
	}
}

// Key acts on a key: ↑ and ↓ pick, → opens a submenu, ← and Escape
// close one or the pop-up, Enter runs the item picked; F10 and the Menu
// key close it.
func (popup *Popup) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if !popup.open {
		return
	}
	innermost := popup.innermost()
	switch key {
	case ebiten.KeyEscape, ebiten.KeyArrowLeft:
		if len(popup.levels) > 1 {
			popup.levels = popup.levels[:len(popup.levels)-1]
			return
		}
		if key == ebiten.KeyEscape {
			popup.Close()
		}
	case ebiten.KeyF10, ebiten.KeyContextMenu:
		popup.Close()
	case ebiten.KeyArrowDown:
		innermost.selected = nextItem(innermost.items, innermost.selected, 1)
	case ebiten.KeyArrowUp:
		innermost.selected = nextItem(innermost.items, innermost.selected, -1)
	case ebiten.KeyArrowRight:
		if innermost.selected >= 0 && innermost.items[innermost.selected].Items != nil {
			popup.submenu(true)
			popup.place()
		}
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		popup.choose()
	}
}

// choose runs the item picked in the innermost list, the pop-up closed
// first, or opens its submenu.
func (popup *Popup) choose() {
	innermost := popup.innermost()
	if innermost.selected < 0 {
		return
	}
	item := innermost.items[innermost.selected]
	if item.Items != nil {
		popup.submenu(true)
		popup.place()
		return
	}
	popup.Close()
	if item.Run != nil {
		item.Run()
	}
}

// Pointer acts on the mouse's left button while it is open: hovering
// picks, a click on an item runs it, and a press anywhere else closes it.
func (popup *Popup) Pointer(point stdimage.Point, pressed bool, released bool, modifiers pixframe.Modifiers) {
	if !popup.open {
		return
	}
	moved := point != popup.pointer
	popup.pointer = point
	if !moved && !pressed && !released {
		return
	}
	popup.place()
	at, item := popup.hover(point)
	if at == none {
		if pressed {
			popup.Close()
		}
		return
	}
	if !item.pickable() {
		popup.pressed = none
		return
	}
	if item.Items != nil && at.level == len(popup.levels)-1 {
		popup.submenu(false)
		popup.place()
	}
	if pressed {
		popup.pressed = at
	}
	if released && popup.pressed == at && item.Items == nil {
		popup.choose()
	}
	if released {
		popup.pressed = none
	}
}

// CursorAt is the hand over an item that can be picked.
func (popup *Popup) CursorAt(point stdimage.Point) pixframe.Cursor {
	if !popup.open {
		return pixframe.CursorDefault
	}
	if at := popup.itemAt(point); at != none && popup.levels[at.level].items[at.item].pickable() {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

// draw draws its lists.
func (popup *Popup) draw(screen *ebiten.Image) {
	popup.place()
	popup.drawLists(screen)
}
