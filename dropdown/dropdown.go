// Package dropdown is a button that opens a list of choices beneath it,
// reading "Side: Any ▼": for a choice from more than a few, where a
// segmented control would not fit. One popup, registered on the window,
// shows the list of the dropdown open and takes the input while it is.
//
// The list works by keyboard and mouse: ↑ ↓, Page Up and Down, Home and
// End move, Enter picks, a letter goes to the next choice starting with
// it, and Escape or a click outside closes it without picking.
package dropdown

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

	"github.com/wolfgarnet/goreview/coreframe"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

// Popup shows the list of whichever dropdown is open. Make it with New,
// register it on the window, and make the dropdowns with it.
type Popup struct {
	// Bounds is the area the list stays in; the window's, as a rule.
	Bounds func() stdimage.Rectangle

	kit     widgets.Kit
	face    *text.Face
	options text.DrawOptions
	open    *Dropdown
	// picked is the row the keys or the mouse are on; top the first row
	// shown.
	picked int
	top    int
	// pointer is where the mouse was last: only a move picks by hovering.
	// pressed is the row a press went down on, -1 for none.
	pointer stdimage.Point
	pressed int
}

// New makes the popup the dropdowns open in.
func New(kit widgets.Kit, face *text.Face) *Popup {
	return &Popup{kit: kit, face: face, pressed: -1}
}

// Register adds the popup to the window as an overlay over those added
// before it.
func (popup *Popup) Register(window *coreframe.Window) {
	if popup.Bounds == nil {
		popup.Bounds = window.Bounds
	}
	window.AddOverlay(coreframe.Overlay{Open: popup.IsOpen, Update: popup.update, Draw: popup.draw, Cursor: popup.CursorAt})
}

// IsOpen says whether a dropdown's list is open.
func (popup *Popup) IsOpen() bool { return popup.open != nil }

// Close closes the list without picking.
func (popup *Popup) Close() {
	popup.open, popup.pressed = nil, -1
}

// Dropdown is a button showing a choice, which opens the list of choices.
type Dropdown struct {
	popup   *Popup
	label   string
	choices []widgets.Choice
	value   string
	onPick  func(value string)
	button  *widget.Button
}

// Dropdown makes a dropdown showing value under label ("" for none),
// calling onPick with the value of a choice picked when that changes the
// choice.
func (popup *Popup) Dropdown(label string, choices []widgets.Choice, value string, onPick func(value string)) *Dropdown {
	theme := popup.kit.Theme
	scale := popup.kit.Scale
	dropdown := &Dropdown{popup: popup, label: label, choices: choices, value: value, onPick: onPick}
	dropdown.button = widget.NewButton(
		widget.ButtonOpts.Image(popup.kit.ToggleImage(false)),
		widget.ButtonOpts.Text(dropdown.text(), popup.face, &widget.ButtonTextColor{Idle: theme.Text, Hover: theme.Text, Pressed: theme.Text, Disabled: theme.Dim}),
		widget.ButtonOpts.TextPosition(widget.TextPositionStart, widget.TextPositionCenter),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(3 * scale), Bottom: int(3 * scale)}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { dropdown.Open() }),
	)
	return dropdown
}

// Button is the dropdown's button, to add where it goes.
func (dropdown *Dropdown) Button() *widget.Button { return dropdown.button }

// Value is the value of the choice shown.
func (dropdown *Dropdown) Value() string { return dropdown.value }

// Open opens the list beneath the button, on the choice shown.
func (dropdown *Dropdown) Open() {
	popup := dropdown.popup
	if len(dropdown.choices) == 0 {
		return
	}
	popup.open, popup.picked, popup.top, popup.pressed = dropdown, max(dropdown.index(dropdown.value), 0), 0, -1
	popup.pointer = stdimage.Pt(ebiten.CursorPosition())
	popup.keepPickedShown()
}

// Pick chooses the choice of value as picking it in the list does,
// telling onPick when the choice changes. A value no choice has is
// ignored.
func (dropdown *Dropdown) Pick(value string) {
	if value == dropdown.value || dropdown.index(value) < 0 {
		return
	}
	dropdown.Show(value)
	if dropdown.onPick != nil {
		dropdown.onPick(value)
	}
}

// Show shows the choice of value without telling onPick: for a choice
// changed some other way. A value no choice has is ignored.
func (dropdown *Dropdown) Show(value string) {
	if dropdown.index(value) < 0 {
		return
	}
	dropdown.value = value
	dropdown.button.SetText(dropdown.text())
}

// SetChoices changes the choices offered, keeping the value shown if a
// choice still has it.
func (dropdown *Dropdown) SetChoices(choices []widgets.Choice) {
	dropdown.choices = choices
	if dropdown.popup.open == dropdown {
		dropdown.popup.Close()
	}
	dropdown.button.SetText(dropdown.text())
}

// SetTooltip sets what hovering the dropdown says.
func (dropdown *Dropdown) SetTooltip(label string) {
	dropdown.button.GetWidget().ToolTips = []*widget.ToolTip{dropdown.popup.kit.Tooltip(dropdown.popup.face, label)}
}

// text is what the button reads: the label, the choice shown and the
// arrow that says it opens a list.
func (dropdown *Dropdown) text() string {
	shown := dropdown.value
	if index := dropdown.index(dropdown.value); index >= 0 {
		shown = dropdown.choices[index].Label
	}
	if dropdown.label != "" {
		shown = dropdown.label + ": " + shown
	}
	return shown + " ▼"
}

// index is the place of the choice of value, -1 for none.
func (dropdown *Dropdown) index(value string) int {
	for index, choice := range dropdown.choices {
		if choice.Value == value {
			return index
		}
	}
	return -1
}

func (popup *Popup) update() {
	modifiers := coreframe.HeldModifiers()
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyPageUp,
		ebiten.KeyPageDown, ebiten.KeyHome, ebiten.KeyEnd, ebiten.KeyEnter, ebiten.KeyNumpadEnter} {
		if inpututil.IsKeyJustPressed(key) {
			popup.Key(key, modifiers)
			return
		}
	}
	for _, character := range ebiten.AppendInputChars(nil) {
		popup.Typed(character)
	}
	if _, wheel := ebiten.Wheel(); wheel != 0 && popup.IsOpen() {
		popup.top = max(0, min(popup.top-int(math.Copysign(math.Ceil(math.Abs(wheel)), wheel)), len(popup.open.choices)-popup.rows()))
	}
	popup.Pointer(stdimage.Pt(ebiten.CursorPosition()),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft),
		modifiers)
}

// Key acts on a key in the open list: Escape closes it, the arrows, pages,
// Home and End move, Enter picks.
func (popup *Popup) Key(key ebiten.Key, modifiers coreframe.Modifiers) {
	if !popup.IsOpen() || modifiers.Control {
		return
	}
	count := len(popup.open.choices)
	switch key {
	case ebiten.KeyEscape:
		popup.Close()
		return
	case ebiten.KeyArrowDown:
		popup.picked = min(popup.picked+1, count-1)
	case ebiten.KeyArrowUp:
		popup.picked = max(popup.picked-1, 0)
	case ebiten.KeyPageDown:
		popup.picked = min(popup.picked+popup.rows(), count-1)
	case ebiten.KeyPageUp:
		popup.picked = max(popup.picked-popup.rows(), 0)
	case ebiten.KeyHome:
		popup.picked = 0
	case ebiten.KeyEnd:
		popup.picked = count - 1
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		popup.choose(popup.picked)
		return
	}
	popup.keepPickedShown()
}

// Typed goes to the next choice after the one picked whose label starts
// with the character typed, wrapping round.
func (popup *Popup) Typed(character rune) {
	if !popup.IsOpen() {
		return
	}
	choices := popup.open.choices
	for step := 1; step <= len(choices); step++ {
		index := (popup.picked + step) % len(choices)
		first := []rune(strings.TrimSpace(choices[index].Label))
		if len(first) > 0 && unicode.ToLower(first[0]) == unicode.ToLower(character) {
			popup.picked = index
			popup.keepPickedShown()
			return
		}
	}
}

// Pointer acts on the mouse: moving over a row picks it, a press and
// release on a row chooses it, and a press outside the list closes it.
// The modifiers change nothing yet; every part takes them alike.
func (popup *Popup) Pointer(point stdimage.Point, pressed bool, released bool, modifiers coreframe.Modifiers) {
	if !popup.IsOpen() {
		return
	}
	row := popup.rowAt(point)
	if point != popup.pointer && row >= 0 {
		popup.picked = row
	}
	popup.pointer = point
	switch {
	case pressed && !point.In(popup.box()):
		popup.Close()
	case pressed:
		popup.pressed = row
	case released:
		if row >= 0 && row == popup.pressed {
			popup.choose(row)
			return
		}
		popup.pressed = -1
	}
}

// CursorAt is the hand over a choice in the open list.
func (popup *Popup) CursorAt(point stdimage.Point) coreframe.Cursor {
	if popup.IsOpen() && popup.rowAt(point) >= 0 {
		return coreframe.CursorPointer
	}
	return coreframe.CursorDefault
}

// choose picks a row's choice and closes the list.
func (popup *Popup) choose(row int) {
	dropdown := popup.open
	popup.Close()
	if row >= 0 && row < len(dropdown.choices) {
		dropdown.Pick(dropdown.choices[row].Value)
	}
}

func (popup *Popup) keepPickedShown() {
	rows := popup.rows()
	if popup.picked < popup.top {
		popup.top = popup.picked
	}
	if popup.picked >= popup.top+rows {
		popup.top = popup.picked - rows + 1
	}
	popup.top = max(0, min(popup.top, len(popup.open.choices)-rows))
}

func (popup *Popup) scale() float64 { return popup.kit.Scale }

func (popup *Popup) lineHeight() float64 {
	metrics := (*popup.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

func (popup *Popup) rowHeight() float64 { return math.Ceil(popup.lineHeight() * 1.5) }

func (popup *Popup) padding() float64 { return 10 * popup.scale() }

// markWidth is the room before a label for the mark of the choice shown.
func (popup *Popup) markWidth() float64 { return text.Advance("√ ", *popup.face) }

// place is where the list opens: beneath the button, or above it when
// more of it fits there, as wide as the button or its longest choice, and
// as tall as fits.
func (popup *Popup) place() (stdimage.Rectangle, int) {
	dropdown := popup.open
	button := dropdown.button.GetWidget().Rect
	bounds := popup.Bounds()
	width := float64(button.Dx())
	for _, choice := range dropdown.choices {
		width = max(width, popup.markWidth()+text.Advance(choice.Label, *popup.face)+2*popup.padding())
	}
	width = min(width, float64(bounds.Dx()))
	row := popup.rowHeight()
	below := int(float64(bounds.Max.Y-button.Max.Y) / row)
	above := int(float64(button.Min.Y-bounds.Min.Y) / row)
	count := len(dropdown.choices)
	left := max(bounds.Min.X, min(button.Min.X, bounds.Max.X-int(width)))
	if below >= min(count, 3) || below >= above {
		rows := max(1, min(count, below))
		return stdimage.Rect(left, button.Max.Y, left+int(width), button.Max.Y+int(float64(rows)*row)), rows
	}
	rows := max(1, min(count, above))
	return stdimage.Rect(left, button.Min.Y-int(float64(rows)*row), left+int(width), button.Min.Y), rows
}

func (popup *Popup) box() stdimage.Rectangle {
	box, _ := popup.place()
	return box
}

func (popup *Popup) rows() int {
	_, rows := popup.place()
	return rows
}

// rowAt is the choice under a point, -1 for none.
func (popup *Popup) rowAt(point stdimage.Point) int {
	box, rows := popup.place()
	if !point.In(box) {
		return -1
	}
	row := popup.top + int(float64(point.Y-box.Min.Y)/popup.rowHeight())
	if row >= popup.top+rows || row >= len(popup.open.choices) {
		return -1
	}
	return row
}

func (popup *Popup) draw(screen *ebiten.Image) {
	if !popup.IsOpen() {
		return
	}
	theme := popup.kit.Theme
	box, rows := popup.place()
	border := int(max(1, math.Round(popup.scale())))
	fill(screen, box.Inset(-border), theme.Border)
	fill(screen, box, theme.Raised)
	dropdown := popup.open
	for row := popup.top; row < popup.top+rows && row < len(dropdown.choices); row++ {
		top := float64(box.Min.Y) + float64(row-popup.top)*popup.rowHeight()
		if row == popup.picked {
			fill(screen, stdimage.Rect(box.Min.X, int(top), box.Max.X, int(top+popup.rowHeight())), theme.ListSelected)
		}
		textTop := top + (popup.rowHeight()-popup.lineHeight())/2
		left := float64(box.Min.X) + popup.padding()
		if dropdown.choices[row].Value == dropdown.value {
			popup.drawText(screen, "√", left, textTop, theme.Accent)
		}
		popup.drawText(screen, dropdown.choices[row].Label, left+popup.markWidth(), textTop, theme.Text)
	}
	if len(dropdown.choices) > rows {
		// A bar along the right edge says how much of the list shows.
		height := float64(box.Dy()) * float64(rows) / float64(len(dropdown.choices))
		offset := float64(box.Dy()) * float64(popup.top) / float64(len(dropdown.choices))
		width := float32(3 * popup.scale())
		vector.FillRect(screen, float32(box.Max.X)-width-1, float32(float64(box.Min.Y)+offset), width, float32(height), theme.Dim, false)
	}
}

func (popup *Popup) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	options := &popup.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *popup.face, options)
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
