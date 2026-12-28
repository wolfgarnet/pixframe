// Package detail shows what a link points to in a modal over the window:
// a title, and label and value pairs in sections. A value can be a link of
// its own, which opens another modal on top, and Escape closes the top one,
// so following links and coming back needs no pages.
//
// The framework never sees the app's data. A link names what it points to
// by kind and ID; the app is asked to open it, finds what to show, perhaps
// in the background, and shows it with Show.
package detail

import (
	stdimage "image"
	"image/color"
	"math"
	"strings"

	"github.com/ebitenui/ebitenui/image"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/notice"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Link names what a value points to: its kind, such as "employee", and
// its ID.
type Link struct {
	Kind string
	ID   string
}

// Field is a label and its value. With Link set, the value is a link.
// Out, when set, is what is copied instead of Value, so a value can be
// read in full on screen and leave masked. With Copy set, a copy icon
// follows the value, and a click on it copies the field, as Ctrl+C does.
type Field struct {
	Label string
	Value string
	Link  *Link
	Out   string
	Copy  bool
	// Tip, when set, says what the field is, as a tooltip while the mouse
	// rests on its label in a table's open row.
	Tip string
	// Badge, when set, is drawn in front of Value in the theme's badge
	// colour, as tags. It is only drawn: the field copies as its value.
	Badge string
}

// Shown is the field's value as drawn: its badge, if any, then its value.
func (field Field) Shown() string {
	if field.Badge == "" {
		return field.Value
	}
	return field.Badge + " " + field.Value
}

// OutValue is the value the field is copied as.
func (field Field) OutValue() string {
	if field.Out != "" {
		return field.Out
	}
	return field.Value
}

// Section is a group of fields under a heading; the first may have none.
type Section struct {
	Name   string
	Fields []Field
}

// Detail is what a modal shows.
type Detail struct {
	Title    string
	Sections []Section
}

// Stack is the modals on show, the top one taking the input. Make it with
// New and register it on the window.
type Stack struct {
	// OnLink asks the app to open a link: it shows what the link points
	// to with Show, now or once it has it.
	OnLink func(link Link)
	// Bounds is the area modals are placed in; the window's, as a rule.
	Bounds func() stdimage.Rectangle

	kit     widgets.Kit
	face    *text.Face
	window  *pixframe.Window
	modals  []*modal
	options text.DrawOptions
	// pointer is where the mouse was last: only a move picks by hovering.
	pointer stdimage.Point
	// pressed is the field the mouse went down on, -1 for none, and
	// pressedCopy whether it went down on the field's copy icon.
	pressed     int
	pressedCopy bool
	// looks are the rounded box and title bar, made in the colours they
	// were made with, again when the theme's change.
	looks looks
}

// looks are a modal's rounded images and the colours they were made in.
type looks struct {
	colours [3]color.NRGBA
	scale   float64
	border  *image.NineSlice
	panel   *image.NineSlice
	title   *image.NineSlice
}

// modal is a detail on show.
type modal struct {
	detail Detail
	// lines are the detail laid out at the width the modal had when last
	// drawn, and fields each field's first line.
	lines  []line
	fields []int
	// picked is the field picked, -1 for none; top the first line shown.
	picked int
	top    int
	box    stdimage.Rectangle
}

// line is a line of a modal.
type line struct {
	label string
	// badge is the field's badge, its space included, on its first line;
	// value is the rest of the line.
	badge string
	value string
	// field is the field the line belongs to, -1 for a title, heading or
	// gap.
	field   int
	heading bool
}

// New makes an empty stack.
func New(kit widgets.Kit) *Stack {
	face := kit.TextFace()
	return &Stack{kit: kit, face: face, pressed: -1}
}

// Register adds the stack to the window as an overlay over those added
// before it, placed in the window's bounds.
func (stack *Stack) Register(window *pixframe.Window) {
	if stack.Bounds == nil {
		stack.Bounds = window.Bounds
	}
	stack.window = window
	window.AddOverlay(pixframe.Overlay{Open: stack.IsOpen, Update: stack.update, Draw: stack.draw, Cursor: stack.CursorAt})
}

// CursorAt is the hand over a link in the top modal.
func (stack *Stack) CursorAt(point stdimage.Point) pixframe.Cursor {
	if !stack.IsOpen() {
		return pixframe.CursorDefault
	}
	top := stack.modals[len(stack.modals)-1]
	stack.layOut(top)
	if stack.copyAt(top, point) >= 0 {
		return pixframe.CursorPointer
	}
	field := stack.fieldAt(top, point)
	if all := fields(top.detail); field >= 0 && all[field].Link != nil {
		return pixframe.CursorPointer
	}
	return pixframe.CursorDefault
}

// Show puts a detail on top of the modals on show, its first link picked.
func (stack *Stack) Show(detail Detail) {
	shown := &modal{detail: detail, picked: -1}
	for index, field := range fields(detail) {
		if field.Link != nil {
			shown.picked = index
			break
		}
	}
	stack.modals = append(stack.modals, shown)
	stack.pressed = -1
}

// IsOpen says whether a modal is on show.
func (stack *Stack) IsOpen() bool {
	return len(stack.modals) > 0
}

// Depth is how many modals are on show.
func (stack *Stack) Depth() int {
	return len(stack.modals)
}

// Title is the top modal's title, or "".
func (stack *Stack) Title() string {
	if !stack.IsOpen() {
		return ""
	}
	return stack.modals[len(stack.modals)-1].detail.Title
}

// Picked is the field picked in the top modal, or false.
func (stack *Stack) Picked() (Field, bool) {
	if !stack.IsOpen() {
		return Field{}, false
	}
	top := stack.modals[len(stack.modals)-1]
	all := fields(top.detail)
	if top.picked < 0 || top.picked >= len(all) {
		return Field{}, false
	}
	return all[top.picked], true
}

// Close closes the top modal, back to the one under it.
func (stack *Stack) Close() {
	if stack.IsOpen() {
		stack.modals = stack.modals[:len(stack.modals)-1]
	}
	stack.pressed = -1
}

// CloseAll closes every modal.
func (stack *Stack) CloseAll() {
	stack.modals = nil
	stack.pressed = -1
}

// fields are a detail's fields in order, across its sections.
func fields(detail Detail) []Field {
	var all []Field
	for _, section := range detail.Sections {
		all = append(all, section.Fields...)
	}
	return all
}

// update runs while the stack is the top overlay.
func (stack *Stack) update() {
	modifiers := pixframe.HeldModifiers()
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyC, ebiten.KeyArrowUp, ebiten.KeyArrowDown,
		ebiten.KeyPageUp, ebiten.KeyPageDown, ebiten.KeyEnter, ebiten.KeyNumpadEnter} {
		if inpututil.IsKeyJustPressed(key) {
			stack.Key(key, modifiers)
			return
		}
	}
	if _, wheel := ebiten.Wheel(); wheel != 0 {
		stack.scroll(-int(math.Copysign(math.Ceil(math.Abs(wheel)), wheel)))
	}
	stack.Pointer(stdimage.Pt(ebiten.CursorPosition()),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft),
		inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft),
		modifiers)
}

// Key acts on a key in the top modal: Escape closes it, the arrows pick a
// field, Enter opens the field's link, Page Up and Down scroll, and
// Ctrl+C copies the field's value.
func (stack *Stack) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if !stack.IsOpen() {
		return
	}
	if modifiers.Control {
		if key == ebiten.KeyC {
			stack.Copy()
		}
		return
	}
	top := stack.modals[len(stack.modals)-1]
	count := len(fields(top.detail))
	switch key {
	case ebiten.KeyEscape:
		stack.Close()
	case ebiten.KeyArrowDown:
		if count > 0 {
			top.picked = min(top.picked+1, count-1)
			stack.keepPickedShown(top)
		}
	case ebiten.KeyArrowUp:
		if count > 0 {
			top.picked = max(top.picked-1, 0)
			stack.keepPickedShown(top)
		}
	case ebiten.KeyPageDown:
		stack.scroll(stack.rows(top))
	case ebiten.KeyPageUp:
		stack.scroll(-stack.rows(top))
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		stack.follow(top.picked)
	}
}

// Copy copies the picked field's value to the kit's clipboard, and says
// so, as Ctrl+C does.
func (stack *Stack) Copy() {
	field, ok := stack.Picked()
	if !ok {
		return
	}
	var notices *notice.Board
	if stack.window != nil {
		notices = &stack.window.Notices
	}
	stack.kit.Copy(field.OutValue(), notices)
}

// follow asks the app to open a field's link, if it has one.
func (stack *Stack) follow(index int) {
	top := stack.modals[len(stack.modals)-1]
	all := fields(top.detail)
	if index < 0 || index >= len(all) || all[index].Link == nil || stack.OnLink == nil {
		return
	}
	stack.OnLink(*all[index].Link)
}

// Pointer acts on the mouse: hovering a field picks it, a press and
// release on a link opens it, on a copy icon copies its field, and a press
// outside the top modal closes it.
// The modifiers change nothing yet; every part takes them alike.
func (stack *Stack) Pointer(point stdimage.Point, pressed bool, released bool, modifiers pixframe.Modifiers) {
	if !stack.IsOpen() {
		return
	}
	moved := point != stack.pointer
	stack.pointer = point
	top := stack.modals[len(stack.modals)-1]
	stack.layOut(top)
	if pressed && !point.In(top.box) {
		stack.Close()
		return
	}
	field := stack.fieldAt(top, point)
	if field >= 0 && moved {
		top.picked = field
	}
	copied := stack.copyAt(top, point)
	if pressed {
		stack.pressed, stack.pressedCopy = field, copied >= 0
	}
	if released {
		switch {
		case stack.pressedCopy && copied >= 0 && copied == stack.pressed:
			top.picked = copied
			stack.Copy()
		case !stack.pressedCopy && field >= 0 && field == stack.pressed:
			top.picked = field
			stack.follow(field)
		}
		stack.pressed, stack.pressedCopy = -1, false
	}
}

// copyBox is where a field's copy icon is in a modal, after the first
// line of its value, or empty when the field has none or it is scrolled
// out of sight.
func (stack *Stack) copyBox(shown *modal, field int) stdimage.Rectangle {
	all := fields(shown.detail)
	if field < 0 || field >= len(all) || field >= len(shown.fields) || !all[field].Copy {
		return stdimage.Rectangle{}
	}
	at := shown.fields[field]
	row := at - shown.top
	if row < 0 || row >= stack.rows(shown) {
		return stdimage.Rectangle{}
	}
	face := *stack.face
	metrics := face.Metrics()
	textHeight := math.Ceil(metrics.HAscent + metrics.HDescent)
	top := float64(shown.box.Min.Y) + stack.padding() + float64(row)*stack.lineHeight()
	left := float64(shown.box.Min.X) + stack.padding() + stack.labelWidth(shown) + text.Advance(shown.lines[at].badge+shown.lines[at].value, face) + text.Advance(" ", face)
	left = min(left, float64(shown.box.Max.X)-stack.padding()-textHeight)
	return widgets.CopyIconBox(left, top, textHeight)
}

// copyAt is the field whose copy icon is at a point in a modal, or -1.
func (stack *Stack) copyAt(shown *modal, point stdimage.Point) int {
	field := stack.fieldAt(shown, point)
	if field >= 0 && point.In(stack.copyBox(shown, field)) {
		return field
	}
	return -1
}

// scroll moves the top modal's lines by rows, within its length.
func (stack *Stack) scroll(rows int) {
	top := stack.modals[len(stack.modals)-1]
	stack.layOut(top)
	top.top = max(0, min(top.top+rows, len(top.lines)-stack.rows(top)))
}

// keepPickedShown scrolls the picked field into view.
func (stack *Stack) keepPickedShown(top *modal) {
	stack.layOut(top)
	if top.picked < 0 || top.picked >= len(top.fields) {
		return
	}
	first := top.fields[top.picked]
	last := first
	for last+1 < len(top.lines) && top.lines[last+1].field == top.picked {
		last++
	}
	rows := stack.rows(top)
	if first < top.top {
		top.top = first
	} else if last >= top.top+rows {
		top.top = last - rows + 1
	}
}

// geometry -----------------------------------------------------------

func (stack *Stack) scale() float64 { return stack.kit.Factor() }

func (stack *Stack) lineHeight() float64 {
	metrics := (*stack.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
}

func (stack *Stack) padding() float64 { return 16 * stack.scale() }

// bounds is the area to place modals in.
func (stack *Stack) bounds() stdimage.Rectangle {
	if stack.Bounds != nil {
		if bounds := stack.Bounds(); !bounds.Empty() {
			return bounds
		}
	}
	return stdimage.Rect(0, 0, int(1024*stack.scale()), int(768*stack.scale()))
}

// rows is how many lines a modal shows at once.
func (stack *Stack) rows(shown *modal) int {
	usable := float64(shown.box.Dy()) - 2*stack.padding()
	return max(1, int(usable/stack.lineHeight()))
}

// layOut works out a modal's box and lines: as wide as half the window or
// more, as tall as its lines up to most of the window, each above the one
// under it set a little down and right so the stack shows.
func (stack *Stack) layOut(shown *modal) {
	depth := 0
	for index, each := range stack.modals {
		if each == shown {
			depth = index
		}
	}
	bounds := stack.bounds()
	width := min(max(float64(bounds.Dx())/2, 520*stack.scale()), float64(bounds.Dx())-80*stack.scale())

	face := *stack.face
	labelWidth := 0.0
	for _, field := range fields(shown.detail) {
		labelWidth = max(labelWidth, text.Advance(field.Label, face))
	}
	gap := 2 * stack.padding()
	// At least ten characters' room: a narrow window squeezes the
	// labels, not the values to a word a line.
	valueWidth := max(10*text.Advance("x", face), width-2*stack.padding()-labelWidth-gap)

	shown.lines, shown.fields = nil, nil
	shown.lines = append(shown.lines, line{value: shown.detail.Title, field: -1, heading: true})
	index := 0
	for _, section := range shown.detail.Sections {
		shown.lines = append(shown.lines, line{field: -1})
		if section.Name != "" {
			shown.lines = append(shown.lines, line{value: section.Name, field: -1, heading: true})
		}
		for _, field := range section.Fields {
			shown.fields = append(shown.fields, len(shown.lines))
			wrapped := strings.Split(widgets.WrapWords(field.Shown(), valueWidth, face), "\n")
			for number, value := range wrapped {
				label, badge := "", ""
				if number == 0 {
					label = field.Label
					if field.Badge != "" {
						badge, value = splitBadge(value, field.Badge)
					}
				}
				shown.lines = append(shown.lines, line{label: label, badge: badge, value: value, field: index})
			}
			index++
		}
	}

	height := min(float64(len(shown.lines))*stack.lineHeight()+2*stack.padding(), float64(bounds.Dy())*0.8)
	offset := float64(depth) * 24 * stack.scale()
	x := float64(bounds.Min.X) + (float64(bounds.Dx())-width)/2 + offset
	y := float64(bounds.Min.Y) + float64(bounds.Dy())/8 + offset
	shown.box = stdimage.Rect(int(x), int(y), int(x+width), int(y+height))
	shown.top = max(0, min(shown.top, len(shown.lines)-stack.rows(shown)))
}

// labelWidth is the width of a modal's label column, gap included.
func (stack *Stack) labelWidth(shown *modal) float64 {
	width := 0.0
	for _, field := range fields(shown.detail) {
		width = max(width, text.Advance(field.Label, *stack.face))
	}
	return width + 2*stack.padding()
}

// fieldAt is the field at a point in a modal, or -1.
func (stack *Stack) fieldAt(shown *modal, point stdimage.Point) int {
	if !point.In(shown.box) {
		return -1
	}
	row := int((float64(point.Y-shown.box.Min.Y) - stack.padding()) / stack.lineHeight())
	if row < 0 || row >= stack.rows(shown) {
		return -1
	}
	at := shown.top + row
	if at >= len(shown.lines) {
		return -1
	}
	return shown.lines[at].field
}

// drawing ------------------------------------------------------------

// radius is how round a modal's corners are.
func (stack *Stack) radius() int { return int(8 * stack.scale()) }

// stripe is how wide the stripe down the picked field's left edge is.
func (stack *Stack) stripe() int { return max(2, int(math.Round(3*stack.scale()))) }

// currentLooks are the rounded images in the theme's colours now, made
// again when those have changed since they were made.
func (stack *Stack) currentLooks() looks {
	theme := stack.kit.Theme
	colours := [3]color.NRGBA{nrgba(theme.Border), nrgba(theme.HeaderBackground), nrgba(theme.ButtonOn)}
	if stack.looks.panel == nil || stack.looks.colours != colours || stack.looks.scale != stack.scale() {
		radius := stack.radius()
		stack.looks = looks{
			colours: colours,
			scale:   stack.scale(),
			border:  widgets.RoundedImage(colours[0], nil, radius+int(max(1, math.Round(stack.scale()))), 0),
			panel:   widgets.RoundedImage(colours[1], nil, radius, 0),
			title:   widgets.RoundedImage(colours[2], nil, radius, 0),
		}
	}
	return stack.looks
}

func nrgba(colour color.Color) color.NRGBA {
	return color.NRGBAModel.Convert(colour).(color.NRGBA)
}

// draw draws the modals, lowest first, each dimming what is under it: a
// box with rounded corners and a thin border, its title on a bar across
// the top while the title is on show.
func (stack *Stack) draw(screen *ebiten.Image) {
	theme := stack.kit.Theme
	bounds := screen.Bounds()
	made := stack.currentLooks()
	for _, shown := range stack.modals {
		stack.layOut(shown)
		fill(screen, bounds, theme.Overlay)
		border := int(max(1, math.Round(stack.scale())))
		drawSlice(screen, made.border, shown.box.Inset(-border))
		drawSlice(screen, made.panel, shown.box)
		if bar := stack.titleBar(shown); !bar.Empty() {
			// Rounded at the top only: the bar's lower corners meet the box.
			drawSlice(screen, made.title, bar)
			fill(screen, stdimage.Rect(bar.Min.X, bar.Max.Y-stack.radius(), bar.Max.X, bar.Max.Y), theme.ButtonOn)
		}
		stack.drawLines(screen, shown, shown == stack.modals[len(stack.modals)-1])
	}
}

// titleBar is the bar behind a modal's title, the width of its box and
// down to half way into the gap after the title; empty when the title is
// scrolled away.
func (stack *Stack) titleBar(shown *modal) stdimage.Rectangle {
	if shown.top > 0 {
		return stdimage.Rectangle{}
	}
	bottom := float64(shown.box.Min.Y) + stack.padding() + stack.lineHeight() + stack.padding()/2
	return stdimage.Rect(shown.box.Min.X, shown.box.Min.Y, shown.box.Max.X, int(bottom))
}

func drawSlice(screen *ebiten.Image, slice *image.NineSlice, rect stdimage.Rectangle) {
	slice.Draw(screen, rect.Dx(), rect.Dy(), func(options *ebiten.DrawImageOptions) {
		options.GeoM.Translate(float64(rect.Min.X), float64(rect.Min.Y))
	})
}

// drawLines draws a modal's lines on show: the title on its bar, a
// section's heading in the accent colour with a rule to the right edge,
// then labels dim and values in the text colour, links in the link colour
// and underlined. The picked field is lit in the top modal, with a stripe
// down its left edge.
func (stack *Stack) drawLines(screen *ebiten.Image, shown *modal, isTop bool) {
	theme := stack.kit.Theme
	all := fields(shown.detail)
	left := float64(shown.box.Min.X) + stack.padding()
	valueLeft := left + stack.labelWidth(shown)
	canvas := screen.SubImage(shown.box).(*ebiten.Image)
	for row := range stack.rows(shown) {
		at := shown.top + row
		if at >= len(shown.lines) {
			break
		}
		current := shown.lines[at]
		top := float64(shown.box.Min.Y) + stack.padding() + float64(row)*stack.lineHeight()
		if current.field < 0 {
			if at == 0 {
				stack.drawText(canvas, current.value, left, top, theme.Strong)
				continue
			}
			stack.drawText(canvas, current.value, left, top, theme.Accent)
			if rule := stack.headingRule(shown, current.value, top); !rule.Empty() {
				fill(canvas, rule, theme.Border)
			}
			continue
		}
		if isTop && current.field == shown.picked {
			band := stdimage.Rect(shown.box.Min.X, int(top), shown.box.Max.X, int(top+stack.lineHeight()))
			fill(canvas, band, theme.ListFocused)
			fill(canvas, stdimage.Rect(band.Min.X, band.Min.Y, band.Min.X+stack.stripe(), band.Max.Y), theme.Accent)
		}
		stack.drawText(canvas, current.label, left, top, theme.Dim)
		valueLeft := valueLeft
		if current.badge != "" {
			stack.drawText(canvas, current.badge, valueLeft, top, theme.BadgeColour())
			valueLeft += text.Advance(current.badge, *stack.face)
		}
		colour := theme.Text
		if all[current.field].Link != nil {
			colour = theme.Link
			width := text.Advance(current.value, *stack.face)
			metrics := (*stack.face).Metrics()
			y := top + math.Ceil(metrics.HAscent+metrics.HDescent)
			vector.FillRect(canvas, float32(valueLeft), float32(y), float32(width), float32(max(1, math.Round(stack.scale()))), theme.Link, false)
		}
		stack.drawText(canvas, current.value, valueLeft, top, colour)
		if box := stack.copyBox(shown, current.field); at == shown.fields[current.field] && !box.Empty() {
			ink := theme.Dim
			if isTop && stack.pointer.In(box) {
				ink = theme.Accent
			}
			paper := theme.HeaderBackground
			if isTop && current.field == shown.picked {
				paper = theme.ListFocused
			}
			widgets.DrawCopyIcon(canvas, box, ink, paper, stack.scale())
		}
	}
}

// headingRule is the line after a section's heading, from a space past
// its text to the box's padding, half way down its line; empty for a gap
// or when there is no room.
func (stack *Stack) headingRule(shown *modal, heading string, top float64) stdimage.Rectangle {
	if heading == "" {
		return stdimage.Rectangle{}
	}
	start := float64(shown.box.Min.X) + stack.padding() + text.Advance(heading+" ", *stack.face)
	end := float64(shown.box.Max.X) - stack.padding()
	if start >= end {
		return stdimage.Rectangle{}
	}
	thickness := max(1, math.Round(stack.scale()))
	middle := math.Round(top + stack.lineHeight()/2)
	return stdimage.Rect(int(start), int(middle), int(end), int(middle+thickness))
}

func (stack *Stack) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	options := &stack.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *stack.face, options)
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}

// splitBadge splits a line that starts with badge and a space, perhaps
// wrapped short, into the badge's part, the space included, and the rest.
func splitBadge(line string, badge string) (string, string) {
	runes := []rune(line)
	at := min(len(runes), len([]rune(badge))+1)
	return string(runes[:at]), string(runes[at:])
}
