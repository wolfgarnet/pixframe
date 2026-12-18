package main

import (
	stdimage "image"
	"os"
	"path/filepath"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/atomicfile"
	"github.com/wolfgarnet/pixframe/files"
	"github.com/wolfgarnet/pixframe/textedit/editor"
	"github.com/wolfgarnet/pixframe/widgets"
)

// notesExtensions are the files the notes open and save as.
var notesExtensions = []string{".txt", ".md"}

// makeNotes makes the Notes tab: text written in the window and kept in
// a file. While it differs from the file, the title is marked and
// quitting asks.
func (example *example) makeNotes(kit widgets.Kit) *widget.Container {
	theme := example.theme
	example.notes = editor.New(editor.Options{
		Face: *kit.MonoFace(),
		Colours: editor.Colours{
			Background: theme.Background, Text: theme.Text, Placeholder: theme.Dim,
			Caret: theme.Text, Selection: theme.Selection,
		},
		Padding:     int(6 * kit.Factor()),
		Placeholder: "Click to write notes",
		MaxLines:    16,
		TabWidth:    4,
		Copy:        func(value string) { kit.Copy(value, nil) },
		Paste:       kit.Paste,
		// ctrl+s saves while writing, when the window's keys don't run.
		Intercept: func(key ebiten.Key, shift bool, control bool) bool {
			if control && key == ebiten.KeyS {
				example.saveNotes()
				return true
			}
			return false
		},
	})
	// The editor is as wide as the page; left to itself it is as narrow
	// as it can be, and wraps every few characters.
	page := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false}),
		widget.GridLayoutOpts.Padding(kit.InsetsSimple(6)),
	)))
	widgets.Keep(kit, example.notes, func(target *editor.Editor, scale float64) {
		target.Rescale(*kit.MonoFace(), int(6*scale))
	})
	page.AddChild(example.notes)
	example.window.AddKeyTaker(example.notes.IsFocused)
	// A press elsewhere gives the window its keys back.
	example.window.AddPoll(func() {
		point := stdimage.Pt(ebiten.CursorPosition())
		if example.notes.IsFocused() && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !point.In(example.notes.GetWidget().Rect) {
			example.notes.Focus(false)
		}
	})
	example.window.AddEscape(pixframe.Closes(example.notes.IsFocused, func() { example.notes.Focus(false) }))
	example.window.Unsaved = example.unsaved
	example.window.SetTitle(example.title())
	return page
}

// unsaved names what holds work not saved: the notes, the shop's
// settings.
func (example *example) unsaved() []string {
	unsaved := example.notesUnsaved()
	if example.shop != nil && len(example.shop.Modified()) > 0 {
		unsaved = append(unsaved, "Shop settings")
	}
	return unsaved
}

// notesUnsaved names the notes while they differ from their file.
func (example *example) notesUnsaved() []string {
	if example.notes.GetText() == example.notesSaved {
		return nil
	}
	return []string{"Notes"}
}

// title is the window's title: the example, and the notes' file.
func (example *example) title() string {
	if example.notesPath == "" {
		return "pixframe example"
	}
	return "pixframe example — " + filepath.Base(example.notesPath)
}

// notesShown makes what the notes are part of the title and the menus.
func (example *example) notesShown() {
	example.window.SetTitle(example.title())
	if example.menus != nil {
		example.menus.SetMenus(example.menuList())
	}
}

// notesFolder is where the files dialog starts: the notes' folder.
func (example *example) notesFolder() string {
	if example.notesPath == "" {
		return ""
	}
	return filepath.Dir(example.notesPath)
}

// newNotes starts empty notes, asking first while they are unsaved.
func (example *example) newNotes() {
	example.window.ConfirmUnsaved("Start new notes?", "Start new", func() {
		example.notes.SetText("")
		example.notesPath, example.notesSaved = "", ""
		example.notesShown()
	})
}

// openNotes picks notes to open, asking first while they are unsaved.
func (example *example) openNotes() {
	example.window.ConfirmUnsaved("Open other notes?", "Open", func() {
		example.picker.Open(files.Request{Title: "Open notes", Folder: example.notesFolder(), Extensions: notesExtensions}, example.loadNotes)
	})
}

// openRecent opens notes opened before, asking first while they are
// unsaved.
func (example *example) openRecent(path string) {
	example.window.ConfirmUnsaved("Open other notes?", "Open", func() { example.loadNotes(path) })
}

// loadNotes reads notes from a file. One that can't be read leaves the
// recent files.
func (example *example) loadNotes(path string) {
	data, err := os.ReadFile(path)
	if err != nil {
		example.recent.Remove(path)
		example.notesShown()
		example.window.Notices.Notify("Not opened: " + err.Error())
		return
	}
	example.notes.SetText(string(data))
	// The editor tidies line ends; what it holds is what counts as saved.
	example.notesPath, example.notesSaved = path, example.notes.GetText()
	example.recent.Add(path)
	example.notesShown()
}

// saveNotes saves the notes to their file, or asks where when they have
// none.
func (example *example) saveNotes() {
	if example.notesPath == "" {
		example.saveNotesAs()
		return
	}
	example.writeNotes(example.notesPath)
}

// saveNotesAs asks where to save the notes, and saves them there.
func (example *example) saveNotesAs() {
	name := "notes.txt"
	if example.notesPath != "" {
		name = filepath.Base(example.notesPath)
	}
	example.picker.Open(files.Request{Kind: files.SaveFile, Title: "Save the notes", Folder: example.notesFolder(), Name: name, Extensions: notesExtensions}, example.writeNotes)
}

// writeNotes writes the notes to a file, which becomes theirs.
func (example *example) writeNotes(path string) {
	text := example.notes.GetText()
	if err := atomicfile.Write(path, []byte(text), 0o644); err != nil {
		example.window.Notices.Notify("Not saved: " + err.Error())
		return
	}
	example.notesPath, example.notesSaved = path, text
	example.recent.Add(path)
	example.notesShown()
	example.window.Notices.Notify("Saved " + filepath.Base(path))
}
