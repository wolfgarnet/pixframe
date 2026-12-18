package pixframe

import (
	stdimage "image"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// UnsavedMark is before the window's title while there is work not saved.
const UnsavedMark = "• "

// titleTicks is how often the title is looked at again: asking what is
// unsaved may walk all of an app's work, and a title needn't follow it
// sixty times a second.
const titleTicks = 15

// SetTitle names the window. The title is the name, with UnsavedMark
// before it while Unsaved names something.
func (window *Window) SetTitle(name string) {
	window.title = name
	window.showTitle()
}

// Title is the window's title as shown: the name given to SetTitle, marked
// while something is unsaved; "" before a name is given.
func (window *Window) Title() string {
	if window.title == "" {
		return ""
	}
	if len(window.unsaved()) > 0 {
		return UnsavedMark + window.title
	}
	return window.title
}

// showTitle gives the title to the window when it changed: the desktop
// redraws a title bar each time it is given one.
func (window *Window) showTitle() {
	if title := window.Title(); title != "" && title != window.shownTitle {
		window.shownTitle = title
		ebiten.SetWindowTitle(title)
	}
}

// updateTitle looks at the title now and then.
func (window *Window) updateTitle() {
	window.titleTick++
	if window.titleTick >= titleTicks {
		window.titleTick = 0
		window.showTitle()
	}
}

// unsaved is what Unsaved names, or nothing without it.
func (window *Window) unsaved() []string {
	if window.Unsaved == nil {
		return nil
	}
	return window.Unsaved()
}

// QuitNow ends the program at the next update without asking, for an app
// that has saved its work or means to drop it.
func (window *Window) QuitNow() {
	window.quitNow = true
}

// leave says whether the program may end now: it may when nothing is
// unsaved; otherwise the window asks, and ends it at the next update if
// told to.
func (window *Window) leave() bool {
	window.quitting = false
	unsaved := window.unsaved()
	if window.quitNow || len(unsaved) == 0 {
		return true
	}
	window.Ask(widgets.Question{
		Title: "Quit without saving?",
		Text:  unsavedText(unsaved, "Quitting now"),
		Yes:   "Quit",
		No:    "Stay",
		Risky: true,
	}, window.QuitNow)
	return false
}

// ConfirmUnsaved runs proceed at once when nothing is unsaved, and asks
// first otherwise, naming what would be lost: for what replaces work, as
// opening another file over one being edited. title is the question, as
// "Open another file?", and button the answer that goes on, as "Open".
func (window *Window) ConfirmUnsaved(title string, button string, proceed func()) {
	unsaved := window.unsaved()
	if len(unsaved) == 0 {
		proceed()
		return
	}
	window.Ask(widgets.Question{
		Title: title,
		Text:  unsavedText(unsaved, "Going on"),
		Yes:   button,
		No:    "Stay",
		Risky: true,
	}, proceed)
}

// unsavedText says what is unsaved and that doing so loses it. Naming it
// is the point: the work forgotten is rarely what is in front.
func unsavedText(unsaved []string, doing string) string {
	if len(unsaved) == 1 {
		return unsaved[0] + " has changes that are not saved. " + doing + " loses them."
	}
	return "These have changes that are not saved: " + strings.Join(unsaved, ", ") + ". " + doing + " loses them."
}

// Ask asks a question over everything but a block, and runs yes if the
// answer is yes. It is drawn in the window's theme.
func (window *Window) Ask(question widgets.Question, yes func()) {
	if window.ask == nil {
		theme := window.Theme
		if theme == nil {
			theme = &look.Dark
		}
		window.ask = widgets.NewAsk(widgets.Kit{Theme: theme, Scale: window.Scale, Scaling: window.following, Text: window.Face})
		window.askOverlay = &Overlay{
			Open:   window.ask.IsOpen,
			Update: func() { window.ask.Update(window.Bounds()) },
			Draw:   func(screen *ebiten.Image) { window.ask.Draw(screen, window.Bounds()) },
			Cursor: func(point stdimage.Point) Cursor {
				if window.ask.OnButton(point, window.Bounds()) {
					return CursorPointer
				}
				return CursorDefault
			},
		}
	}
	window.ask.Open(question, yes)
}

// Asking is the question the window asks, or nil.
func (window *Window) Asking() *widgets.Question {
	if window.ask == nil {
		return nil
	}
	return window.ask.Asked()
}

// Answer answers the window's question, as its buttons do.
func (window *Window) Answer(yes bool) {
	if window.ask != nil {
		window.ask.Answer(yes)
	}
}

// end ends the window's run. It hands the close button back first: a
// program that runs on after it, as a launcher the window was opened
// from, could not be closed otherwise.
func (window *Window) end() error {
	if window.closingHandled {
		ebiten.SetWindowClosingHandled(false)
		window.closingHandled = false
	}
	return ebiten.Termination
}

// watchClosing takes the window's close button while Unsaved is set, so
// it asks as quitting does; it says whether the program may end.
func (window *Window) watchClosing() bool {
	if window.Unsaved == nil {
		return false
	}
	if !window.closingHandled {
		ebiten.SetWindowClosingHandled(true)
		window.closingHandled = true
	}
	return ebiten.IsWindowBeingClosed() && window.leave()
}
