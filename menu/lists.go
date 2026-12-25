package menu

import (
	stdimage "image"
	"image/color"
	"math"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/widgets"
)

// lists are lists of items on show, a submenu's beside the item it opened
// from: the bar's open menu, or a pop-up. They are sized, placed, drawn
// and picked in alike.
type lists struct {
	kit  widgets.Kit
	face *text.Face
	// levels are the lists on show, outermost first.
	levels []level
	// pressed is the item the mouse went down on, so a click is a press
	// and release on the same item; -1 levels for none.
	pressed place
	// pointer is where the mouse was last: only a move picks by hovering,
	// so a mouse at rest doesn't undo what the keys picked.
	pointer stdimage.Point
	options text.DrawOptions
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

// innermost is the list opened last.
func (lists *lists) innermost() *level { return &lists.levels[len(lists.levels)-1] }

// pickLetter picks the innermost list's item with a letter, or with
// several, the next of them; it says whether it was the only one, to
// run.
func (lists *lists) pickLetter(letter rune) bool {
	innermost := lists.innermost()
	var matching []int
	for index, item := range innermost.items {
		if item.pickable() && Letter(item.Name) == letter {
			matching = append(matching, index)
		}
	}
	switch len(matching) {
	case 0:
		return false
	case 1:
		innermost.selected = matching[0]
		return true
	}
	next := matching[0]
	for _, index := range matching {
		if index > innermost.selected {
			next = index
			break
		}
	}
	innermost.selected = next
	return false
}

// submenu shows the submenu of the item picked in the innermost list;
// byKeyboard picks its first item.
func (lists *lists) submenu(byKeyboard bool) {
	innermost := lists.innermost()
	sub := level{items: innermost.items[innermost.selected].Items, selected: -1}
	if byKeyboard {
		sub.selected = nextItem(sub.items, -1, 1)
	}
	lists.levels = append(lists.levels, sub)
}

// hover picks the item at a point, closing the submenus beyond its list:
// the item and its place, or none.
func (lists *lists) hover(point stdimage.Point) (place, Item) {
	at := lists.itemAt(point)
	if at == none {
		return none, Item{}
	}
	if at.level < len(lists.levels)-1 && lists.levels[at.level].selected != at.item {
		lists.levels = lists.levels[:at.level+1]
	}
	current := &lists.levels[at.level]
	item := current.items[at.item]
	switch {
	case item.pickable():
		current.selected = at.item
	case item.Off:
		current.selected = -1 // the mouse is on it, and nothing is picked
	}
	return at, item
}

// placeSubmenus places each submenu beside the item it opened from,
// inside area: on the left of its list where there is no room on the
// right, and up where there is none below.
func (lists *lists) placeSubmenus(area stdimage.Rectangle) {
	for depth := 1; depth < len(lists.levels); depth++ {
		current := &lists.levels[depth]
		parent := lists.levels[depth-1]
		width, height := lists.listSize(current.items)
		x := float64(parent.box.Max.X)
		y := float64(parent.box.Min.Y) + lists.itemTop(parent.items, parent.selected)
		if x+width > float64(area.Max.X) {
			x = float64(parent.box.Min.X) - width // no room on the right
		}
		x = max(float64(area.Min.X), min(x, float64(area.Max.X)-width))
		y = max(float64(area.Min.Y), min(y, float64(area.Max.Y)-height))
		current.box = stdimage.Rect(int(x), int(y), int(x+width), int(y+height))
	}
}

// geometry -----------------------------------------------------------

func (lists *lists) scale() float64 { return lists.kit.Factor() }

// lineHeight is the height of a line of text.
func (lists *lists) lineHeight() float64 {
	metrics := (*lists.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

// padding is the room either side of a title, and round a list's text.
func (lists *lists) padding() float64 { return 10 * lists.scale() }

// rowHeight is an item's height; a separator is half that.
func (lists *lists) rowHeight() float64 { return math.Ceil(lists.lineHeight() * 1.5) }

func (lists *lists) separatorHeight() float64 { return math.Ceil(lists.rowHeight() / 2) }

// listSize is a list's width and height.
func (lists *lists) listSize(items []Item) (float64, float64) {
	nameWidth, keyWidth := 0.0, 0.0
	height := 0.0
	for _, item := range items {
		if item.Name == "" {
			height += lists.separatorHeight()
			continue
		}
		height += lists.rowHeight()
		nameWidth = max(nameWidth, text.Advance(label(item.Name), *lists.face))
		side := item.Key
		if item.Items != nil {
			side = "►"
		}
		keyWidth = max(keyWidth, text.Advance(side, *lists.face))
	}
	gap := 0.0
	if keyWidth > 0 {
		gap = 3 * lists.padding()
	}
	return nameWidth + gap + keyWidth + 2*lists.padding(), height
}

// itemTop is how far down its list an item starts.
func (lists *lists) itemTop(items []Item, index int) float64 {
	top := 0.0
	for _, item := range items[:max(0, index)] {
		if item.Name == "" {
			top += lists.separatorHeight()
		} else {
			top += lists.rowHeight()
		}
	}
	return top
}

// itemAt is the item at a point in the lists on show, innermost first, or
// none.
func (lists *lists) itemAt(point stdimage.Point) place {
	for depth := len(lists.levels) - 1; depth >= 0; depth-- {
		current := lists.levels[depth]
		if !point.In(current.box) {
			continue
		}
		offset := float64(point.Y - current.box.Min.Y)
		for index, item := range current.items {
			height := lists.rowHeight()
			if item.Name == "" {
				height = lists.separatorHeight()
			}
			if offset < height {
				return place{level: depth, item: index}
			}
			offset -= height
		}
	}
	return none
}

// underline draws a line under the letter a menu or item is picked by.
func (lists *lists) underline(screen *ebiten.Image, name string, left float64, top float64, colour color.Color) {
	shown := label(name)
	at := strings.IndexRune(name, '&')
	if at < 0 {
		at = 0
	}
	if at >= len(shown) {
		return
	}
	before := text.Advance(shown[:at], *lists.face)
	letter := string([]rune(shown[at:])[0])
	width := text.Advance(letter, *lists.face)
	thickness := max(1, math.Round(lists.scale()))
	y := top + lists.lineHeight()
	vector.FillRect(screen, float32(left+before), float32(y), float32(width), float32(thickness), colour, false)
}

func (lists *lists) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	options := &lists.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *lists.face, options)
}

// drawLists draws the lists on show, outermost first, where they were
// placed.
func (lists *lists) drawLists(screen *ebiten.Image) {
	theme := lists.kit.Theme
	border := float64(max(1, math.Round(lists.scale())))
	for _, current := range lists.levels {
		box := current.box
		fill(screen, box.Inset(-int(border)), theme.Border)
		fill(screen, box, theme.Raised)
		top := float64(box.Min.Y)
		for index, item := range current.items {
			if item.Name == "" {
				middle := top + lists.separatorHeight()/2
				vector.FillRect(screen, float32(box.Min.X)+float32(lists.padding()/2), float32(middle), float32(box.Dx())-float32(lists.padding()), float32(border), theme.Border, false)
				top += lists.separatorHeight()
				continue
			}
			if index == current.selected {
				fill(screen, stdimage.Rect(box.Min.X, int(top), box.Max.X, int(top+lists.rowHeight())), theme.ListSelected)
			}
			textTop := top + (lists.rowHeight()-lists.lineHeight())/2
			if item.Off {
				lists.drawText(screen, label(item.Name), float64(box.Min.X)+lists.padding(), textTop, theme.Dim)
			} else {
				lists.drawText(screen, label(item.Name), float64(box.Min.X)+lists.padding(), textTop, theme.Text)
				lists.underline(screen, item.Name, float64(box.Min.X)+lists.padding(), textTop, theme.Dim)
			}
			side := item.Key
			if item.Items != nil {
				side = "►"
			}
			if side != "" {
				width := text.Advance(side, *lists.face)
				lists.drawText(screen, side, float64(box.Max.X)-lists.padding()-width, textTop, theme.Dim)
			}
			top += lists.rowHeight()
		}
	}
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}

// label is a name as shown, without its &.
func label(name string) string {
	return strings.Replace(name, "&", "", 1)
}
