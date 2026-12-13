package widgets

import (
	"github.com/ebitenui/ebitenui/image"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
)

// Choice is one thing to choose: what it says, and the value it stands
// for.
type Choice struct {
	Label string
	Value string
}

// Segmented is a row of a few choices drawn as one control, the chosen one
// lit: for two to four short choices worth seeing at once, as Edit | View.
// A longer list is a dropdown. The segments share the width.
type Segmented struct {
	kit       Kit
	container *widget.Container
	choices   []Choice
	buttons   []*widget.Button
	value     string
	onPick    func(value string)
}

// segmentedInset is the track's padding around its segments, before
// scaling.
const segmentedInset = 2

// Segmented makes the control showing value, calling onPick with the value
// of a segment pressed when that changes the choice.
func (kit Kit) Segmented(face *text.Face, choices []Choice, value string, onPick func(value string)) *Segmented {
	theme := kit.Theme
	segmented := &Segmented{kit: kit, choices: choices, value: value, onPick: onPick}
	stretch := make([]bool, max(len(choices), 1))
	for index := range stretch {
		stretch[index] = true
	}
	inset := int(segmentedInset * kit.Scale)
	segmented.container = widget.NewContainer(
		widget.ContainerOpts.BackgroundImage(image.NewNineSliceColor(theme.HeaderBackground)),
		widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(len(stretch)),
			widget.GridLayoutOpts.Stretch(stretch, []bool{true}),
			widget.GridLayoutOpts.Spacing(inset, 0),
			widget.GridLayoutOpts.Padding(widget.NewInsetsSimple(inset)),
		)),
	)
	for _, choice := range choices {
		picked := choice.Value
		button := widget.NewButton(
			widget.ButtonOpts.Image(kit.ChoiceImage(choice.Value == value)),
			widget.ButtonOpts.Text(choice.Label, face, &widget.ButtonTextColor{Idle: theme.Text, Hover: theme.Text, Pressed: theme.Text, Disabled: theme.Dim}),
			widget.ButtonOpts.TextPadding(&widget.Insets{Left: int(10 * kit.Scale), Right: int(10 * kit.Scale), Top: int(3 * kit.Scale), Bottom: int(3 * kit.Scale)}),
			widget.ButtonOpts.ClickedHandler(func(*widget.ButtonClickedEventArgs) { segmented.Pick(picked) }),
		)
		segmented.buttons = append(segmented.buttons, button)
		segmented.container.AddChild(button)
	}
	return segmented
}

// Container is the control, to add where it goes.
func (segmented *Segmented) Container() *widget.Container { return segmented.container }

// Value is the chosen segment's value.
func (segmented *Segmented) Value() string { return segmented.value }

// Pick chooses the segment of value as a press does, telling onPick when
// the choice changes. A value no segment has is ignored.
func (segmented *Segmented) Pick(value string) {
	if value == segmented.value || segmented.index(value) < 0 {
		return
	}
	segmented.Show(value)
	if segmented.onPick != nil {
		segmented.onPick(value)
	}
}

// Show lights the segment of value without telling onPick: for a choice
// changed some other way. A value no segment has is ignored.
func (segmented *Segmented) Show(value string) {
	if segmented.index(value) < 0 {
		return
	}
	segmented.value = value
	for index, button := range segmented.buttons {
		button.SetImage(segmented.kit.ChoiceImage(segmented.choices[index].Value == value))
	}
}

// Step chooses the next segment (1) or the one before (-1), wrapping
// round, as ← and → do where the app gives them to it.
func (segmented *Segmented) Step(direction int) {
	count := len(segmented.choices)
	if count == 0 {
		return
	}
	at := max(segmented.index(segmented.value), 0)
	segmented.Pick(segmented.choices[((at+direction)%count+count)%count].Value)
}

// SetTooltip sets what hovering the segment of value says.
func (segmented *Segmented) SetTooltip(face *text.Face, value string, label string) {
	if index := segmented.index(value); index >= 0 {
		segmented.buttons[index].GetWidget().ToolTips = []*widget.ToolTip{segmented.kit.Tooltip(face, label)}
	}
}

// index is the place of the segment of value, -1 for none.
func (segmented *Segmented) index(value string) int {
	for index, choice := range segmented.choices {
		if choice.Value == value {
			return index
		}
	}
	return -1
}
