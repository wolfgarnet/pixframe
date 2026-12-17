package form

import (
	stdimage "image"
	"slices"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		name    string
		field   Field
		typed   string
		value   string
		problem string
	}{
		{"empty and optional", Field{Kind: Date}, "  ", "", ""},
		{"empty and needed", Field{Kind: Text, Required: true}, "", "", "Needed"},
		{"a date", Field{Kind: Date}, " 2026-12-10 ", "2026-12-10", ""},
		{"not a date", Field{Kind: Date}, "10-12-2026", "10-12-2026", "A date as 2026-12-10"},
		{"no such day", Field{Kind: Date}, "2026-02-30", "2026-02-30", "A date as 2026-12-10"},
		{"an ID", Field{Kind: ID}, "e1-77", "e1-77", ""},
		{"an ID with a space", Field{Kind: ID}, "e1 77", "e1 77", "An ID has no spaces"},
		{"a whole number", Field{Kind: Integer}, "-42", "-42", ""},
		{"not whole", Field{Kind: Integer}, "4.2", "4.2", "A whole number"},
		{"a decimal with a comma", Field{Kind: Decimal}, "12,50", "12.50", ""},
		{"a decimal as an exponent", Field{Kind: Decimal}, "1e3", "1e3", "A number, as 12.50"},
		{"a choice", Field{Kind: Choice, Choices: []string{"a", "b"}}, "b", "b", ""},
		{"not a choice", Field{Kind: Choice, Choices: []string{"a", "b"}}, "c", "c", "One of a, b"},
		{"the app's check", Field{Kind: Integer, Check: func(value string) string {
			if value == "0" {
				return "Not zero"
			}
			return ""
		}}, "0", "0", "Not zero"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			value, problem := Check(test.field, test.typed)
			assert.Equal(t, test.value, value)
			assert.Equal(t, test.problem, problem)
		})
	}
}

func TestValues(t *testing.T) {
	values := Values{"day": "2026-12-10", "count": "3", "amount": "12.50", "empty": ""}
	day, ok := values.Date("day")
	assert.True(t, ok)
	assert.Equal(t, 10, day.Day())
	_, ok = values.Date("empty")
	assert.False(t, ok)
	count, _ := values.Integer("count")
	assert.Equal(t, int64(3), count)
	amount, _ := values.Decimal("amount")
	assert.Equal(t, "12.50", amount)
	number, _ := values.Float("amount")
	assert.InDelta(t, 12.5, number, 0.001)
}

var findForm = Form{Title: "Find", Submit: "Find", Fields: []Field{
	{Name: "name", Label: "Name", Kind: Text},
	{Name: "from", Label: "From", Kind: Date, Required: true, Hint: "2026-12-10"},
	{Name: "team", Label: "Team", Kind: Choice, Choices: []string{"any", "blue", "red", "rose"}},
}}

func testModal(t *testing.T) *Modal {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	modal := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face})
	modal.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 1000, 800) }
	return modal
}

func TestTypingAndRunning(t *testing.T) {
	modal := testModal(t)
	var got []Values
	modal.Open(findForm, func(values Values) { got = append(got, values) })
	assert.Equal(t, "any", modal.Text(2), "a choice starts on its first")

	typeIn(modal, "Ada")
	modal.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	modal.Key(ebiten.KeyBackspace, pixframe.Modifiers{})
	typeIn(modal, "x")
	modal.Key(ebiten.KeyEnd, pixframe.Modifiers{})
	modal.Key(ebiten.KeyDelete, pixframe.Modifiers{})
	assert.Equal(t, "Axa", modal.Text(0))

	assert.False(t, modal.Submit())
	assert.Equal(t, "Needed", modal.Problem(1))
	assert.Equal(t, 1, modal.Focused(), "the first wrong field is focused")

	typeIn(modal, "2026-13-01")
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	assert.Equal(t, "A date as 2026-12-10", modal.Problem(1), "checked as it is left")
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{Shift: true})
	for range 5 {
		modal.Key(ebiten.KeyBackspace, pixframe.Modifiers{})
	}
	typeIn(modal, "12-10")
	assert.Empty(t, modal.Problem(1), "typing clears the problem")

	modal.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	typeIn(modal, "r")
	assert.Equal(t, "red", modal.Text(2))
	typeIn(modal, "r")
	assert.Equal(t, "rose", modal.Text(2), "the same letter again, the next with it")
	modal.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	assert.Equal(t, "any", modal.Text(2), "round again")

	modal.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.False(t, modal.IsOpen())
	assert.Equal(t, []Values{{"name": "Axa", "from": "2026-12-10", "team": "any"}}, got)
}

func TestEscapeCancels(t *testing.T) {
	modal := testModal(t)
	ran := false
	modal.Open(findForm, func(Values) { ran = true })
	modal.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.False(t, modal.IsOpen())
	assert.False(t, ran)
}

func TestMouse(t *testing.T) {
	modal := testModal(t)
	ran := false
	modal.Open(findForm, func(Values) { ran = true })
	layout := modal.layOut()
	choice := layout.fields[2]
	clickAt(modal, choice.Min.Add(stdimage.Pt(5, 5)))
	assert.Equal(t, 2, modal.Focused())
	require.True(t, modal.ListOpen(), "a click on a choice opens its list")
	assert.Equal(t, pixframe.CursorPointer, modal.CursorAt(modal.listBox().Min.Add(stdimage.Pt(2, 2))))
	blue := modal.listBox().Min.Add(stdimage.Pt(5, int(1.5*modal.lineHeight())))
	clickAt(modal, blue)
	assert.False(t, modal.ListOpen())
	assert.Equal(t, "blue", modal.Text(2), "a click on an option picks it")

	name := layout.fields[0]
	clickAt(modal, name.Min.Add(stdimage.Pt(5, 5)))
	typeIn(modal, "Bo")
	clickAt(modal, stdimage.Pt(name.Min.X+int(modal.inset()+modal.character()), name.Min.Y+5))
	typeIn(modal, "-")
	assert.Equal(t, "B-o", modal.Text(0), "the cursor goes where the click was")

	clickAt(modal, stdimage.Pt(2, 2))
	assert.True(t, modal.IsOpen(), "a click outside keeps what was typed")
	clickAt(modal, layout.submit.Min.Add(stdimage.Pt(2, 2)))
	assert.True(t, modal.IsOpen(), "From is still needed")
	assert.False(t, ran)
	clickAt(modal, modal.layOut().cancel.Min.Add(stdimage.Pt(2, 2))) // moved down by the problem shown
	assert.False(t, modal.IsOpen())
}

func TestPastedControlsAreLeftOut(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, nil)
	typeIn(modal, "a\tb\n")
	assert.Equal(t, "ab", modal.Text(0))
}

func TestRegister(t *testing.T) {
	modal := testModal(t)
	var window pixframe.Window
	modal.Register(&window)
	assert.Nil(t, window.TopOverlay())
	modal.Open(findForm, nil)
	require.NotNil(t, window.TopOverlay())
	assert.True(t, window.TakesKeys())
	require.NoError(t, window.Update())
	assert.True(t, modal.IsOpen())
	assert.True(t, window.TopOverlay().TextBox(modal.layOut().fields[0].Min.Add(stdimage.Pt(2, 2))))
	assert.False(t, window.TopOverlay().TextBox(modal.layOut().fields[2].Min.Add(stdimage.Pt(2, 2))), "a choice takes no text")
}

func TestTheFormsOwnCheck(t *testing.T) {
	modal := testModal(t)
	period := Form{Fields: []Field{{Name: "from", Kind: Date}, {Name: "to", Kind: Date}},
		Check: func(values Values) (string, string) {
			if values["to"] != "" && values["to"] < values["from"] {
				return "to", "Before From"
			}
			return "", ""
		}}
	ran := false
	modal.Open(period, func(Values) { ran = true })
	typeIn(modal, "2026-12-10")
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(modal, "2026-12-01")
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	assert.False(t, modal.Submit())
	assert.Equal(t, "Before From", modal.Problem(1))
	assert.Equal(t, 1, modal.Focused())
	modal.Key(ebiten.KeyBackspace, pixframe.Modifiers{})
	modal.Key(ebiten.KeyBackspace, pixframe.Modifiers{})
	typeIn(modal, "19")
	assert.True(t, modal.Submit())
	assert.True(t, ran)
}

func TestCursor(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, nil)
	layout := modal.layOut()
	inside := func(box stdimage.Rectangle) stdimage.Point { return box.Min.Add(stdimage.Pt(2, 2)) }
	assert.Equal(t, pixframe.CursorPointer, modal.CursorAt(inside(layout.submit)))
	assert.Equal(t, pixframe.CursorPointer, modal.CursorAt(inside(layout.fields[2])), "a choice")
	assert.Equal(t, pixframe.CursorDefault, modal.CursorAt(inside(layout.fields[0])), "text: TextBox's")
	assert.True(t, modal.inField(inside(layout.fields[0])))
}

func TestDropdownKeys(t *testing.T) {
	modal := testModal(t)
	ran := false
	modal.Open(findForm, func(Values) { ran = true })
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	typeIn(modal, " ")
	require.True(t, modal.ListOpen(), "space opens the list")
	modal.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	modal.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	assert.Equal(t, "any", modal.Text(2), "lighting an option doesn't pick it")
	modal.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.False(t, modal.ListOpen())
	assert.True(t, modal.IsOpen(), "Escape closes the list, not the form")
	assert.Equal(t, "any", modal.Text(2))

	modal.OpenList()
	typeIn(modal, "r")
	typeIn(modal, "r")
	modal.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, "rose", modal.Text(2), "letters light, Enter picks")
	assert.False(t, ran, "Enter in the list doesn't run the form")

	modal.OpenList()
	modal.Key(ebiten.KeyHome, pixframe.Modifiers{})
	typeIn(modal, " ")
	assert.Equal(t, "any", modal.Text(2), "space picks too")

	modal.OpenList()
	modal.Key(ebiten.KeyEnd, pixframe.Modifiers{})
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	assert.Equal(t, "rose", modal.Text(2), "Tab picks and goes on")
	assert.Equal(t, 0, modal.Focused())

	modal.OpenList()
	assert.False(t, modal.ListOpen(), "only a choice has a list")
}

func TestAClickElsewhereClosesTheList(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, nil)
	choice := modal.layOut().fields[2].Min.Add(stdimage.Pt(5, 5))
	clickAt(modal, choice)
	require.True(t, modal.ListOpen())
	clickAt(modal, stdimage.Pt(2, 2))
	assert.False(t, modal.ListOpen())
	assert.True(t, modal.IsOpen())
	clickAt(modal, choice)
	clickAt(modal, choice)
	assert.False(t, modal.ListOpen(), "a second click on the choice closes it")
	assert.Equal(t, "any", modal.Text(2))
}

func TestStepper(t *testing.T) {
	modal := testModal(t)
	stepped := Form{Fields: []Field{{Name: "on", Kind: Choice, Picker: Stepper, Choices: []string{"on", "off", "auto"}}}}
	modal.Open(stepped, nil)
	typeIn(modal, " ")
	assert.False(t, modal.ListOpen(), "a stepper has no list")
	assert.Equal(t, "off", modal.Text(0), "space steps")
	modal.OpenList()
	assert.False(t, modal.ListOpen())
	box := modal.layOut().fields[0]
	clickAt(modal, stdimage.Pt(box.Max.X-3, box.Min.Y+3))
	assert.Equal(t, "auto", modal.Text(0), "the right half steps on")
	clickAt(modal, stdimage.Pt(box.Min.X+3, box.Min.Y+3))
	assert.Equal(t, "off", modal.Text(0), "the left half steps back")
	modal.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	modal.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	assert.Equal(t, "auto", modal.Text(0), "round again")
}

// A checklist opens its list with space or a click; there, space and a click tick an option or untick it,
// and the list stays open until Enter, Escape or Tab. Its value is the options ticked, in their order.
func TestChecklist(t *testing.T) {
	modal := testModal(t)
	var got Values
	modal.Open(Form{Fields: []Field{{Name: "columns", Kind: Checklist, Choices: []string{"a", "b", "c"}, Value: JoinPicked("a", "c"), Required: true}}},
		func(values Values) { got = values })
	assert.Equal(t, "2 of 3: a, c", pickedSummary([]string{"a", "b", "c"}, splitPicked(modal.Text(0))))
	modal.Key(ebiten.KeyBackspace, pixframe.Modifiers{})
	assert.Equal(t, JoinPicked("a", "c"), modal.Text(0), "a checklist is not typed in")

	typeIn(modal, " ")
	require.True(t, modal.ListOpen())
	typeIn(modal, " ")
	assert.Equal(t, "c", modal.Text(0), "space unticks the lit option")
	assert.True(t, modal.ListOpen(), "and the list stays open")
	clickAt(modal, stdimage.Pt(modal.listBox().Min.X+3, modal.listBox().Min.Y+int(modal.lineHeight())+3))
	assert.Equal(t, JoinPicked("b", "c"), modal.Text(0), "a click ticks, in the options' order")
	assert.True(t, modal.ListOpen())
	modal.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.False(t, modal.ListOpen(), "Enter closes the list")
	assert.True(t, modal.IsOpen(), "without running the form")

	require.True(t, modal.Submit())
	assert.Equal(t, []string{"b", "c"}, got.Picked("columns"))

	field := Field{Kind: Checklist, Choices: []string{"a", "b"}, Required: true}
	_, problem := Check(field, "")
	assert.Equal(t, "Needed", problem, "required is at least one")
	_, problem = Check(field, JoinPicked("a", "z"))
	assert.Equal(t, "Some of a, b", problem)
	value, problem := Check(field, JoinPicked("b", "a"))
	assert.Empty(t, problem)
	assert.Equal(t, JoinPicked("a", "b"), value, "in the choices' order")
	assert.Equal(t, "all 2", pickedSummary(field.Choices, splitPicked(value)))
	assert.Equal(t, "none", pickedSummary(field.Choices, nil))
}

// typeIn types text into a form, a character at a time, as typed.
func typeIn(modal *Modal, text string) {
	for _, character := range text {
		modal.Typed(character)
	}
}

// clickAt presses and lets go at a point.
func clickAt(modal *Modal, point stdimage.Point) {
	modal.Pointer(point, true, false, pixframe.Modifiers{})
	modal.Pointer(point, false, true, pixframe.Modifiers{})
}

// pasteBoard is a clipboard holding one value.
type pasteBoard struct{ value string }

func (clipboard *pasteBoard) Write(value string) error {
	clipboard.value = value
	return nil
}

func (clipboard *pasteBoard) Read() (string, error) { return clipboard.value, nil }

func TestPaste(t *testing.T) {
	modal := testModal(t)
	modal.kit.Clipboard = &pasteBoard{value: "  S-0\n42  "}
	modal.Open(findForm, nil)
	typeIn(modal, "x")
	modal.Key(ebiten.KeyV, pixframe.Modifiers{Control: true})
	assert.Equal(t, "xS-0 42", modal.Text(0), "pasted on one line, at the cursor")
	modal.Key(ebiten.KeyV, pixframe.Modifiers{})
	assert.Equal(t, "xS-0 42", modal.Text(0), "V alone is typed, not a key")
}

func TestSelectingWithKeys(t *testing.T) {
	modal := testModal(t)
	board := &pasteBoard{}
	modal.kit.Clipboard = board
	modal.Open(findForm, nil)
	shift, control := pixframe.Modifiers{Shift: true}, pixframe.Modifiers{Control: true}
	typeIn(modal, "hello world")

	modal.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{Shift: true, Control: true})
	modal.Key(ebiten.KeyC, control)
	assert.Equal(t, "world", board.value, "Shift+Control+← selects the word, Control+C copies it")
	typeIn(modal, "there")
	assert.Equal(t, "hello there", modal.Text(0), "typing replaces the selection")

	modal.Key(ebiten.KeyHome, shift)
	modal.Key(ebiten.KeyX, control)
	assert.Equal(t, "", modal.Text(0), "Shift+Home selects to the start, Control+X cuts it")
	assert.Equal(t, "hello there", board.value)
	modal.Key(ebiten.KeyZ, control)
	assert.Equal(t, "hello there", modal.Text(0), "Control+Z undoes the cut")
	modal.Key(ebiten.KeyY, control)
	assert.Equal(t, "", modal.Text(0), "Control+Y redoes it")
	modal.Key(ebiten.KeyZ, control)

	modal.Key(ebiten.KeyA, control)
	board.value = "bye"
	modal.Key(ebiten.KeyV, control)
	assert.Equal(t, "bye", modal.Text(0), "Control+A selects all, a paste replaces it")
	modal.Key(ebiten.KeyBackspace, control)
	assert.Equal(t, "", modal.Text(0), "Control+Backspace deletes the word")
}

func TestSelectingWithTheMouse(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, nil)
	typeIn(modal, "hello world")
	box := modal.layOut().fields[0]
	at := func(column int) stdimage.Point {
		return stdimage.Pt(box.Min.X+int(modal.inset()+float64(column)*modal.character()), box.Min.Y+5)
	}
	modal.Pointer(at(1), true, false, pixframe.Modifiers{})
	modal.Pointer(at(3), false, false, pixframe.Modifiers{})
	modal.Pointer(at(5), false, true, pixframe.Modifiers{})
	assert.Equal(t, "ello", modal.edits[0].SelectedText(), "a drag selects")
	modal.Pointer(at(8), false, false, pixframe.Modifiers{})
	assert.Equal(t, "ello", modal.edits[0].SelectedText(), "moving after the release does not")

	modal.Pointer(at(8), true, false, pixframe.Modifiers{Shift: true})
	assert.Equal(t, "ello wo", modal.edits[0].SelectedText(), "Shift+click selects on to there")
	modal.Pointer(at(8), false, true, pixframe.Modifiers{})

	for range doubleClickTicks + 1 {
		modal.Pointer(at(8), false, false, pixframe.Modifiers{})
	}
	clickAt(modal, at(8))
	assert.False(t, modal.edits[0].HasSelection(), "a click places the caret")
	clickAt(modal, at(8))
	assert.Equal(t, "world", modal.edits[0].SelectedText(), "a second click soon after selects the word")
}

// TestLongTitleWraps checks that a title too long for the form wraps inside it, and the fields move
// down to make room.
func TestLongTitleWraps(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, func(Values) {})
	short := modal.layOut()
	require.Len(t, short.title, 1)

	long := findForm
	long.Title = strings.Repeat("A title far too long for one line of the form. ", 8)
	modal.Open(long, func(Values) {})
	layout := modal.layOut()
	assert.Greater(t, len(layout.title), 1)
	for _, line := range layout.title {
		assert.LessOrEqual(t, layout.labelLeft+text.Advance(line, *modal.face), float64(layout.box.Max.X)-modal.padding(), line)
	}
	assert.InDelta(t, short.fields[0].Min.Y-short.box.Min.Y+int(float64(len(layout.title)-1)*modal.lineHeight()), layout.fields[0].Min.Y-layout.box.Min.Y, 1)
}

// The focused field's description shows under the fields, in room kept
// for the longest, so the form keeps its size as the focus moves.
func TestDescriptionOfTheFocusedField(t *testing.T) {
	modal := testModal(t)
	described := findForm
	described.Fields = slices.Clone(findForm.Fields)
	described.Fields[0].Description = "Who to find."
	described.Fields[1].Description = strings.Repeat("A description long enough to take more than one line. ", 3)
	modal.Open(described, func(Values) {})
	first := modal.layOut()
	assert.Equal(t, []string{"Who to find."}, first.description)
	assert.Greater(t, first.descriptionTop, float64(first.fields[len(first.fields)-1].Max.Y))
	assert.Less(t, first.descriptionTop, float64(first.submit.Min.Y))

	modal.moveFocus(1)
	second := modal.layOut()
	assert.Greater(t, len(second.description), 1)
	assert.Equal(t, first.box, second.box, "the form keeps its size")

	modal.moveFocus(1)
	assert.Empty(t, modal.layOut().description, "a field with none shows none")
}

// A form's text is read between its title and its fields, wrapped.
func TestTextAboveTheFields(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, func(Values) {})
	plain := modal.layOut()
	withText := findForm
	withText.Text = strings.Repeat("A warning long enough to wrap. ", 6)
	modal.Open(withText, func(Values) {})
	layout := modal.layOut()
	require.Greater(t, len(layout.text), 1)
	assert.Greater(t, layout.textTop, float64(layout.box.Min.Y)+modal.padding())
	assert.Greater(t, layout.fields[0].Min.Y-layout.box.Min.Y, plain.fields[0].Min.Y-plain.box.Min.Y)
}

// A required field's label has a star, and the hint says what it means.
func TestRequiredFieldsAreMarked(t *testing.T) {
	modal := testModal(t)
	required := findForm
	required.Fields = slices.Clone(findForm.Fields)
	required.Fields[0].Required = true
	modal.Open(required, func(Values) {})
	assert.Equal(t, required.Fields[0].Label+" *", modal.label(required.Fields[0]))
	assert.Equal(t, required.Fields[2].Label, modal.label(required.Fields[2]))
	assert.Contains(t, modal.hint(), "*: needed")

	for index := range required.Fields {
		required.Fields[index].Required = false
	}
	modal.Open(required, func(Values) {})
	assert.NotContains(t, modal.hint(), "*")
}

func TestBrowse(t *testing.T) {
	modal := testModal(t)
	var asked []string
	var putBack func(value string)
	browse := func(current string, put func(value string)) {
		asked = append(asked, current)
		putBack = put
	}
	var got Values
	modal.Open(Form{Fields: []Field{
		{Name: "file", Label: "File", Kind: Text, Value: "a.csv", Browse: browse},
		{Name: "team", Label: "Team", Kind: Choice, Choices: []string{"blue"}, Browse: browse},
	}}, func(values Values) { got = values })
	assert.Contains(t, modal.hint(), "ctrl+o: browse")

	modal.Key(ebiten.KeyO, pixframe.Modifiers{Control: true})
	require.Equal(t, []string{"a.csv"}, asked, "ctrl+o browses with the field's text")
	putBack("/tmp/b.csv")
	assert.Equal(t, "/tmp/b.csv", modal.Text(0))

	layout := modal.layOut()
	button := modal.browseBox(0, layout.fields[0])
	require.False(t, button.Empty())
	assert.Equal(t, pixframe.CursorPointer, modal.CursorAt(button.Min.Add(stdimage.Pt(2, 2))))
	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	clickAt(modal, button.Min.Add(stdimage.Pt(2, 2)))
	assert.Equal(t, 0, modal.Focused(), "a click on the button focuses its field")
	assert.Equal(t, []string{"a.csv", "/tmp/b.csv"}, asked)

	modal.Key(ebiten.KeyTab, pixframe.Modifiers{})
	modal.Key(ebiten.KeyO, pixframe.Modifiers{Control: true})
	assert.Len(t, asked, 2, "a choice doesn't browse")
	assert.True(t, modal.browseBox(1, layout.fields[1]).Empty())
	modal.draw(ebiten.NewImage(1000, 800))

	modal.Submit()
	assert.Equal(t, "/tmp/b.csv", got["file"])
	putBack("/late.csv")
	assert.False(t, modal.IsOpen(), "a path put back after the form closed goes nowhere")
}

// A form with help has a Help button at the left and says F1 in its hint;
// the button and F1 open the help and leave the form open. A form
// without help has neither.
func TestFormHelp(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, func(Values) {})
	assert.True(t, modal.layOut().help.Empty())
	assert.NotContains(t, modal.hint(), "F1")

	helped := 0
	withHelp := findForm
	withHelp.Help = func() { helped++ }
	modal.Open(withHelp, func(Values) {})
	assert.Contains(t, modal.hint(), "F1: help")
	modal.Key(ebiten.KeyF1, pixframe.Modifiers{})
	assert.Equal(t, 1, helped, "F1 opens the help")

	layout := modal.layOut()
	require.False(t, layout.help.Empty())
	assert.Less(t, layout.help.Max.X, layout.submit.Min.X, "the button is left of the others")
	inside := layout.help.Min.Add(stdimage.Pt(2, 2))
	assert.Equal(t, pixframe.CursorPointer, modal.CursorAt(inside))
	clickAt(modal, inside)
	assert.Equal(t, 2, helped, "so does the button")
	assert.True(t, modal.IsOpen(), "the form stays open under the help")
	modal.draw(ebiten.NewImage(1000, 800))
}
