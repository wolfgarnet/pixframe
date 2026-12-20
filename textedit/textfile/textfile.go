// Package textfile edits a text file in place: the editor filling its
// place, the file saved whole or reverted, and quitting asked about while
// it is changed.
//
// Its options are plain data with JSON names, so a recipe can set them.
package textfile

import (
	"errors"
	"fmt"
	stdimage "image"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/atomicfile"
	"github.com/wolfgarnet/pixframe/textedit/editor"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Options say which file is edited, and how.
type Options struct {
	// File is the file edited; a leading ~ is the home folder. One not
	// there yet is made when saved.
	File string `json:"file"`
	// Placeholder shows while the text is empty; "Click to write" by
	// default.
	Placeholder string `json:"placeholder,omitempty"`
	// TabWidth is the columns between tab stops; 4 by default.
	TabWidth int `json:"tabWidth,omitempty"`
}

// File is a text file edited. Make it with New, place Container, and
// register it.
type File struct {
	kit     widgets.Kit
	window  *pixframe.Window
	editor  *editor.Editor
	page    *widget.Container
	path    string
	options Options
	// saved is the text as the file has it.
	saved string
}

// New reads the file at path (one not there is empty) and makes its
// editor. path is the system's: see recipe.Path for a recipe's.
func New(kit widgets.Kit, path string, options Options) (*File, error) {
	if path == "" {
		return nil, errors.New("no file to edit")
	}
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("reading %s: %w", path, err)
	}
	if options.Placeholder == "" {
		options.Placeholder = "Click to write"
	}
	if options.TabWidth <= 0 {
		options.TabWidth = 4
	}
	file := &File{kit: kit, path: path, options: options, saved: string(data)}
	theme := kit.Theme
	file.editor = editor.New(editor.Options{
		Face: *kit.MonoFace(),
		Colours: editor.Colours{
			Background: theme.Background, Text: theme.Text, Placeholder: theme.Dim,
			Caret: theme.Text, Selection: theme.Selection,
		},
		Padding:     int(6 * kit.Factor()),
		Placeholder: options.Placeholder,
		MaxLines:    1,
		Fill:        true,
		TabWidth:    options.TabWidth,
		Copy:        func(value string) { kit.Copy(value, nil) },
		Paste:       kit.Paste,
		// Ctrl+S saves while writing, when the window's keys don't run.
		Intercept: func(key ebiten.Key, shift bool, control bool) bool {
			if control && key == ebiten.KeyS {
				file.SaveAndSay()
				return true
			}
			return false
		},
	})
	file.editor.SetText(file.saved)
	widgets.Keep(kit, file.editor, func(target *editor.Editor, scale float64) {
		target.Rescale(*kit.MonoFace(), int(6*scale))
	})
	file.page = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1),
		widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
		widget.GridLayoutOpts.Padding(kit.InsetsSimple(6)),
	)))
	file.page.AddChild(file.editor)
	return file, nil
}

// Container is the editor, to place.
func (file *File) Container() *widget.Container { return file.page }

// Editor is the editor, for an app that works with its text.
func (file *File) Editor() *editor.Editor { return file.editor }

// Register gives the window's keys to the editor while it has them back
// by Escape or a click elsewhere.
func (file *File) Register(window *pixframe.Window) {
	file.window = window
	window.AddKeyTaker(file.editor.IsFocused)
	window.AddEscape(pixframe.Closes(file.editor.IsFocused, func() { file.editor.Focus(false) }))
	window.AddPoll(func() {
		point := stdimage.Pt(ebiten.CursorPosition())
		if file.editor.IsFocused() && inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !point.In(file.editor.GetWidget().Rect) {
			file.editor.Focus(false)
		}
	})
}

// Path is the file's path.
func (file *File) Path() string { return file.path }

// Text is the text as it is now.
func (file *File) Text() string { return file.editor.GetText() }

// Changed says whether the text differs from the file's.
func (file *File) Changed() bool { return file.editor.GetText() != file.saved }

// Save writes the text to the file, whole or not at all; a file that was
// there keeps its mode.
func (file *File) Save() error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(file.path); err == nil {
		mode = info.Mode().Perm()
	}
	text := file.editor.GetText()
	if err := atomicfile.Write(file.path, []byte(text), mode); err != nil {
		return err
	}
	file.saved = text
	return nil
}

// SaveAndSay saves, and says so, or what went wrong, in a notice.
func (file *File) SaveAndSay() {
	if err := file.Save(); err != nil {
		file.say("Not saved: " + err.Error())
		return
	}
	file.say("Saved " + filepath.Base(file.path))
}

// Revert puts back the text the file has.
func (file *File) Revert() {
	file.editor.SetText(file.saved)
	file.say("Back to " + filepath.Base(file.path) + " as saved")
}

func (file *File) say(message string) {
	if file.window != nil {
		file.window.Notices.Notify(message)
	}
}

// Actions are what can be done with the file.
func (file *File) Actions() []pixframe.Action {
	return []pixframe.Action{
		{Name: "Save", Key: "ctrl+s", Run: file.SaveAndSay},
		{Name: "Revert to saved", Run: file.Revert},
	}
}

// Summary says which file it is, and whether it is changed, for the
// status bar.
func (file *File) Summary() string {
	if file.Changed() {
		return filepath.Base(file.path) + " — changed"
	}
	return filepath.Base(file.path)
}

// Unsaved names the file while it is changed, so quitting asks first.
func (file *File) Unsaved() []string {
	if file.Changed() {
		return []string{filepath.Base(file.path)}
	}
	return nil
}
