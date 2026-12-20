package browser

import (
	"bytes"
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/imagefs"
	"github.com/wolfgarnet/pixframe/notice"
)

// viewer shows a file's first bytes over the window: text with its lines
// numbered, or hex.
type viewer struct {
	browser *Browser
	open    bool
	node    *imagefs.Node
	found   content
	data    []byte
	// cut says the file has more than was read.
	cut   bool
	hex   bool
	lines []string
	// top is the first line on show, left the characters scrolled past.
	top  int
	left int
	// quiet ticks swallow the characters typed as it opened.
	quiet int
	// bounds, when set, is where it is placed; the window's otherwise.
	bounds  func() stdimage.Rectangle
	options text.DrawOptions
}

// hexWidth is the bytes on a line of hex.
const hexWidth = 16

// tabWidth is the spaces a tab is shown as.
const tabWidth = 4

// show opens the viewer on a file's bytes.
func (shown *viewer) show(node *imagefs.Node, found content, data []byte, options Options) {
	shown.open, shown.node, shown.found, shown.data = true, node, found, data
	shown.cut = int64(len(data)) < found.entry.Size
	shown.hex = !isText(data, shown.cut)
	shown.top, shown.left, shown.quiet = 0, 0, 2
	shown.makeLines()
}

func (shown *viewer) close() {
	shown.open, shown.node, shown.data, shown.lines = false, nil, nil, nil
}

// IsViewing says whether a file's contents are on show.
func (browser *Browser) IsViewing() bool { return browser.viewer.open }

// CloseView closes the file's contents.
func (browser *Browser) CloseView() { browser.viewer.close() }

// Viewed are the lines on show of the file viewed, as text or hex.
func (browser *Browser) Viewed() []string { return browser.viewer.lines }

// ShowHex shows the file viewed as hex, or as text again.
func (browser *Browser) ShowHex(hex bool) {
	browser.viewer.hex = hex
	browser.viewer.top, browser.viewer.left = 0, 0
	browser.viewer.makeLines()
}

// isText says whether bytes read as text: UTF-8, with no zero byte. A
// rune cut short where the read stopped doesn't count against them.
func isText(data []byte, cut bool) bool {
	if bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	if cut {
		for trim := 0; trim < utf8.UTFMax && len(data) > 0 && !utf8.Valid(data); trim++ {
			data = data[:len(data)-1]
		}
	}
	return utf8.Valid(data)
}

// makeLines makes the lines shown from the bytes read.
func (shown *viewer) makeLines() {
	shown.lines = nil
	if shown.hex {
		for start := 0; start < len(shown.data); start += hexWidth {
			shown.lines = append(shown.lines, hexLine(start, shown.data[start:min(start+hexWidth, len(shown.data))]))
		}
		return
	}
	value := strings.ReplaceAll(string(shown.data), "\t", strings.Repeat(" ", tabWidth))
	value = strings.TrimSuffix(value, "\n")
	for _, line := range strings.Split(value, "\n") {
		shown.lines = append(shown.lines, strings.TrimSuffix(line, "\r"))
	}
}

// hexLine is a line of hex: where it starts, its bytes, and those that
// print as themselves.
func hexLine(start int, data []byte) string {
	var line strings.Builder
	fmt.Fprintf(&line, "%08x  ", start)
	for index := range hexWidth {
		if index < len(data) {
			fmt.Fprintf(&line, "%02x ", data[index])
		} else {
			line.WriteString("   ")
		}
		if index == hexWidth/2-1 {
			line.WriteByte(' ')
		}
	}
	line.WriteString(" |")
	for _, value := range data {
		if value >= 0x20 && value < 0x7f {
			line.WriteByte(value)
		} else {
			line.WriteByte('.')
		}
	}
	line.WriteByte('|')
	return line.String()
}

// register adds the viewer over the window.
func (shown *viewer) register(window *pixframe.Window) {
	window.AddOverlay(pixframe.Overlay{
		Open:   func() bool { return shown.open },
		Update: shown.update,
		Draw:   shown.draw,
		Cursor: func(stdimage.Point) pixframe.Cursor { return pixframe.CursorDefault },
	})
}

// update reads this tick's keys and mouse.
func (shown *viewer) update() {
	if shown.quiet > 0 {
		shown.quiet--
		ebiten.AppendInputChars(nil)
	} else {
		for _, character := range ebiten.AppendInputChars(nil) {
			shown.Typed(character)
		}
	}
	modifiers := pixframe.HeldModifiers()
	for _, key := range []ebiten.Key{ebiten.KeyEscape, ebiten.KeyS, ebiten.KeyC} {
		if inpututil.IsKeyJustPressed(key) {
			shown.Key(key, modifiers)
			if !shown.open {
				return
			}
		}
	}
	for _, key := range []ebiten.Key{ebiten.KeyArrowUp, ebiten.KeyArrowDown, ebiten.KeyArrowLeft, ebiten.KeyArrowRight,
		ebiten.KeyPageUp, ebiten.KeyPageDown, ebiten.KeyHome, ebiten.KeyEnd} {
		if repeated(key) {
			shown.Key(key, modifiers)
		}
	}
	if horizontal, vertical := ebiten.Wheel(); horizontal != 0 || vertical != 0 {
		if ebiten.IsKeyPressed(ebiten.KeyShift) {
			horizontal, vertical = vertical, 0
		}
		shown.scroll(-int(vertical*3), -int(horizontal*4))
	}
	if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
		shown.Press(stdimage.Pt(ebiten.CursorPosition()))
	}
}

// repeated says whether a key was pressed this tick, or is held long
// enough to repeat.
func repeated(key ebiten.Key) bool {
	duration := inpututil.KeyPressDuration(key)
	if duration == 1 {
		return true
	}
	delay, interval := ebiten.TPS()*2/5, max(1, ebiten.TPS()/25)
	return duration > delay && (duration-delay)%interval == 0
}

// Key acts on a key: Escape closes; the arrows, Page Up and Down, Home
// and End scroll; Ctrl+S saves the file, Ctrl+C copies its path.
func (shown *viewer) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	if modifiers.Control {
		switch key {
		case ebiten.KeyS:
			shown.browser.SaveFile()
		case ebiten.KeyC:
			shown.browser.CopyPath()
		}
		return
	}
	page := shown.pageLines()
	switch key {
	case ebiten.KeyEscape:
		shown.close()
	case ebiten.KeyArrowUp:
		shown.scroll(-1, 0)
	case ebiten.KeyArrowDown:
		shown.scroll(1, 0)
	case ebiten.KeyPageUp:
		shown.scroll(-page, 0)
	case ebiten.KeyPageDown:
		shown.scroll(page, 0)
	case ebiten.KeyHome:
		shown.top, shown.left = 0, 0
	case ebiten.KeyEnd:
		shown.scroll(len(shown.lines), 0)
	case ebiten.KeyArrowLeft:
		shown.scroll(0, -8)
	case ebiten.KeyArrowRight:
		shown.scroll(0, 8)
	}
}

// Typed acts on a character: h shows the file as hex, or as text again.
func (shown *viewer) Typed(character rune) {
	if character == 'h' {
		shown.browser.ShowHex(!shown.hex)
	}
}

// Press closes the viewer when the press is outside it.
func (shown *viewer) Press(point stdimage.Point) {
	if !point.In(shown.layOut().box) {
		shown.close()
	}
}

// scroll moves the lines on show, and the text sideways, keeping them in
// range.
func (shown *viewer) scroll(lines int, characters int) {
	shown.top = max(0, min(shown.top+lines, len(shown.lines)-shown.pageLines()))
	widest := 0
	for _, line := range shown.lines {
		widest = max(widest, utf8.RuneCountInString(line))
	}
	shown.left = max(0, min(shown.left+characters, widest-shown.pageColumns()))
}

// geometry -----------------------------------------------------------

type viewerLayout struct {
	box, header, body, footer stdimage.Rectangle
	gutter                    float64
}

func (shown *viewer) face() *text.Face { return shown.browser.kit.MonoFace() }

func (shown *viewer) lineHeight() float64 {
	metrics := (*shown.face()).Metrics()
	return math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.3)
}

func (shown *viewer) character() float64 { return text.Advance("0", *shown.face()) }

func (shown *viewer) layOut() viewerLayout {
	bounds := stdimage.Rect(0, 0, 1024, 768)
	switch {
	case shown.bounds != nil:
		bounds = shown.bounds()
	case shown.browser.window != nil:
		bounds = shown.browser.window.Bounds()
	}
	scale := shown.browser.kit.Factor()
	inset := max(int(24*scale), bounds.Dx()/20)
	box := bounds.Inset(inset)
	line := int(shown.lineHeight())
	pad := int(10 * scale)
	header := stdimage.Rect(box.Min.X, box.Min.Y, box.Max.X, box.Min.Y+line+2*pad)
	footer := stdimage.Rect(box.Min.X, box.Max.Y-line-pad, box.Max.X, box.Max.Y)
	body := stdimage.Rect(box.Min.X+pad, header.Max.Y+pad/2, box.Max.X-pad, footer.Min.Y)
	digits := len(strconv.Itoa(max(1, len(shown.lines))))
	gutter := float64(digits+2) * shown.character()
	if shown.hex {
		gutter = 0 // a hex line says where it starts
	}
	return viewerLayout{box: box, header: header, body: body, footer: footer, gutter: gutter}
}

func (shown *viewer) pageLines() int {
	return max(1, int(float64(shown.layOut().body.Dy())/shown.lineHeight()))
}

func (shown *viewer) pageColumns() int {
	layout := shown.layOut()
	return max(1, int((float64(layout.body.Dx())-layout.gutter)/shown.character()))
}

// drawing ------------------------------------------------------------

// title says what is shown: the path, its size, how it was come to.
func (shown *viewer) title() string {
	parts := []string{"/" + shown.node.Path(), files.Size(shown.found.entry.Size)}
	if shown.found.how != "" {
		parts = append(parts, shown.found.how)
	}
	return strings.Join(parts, "  ·  ")
}

// footText says how much is shown, and the keys.
func (shown *viewer) footText() string {
	var parts []string
	if shown.cut {
		parts = append(parts, fmt.Sprintf("The first %s of %s", files.Size(int64(len(shown.data))), files.Size(shown.found.entry.Size)))
	}
	if len(shown.data) == 0 {
		parts = append(parts, "Empty")
	}
	kind := "h: as hex"
	if shown.hex {
		kind = "h: as text"
	}
	parts = append(parts, kind, "ctrl+s: save as", "ctrl+c: copy the path", "esc: close")
	return strings.Join(parts, "  ·  ")
}

func (shown *viewer) draw(screen *ebiten.Image) {
	theme := shown.browser.kit.Theme
	layout := shown.layOut()
	fill(screen, screen.Bounds(), theme.Overlay)
	fill(screen, layout.box, theme.Background)
	frame(screen, layout.box, max(1, int(math.Round(shown.browser.kit.Factor()))), theme.Border)
	fill(screen, layout.header, theme.HeaderBackground)
	pad := 10 * shown.browser.kit.Factor()
	shown.drawText(screen, shown.title(), float64(layout.header.Min.X)+pad, float64(layout.header.Min.Y)+pad, theme.Text)

	body := screen.SubImage(layout.body).(*ebiten.Image)
	height := shown.lineHeight()
	for slot := range shown.pageLines() {
		at := shown.top + slot
		if at >= len(shown.lines) {
			break
		}
		top := float64(layout.body.Min.Y) + float64(slot)*height
		if !shown.hex {
			number := strconv.Itoa(at + 1)
			x := float64(layout.body.Min.X) + layout.gutter - 2*shown.character() - text.Advance(number, *shown.face())
			shown.drawText(body, number, x, top, theme.Dim)
		}
		line := []rune(shown.lines[at])
		line = line[min(shown.left, len(line)):]
		shown.drawText(body, string(line), float64(layout.body.Min.X)+layout.gutter, top, theme.Text)
	}
	shown.drawText(screen, shown.footText(), float64(layout.footer.Min.X)+pad, float64(layout.footer.Min.Y), theme.Dim)
}

func (shown *viewer) drawText(screen *ebiten.Image, value string, x float64, top float64, colour color.Color) {
	options := &shown.options
	options.GeoM.Reset()
	options.GeoM.Translate(math.Round(x), math.Round(top))
	options.ColorScale.Reset()
	options.ColorScale.ScaleWithColor(colour)
	text.Draw(screen, value, *shown.face(), options)
}

func (browser *Browser) notices() *notice.Board {
	if browser.window == nil {
		return nil
	}
	return &browser.window.Notices
}

func fill(screen *ebiten.Image, rect stdimage.Rectangle, colour color.Color) {
	vector.FillRect(screen, float32(rect.Min.X), float32(rect.Min.Y), float32(rect.Dx()), float32(rect.Dy()), colour, false)
}

// frame draws a rectangle's edge, width wide, inside it.
func frame(screen *ebiten.Image, rect stdimage.Rectangle, width int, colour color.Color) {
	fill(screen, stdimage.Rect(rect.Min.X, rect.Min.Y, rect.Max.X, rect.Min.Y+width), colour)
	fill(screen, stdimage.Rect(rect.Min.X, rect.Max.Y-width, rect.Max.X, rect.Max.Y), colour)
	fill(screen, stdimage.Rect(rect.Min.X, rect.Min.Y, rect.Min.X+width, rect.Max.Y), colour)
	fill(screen, stdimage.Rect(rect.Max.X-width, rect.Min.Y, rect.Max.X, rect.Max.Y), colour)
}
