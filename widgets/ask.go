package widgets

import (
	stdimage "image"
	"image/color"
	"math"
	"strings"
	"unicode"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Question is what Ask asks: a title, text under it, and two answers. Yes
// runs what was asked about; No leaves things as they are. Risky marks a
// yes that loses something, as quitting without saving: then Enter
// answers no, and yes takes its button or its first letter, so a reflex
// Enter loses nothing.
type Question struct {
	Title string
	Text  string
	Yes   string
	No    string
	Risky bool
}

// Ask asks a question over the window, and runs yes if the answer is yes.
// It is drawn with a kit; the window shows it, over its overlays.
type Ask struct {
	kit      Kit
	face     *text.Face
	question *Question
	yes      func()
	options  text.DrawOptions
	// quiet ignores characters for the first ticks: the key that opened
	// the question is not an answer.
	quiet int
}

// askQuietTicks is how many ticks a question just asked ignores typing.
const askQuietTicks = 2

// NewAsk makes a question box, closed.
func NewAsk(kit Kit) *Ask {
	return &Ask{kit: kit, face: kit.TextFace()}
}

// Open asks a question; yes runs once it is answered yes, after the box
// has closed. A question asked while another is open takes its place.
func (ask *Ask) Open(question Question, yes func()) {
	if question.Yes == "" {
		question.Yes = "Yes"
	}
	if question.No == "" {
		question.No = "No"
	}
	ask.question = &question
	ask.yes = yes
	ask.quiet = askQuietTicks
}

// IsOpen says whether a question is on show.
func (ask *Ask) IsOpen() bool { return ask.question != nil }

// Asked is the question on show, or nil.
func (ask *Ask) Asked() *Question { return ask.question }

// Close closes the question, answered no.
func (ask *Ask) Close() {
	ask.question = nil
	ask.yes = nil
}

// Answer answers the question.
func (ask *Ask) Answer(yes bool) {
	if !ask.IsOpen() {
		return
	}
	run := ask.yes
	ask.Close()
	if yes && run != nil {
		run()
	}
}

// Key acts on a key: Enter answers yes, or no when the question is risky;
// Escape answers no.
func (ask *Ask) Key(key ebiten.Key) {
	if !ask.IsOpen() {
		return
	}
	switch key {
	case ebiten.KeyEnter, ebiten.KeyNumpadEnter:
		ask.Answer(!ask.question.Risky)
	case ebiten.KeyEscape:
		ask.Answer(false)
	}
}

// Typed acts on a character: the first letter of an answer gives it.
func (ask *Ask) Typed(character rune) {
	if !ask.IsOpen() {
		return
	}
	letter := unicode.ToLower(character)
	switch letter {
	case firstLetter(ask.question.Yes):
		ask.Answer(true)
	case firstLetter(ask.question.No):
		ask.Answer(false)
	}
}

func firstLetter(answer string) rune {
	for _, character := range answer {
		return unicode.ToLower(character)
	}
	return 0
}

// Pointer acts on a press: on a button it answers.
func (ask *Ask) Pointer(point stdimage.Point, pressed bool, bounds stdimage.Rectangle) {
	if !ask.IsOpen() || !pressed {
		return
	}
	layout := ask.layOut(bounds)
	switch {
	case point.In(layout.yes):
		ask.Answer(true)
	case point.In(layout.no):
		ask.Answer(false)
	}
}

// OnButton says whether a point is on a button, for the hand.
func (ask *Ask) OnButton(point stdimage.Point, bounds stdimage.Rectangle) bool {
	if !ask.IsOpen() {
		return false
	}
	layout := ask.layOut(bounds)
	return point.In(layout.yes) || point.In(layout.no)
}

// Update reads the keys, what was typed and the mouse, in bounds.
func (ask *Ask) Update(bounds stdimage.Rectangle) {
	if ask.quiet > 0 {
		ask.quiet--
		ebiten.AppendInputChars(nil) // read and let go
	} else {
		for _, character := range ebiten.AppendInputChars(nil) {
			ask.Typed(character)
			if !ask.IsOpen() {
				return
			}
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyEnter, ebiten.KeyNumpadEnter, ebiten.KeyEscape} {
		if inpututil.IsKeyJustPressed(key) {
			ask.Key(key)
			if !ask.IsOpen() {
				return
			}
		}
	}
	ask.Pointer(stdimage.Pt(ebiten.CursorPosition()), inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft), bounds)
}

// askLayout is where the parts of the question are.
type askLayout struct {
	box     stdimage.Rectangle
	left    float64
	top     float64
	title   []string
	text    []string
	yes     stdimage.Rectangle
	no      stdimage.Rectangle
	hintTop float64
}

func (ask *Ask) scale() float64 { return max(ask.kit.Factor(), 1) }

func (ask *Ask) lineHeight() float64 {
	metrics := (*ask.face).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
}

// layOut places the question in the middle of the bounds, a third down.
func (ask *Ask) layOut(bounds stdimage.Rectangle) askLayout {
	face := *ask.face
	padding := 16 * ask.scale()
	inset := 6 * ask.scale()
	line := ask.lineHeight()
	width := min(480*ask.scale(), float64(bounds.Dx())-40*ask.scale())
	room := width - 2*padding
	title := strings.Split(WrapWords(ask.question.Title, room, face), "\n")
	var paragraphs []string
	if ask.question.Text != "" {
		paragraphs = strings.Split(WrapWords(ask.question.Text, room, face), "\n")
	}
	height := padding + float64(len(title))*line + line/2 + float64(len(paragraphs))*line + line/2 + line + line/2 + line + padding
	left := float64(bounds.Min.X) + (float64(bounds.Dx())-width)/2
	top := float64(bounds.Min.Y) + max(0, (float64(bounds.Dy())-height)/3)
	result := askLayout{
		box:   stdimage.Rect(int(left), int(top), int(left+width), int(top+height)),
		left:  left + padding,
		top:   top + padding,
		title: title,
		text:  paragraphs,
	}
	buttonTop := top + padding + float64(len(title))*line + line/2 + float64(len(paragraphs))*line + line/2
	right := left + width - padding
	noWidth := text.Advance(ask.question.No, face) + 4*inset
	yesWidth := text.Advance(ask.question.Yes, face) + 4*inset
	result.no = stdimage.Rect(int(right-noWidth), int(buttonTop), int(right), int(buttonTop+line))
	result.yes = stdimage.Rect(int(right-noWidth-padding-yesWidth), int(buttonTop), int(right-noWidth-padding), int(buttonTop+line))
	result.hintTop = buttonTop + line + line/2
	return result
}

// hint is the line under the buttons: the keys.
func (ask *Ask) hint() string {
	yes, no := strings.ToLower(ask.question.Yes), strings.ToLower(ask.question.No)
	if ask.question.Risky {
		return string(firstLetter(yes)) + ": " + yes + " · Enter or Esc: " + no
	}
	return "Enter: " + yes + " · Esc: " + no
}

// Draw dims the window and draws the question in bounds.
func (ask *Ask) Draw(screen *ebiten.Image, bounds stdimage.Rectangle) {
	if !ask.IsOpen() {
		return
	}
	theme := ask.kit.Theme
	layout := ask.layOut(bounds)
	line := ask.lineHeight()
	border := int(max(1, math.Round(ask.scale())))
	fillRect(screen, screen.Bounds(), theme.Overlay)
	fillRect(screen, layout.box.Inset(-border), theme.Border)
	fillRect(screen, layout.box, theme.HeaderBackground)
	y := layout.top
	for _, title := range layout.title {
		ask.drawText(screen, title, layout.left, y, theme.Text)
		y += line
	}
	y += line / 2
	for _, paragraph := range layout.text {
		ask.drawText(screen, paragraph, layout.left, y, theme.Dim)
		y += line
	}
	// The answer Enter gives is lit; a risky yes is edged in the
	// problem's colour.
	yesEdge, noEdge := theme.Accent, theme.Border
	if ask.question.Risky {
		yesEdge, noEdge = theme.Problem, theme.Accent
	}
	for _, button := range []struct {
		box  stdimage.Rectangle
		name string
		edge color.Color
	}{{layout.yes, ask.question.Yes, yesEdge}, {layout.no, ask.question.No, noEdge}} {
		fillRect(screen, button.box.Inset(-border), button.edge)
		fillRect(screen, button.box, theme.Raised)
		width := text.Advance(button.name, *ask.face)
		ask.drawText(screen, button.name, float64(button.box.Min.X)+(float64(button.box.Dx())-width)/2, float64(button.box.Min.Y), theme.Text)
	}
	ask.drawText(screen, ask.hint(), layout.left, layout.hintTop, theme.Dim)
}

func (ask *Ask) drawText(screen *ebiten.Image, value string, left float64, top float64, colour color.Color) {
	metrics := (*ask.face).Metrics()
	height := math.Ceil(metrics.HAscent + metrics.HDescent)
	options := &ask.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(left), math.Round(top+(ask.lineHeight()-height)/2))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *ask.face, options)
}
