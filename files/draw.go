package files

import (
	stdimage "image"
	"image/color"
	"math"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// changedLayout is how a file's time changed is shown.
const changedLayout = "2006-01-02 15:04"

// layout is where the parts of the dialog are.
type layout struct {
	box        stdimage.Rectangle
	left       float64
	titleTop   float64
	places     []stdimage.Rectangle
	crumbs     []stdimage.Rectangle
	crumbPaths []string
	crumbNames []string
	// elided says the path's first parts are left out, for room.
	elided   bool
	crumbTop float64
	// headerTop is the columns' names; list the rows under them, rows how
	// many fit.
	headerTop   float64
	list        stdimage.Rectangle
	rows        int
	sizeRight   float64
	changedLeft float64
	field       stdimage.Rectangle
	problemTop  float64
	submit      stdimage.Rectangle
	cancel      stdimage.Rectangle
	hintTop     float64
}

func (dialog *Dialog) scale() float64 { return dialog.kit.Factor() }

func (dialog *Dialog) lineHeight() float64 {
	metrics := (*dialog.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
}

func (dialog *Dialog) textHeight() float64 {
	metrics := (*dialog.face).Metrics()
	return math.Ceil(metrics.HAscent + metrics.HDescent)
}

func (dialog *Dialog) character() float64 { return text.Advance("0", *dialog.mono) }

func (dialog *Dialog) padding() float64 { return 16 * dialog.scale() }

// inset is the space left of a field's or a chip's text in its box.
func (dialog *Dialog) inset() float64 { return 6 * dialog.scale() }

// layOut places the dialog: most of the bounds, the same size whatever
// folder is shown. From the top: the title, the places, the path, the
// columns' names and the rows, the field, a line for a problem, the
// buttons and the hint.
func (dialog *Dialog) layOut() layout {
	bounds := stdimage.Rect(0, 0, int(1024*dialog.scale()), int(768*dialog.scale()))
	if dialog.Bounds != nil {
		if given := dialog.Bounds(); !given.Empty() {
			bounds = given
		}
	}
	face := *dialog.face
	margin := 40 * dialog.scale()
	width := min(float64(bounds.Dx())-2*margin, 960*dialog.scale())
	height := min(float64(bounds.Dy())-2*margin, 640*dialog.scale())
	left := float64(bounds.Min.X) + (float64(bounds.Dx())-width)/2
	top := float64(bounds.Min.Y) + (float64(bounds.Dy())-height)/2
	line := dialog.lineHeight()
	gap := 8 * dialog.scale()
	inner := left + dialog.padding()
	right := left + width - dialog.padding()
	result := layout{
		box:      stdimage.Rect(int(left), int(top), int(left+width), int(top+height)),
		left:     inner,
		titleTop: top + dialog.padding(),
	}

	y := result.titleTop + line + gap
	x := inner
	if dialog.IsOpen() {
		for _, place := range dialog.places() {
			chip := text.Advance(place.Name, face) + 2*dialog.inset()
			if x+chip > right {
				break
			}
			result.places = append(result.places, stdimage.Rect(int(x), int(y), int(x+chip), int(y+line)))
			x += chip + gap
		}
	}
	y += line + gap

	result.crumbTop = y
	parts := crumbs(dialog.folder)
	room := right - inner
	shown := 0
	used := 0.0
	ellipsis := text.Advance("…"+string(filepath.Separator), face)
	// The folder shown and those nearest it are kept; the top ones go
	// first.
	for index := len(parts) - 1; index >= 0; index-- {
		width := text.Advance(parts[index].name, face)
		extra := 0.0
		if index > 0 {
			extra = ellipsis
		}
		if shown > 0 && used+width+extra > room {
			break
		}
		used += width
		shown++
	}
	first := len(parts) - shown
	x = inner
	if first > 0 {
		result.elided = true
		x += ellipsis
	}
	for _, part := range parts[first:] {
		width := text.Advance(part.name, face)
		result.crumbs = append(result.crumbs, stdimage.Rect(int(x), int(y), int(x+width), int(y+line)))
		result.crumbPaths = append(result.crumbPaths, part.path)
		result.crumbNames = append(result.crumbNames, part.name)
		x += width
	}
	y += line + gap

	result.headerTop = y
	y += line
	bottom := top + height - dialog.padding() - line - gap - line - line // the hint, the buttons, a problem
	if dialog.field != nil {
		bottom -= line + gap
		result.field = stdimage.Rect(int(inner+dialog.fieldLabelWidth()), int(bottom+gap), int(right), int(bottom+gap+line))
	}
	result.list = stdimage.Rect(int(inner), int(y), int(right), int(bottom))
	result.rows = max(1, int(float64(result.list.Dy())/line))
	result.sizeRight = right - text.Advance(changedLayout, face) - 3*gap
	result.changedLeft = right - text.Advance(changedLayout, face) - gap
	result.problemTop = top + height - dialog.padding() - line - gap - line - line
	buttonTop := top + height - dialog.padding() - line - gap - line
	cancelWidth := text.Advance("Cancel", face) + 4*dialog.inset()
	submitWidth := text.Advance(dialog.buttonName(), face) + 4*dialog.inset()
	result.cancel = stdimage.Rect(int(right-cancelWidth), int(buttonTop), int(right), int(buttonTop+line))
	result.submit = stdimage.Rect(int(right-cancelWidth-dialog.padding()-submitWidth), int(buttonTop), int(right-cancelWidth-dialog.padding()), int(buttonTop+line))
	result.hintTop = buttonTop + line + gap
	return result
}

// fieldLabel is the field's label: the name when saving, a path typed
// otherwise.
func (dialog *Dialog) fieldLabel() string {
	if dialog.going {
		return "Go to"
	}
	return "Name"
}

// fieldLabelWidth is the room the field's label takes left of it.
func (dialog *Dialog) fieldLabelWidth() float64 {
	return text.Advance(dialog.fieldLabel(), *dialog.face) + dialog.padding()
}

// buttonName is what the main button says.
func (dialog *Dialog) buttonName() string {
	switch {
	case dialog.replacing != "":
		return "Replace"
	case !dialog.IsOpen():
		return "Open"
	case dialog.request.Kind == SaveFile:
		return "Save"
	case dialog.request.Kind == PickFolder:
		return "Choose"
	}
	return "Open"
}

// title is the dialog's title: the request's, or one for its kind.
func (dialog *Dialog) title() string {
	if dialog.request.Title != "" {
		return dialog.request.Title
	}
	switch dialog.request.Kind {
	case SaveFile:
		return "Save a file"
	case PickFolder:
		return "Pick a folder"
	}
	return "Open a file"
}

// hint is the line under the buttons: the keys.
func (dialog *Dialog) hint() string {
	if dialog.replacing != "" {
		return "Enter or y: replace · Esc or n: don't"
	}
	if dialog.going {
		return "Enter: go there · Esc: back to the list"
	}
	switch dialog.request.Kind {
	case SaveFile:
		return "Enter: save · ↑ ↓: files · Tab: the file's name · alt+↑: up · ctrl+h: hidden files · Esc: cancel"
	case PickFolder:
		return "Enter: into the folder · ctrl+Enter: choose the folder shown · Backspace: up · ctrl+h: hidden · ctrl+l: type a path · Esc: cancel"
	}
	return "Enter: open · Backspace: up · a letter: jump · ctrl+h: hidden files · ctrl+l: type a path · Esc: cancel"
}

// empty is what an empty list says.
func (dialog *Dialog) empty() string {
	switch {
	case dialog.request.Kind == PickFolder:
		return "No folders here"
	case len(dialog.request.Extensions) > 0:
		return "No " + strings.Join(dialog.request.Extensions, " or ") + " files here"
	}
	return "Nothing here"
}

// scrolled is the first character shown in the field, so its caret shows.
func (dialog *Dialog) scrolled(box stdimage.Rectangle) int {
	columns := max(1, int((float64(box.Dx())-2*dialog.inset())/dialog.character()))
	return max(0, dialog.caretColumn()-columns+1)
}

// caretColumn is the column of the field's caret.
func (dialog *Dialog) caretColumn() int {
	return utf8.RuneCountInString(dialog.Field()[:dialog.field.Caret()])
}

// draw dims the window and draws the dialog.
func (dialog *Dialog) draw(screen *ebiten.Image) {
	theme := dialog.kit.Theme
	layout := dialog.layOut()
	face := *dialog.face
	line := dialog.lineHeight()
	border := int(max(1, math.Round(dialog.scale())))
	fill(screen, screen.Bounds(), theme.Overlay)
	fill(screen, layout.box.Inset(-border), theme.Border)
	fill(screen, layout.box, theme.HeaderBackground)
	dialog.drawText(screen, dialog.title(), layout.left, layout.titleTop, theme.Text)

	for index, box := range layout.places {
		place := dialog.places()[index]
		edge := theme.Border
		if filepath.Clean(place.Path) == dialog.folder {
			edge = theme.Accent
		}
		fill(screen, box.Inset(-border), edge)
		fill(screen, box, theme.Raised)
		dialog.drawText(screen, place.Name, float64(box.Min.X)+dialog.inset(), float64(box.Min.Y), theme.Text)
	}

	if layout.elided {
		dialog.drawText(screen, "…"+string(filepath.Separator), layout.left, layout.crumbTop, theme.Dim)
	}
	for index, box := range layout.crumbs {
		colour := theme.Dim
		if index == len(layout.crumbs)-1 {
			colour = theme.Text
		}
		dialog.drawText(screen, layout.crumbNames[index], float64(box.Min.X), float64(box.Min.Y), colour)
	}

	list := layout.list
	dialog.drawText(screen, "Name", float64(list.Min.X)+dialog.inset(), layout.headerTop, theme.Dim)
	if dialog.request.Kind != PickFolder {
		size := "Size"
		dialog.drawText(screen, size, layout.sizeRight-text.Advance(size, face), layout.headerTop, theme.Dim)
	}
	dialog.drawText(screen, "Changed", layout.changedLeft, layout.headerTop, theme.Dim)
	fill(screen, list.Inset(-border), theme.Border)
	fill(screen, list, theme.Background)
	if len(dialog.entries) == 0 {
		dialog.drawText(screen, dialog.empty(), float64(list.Min.X)+dialog.inset(), float64(list.Min.Y), theme.Dim)
	}
	nameRoom := layout.sizeRight - text.Advance("1023.9 KB", face) - 2*dialog.padding() - float64(list.Min.X)
	canvas := screen.SubImage(list).(*ebiten.Image)
	for row := dialog.top; row < len(dialog.entries) && row < dialog.top+layout.rows; row++ {
		entry := dialog.entries[row]
		top := float64(list.Min.Y) + float64(row-dialog.top)*line
		if row == dialog.marked {
			fill(canvas, stdimage.Rect(list.Min.X, int(top), list.Max.X, int(top+line)), theme.ListSelected)
		}
		name := entry.Name
		colour := theme.Text
		if entry.Folder {
			name += string(filepath.Separator)
			colour = theme.Strong
		}
		dialog.drawText(canvas, shorten(name, nameRoom, face), float64(list.Min.X)+dialog.inset(), top, colour)
		if !entry.Folder {
			size := Size(entry.Size)
			dialog.drawText(canvas, size, layout.sizeRight-text.Advance(size, face), top, theme.Dim)
		}
		dialog.drawText(canvas, entry.Changed.Format(changedLayout), layout.changedLeft, top, theme.Dim)
	}
	if count := len(dialog.entries); count > layout.rows {
		// A thin bar says where in the folder the rows shown are.
		bar := float64(list.Dy()) * float64(layout.rows) / float64(count)
		at := float64(list.Dy()) * float64(dialog.top) / float64(count)
		thumb := 4 * dialog.scale()
		fill(screen, stdimage.Rect(list.Max.X-int(thumb), list.Min.Y+int(at), list.Max.X, list.Min.Y+int(at+bar)), theme.Border)
	}

	if dialog.field != nil {
		box := layout.field
		dialog.drawText(screen, dialog.fieldLabel(), layout.left, float64(box.Min.Y), theme.Dim)
		fill(screen, box.Inset(-border), theme.Accent)
		fill(screen, box, theme.Background)
		inside := screen.SubImage(box).(*ebiten.Image)
		value := dialog.Field()
		start := dialog.scrolled(box)
		textLeft := float64(box.Min.X) + dialog.inset()
		boxTop := float64(box.Min.Y)
		if from, to := dialog.field.Selection(); from != to {
			fromColumn := utf8.RuneCountInString(value[:from]) - start
			toColumn := utf8.RuneCountInString(value[:to]) - start
			fill(inside, stdimage.Rect(int(textLeft+float64(fromColumn)*dialog.character()), int(boxTop+2*dialog.scale()),
				int(textLeft+float64(toColumn)*dialog.character()), int(boxTop+line-2*dialog.scale())), theme.Selection)
		}
		dialog.drawTextIn(inside, string([]rune(value)[start:]), *dialog.mono, textLeft, boxTop, theme.Text)
		x := textLeft + float64(dialog.caretColumn()-start)*dialog.character()
		fill(inside, stdimage.Rect(int(x), int(boxTop+2*dialog.scale()), int(x)+border, int(boxTop+line-2*dialog.scale())), theme.Text)
	}

	switch {
	case dialog.replacing != "":
		dialog.drawText(screen, "Replace "+filepath.Base(dialog.replacing)+"? It is there already.", layout.left, layout.problemTop, theme.Problem)
	case dialog.problem != "":
		dialog.drawText(screen, dialog.problem, layout.left, layout.problemTop, theme.Problem)
	}

	for _, button := range []struct {
		box  stdimage.Rectangle
		name string
		main bool
	}{{layout.submit, dialog.buttonName(), true}, {layout.cancel, "Cancel", false}} {
		edge := theme.Border
		if button.main {
			edge = theme.Accent
		}
		fill(screen, button.box.Inset(-border), edge)
		fill(screen, button.box, theme.Raised)
		width := text.Advance(button.name, face)
		dialog.drawText(screen, button.name, float64(button.box.Min.X)+(float64(button.box.Dx())-width)/2, float64(button.box.Min.Y), theme.Text)
	}
	dialog.drawText(screen, dialog.hint(), layout.left, layout.hintTop, theme.Dim)
}

// shorten cuts a name to fit a width, with an ellipsis in the middle so
// its extension still shows.
func shorten(name string, width float64, face text.Face) string {
	if text.Advance(name, face) <= width {
		return name
	}
	runes := []rune(name)
	for keep := len(runes) - 1; keep > 1; keep-- {
		head := keep / 2
		shortened := string(runes[:head]) + "…" + string(runes[len(runes)-(keep-head):])
		if text.Advance(shortened, face) <= width {
			return shortened
		}
	}
	return "…"
}

func (dialog *Dialog) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	dialog.drawTextIn(screen, value, *dialog.face, left, top, colour)
}

func (dialog *Dialog) drawTextIn(screen *ebiten.Image, value string, face text.Face, left float64, top float64, colour color.Color) {
	options := &dialog.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top+(dialog.lineHeight()-dialog.textHeight())/2))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, face, options)
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}
