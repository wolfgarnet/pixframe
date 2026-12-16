package pixframe

import (
	"fmt"
	stdimage "image"
	"image/color"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Block is the window waiting on work: no input reaches it while any block
// is up. Blocks wait in line, the oldest on show; each is ended by its own
// handle, so work can only end the block it started.
type Block struct {
	Message string
	Started time.Time
	Options BlockOptions
}

// BlockOptions say what Escape and Enter do while a block is on show, and
// how the work goes. Each is nil for none.
type BlockOptions struct {
	// Cancel is what Escape does, and a click outside the box. Nil: the
	// work can't be cancelled, as with something sent that may already
	// have arrived.
	Cancel func()
	// Aside is what Enter does, letting the work go on behind the window.
	Aside func()
	// Detail, asked each frame, says how the work goes.
	Detail func() string
	// Progress, asked each frame, says how many of how many things are
	// done. With a total above zero, a bar under the message shows how
	// far the work has come, with "done of total · percent" under it.
	Progress func() (done int, total int)
}

// Block blocks the window while work runs, saying message. A block
// already up stays on show; this one waits in line behind it, its work
// running meanwhile.
func (window *Window) Block(message string, options BlockOptions) *Block {
	started := &Block{Message: message, Started: time.Now(), Options: options}
	window.blocks = append(window.blocks, started)
	return started
}

// EndBlock takes a block down. One already down, or nil, is no matter.
func (window *Window) EndBlock(ended *Block) {
	window.blocks = slices.DeleteFunc(window.blocks, func(up *Block) bool { return up == ended })
}

// ShownBlock is the block on show, the oldest, or nil.
func (window *Window) ShownBlock() *Block {
	if len(window.blocks) == 0 {
		return nil
	}
	return window.blocks[0]
}

// BlockedMessage is what the block on show says, or "".
func (window *Window) BlockedMessage() string {
	if shown := window.ShownBlock(); shown != nil {
		return shown.Message
	}
	return ""
}

// updateBlocked runs instead of the window's update while blocked: Escape
// cancels the block on show, and so does a click outside its box, and
// Enter sets its work aside, where it allows.
func (window *Window) updateBlocked() {
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		window.CancelBlock()
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		window.AsideBlock()
	}
	window.ClickBlocked(stdimage.Pt(ebiten.CursorPosition()),
		inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft), inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft))
}

// ClickBlocked acts on the mouse while blocked: a click outside the block's
// box, pressed and let go there, cancels it, as Escape does. A press that
// began before the block, or inside its box, cancels nothing.
func (window *Window) ClickBlocked(point stdimage.Point, pressed bool, released bool) {
	shown := window.ShownBlock()
	if shown == nil {
		window.pressedOutside = false
		return
	}
	outside := !point.In(window.blockedLayout(shown, window.Bounds()).box)
	if pressed {
		window.pressedOutside = outside
	}
	if released {
		if window.pressedOutside && outside {
			window.CancelBlock()
		}
		window.pressedOutside = false
	}
}

// CancelBlock ends the block on show and cancels its work, if it can be:
// what Escape does.
func (window *Window) CancelBlock() {
	shown := window.ShownBlock()
	if shown == nil || shown.Options.Cancel == nil {
		return
	}
	window.EndBlock(shown)
	shown.Options.Cancel()
}

// AsideBlock ends the block on show and lets its work go on behind the
// window, if it can: what Enter does.
func (window *Window) AsideBlock() {
	shown := window.ShownBlock()
	if shown == nil || shown.Options.Aside == nil {
		return
	}
	window.EndBlock(shown)
	shown.Options.Aside()
}

// work is something run in the background with the window blocked, and
// what to do on the UI's goroutine when it is done.
type work struct {
	result chan error
	done   func(err error)
	block  *Block
}

// RunBlocked runs task in the background, blocking the window and saying
// message, then done with its error, on the UI's goroutine. It can't be
// cancelled. A second while one runs is turned down with "Still busy"
// rather than put in line: such work is started by hand, so the person
// can start it again.
func (window *Window) RunBlocked(message string, task func() error, done func(err error)) {
	if window.working != nil {
		window.Notices.Notify("Still busy")
		return
	}
	result := make(chan error, 1)
	window.working = &work{result: result, done: done, block: window.Block(message, BlockOptions{})}
	go func() { result <- task() }()
}

// Working says whether work started by RunBlocked is still running.
func (window *Window) Working() bool {
	return window.working != nil
}

// pollWork finishes background work on the UI's goroutine, after the
// app's polls.
func (window *Window) pollWork() {
	current := window.working
	if current == nil {
		return
	}
	select {
	case err := <-current.result:
		window.working = nil
		window.EndBlock(current.block)
		current.done(err)
	default:
	}
}

// blockedScreen is where the blocked screen's parts go: its box, as drawn
// and as clicked, the sun's centre and size, and its lines of text and
// where they start.
type blockedScreen struct {
	left, top, right, bottom float64
	box                      stdimage.Rectangle
	border                   float32
	sunX, sunY, sun          float64
	lines                    []string
	// bar is the line the progress bar is drawn on, -1 for none, and
	// filled how much of it is done, from 0 to 1.
	bar            int
	filled         float64
	barWidth       float64
	textX, textTop float64
	lineHeight     float64
}

// blockedLayout lays out the blocked screen of a block in an area: a box
// in the middle, the sun beside what is going on, for how long, how it
// goes, and what Escape and Enter do.
func (window *Window) blockedLayout(shown *Block, bounds stdimage.Rectangle) blockedScreen {
	elapsed := time.Since(shown.Started)
	seconds := int(elapsed.Seconds())
	message := shown.Message + "…"
	if seconds > 0 {
		message += fmt.Sprintf(" %d:%02d", seconds/60, seconds%60)
	}
	lines := []string{message}
	bar, filled := -1, 0.0
	if shown.Options.Progress != nil {
		if done, total := shown.Options.Progress(); total > 0 {
			filled = math.Min(1, math.Max(0, float64(done)/float64(total)))
			bar = len(lines)
			lines = append(lines, "", fmt.Sprintf("%d of %d · %d%%", done, total, int(filled*100)))
		}
	}
	switch {
	case shown.Options.Detail != nil:
		lines = append(lines, strings.Split(shown.Options.Detail(), "\n")...)
	case shown.Options.Cancel != nil:
		lines = append(lines, "Escape or a click outside cancels")
	}
	lineHeight, textWidth := 0.0, 0.0
	if window.Face != nil {
		face := *window.Face
		metrics := face.Metrics()
		lineHeight = math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
		for _, line := range lines {
			textWidth = max(textWidth, text.Advance(line, face))
		}
	}
	barWidth := 0.0
	if bar >= 0 {
		barWidth = 280 * window.Scale
		textWidth = max(textWidth, barWidth)
	}
	// The sun is four lines high, whatever the face.
	sunSize := 4 * lineHeight
	padding := 16 * window.Scale
	gap := 16 * window.Scale
	height := max(lineHeight*float64(len(lines)), sunSize)
	boxWidth, boxHeight := sunSize+gap+textWidth+2*padding, height+2*padding
	x := float64(bounds.Min.X) + (float64(bounds.Dx())-boxWidth)/2
	y := float64(bounds.Min.Y) + (float64(bounds.Dy())-boxHeight)/2
	return blockedScreen{
		box:        stdimage.Rect(int(math.Floor(x)), int(math.Floor(y)), int(math.Ceil(x+boxWidth)), int(math.Ceil(y+boxHeight))),
		sunX:       x + padding + sunSize/2,
		sunY:       y + padding + height/2,
		sun:        sunSize,
		lines:      lines,
		bar:        bar,
		filled:     filled,
		barWidth:   barWidth,
		textX:      x + padding + sunSize + gap,
		textTop:    y + padding + (height-lineHeight*float64(len(lines)))/2,
		lineHeight: lineHeight,
		border:     float32(max(1, window.Scale)),
		left:       x,
		top:        y,
		right:      x + boxWidth,
		bottom:     y + boxHeight,
	}
}

// drawBlocked dims the window and draws the blocked screen over it.
func (window *Window) drawBlocked(screen *ebiten.Image) {
	shown := window.ShownBlock()
	if shown == nil || window.Face == nil || window.Theme == nil {
		return
	}
	theme := window.Theme
	bounds := screen.Bounds()
	vector.DrawFilledRect(screen, 0, 0, float32(bounds.Dx()), float32(bounds.Dy()), theme.Overlay, false)

	laid := window.blockedLayout(shown, bounds)
	left, top := float32(laid.left), float32(laid.top)
	width, height := float32(laid.right-laid.left), float32(laid.bottom-laid.top)
	vector.DrawFilledRect(screen, left, top, width, height, theme.Border, false)
	vector.DrawFilledRect(screen, left+laid.border, top+laid.border, width-2*laid.border, height-2*laid.border, theme.HeaderBackground, false)
	drawSun(screen, laid.sunX, laid.sunY, laid.sun, time.Since(shown.Started), theme.Creature, theme.HeaderBackground)

	if laid.bar >= 0 {
		barTop := laid.textTop + float64(laid.bar)*laid.lineHeight + laid.lineHeight*0.3
		barHeight := float32(laid.lineHeight * 0.4)
		vector.DrawFilledRect(screen, float32(laid.textX), float32(barTop), float32(laid.barWidth), barHeight, theme.Border, false)
		vector.DrawFilledRect(screen, float32(laid.textX), float32(barTop), float32(laid.barWidth*laid.filled), barHeight, theme.Link, false)
	}
	face := *window.Face
	for index, line := range laid.lines {
		colour := theme.Text
		if index > 0 {
			colour = theme.Dim
		}
		options := &text.DrawOptions{}
		options.GeoM.Translate(laid.textX, laid.textTop+float64(index)*laid.lineHeight)
		options.ColorScale.ScaleWithColor(colour)
		text.Draw(screen, line, face, options)
	}
}

// drawSun draws the sun about a centre, in a square of a size: its disc,
// its rays with round ends, and its face in the colour of what is behind
// it, as if cut out.
func drawSun(screen *ebiten.Image, centreX float64, centreY float64, size float64, elapsed time.Duration, colour color.Color, behind color.Color) {
	disc, rays := sun(elapsed, size)
	var path vector.Path
	for _, each := range rays {
		path.MoveTo(float32(centreX+each.fromX), float32(centreY+each.fromY))
		path.LineTo(float32(centreX+each.toX), float32(centreY+each.toY))
	}
	stroke := func(path *vector.Path, width float64, colour color.Color) {
		options := &vector.DrawPathOptions{AntiAlias: true}
		options.ColorScale.ScaleWithColor(colour)
		vector.StrokePath(screen, path, &vector.StrokeOptions{Width: float32(width), LineCap: vector.LineCapRound}, options)
	}
	stroke(&path, sunWidth*size, colour)
	vector.FillCircle(screen, float32(centreX), float32(centreY), float32(disc), colour, true)

	face := faceOf(elapsed, size)
	eyesY := centreY + face.eyesY
	if face.shut {
		var lids vector.Path
		for _, eyeX := range []float64{face.leftX, face.rightX} {
			lids.MoveTo(float32(centreX+eyeX-sunEye*size), float32(eyesY))
			lids.LineTo(float32(centreX+eyeX+sunEye*size), float32(eyesY))
		}
		stroke(&lids, sunLine*size, behind)
	} else {
		for _, eyeX := range []float64{face.leftX, face.rightX} {
			vector.FillCircle(screen, float32(centreX+eyeX), float32(eyesY), float32(sunEye*size), behind, true)
		}
	}
	var smile vector.Path
	smile.Arc(float32(centreX), float32(centreY+face.smileY), float32(sunSmile*size), sunSmileFrom, sunSmileTo, vector.Clockwise)
	stroke(&smile, sunLine*size, behind)
}
