package pixframe

import (
	stdimage "image"
	"image/color"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/crash"
	"github.com/wolfgarnet/pixframe/fonts"
)

// The crash screen's colours: its own, as the theme may be what broke.
var (
	crashBackground = color.NRGBA{R: 0x1e, G: 0x1f, B: 0x24, A: 0xff}
	crashText       = color.NRGBA{R: 0xe6, G: 0xe6, B: 0xe6, A: 0xff}
	crashDim        = color.NRGBA{R: 0x9a, G: 0x9c, B: 0xa3, A: 0xff}
	crashButton     = color.NRGBA{R: 0x8c, G: 0x2f, B: 0x2f, A: 0xff}
)

// GuardCrashes turns the crash guard on: a panic in the window's update
// or draw, the app's included, or in any goroutine whose root defers
// crash.Recover, writes a report and puts up the crash screen in place of
// the app. Quit there, or Escape, ends the run with a *crash.Error. Call
// it in main, not in tests: there a panic should stay one.
func (window *Window) GuardCrashes() {
	window.guarded = true
}

// Crashed says whether the window shows the crash screen.
func (window *Window) Crashed() bool {
	return window.crashed
}

// guardedUpdate is the window's tick, a panic in it a crash.
func (window *Window) guardedUpdate() error {
	defer crash.Recover("window's update", nil)
	return window.update()
}

// guardedDraw is the window's drawing, a panic in it a crash.
func (window *Window) guardedDraw(screen *ebiten.Image) {
	defer crash.Recover("window's drawing", nil)
	window.draw(screen)
}

// noticeCrash turns to the crash screen once the process has crashed,
// and says whether it has.
func (window *Window) noticeCrash() bool {
	if window.crashed {
		return true
	}
	select {
	case <-crash.Crashed():
	default:
		return false
	}
	window.crashReport, _ = crash.Last()
	window.crashed = true
	// The UI set the cursor; it no longer runs to set it back.
	ebiten.SetCursorShape(ebiten.CursorShapeDefault)
	ebiten.SetCursorMode(ebiten.CursorModeVisible)
	return true
}

// updateCrashed waits on the crash screen: Escape, Quit or the close
// button ends the run.
func (window *Window) updateCrashed() error {
	clicked := inpututil.IsMouseButtonJustReleased(ebiten.MouseButtonLeft) &&
		stdimage.Pt(ebiten.CursorPosition()).In(window.crashQuitButton())
	closing := window.closingHandled && ebiten.IsWindowBeingClosed()
	return window.leaveCrash(inpututil.IsKeyJustPressed(ebiten.KeyEscape) || clicked || closing)
}

// leaveCrash ends the run when told to quit.
func (window *Window) leaveCrash(quit bool) error {
	if !quit {
		return nil
	}
	// Ended as any run ends, the close button handed back, but saying
	// it crashed.
	_ = window.end()
	return &crash.Error{Report: window.crashReport}
}

// crashScale is the scale the crash screen is drawn at.
func (window *Window) crashScale() float64 {
	if window.Scale <= 0 {
		return 1
	}
	return window.Scale
}

// crashQuitButton is where the Quit button is.
func (window *Window) crashQuitButton() stdimage.Rectangle {
	scale := window.crashScale()
	bounds := window.Bounds()
	width, height := int(96*scale), int(32*scale)
	margin := int(32 * scale)
	return stdimage.Rect(margin, bounds.Dy()-margin-height, margin+width, bounds.Dy()-margin)
}

// CrashLines is what the crash screen says.
func (window *Window) CrashLines() []string {
	report := window.crashReport
	name := "The app"
	if window.title != "" {
		name = window.title
	}
	place := "The report went to the console (stderr)."
	if report.Path != "" {
		place = "The report is in " + report.Path
	}
	return []string{
		name + " crashed, and can't go on.",
		"",
		"In the " + report.Where + ": " + report.Panic,
		"",
		place,
		"It says what happened; send it with a word on what you were doing.",
		"",
		"Escape or Quit closes the window.",
	}
}

// drawCrashed draws the crash screen with nothing of the app's.
func (window *Window) drawCrashed(screen *ebiten.Image) {
	screen.Fill(crashBackground)
	scale := window.crashScale()
	if window.crashFace == nil || window.crashFaceScale != scale {
		face, err := fonts.Face(0, 14*scale)
		if err != nil {
			return
		}
		window.crashFace, window.crashFaceScale = face, scale
	}
	margin := 32 * scale
	advance := text.Advance("m", window.crashFace)
	columns := max(20, int((float64(screen.Bounds().Dx())-2*margin)/max(1, advance)))
	lineHeight := window.crashFace.Metrics().HAscent + window.crashFace.Metrics().HDescent + 6*scale
	y := margin
	for index, line := range window.CrashLines() {
		colour := crashText
		if index > 0 {
			colour = crashDim
		}
		for _, part := range wrapColumns(line, columns) {
			options := &text.DrawOptions{}
			options.GeoM.Translate(margin, y)
			options.ColorScale.ScaleWithColor(colour)
			text.Draw(screen, part, window.crashFace, options)
			y += lineHeight
		}
	}
	button := window.crashQuitButton()
	vector.FillRect(screen, float32(button.Min.X), float32(button.Min.Y), float32(button.Dx()), float32(button.Dy()), crashButton, false)
	label := &text.DrawOptions{}
	labelWidth := text.Advance("Quit", window.crashFace)
	label.GeoM.Translate(float64(button.Min.X)+(float64(button.Dx())-labelWidth)/2, float64(button.Min.Y)+(float64(button.Dy())-lineHeight+6*scale)/2)
	label.ColorScale.ScaleWithColor(crashText)
	text.Draw(screen, "Quit", window.crashFace, label)
}

// wrapColumns breaks a line at spaces to fit columns characters, and a
// word longer than that where it must.
func wrapColumns(line string, columns int) []string {
	if len(line) <= columns {
		return []string{line}
	}
	var lines []string
	current := ""
	for _, word := range strings.Fields(line) {
		for len(word) > columns {
			if current != "" {
				lines = append(lines, current)
				current = ""
			}
			lines = append(lines, word[:columns])
			word = word[columns:]
		}
		switch {
		case current == "":
			current = word
		case len(current)+1+len(word) <= columns:
			current += " " + word
		default:
			lines = append(lines, current)
			current = word
		}
	}
	if current != "" {
		lines = append(lines, current)
	}
	return lines
}
