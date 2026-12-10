// Package help is a page over the window that lists an app's keys, in
// sections, with a filter.
package help

import (
	stdimage "image"
	"strings"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe"
	"github.com/wolfgarnet/goreview/coreframe/keys"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/markdown"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

// Key is a key and what it does.
type Key struct {
	Key  string
	Does string
}

// Section is a group of keys under a heading, such as where they work.
type Section struct {
	Name string
	Keys []Key
}

// Page lists the keys over the window, with a filter. Escape, ? or F1, or
// a click outside it, closes it.
type Page struct {
	theme    *look.Theme
	sections []Section
	ui       *ebitenui.UI
	page     *widget.Container
	input    *widget.TextInput
	area     *widget.TextArea
	open     bool
	// focusPending focuses the filter on the next update.
	focusPending bool
	// opening says the page opened this tick: the key that opened it is
	// still down, and must not close it again.
	opening bool
}

const placeholder = "Filter keys — Escape, ? or F1 closes"

// New makes the page, closed, in the kit's style.
func New(kit widgets.Kit, face *text.Face, sections []Section) *Page {
	theme := kit.Theme
	scale := kit.Scale
	help := &Page{theme: theme, sections: sections}

	title := widget.NewText(widget.TextOpts.Text("Keys", face, theme.Text),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(8 * scale), Bottom: int(4 * scale)}))
	background := image.NewNineSliceColor(theme.Background)
	help.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle: theme.Text, Disabled: theme.Dim, Caret: theme.Text, DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{Idle: background, Disabled: background}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder(placeholder),
		widget.TextInputOpts.ChangedHandler(func(args *widget.TextInputChangedEventArgs) {
			help.area.SetText(Text(help.theme, help.sections, args.InputText))
		}),
	)
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * scale), Right: int(8 * scale), Bottom: int(4 * scale)}),
		)),
	)
	row.AddChild(help.input)
	help.area = widget.NewTextArea(
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
		widget.TextAreaOpts.SliderParams(kit.SliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.VerticalScrollMode(widget.ScrollBeginning),
		widget.TextAreaOpts.FontFace(face),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(true),
	)
	help.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Bottom: int(8 * scale)}),
		)),
	)
	help.page.AddChild(title, row, help.area)
	help.ui = kit.WindowModal(help.page)
	return help
}

// Register adds the page to the window as an overlay, over those added
// before it, and ? and F1 as the keys that open it while no text box has
// them.
func (help *Page) Register(window *coreframe.Window) {
	window.AddOverlay(help.Overlay())
	window.AddOpener(func(typing bool) {
		if !typing && KeyPressed() {
			help.Open()
		}
	})
}

// Overlay is the page as the window's overlay.
func (help *Page) Overlay() coreframe.Overlay {
	return coreframe.Overlay{
		Open:    help.IsOpen,
		Update:  help.Update,
		Draw:    help.Draw,
		TextBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(help.ui.Container, point) },
	}
}

// IsOpen says whether the page is on show.
func (help *Page) IsOpen() bool {
	return help.open
}

// Open shows every key, the filter emptied. The colours are written into
// the text, so it is made again on each opening, in the theme then in use.
func (help *Page) Open() {
	if help.open {
		return
	}
	help.input.SetText("")
	help.area.SetText(Text(help.theme, help.sections, ""))
	help.open = true
	help.focusPending = true
	help.opening = true
}

// Close hides the page.
func (help *Page) Close() {
	if !help.open {
		return
	}
	help.input.Focus(false)
	help.open = false
}

// Shown is the text on show, tags and all.
func (help *Page) Shown() string {
	return help.area.GetText()
}

// KeyPressed is ? or F1, which open and close the page. ? is matched as
// typed, so other keyboard layouts work.
func KeyPressed() bool {
	return keys.Typed('?') || inpututil.IsKeyJustPressed(ebiten.KeyF1)
}

// Update runs while the page is the top overlay.
func (help *Page) Update() {
	cursor := stdimage.Pt(ebiten.CursorPosition())
	outside := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !cursor.In(help.page.GetWidget().Rect)
	opening := help.opening
	help.opening = false
	if !opening && (inpututil.IsKeyJustPressed(ebiten.KeyEscape) || KeyPressed() || outside) {
		help.Close()
		return
	}
	if help.focusPending {
		help.input.Focus(true)
		help.focusPending = false
	}
	help.ui.Update()
}

// Draw draws the page.
func (help *Page) Draw(screen *ebiten.Image) {
	help.ui.Draw(screen)
}

// Text is the keys matching filter, each section under its heading, keys
// in the highlight colour and what they do in the text colour. The filter
// matches a section's name, a key, or what it does, ignoring case.
func Text(theme *look.Theme, sections []Section, filter string) string {
	heading := "[color=" + look.Format(theme.Dim)[:7] + "]"
	bright := "[color=" + look.Format(theme.Highlight)[:7] + "]"
	width := 0
	for _, section := range sections {
		for _, entry := range section.Keys {
			width = max(width, len([]rune(entry.Key)))
		}
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	var lines []string
	for _, section := range sections {
		var rows []string
		for _, entry := range section.Keys {
			if filter != "" && !strings.Contains(strings.ToLower(section.Name+" "+entry.Key+" "+entry.Does), filter) {
				continue
			}
			key := markdown.KeepBrackets(entry.Key)
			padding := strings.Repeat(" ", max(0, width-len([]rune(key))))
			rows = append(rows, "  "+bright+key+"[/color]"+padding+"  "+markdown.KeepBrackets(entry.Does))
		}
		if len(rows) == 0 {
			continue
		}
		if len(lines) > 0 {
			lines = append(lines, "")
		}
		lines = append(lines, heading+section.Name+"[/color]")
		lines = append(lines, rows...)
	}
	if len(lines) == 0 {
		return heading + "No key matches[/color]"
	}
	return strings.Join(lines, "\n")
}
