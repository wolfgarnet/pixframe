// Package history undoes and redoes what the user does to a document: a
// list of steps, each with its name, for Ctrl+Z, a menu and the title's
// unsaved mark. What a step changes is the app's: it gives a func to undo
// it and one to do it again. A text field's undo while typing is its own.
package history

import (
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/menu"
)

// DefaultLimit is how many steps are kept unless told otherwise.
const DefaultLimit = 200

// JoinWithin is how soon after the last a change to the same thing joins
// its step.
const JoinWithin = time.Second

// lost is the saved place when no undo or redo leads back to it.
const lost = -1

// Step is a change the user made. Name says what was done, as the menu
// shows it after "Undo:". Undo puts back what was there before, and Redo
// what was there after. Steps with the same Join, one soon after the
// other, become one, as a value stepped many times; "" never joins.
type Step struct {
	Name string
	Join string
	Undo func()
	Redo func()
}

// History is the steps done and undone. The zero value is ready, and
// saved.
type History struct {
	// Limit is how many steps are kept; DefaultLimit when 0.
	Limit int
	// OnChange is told after a step is added, undone or redone, and when
	// the document is saved: to set the menus again.
	OnChange func()
	// Typing says whether a text field has the keys, and so Ctrl+Z.
	// Unset, the window is asked. An app with a sheet sets it, since a
	// sheet has the keys on a marked row too, with no field open.
	Typing func() bool

	steps []Step
	// done is how many of the steps are done; those after are undone.
	done int
	// saved is what done was when the document was saved, or lost.
	saved int
	// open says the last step may still be joined, and added is when it
	// was last added to.
	open  bool
	added time.Time
	// running is set while a step's func runs.
	running bool
	// now is the clock, a test's when set.
	now func() time.Time
}

func (history *History) limit() int {
	if history.Limit > 0 {
		return history.Limit
	}
	return DefaultLimit
}

func (history *History) clock() time.Time {
	if history.now != nil {
		return history.now()
	}
	return time.Now()
}

// Add keeps a change just made as a step, and lets go of the steps
// undone. While a step is being undone or redone it does nothing, so a
// part that tells of the change that makes adds no step.
func (history *History) Add(step Step) {
	if history.running {
		return
	}
	now := history.clock()
	if history.joins(step, now) {
		history.steps[history.done-1].Redo = step.Redo
		history.added = now
		history.changed()
		return
	}
	if history.saved > history.done {
		history.saved = lost
	}
	// Cleared, so what the steps let go of hold isn't kept alive.
	clear(history.steps[history.done:])
	history.steps = append(history.steps[:history.done], step)
	history.done++
	if over := len(history.steps) - history.limit(); over > 0 {
		clear(history.steps[:over])
		history.steps = history.steps[over:]
		history.done -= over
		history.saved = max(lost, history.saved-over)
	}
	history.open, history.added = true, now
	history.changed()
}

// joins says whether a change goes into the last step. One saved since
// doesn't, so an undo leads back to what was saved.
func (history *History) joins(step Step, now time.Time) bool {
	return history.open && history.done > 0 && history.saved != history.done &&
		step.Join != "" && history.steps[history.done-1].Join == step.Join &&
		now.Sub(history.added) <= JoinWithin
}

// Break has the next change start a step of its own, however soon.
func (history *History) Break() { history.open = false }

// CanUndo says whether there is a step to undo.
func (history *History) CanUndo() bool { return history.done > 0 }

// CanRedo says whether there is a step to do again.
func (history *History) CanRedo() bool { return history.done < len(history.steps) }

// UndoName is the name of the step Undo undoes, or "".
func (history *History) UndoName() string {
	if !history.CanUndo() {
		return ""
	}
	return history.steps[history.done-1].Name
}

// RedoName is the name of the step Redo does again, or "".
func (history *History) RedoName() string {
	if !history.CanRedo() {
		return ""
	}
	return history.steps[history.done].Name
}

// Undo undoes the last step done; with none it does nothing.
func (history *History) Undo() {
	if history.running || !history.CanUndo() {
		return
	}
	history.done--
	history.run(history.steps[history.done].Undo)
}

// Redo does the last step undone again; with none it does nothing.
func (history *History) Redo() {
	if history.running || !history.CanRedo() {
		return
	}
	history.done++
	history.run(history.steps[history.done-1].Redo)
}

func (history *History) run(change func()) {
	history.open = false
	if change != nil {
		history.running = true
		// Deferred, so a panic the window catches doesn't leave it set.
		defer func() { history.running = false }()
		change()
		history.running = false
	}
	history.changed()
}

func (history *History) changed() {
	if history.OnChange != nil {
		history.OnChange()
	}
}

// MarkSaved says the document is saved as it is now.
func (history *History) MarkSaved() {
	history.saved = history.done
	history.changed()
}

// Unsaved says whether the document differs from what was saved: undone
// or redone back to there, it doesn't.
func (history *History) Unsaved() bool { return history.saved != history.done }

// Clear forgets every step, for another document opened, which is saved.
func (history *History) Clear() {
	history.steps, history.done, history.saved, history.open = nil, 0, 0, false
	history.changed()
}

// Items are Undo and Redo for a menu, named by their steps, "Undo: Delete
// card", and off with none. The app sets its menus again from OnChange.
func (history *History) Items() []menu.Item {
	return []menu.Item{
		{Name: named("&Undo", history.UndoName()), Key: "ctrl+z", Run: history.Undo, Off: !history.CanUndo()},
		{Name: named("&Redo", history.RedoName()), Key: "ctrl+y", Run: history.Redo, Off: !history.CanRedo()},
	}
}

func named(action string, step string) string {
	if step == "" {
		return action
	}
	return action + ": " + step
}

// Register binds the keys on the window: Ctrl+Z undoes, Ctrl+Y and
// Ctrl+Shift+Z redo. While a text field has the keys they are the
// field's.
func (history *History) Register(window *pixframe.Window) {
	window.AddOpener(func(typing bool) {
		if history.Typing != nil {
			typing = history.Typing()
		}
		if typing {
			return
		}
		for _, key := range []ebiten.Key{ebiten.KeyZ, ebiten.KeyY} {
			if inpututil.IsKeyJustPressed(key) {
				history.Key(key, pixframe.HeldModifiers())
				return
			}
		}
	})
}

// Key acts on a key: see Register.
func (history *History) Key(key ebiten.Key, modifiers pixframe.Modifiers) {
	switch {
	case !modifiers.Control || modifiers.Alt:
	case key == ebiten.KeyZ && !modifiers.Shift:
		history.Undo()
	case key == ebiten.KeyZ, key == ebiten.KeyY:
		history.Redo()
	}
}
