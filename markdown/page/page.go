// Package page shows Markdown as a page in the window, scrolled: a text
// given, or a file read again when it changes.
//
// Its options are plain data with JSON names, so a recipe can set them.
package page

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/help"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Options say what the page shows: Text, or the file at File.
type Options struct {
	// Text is the Markdown shown.
	Text string `json:"text,omitempty"`
	// File is a Markdown file shown in place of Text, read again when it
	// changes; a leading ~ is the home folder.
	File string `json:"file,omitempty"`
}

// watchEvery is how many ticks pass between looks at the file.
const watchEvery = 60

// Page is Markdown shown. Make it with New, place Container, and
// register it.
type Page struct {
	kit    widgets.Kit
	window *pixframe.Window
	area   *widget.TextArea
	path   string
	source string
	// modified is the file's time when it was read, and colours the
	// theme's text when the page was rendered, so either changed renders
	// it again.
	modified time.Time
	colours  string
	ticks    int
}

// New makes a page of text, or of the file at path when path isn't "".
// path is the system's: see recipe.Path for a recipe's.
func New(kit widgets.Kit, text string, path string) (*Page, error) {
	page := &Page{kit: kit, source: text, path: path}
	if path != "" {
		if err := page.read(); err != nil {
			return nil, err
		}
	}
	theme := kit.Theme
	background := image.NewNineSliceColor(theme.Background)
	scale := kit.Factor()
	page.area = widget.NewTextArea(
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
		widget.TextAreaOpts.SliderParams(kit.SliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.VerticalScrollMode(widget.ScrollBeginning),
		// Markdown renders for one monospaced font.
		widget.TextAreaOpts.FontFace(kit.MonoFace()),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(12 * scale), Right: int(12 * scale), Top: int(8 * scale), Bottom: int(8 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(true),
	)
	page.render()
	return page, nil
}

// read reads the file. One not there, yet or any more, says so, and is
// watched for.
func (page *Page) read() error {
	info, err := os.Stat(page.path)
	if errors.Is(err, fs.ErrNotExist) {
		page.source, page.modified = "_"+filepath.Base(page.path)+" isn't there._", time.Time{}
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", page.path, err)
	}
	if info.IsDir() {
		return fmt.Errorf("reading %s: %w", page.path, errors.New("a folder, not a file"))
	}
	data, err := os.ReadFile(page.path)
	if err != nil {
		return fmt.Errorf("reading %s: %w", page.path, err)
	}
	page.source, page.modified = string(data), info.ModTime()
	return nil
}

// render shows the source in the theme's colours.
func (page *Page) render() {
	page.colours = look.Format(page.kit.Theme.Text)
	page.area.SetText(help.GuideText(page.kit.Theme, page.source, ""))
}

// Container is the page, to place.
func (page *Page) Container() widget.PreferredSizeLocateableWidget { return page.area }

// Shown is the page's text as shown, its colours' codes in it.
func (page *Page) Shown() string { return page.area.GetText() }

// Source is the Markdown shown.
func (page *Page) Source() string { return page.source }

// SetText shows another Markdown text.
func (page *Page) SetText(text string) {
	page.source = text
	page.render()
}

// Register watches the file and the theme, to render the page again
// when either changes.
func (page *Page) Register(window *pixframe.Window) {
	page.window = window
	window.AddPoll(page.watch)
}

// watch renders the page again when the theme switched, and now and
// then, when the file changed.
func (page *Page) watch() {
	if look.Format(page.kit.Theme.Text) != page.colours {
		page.render()
	}
	page.ticks++
	if page.path == "" || page.ticks%watchEvery != 0 {
		return
	}
	if info, err := os.Stat(page.path); err == nil && !info.ModTime().Equal(page.modified) {
		page.Reload()
	}
}

// Reload reads the file again; one that can't be read is a notice, the
// page as it was.
func (page *Page) Reload() {
	if page.path == "" {
		return
	}
	if err := page.read(); err != nil {
		if page.window != nil {
			page.window.Notices.Notify("Not read again: " + err.Error())
		}
		return
	}
	page.render()
}

// Actions are what can be done with the page: read its file again.
func (page *Page) Actions() []pixframe.Action {
	if page.path == "" {
		return nil
	}
	return []pixframe.Action{{Name: "Read " + filepath.Base(page.path) + " again", Key: "F5", Run: page.Reload}}
}
