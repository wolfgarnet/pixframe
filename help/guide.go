package help

import (
	stdimage "image"
	"image/color"
	"strings"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Guide shows a Markdown text over the window, such as tips for a form,
// with a filter that keeps the sections it matches. Escape or F1, or a
// click outside it, closes it. Unlike Page it opens only when asked.
type Guide struct {
	theme  *look.Theme
	source string
	ui     *ebitenui.UI
	page   *widget.Container
	title  *widget.Text
	input  *widget.TextInput
	area   *widget.TextArea
	open   bool
	// focusPending focuses the filter on the next update.
	focusPending bool
	// opening says the guide opened this tick: the key that opened it is
	// still down, and must not close it again.
	opening bool
}

const guidePlaceholder = "Filter sections — Escape or F1 closes"

// NewGuide makes a guide, closed, in the kit's style.
func NewGuide(kit widgets.Kit) *Guide {
	face := kit.TextFace()
	theme := kit.Theme
	scale := kit.Factor()
	guide := &Guide{theme: theme}

	guide.title = widget.NewText(widget.TextOpts.Text("", face, theme.Text),
		widget.TextOpts.Padding(&widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(8 * scale), Bottom: int(4 * scale)}))
	background := image.NewNineSliceColor(theme.Background)
	guide.input = widget.NewTextInput(
		widget.TextInputOpts.Face(face),
		widget.TextInputOpts.Color(&widget.TextInputColor{
			Idle: theme.Text, Disabled: theme.Dim, Caret: theme.Text, DisabledCaret: theme.Dim,
		}),
		widget.TextInputOpts.Image(&widget.TextInputImage{Idle: background, Disabled: background}),
		widget.TextInputOpts.Padding(widget.NewInsetsSimple(int(6*scale))),
		widget.TextInputOpts.Placeholder(guidePlaceholder),
		widget.TextInputOpts.ChangedHandler(func(args *widget.TextInputChangedEventArgs) {
			guide.area.SetText(GuideText(guide.theme, guide.source, args.InputText))
		}),
	)
	row := widget.NewContainer(
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Left: int(8 * scale), Right: int(8 * scale), Bottom: int(4 * scale)}),
		)),
	)
	row.AddChild(guide.input)
	guide.area = widget.NewTextArea(
		widget.TextAreaOpts.ScrollContainerImage(&widget.ScrollContainerImage{Idle: background, Disabled: background, Mask: background}),
		widget.TextAreaOpts.SliderParams(kit.SliderParams()),
		widget.TextAreaOpts.ShowVerticalScrollbar(),
		widget.TextAreaOpts.VerticalScrollMode(widget.ScrollBeginning),
		// Markdown renders for one monospaced font.
		widget.TextAreaOpts.FontFace(kit.MonoFace()),
		widget.TextAreaOpts.FontColor(theme.Text),
		widget.TextAreaOpts.TextPadding(widget.Insets{Left: int(10 * scale), Right: int(10 * scale), Top: int(6 * scale), Bottom: int(6 * scale)}),
		widget.TextAreaOpts.ProcessBBCode(true),
	)
	guide.page = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{false, false, true}),
			widget.GridLayoutOpts.Padding(&widget.Insets{Bottom: int(8 * scale)}),
		)),
	)
	guide.page.AddChild(guide.title, row, guide.area)
	guide.ui = kit.WindowModal(guide.page)
	return guide
}

// Register adds the guide to the window as an overlay, over those added
// before it: register it after the forms that open it.
func (guide *Guide) Register(window *pixframe.Window) {
	window.AddOverlay(pixframe.Overlay{
		Open:    guide.IsOpen,
		Update:  guide.Update,
		Draw:    guide.Draw,
		TextBox: func(point stdimage.Point) bool { return widgets.TextBoxAt(guide.ui.Container, point) },
	})
}

// IsOpen says whether the guide is on show.
func (guide *Guide) IsOpen() bool {
	return guide.open
}

// Open shows a Markdown text under a title, the filter emptied.
func (guide *Guide) Open(title string, source string) {
	guide.source = source
	guide.title.Label = title
	guide.input.SetText("")
	guide.area.SetText(GuideText(guide.theme, source, ""))
	guide.open = true
	guide.focusPending = true
	guide.opening = true
}

// Close hides the guide.
func (guide *Guide) Close() {
	if !guide.open {
		return
	}
	guide.input.Focus(false)
	guide.open = false
}

// Shown is the text on show, tags and all.
func (guide *Guide) Shown() string {
	return guide.area.GetText()
}

// Update runs while the guide is the top overlay.
func (guide *Guide) Update() {
	cursor := stdimage.Pt(ebiten.CursorPosition())
	outside := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !cursor.In(guide.page.GetWidget().Rect)
	opening := guide.opening
	guide.opening = false
	if !opening && (inpututil.IsKeyJustPressed(ebiten.KeyEscape) || inpututil.IsKeyJustPressed(ebiten.KeyF1) || outside) {
		guide.Close()
		return
	}
	if guide.focusPending {
		guide.input.Focus(true)
		guide.focusPending = false
	}
	guide.ui.Update()
}

// Draw draws the guide.
func (guide *Guide) Draw(screen *ebiten.Image) {
	guide.ui.Draw(screen)
}

// GuideText is a Markdown text rendered in the theme's colours. With a
// filter, only the sections whose heading or text holds it show, ignoring
// case; a section starts at a heading of the second level or deeper, and
// the text before the first one shows only without a filter.
func GuideText(theme *look.Theme, source string, filter string) string {
	style := markdown.Style{
		Heading:  hexOf(theme.Highlight),
		Strong:   hexOf(theme.Strong),
		Emphasis: hexOf(theme.Accent),
		Code:     hexOf(theme.Accent),
		Link:     hexOf(theme.Link),
		Dim:      hexOf(theme.Dim),
	}
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return markdown.Render(source, style)
	}
	var kept []string
	for _, section := range guideSections(source)[1:] {
		if strings.Contains(strings.ToLower(section), filter) {
			kept = append(kept, section)
		}
	}
	if len(kept) == 0 {
		return markdown.Text("Nothing matches", style.Dim)
	}
	return markdown.Render(strings.Join(kept, "\n"), style)
}

// guideSections are a Markdown text cut before each heading of the second
// level or deeper: first the text before the first one, then a section
// for each.
func guideSections(source string) []string {
	sections := []string{""}
	for _, line := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n") {
		if strings.HasPrefix(line, "##") {
			sections = append(sections, "")
		}
		sections[len(sections)-1] += line + "\n"
	}
	return sections
}

// hexOf is a colour as markdown takes it, #rrggbb.
func hexOf(colour color.Color) string {
	return look.Format(colour)[:7]
}
