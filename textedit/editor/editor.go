// Package editor is a multi-line text editor widget for ebitenui, on the
// text of package textedit. It wraps its text, grows with it up to a number
// of lines and then scrolls, and takes keys, typed text and the mouse. It
// assumes a monospaced face: columns are the advance of "x".
package editor

import (
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/textedit"
)

// Key repeat, in ticks of 60 a second: a held key acts again after
// repeatDelay, then every repeatEvery.
const (
	repeatDelay = 24
	repeatEvery = 2
)

// doubleClick is the most time between two clicks of a double-click.
const doubleClick = 500 * time.Millisecond

// Colours are the editor's colours.
type Colours struct {
	Background  color.Color
	Text        color.Color
	Placeholder color.Color
	Caret       color.Color
	Selection   color.Color
}

// Options set up an editor.
type Options struct {
	Face    text.Face
	Colours Colours
	// Padding is the space around the text, in pixels.
	Padding int
	// Placeholder shows while the text is empty.
	Placeholder string
	// MaxLines is how high the editor grows before it scrolls; at least 1.
	MaxLines int
	// Fill shows as many lines as the editor's place has, as a page of
	// text does, in place of growing to MaxLines.
	Fill bool
	// TabWidth is the columns between tab stops.
	TabWidth int
	// Submit is called on Enter without Shift, with the text. Without
	// it, Enter adds a line, as Shift+Enter does.
	Submit func(text string)
	// Copy puts text on the clipboard; Paste reads it. Without them the
	// clipboard keys do nothing.
	Copy  func(text string)
	Paste func() string
	// Intercept sees each key before the editor does, as Key gets it; true
	// takes it from the editor. A host uses it for keys of its own, such
	// as Up and Down moving through a list under a one-line field.
	Intercept func(key ebiten.Key, shift bool, control bool) bool
}

// Editor is the widget.
type Editor struct {
	options Options
	text    *textedit.Text
	widget  *widget.Widget

	lineHeight     float64
	characterWidth float64
	// top is the first row shown.
	top     int
	focused bool
	// shownRows is the rows the editor was last laid out for; a change asks
	// for a new layout.
	shownRows int

	// blink counts ticks since the caret last moved, to blink it.
	blink int
	// dragging says a press in the text is held.
	dragging  bool
	lastClick time.Time
	lastPlace int
}

// New makes an editor.
func New(options Options) *Editor {
	options.MaxLines = max(options.MaxLines, 1)
	edited := textedit.New("")
	edited.SetTabWidth(max(options.TabWidth, 1))
	result := &Editor{options: options, text: edited, widget: widget.NewWidget(), lastPlace: -1}
	result.characterWidth = text.Advance("x", options.Face)
	metrics := options.Face.Metrics()
	result.lineHeight = math.Ceil(metrics.HAscent + metrics.HDescent)
	result.shownRows = 1
	return result
}

// Rescale changes the face and the padding, as when the window's scale
// changes, and measures the face again.
func (editor *Editor) Rescale(face text.Face, padding int) {
	editor.options.Face = face
	editor.options.Padding = padding
	editor.characterWidth = text.Advance("x", face)
	metrics := face.Metrics()
	editor.lineHeight = math.Ceil(metrics.HAscent + metrics.HDescent)
}

// Text is the text being edited, to read and change directly.
func (editor *Editor) Text() *textedit.Text { return editor.text }

// GetText is the text.
func (editor *Editor) GetText() string { return editor.text.String() }

// SetText replaces the text, with the caret at its end.
func (editor *Editor) SetText(value string) {
	editor.text.SetText(value)
	editor.top = 0
	editor.keepCaretShown()
}

// GetWidget is the ebitenui widget.
func (editor *Editor) GetWidget() *widget.Widget { return editor.widget }

// Validate is for ebitenui; there is nothing to check.
func (editor *Editor) Validate() {}

// SetLocation places the editor and wraps its text to the width.
func (editor *Editor) SetLocation(rect image.Rectangle) {
	editor.widget.Rect = rect
	columns := int((float64(rect.Dx()-2*editor.options.Padding) - 1) / editor.characterWidth)
	editor.text.SetWidth(max(columns, 1))
	editor.shownRows = editor.rowsToShow()
	editor.keepCaretShown()
}

// PreferredSize is as high as the rows to show, up to MaxLines; a line,
// when it fills its place.
func (editor *Editor) PreferredSize() (int, int) {
	rows := editor.rowsToShow()
	if editor.options.Fill {
		// As small as a line: the place it fills says how high it is.
		rows = 1
	}
	height := int(math.Ceil(float64(rows)*editor.lineHeight)) + 2*editor.options.Padding
	width := 50
	if editor.widget.MinWidth > width {
		width = editor.widget.MinWidth
	}
	return width, max(height, editor.widget.MinHeight)
}

func (editor *Editor) rowsToShow() int {
	if editor.options.Fill {
		fits := int((float64(editor.widget.Rect.Dy()) - float64(2*editor.options.Padding)) / editor.lineHeight)
		return max(fits, 1)
	}
	return min(max(len(editor.text.Rows()), 1), editor.options.MaxLines)
}

// Focus gives or takes the keys.
func (editor *Editor) Focus(focused bool) {
	if focused != editor.focused {
		editor.widget.FireFocusEvent(editor, focused, image.Pt(-1, -1))
	}
	editor.focused = focused
	editor.dragging = false
	editor.blink = 0
}

// IsFocused says whether the editor has the keys.
func (editor *Editor) IsFocused() bool { return editor.focused }

// TabOrder keeps the editor out of Tab's focus order: Tab types.
func (editor *Editor) TabOrder() int { return -1 }

// GetFocus is for ebitenui: the editor links to no other.
func (editor *Editor) GetFocus(widget.FocusDirection) widget.Focuser { return nil }

// AddFocus is for ebitenui: the editor links to no other.
func (editor *Editor) AddFocus(widget.FocusDirection, widget.Focuser) {}

// Update takes the mouse, keys and typed text, and asks for a new layout
// when the editor's height changes.
func (editor *Editor) Update(update *widget.UpdateObject) {
	editor.widget.Update(update)
	editor.blink++
	editor.updateMouse()
	if editor.focused {
		editor.updateKeys()
	}
	if rows := editor.rowsToShow(); rows != editor.shownRows {
		editor.shownRows = rows
		if update != nil {
			update.RelayoutRequested = true
		}
	}
}

func (editor *Editor) updateMouse() {
	x, y := ebiten.CursorPosition()
	point := image.Pt(x, y)
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		if !point.In(editor.widget.Rect) {
			editor.dragging = false
			return
		}
		editor.Press(point, ebiten.IsKeyPressed(ebiten.KeyShift), time.Now())
		return
	}
	if editor.dragging {
		if ebiten.IsMouseButtonPressed(ebiten.MouseButtonLeft) {
			editor.Drag(point)
		} else {
			editor.dragging = false
		}
	}
	// Ctrl+wheel is a zoom, left to the app, as a scroll leaves it.
	zooming := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	if _, wheel := ebiten.Wheel(); wheel != 0 && point.In(editor.widget.Rect) && !zooming {
		editor.Scroll(-int(math.Copysign(math.Ceil(math.Abs(wheel)), wheel)))
	}
}

// Press is a left press at a point in the editor: it focuses the editor and
// puts the caret there, extend keeping the selection's anchor. A second
// press at the same place soon after selects the word.
func (editor *Editor) Press(point image.Point, extend bool, now time.Time) {
	if !editor.focused {
		editor.Focus(true)
	}
	offset := editor.offsetAt(point)
	if !extend && offset == editor.lastPlace && now.Sub(editor.lastClick) < doubleClick {
		editor.text.SelectWord(offset)
		editor.lastClick = time.Time{}
		editor.dragging = false
		editor.blink = 0
		return
	}
	editor.text.SetCaret(offset, extend)
	editor.lastClick, editor.lastPlace = now, offset
	editor.dragging = true
	editor.blink = 0
}

// Drag moves the caret to a point while the press is held, selecting from
// where it began; above or below the editor it scrolls.
func (editor *Editor) Drag(point image.Point) {
	editor.text.SetCaret(editor.offsetAt(point), true)
	editor.keepCaretShown()
	editor.blink = 0
}

// Scroll moves the rows shown by count, down when positive.
func (editor *Editor) Scroll(count int) {
	last := max(len(editor.text.Rows())-editor.rowsToShow(), 0)
	editor.top = min(max(editor.top+count, 0), last)
}

// offsetAt is the text offset nearest a point.
func (editor *Editor) offsetAt(point image.Point) int {
	left := float64(editor.widget.Rect.Min.X + editor.options.Padding)
	top := float64(editor.widget.Rect.Min.Y + editor.options.Padding)
	row := editor.top + int(math.Floor((float64(point.Y)-top)/editor.lineHeight))
	column := int(math.Round((float64(point.X) - left) / editor.characterWidth))
	return editor.text.OffsetAt(row, max(column, 0))
}

// updateKeys acts on keys pressed or repeating, and on typed text.
func (editor *Editor) updateKeys() {
	shift := ebiten.IsKeyPressed(ebiten.KeyShift)
	control := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyMeta)
	for _, key := range keys {
		if repeating(key) {
			editor.Key(key, shift, control)
		}
	}
	if control {
		return
	}
	typed := ebiten.AppendInputChars(nil)
	var kept []rune
	for _, character := range typed {
		if character >= ' ' && character != 0x7f {
			kept = append(kept, character)
		}
	}
	if len(kept) > 0 {
		editor.text.Type(string(kept))
		editor.keepCaretShown()
		editor.blink = 0
	}
}

// keys are the keys the editor acts on.
var keys = []ebiten.Key{
	ebiten.KeyLeft, ebiten.KeyRight, ebiten.KeyUp, ebiten.KeyDown,
	ebiten.KeyHome, ebiten.KeyEnd, ebiten.KeyPageUp, ebiten.KeyPageDown,
	ebiten.KeyBackspace, ebiten.KeyDelete, ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyTab,
	ebiten.KeyA, ebiten.KeyC, ebiten.KeyX, ebiten.KeyV, ebiten.KeyY, ebiten.KeyZ,
}

// repeating says whether a key acts this tick: on its press, then while
// held after a delay.
func repeating(key ebiten.Key) bool {
	held := inpututil.KeyPressDuration(key)
	return held == 1 || held >= repeatDelay && (held-repeatDelay)%repeatEvery == 0
}

// Key acts on a key with the modifiers held, as pressed: true when the key
// is one the editor uses. Letters act only with Control, as shortcuts.
func (editor *Editor) Key(key ebiten.Key, shift bool, control bool) bool {
	if editor.options.Intercept != nil && editor.options.Intercept(key, shift, control) {
		return true
	}
	edited := editor.text
	acted := true
	switch key {
	case ebiten.KeyLeft:
		edited.Move(pick(control, textedit.WordLeft, textedit.Left), shift)
	case ebiten.KeyRight:
		edited.Move(pick(control, textedit.WordRight, textedit.Right), shift)
	case ebiten.KeyUp:
		edited.Move(textedit.Up, shift)
	case ebiten.KeyDown:
		edited.Move(textedit.Down, shift)
	case ebiten.KeyHome:
		edited.Move(pick(control, textedit.TextStart, textedit.RowStart), shift)
	case ebiten.KeyEnd:
		edited.Move(pick(control, textedit.TextEnd, textedit.RowEnd), shift)
	case ebiten.KeyPageUp:
		edited.MoveRows(-editor.rowsToShow(), shift)
	case ebiten.KeyPageDown:
		edited.MoveRows(editor.rowsToShow(), shift)
	case ebiten.KeyBackspace:
		if control {
			edited.DeleteWordBack()
		} else {
			edited.Backspace()
		}
	case ebiten.KeyDelete:
		if control {
			edited.DeleteWordForward()
		} else {
			edited.Delete()
		}
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		if shift || editor.options.Submit == nil {
			edited.Type("\n")
		} else {
			editor.options.Submit(edited.String())
			return true
		}
	case ebiten.KeyTab:
		edited.Tab()
	default:
		acted = control && editor.shortcut(key, shift)
	}
	if acted {
		editor.keepCaretShown()
		editor.blink = 0
	}
	return acted
}

// shortcut acts on a Control+letter.
func (editor *Editor) shortcut(key ebiten.Key, shift bool) bool {
	edited := editor.text
	switch key {
	case ebiten.KeyA:
		edited.SelectAll()
	case ebiten.KeyC:
		if edited.HasSelection() && editor.options.Copy != nil {
			editor.options.Copy(edited.SelectedText())
		}
	case ebiten.KeyX:
		if edited.HasSelection() && editor.options.Copy != nil {
			editor.options.Copy(edited.Cut())
		}
	case ebiten.KeyV:
		if editor.options.Paste != nil {
			edited.Paste(editor.options.Paste())
		}
	case ebiten.KeyZ:
		if shift {
			edited.Redo()
		} else {
			edited.Undo()
		}
	case ebiten.KeyY:
		edited.Redo()
	default:
		return false
	}
	return true
}

func pick(first bool, yes textedit.Motion, no textedit.Motion) textedit.Motion {
	if first {
		return yes
	}
	return no
}

// keepCaretShown scrolls so the caret's row is shown.
func (editor *Editor) keepCaretShown() {
	row, _ := editor.text.Position()
	shown := editor.rowsToShow()
	switch {
	case row < editor.top:
		editor.top = row
	case row >= editor.top+shown:
		editor.top = row - shown + 1
	}
	editor.Scroll(0)
}

// Render draws the background, the selection, the text or placeholder, and
// the caret while focused, clipped to the editor.
func (editor *Editor) Render(screen *ebiten.Image) {
	rect := editor.widget.Rect
	if rect.Empty() {
		return
	}
	editor.widget.Render(screen)
	area := screen.SubImage(rect).(*ebiten.Image)
	if editor.options.Colours.Background != nil {
		area.Fill(editor.options.Colours.Background)
	}
	left := float64(rect.Min.X + editor.options.Padding)
	top := float64(rect.Min.Y + editor.options.Padding)
	edited := editor.text
	if edited.String() == "" && editor.options.Placeholder != "" {
		editor.draw(area, editor.options.Placeholder, left, top, editor.options.Colours.Placeholder)
	}
	start, end := edited.Selection()
	rows := edited.Rows()
	for index := editor.top; index < len(rows) && index < editor.top+editor.rowsToShow(); index++ {
		row := rows[index]
		y := top + float64(index-editor.top)*editor.lineHeight
		if start < end && start <= row.End && end >= row.Start {
			from := edited.ColumnIn(row, max(start, row.Start))
			to := edited.ColumnIn(row, min(end, row.End))
			if end > row.End {
				to++ // the line break, or the wrapped row's end, is selected too
			}
			if to > from {
				vector.FillRect(area, float32(left+float64(from)*editor.characterWidth), float32(y),
					float32(float64(to-from)*editor.characterWidth), float32(editor.lineHeight), editor.options.Colours.Selection, false)
			}
		}
		editor.draw(area, edited.ShownText(row), left, y, editor.options.Colours.Text)
	}
	if editor.focused && editor.blink%60 < 36 {
		row, column := edited.Position()
		if row >= editor.top && row < editor.top+editor.rowsToShow() {
			x := left + float64(column)*editor.characterWidth
			y := top + float64(row-editor.top)*editor.lineHeight
			vector.FillRect(area, float32(x), float32(y), float32(max(1, editor.characterWidth/8)), float32(editor.lineHeight), editor.options.Colours.Caret, false)
		}
	}
}

func (editor *Editor) draw(target *ebiten.Image, value string, x float64, y float64, colour color.Color) {
	if value == "" || colour == nil {
		return
	}
	options := &text.DrawOptions{}
	options.GeoM.Translate(x, y)
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(target, strings.TrimRight(value, "\n"), editor.options.Face, options)
}
