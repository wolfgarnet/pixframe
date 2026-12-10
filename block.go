package coreframe

import (
	"fmt"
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
	// Cancel is what Escape does. Nil: the work can't be cancelled, as
	// with something sent that may already have arrived.
	Cancel func()
	// Aside is what Enter does, letting the work go on behind the window.
	Aside func()
	// Detail, asked each frame, says how the work goes.
	Detail func() string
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
// cancels the block on show and Enter sets its work aside, where it allows.
func (window *Window) updateBlocked() {
	switch {
	case inpututil.IsKeyJustPressed(ebiten.KeyEscape):
		window.CancelBlock()
	case inpututil.IsKeyJustPressed(ebiten.KeyEnter) || inpututil.IsKeyJustPressed(ebiten.KeyNumpadEnter):
		window.AsideBlock()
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

// drawBlocked dims the window and says what is going on, for how long, how
// it goes, and what Escape and Enter do, the creature looking on.
func (window *Window) drawBlocked(screen *ebiten.Image) {
	shown := window.ShownBlock()
	if shown == nil || window.Face == nil || window.Theme == nil {
		return
	}
	theme := window.Theme
	bounds := screen.Bounds()
	vector.DrawFilledRect(screen, 0, 0, float32(bounds.Dx()), float32(bounds.Dy()), theme.Overlay, false)

	elapsed := time.Since(shown.Started)
	seconds := int(elapsed.Seconds())
	message := shown.Message + "…"
	if seconds > 0 {
		message += fmt.Sprintf(" %d:%02d", seconds/60, seconds%60)
	}
	lines := []string{message}
	switch {
	case shown.Options.Detail != nil:
		lines = append(lines, strings.Split(shown.Options.Detail(), "\n")...)
	case shown.Options.Cancel != nil:
		lines = append(lines, "Escape cancels")
	}
	face := *window.Face
	metrics := face.Metrics()
	lineHeight := math.Ceil(math.Ceil(metrics.HAscent+metrics.HDescent) * 1.4)
	ghost := creature(elapsed)
	textWidth := 0.0
	for _, line := range lines {
		textWidth = max(textWidth, text.Advance(line, face))
	}
	ghostWidth := text.Advance(ghost[0], face)
	padding := 16 * window.Scale
	gap := 12 * window.Scale
	height := lineHeight * float64(max(len(lines), len(ghost)))
	boxWidth, boxHeight := ghostWidth+gap+textWidth+2*padding, height+2*padding
	x := (float64(bounds.Dx()) - boxWidth) / 2
	y := (float64(bounds.Dy()) - boxHeight) / 2
	vector.DrawFilledRect(screen, float32(x), float32(y), float32(boxWidth), float32(boxHeight), theme.Border, false)
	border := float32(max(1, window.Scale))
	vector.DrawFilledRect(screen, float32(x)+border, float32(y)+border, float32(boxWidth)-2*border, float32(boxHeight)-2*border, theme.HeaderBackground, false)

	draw := func(line string, left float64, top float64, colour color.Color) {
		options := &text.DrawOptions{}
		options.GeoM.Translate(left, top)
		options.ColorScale.ScaleWithColor(colour)
		text.Draw(screen, line, face, options)
	}
	ghostTop := y + padding + (height-lineHeight*float64(len(ghost)))/2
	for index, line := range ghost {
		draw(line, x+padding, ghostTop+float64(index)*lineHeight, theme.Creature)
	}
	textTop := y + padding + (height-lineHeight*float64(len(lines)))/2
	for index, line := range lines {
		colour := theme.Text
		if index > 0 {
			colour = theme.Dim
		}
		draw(line, x+padding+ghostWidth+gap, textTop+float64(index)*lineHeight, colour)
	}
}
