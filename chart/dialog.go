package chart

import (
	"fmt"
	stdimage "image"
	"slices"

	"github.com/ebitenui/ebitenui"
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text/v2"

	"github.com/wolfgarnet/goreview/coreframe"
	"github.com/wolfgarnet/goreview/coreframe/form"
	"github.com/wolfgarnet/goreview/coreframe/keys"
	"github.com/wolfgarnet/goreview/coreframe/table"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

// noSplit is the split choice for none.
const noSplit = "none"

// DialogOptions say what the app hears of the dialog. Done says how it
// went, for the status bar: a setup that no longer fits, say. Answered is
// given each setup the form is submitted with, so the app can keep it for
// its next run and give it back with SetLast.
type DialogOptions struct {
	Done     func(message string, err error)
	Answered func(setup Setup)
}

// Dialog shows a table's rows as a chart, over the window: the rows shown,
// or the marked ones when there are some. It asks how with a form, unless
// it has an answer already: the last one, or the data source's default.
// Escape, or a click outside, goes back to the table.
type Dialog struct {
	Options DialogOptions

	kit    widgets.Kit
	source *table.Table
	view   *View
	form   *form.Modal
	ui     *ebitenui.UI
	panel  *widget.Container
	open   bool
	// opening says the chart opened this tick, so the key that opened it
	// doesn't close it.
	opening bool
	last    *Setup
	initial *Setup
}

// NewDialog makes a chart dialog for a table.
func NewDialog(kit widgets.Kit, face *text.Face, source *table.Table, options DialogOptions) *Dialog {
	dialog := &Dialog{Options: options, kit: kit, source: source, view: New(kit, face), form: form.New(kit, face)}
	theme := kit.Theme
	scale := kit.Scale
	hint := widget.NewText(widget.TextOpts.Text("Esc back · c change · t numbers · ← → ↑ ↓ pick · a click on a name hides it", face, theme.Dim))
	colours := &widget.ButtonTextColor{Idle: theme.Text, Hover: theme.Text, Pressed: theme.Text}
	change := widget.NewButton(
		widget.ButtonOpts.Image(kit.ToggleImage(false)),
		widget.ButtonOpts.Text("Change…", face, colours),
		widget.ButtonOpts.TextPadding(&widget.Insets{Left: int(12 * scale), Right: int(12 * scale), Top: int(4 * scale), Bottom: int(4 * scale)}),
		widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { dialog.OpenForm() }),
	)
	bar := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(2),
		widget.GridLayoutOpts.Stretch([]bool{true, false}, []bool{false}),
		widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(int(8*scale))),
	)))
	bar.AddChild(hint, change)
	dialog.panel = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1),
			widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true, false}),
		)),
	)
	dialog.panel.AddChild(dialog.view, bar)
	dialog.ui = kit.WindowModal(dialog.panel)
	return dialog
}

// Register adds the chart to the window as an overlay over those added
// before it, and its form over the chart, so changing what is charted
// comes back to the chart.
func (dialog *Dialog) Register(window *coreframe.Window) {
	window.AddOverlay(coreframe.Overlay{
		Open:   dialog.IsOpen,
		Update: dialog.Update,
		Draw:   func(screen *ebiten.Image) { dialog.ui.Draw(screen) },
		Cursor: dialog.view.CursorAt,
	})
	dialog.form.Register(window)
}

// View is the chart's view, as an app sets its colours.
func (dialog *Dialog) View() *View { return dialog.view }

// Form is the dialog's form, which tests and the app drive.
func (dialog *Dialog) Form() *form.Modal { return dialog.form }

// SetInitial gives the data source's setup, for a table nobody has
// charted yet; nil for none.
func (dialog *Dialog) SetInitial(setup *Setup) { dialog.initial = setup }

// SetLast makes a setup the last answer, which the chart opens with: one
// kept from an earlier run. It goes before the initial one.
func (dialog *Dialog) SetLast(setup *Setup) { dialog.last = setup }

// Last is the last setup charted, or given by SetLast; nil when there is
// none.
func (dialog *Dialog) Last() *Setup { return dialog.last }

// IsOpen says whether the chart is on show.
func (dialog *Dialog) IsOpen() bool { return dialog.open }

// Open shows the table as a chart: by the last answer, else the data
// source's, else it asks. An answer that no longer fits the table, as one
// naming a column gone, is said in a notice and the form opens.
func (dialog *Dialog) Open() {
	for _, setup := range []*Setup{dialog.last, dialog.initial} {
		if setup == nil {
			continue
		}
		if err := setup.Check(dialog.source.Columns()); err != nil {
			dialog.done("", fmt.Errorf("charting as before: %w", err))
			dialog.openForm(*setup)
			return
		}
		dialog.show(*setup)
		return
	}
	dialog.openForm(Guess(dialog.source.Columns()))
}

// OpenForm asks what to chart, starting from the setup on show, over the
// chart when it is open.
func (dialog *Dialog) OpenForm() {
	start := Guess(dialog.source.Columns())
	for _, setup := range []*Setup{dialog.last, dialog.initial} {
		if setup != nil {
			start = *setup
			break
		}
	}
	dialog.openForm(start)
}

// Close goes back to the table.
func (dialog *Dialog) Close() { dialog.open = false }

// Update runs while the chart is the top overlay.
func (dialog *Dialog) Update() {
	opening := dialog.opening
	dialog.opening = false
	cursor := stdimage.Pt(ebiten.CursorPosition())
	outside := inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) && !cursor.In(dialog.panel.GetWidget().Rect)
	if !opening && inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		if !dialog.view.Escape() {
			dialog.Close()
		}
		return
	}
	if !opening && outside {
		dialog.Close()
		return
	}
	filtering := dialog.view.TableShown() && dialog.view.Table().Filtering()
	if !opening && !filtering && keys.Typed('c') {
		dialog.OpenForm()
		return
	}
	dialog.ui.Update()
}

// rows are the places of the rows charted: the marked ones when there are
// some, else those shown.
func (dialog *Dialog) rows() []int {
	if marked := dialog.source.Marked(); len(marked) > 0 {
		return marked
	}
	return dialog.source.Shown()
}

// show charts the table by a setup and opens the chart.
func (dialog *Dialog) show(setup Setup) {
	chart, err := FromTable(dialog.source.Columns(), dialog.source.Rows(), dialog.rows(), setup)
	if err != nil {
		dialog.done("", err)
		return
	}
	dialog.view.SetChart(chart)
	dialog.open, dialog.opening = true, true
}

// openForm asks what to chart, starting from a setup. Only the columns
// that fit a field are offered.
func (dialog *Dialog) openForm(start Setup) {
	columns := dialog.source.Columns()
	var kinds, xs, numbers, splits []string
	for _, kind := range Kinds() {
		kinds = append(kinds, kind.String())
	}
	splits = []string{noSplit}
	for _, column := range columns {
		if fitsX(column.Kind) {
			xs = append(xs, column.Name)
		}
		if numberKind(column.Kind) {
			numbers = append(numbers, column.Name)
		}
		if nameKind(column.Kind) {
			splits = append(splits, column.Name)
		}
	}
	keep := func(name string, choices []string) string {
		if slices.Contains(choices, name) {
			return name
		}
		return ""
	}
	var values []string
	for _, name := range start.Values {
		if slices.Contains(numbers, name) {
			values = append(values, name)
		}
	}
	split := keep(start.Split, splits)
	if split == "" {
		split = noSplit
	}
	var periods, combines []string
	for period := Month; int(period) < len(periodNames); period++ {
		periods = append(periods, period.String())
	}
	combines = append(combines, combineNames...)
	// A chart on show stays under the form, so cancelling goes back to it.
	dialog.form.Open(form.Form{
		Title:  "Show as chart",
		Submit: "Chart",
		Fields: []form.Field{
			{Name: "kind", Label: "Chart", Kind: form.Choice, Choices: kinds, Value: keep(start.Kind.String(), kinds)},
			{Name: "x", Label: "Along the bottom", Kind: form.Choice, Choices: xs, Value: keep(start.X, xs),
				Description: "A date groups its rows by the period below; text or a number makes a place of each value. A donut's or pie's slices."},
			{Name: "period", Label: "Period", Kind: form.Choice, Picker: form.Stepper, Choices: periods, Value: keep(start.Period.String(), periods),
				Description: "How a date along the bottom is grouped."},
			{Name: "values", Label: "Measure", Kind: form.Checklist, Choices: numbers, Value: form.JoinPicked(values...),
				Description: "The number columns measured, a series each. Counting rows needs none."},
			{Name: "split", Label: "Split by", Kind: form.Choice, Choices: splits, Value: split,
				Description: "A column whose values become series of their own, as a series an account."},
			{Name: "combine", Label: "Combine", Kind: form.Choice, Picker: form.Stepper, Choices: combines, Value: keep(start.Combine.String(), combines),
				Description: "How the rows at one place make one value. Scatter and box plots show them all."},
		},
		Check: func(values form.Values) (string, string) {
			setup := setupOf(values, start.Title)
			if setup.Kind.raw() && setup.Combine == Count {
				return "combine", "A " + setup.Kind.String() + " shows each value; pick a column to measure"
			}
			if setup.Combine != Count && len(setup.Values) == 0 {
				return "values", "Pick a column to measure, or count rows"
			}
			if setup.Kind.Slices() && setup.Split != "" {
				return "split", "A " + setup.Kind.String() + " is one measure's parts; split by none"
			}
			if setup.Split != "" && setup.Split == setup.X {
				return "split", "It runs along the bottom already"
			}
			if err := setup.Check(columns); err != nil {
				return "values", err.Error()
			}
			return "", ""
		},
	}, func(values form.Values) {
		setup := setupOf(values, start.Title)
		dialog.last = &setup
		if dialog.Options.Answered != nil {
			dialog.Options.Answered(setup)
		}
		dialog.show(setup)
	})
}

// setupOf reads the form's answers. The choices were offered from the
// names, so they parse.
func setupOf(values form.Values, title string) Setup {
	kind, _ := ParseKind(values["kind"])
	period, _ := ParsePeriod(values["period"])
	combine, _ := ParseCombine(values["combine"])
	setup := Setup{Kind: kind, X: values["x"], Period: period, Values: values.Picked("values"), Combine: combine, Title: title}
	if values["split"] != noSplit {
		setup.Split = values["split"]
	}
	if combine == Count {
		setup.Values = nil
	}
	return setup
}

func (dialog *Dialog) done(message string, err error) {
	if dialog.Options.Done != nil {
		dialog.Options.Done(message, err)
	}
}
