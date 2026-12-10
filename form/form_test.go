package form

import (
	stdimage "image"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe"
	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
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
	modal := New(widgets.Kit{Theme: &theme, Scale: 1}, &face)
	modal.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 1000, 800) }
	return modal
}

func TestTypingAndRunning(t *testing.T) {
	modal := testModal(t)
	var got []Values
	modal.Open(findForm, func(values Values) { got = append(got, values) })
	assert.Equal(t, "any", modal.Text(2), "a choice starts on its first")

	modal.Type("Ada")
	modal.Key(ebiten.KeyArrowLeft, false)
	modal.Key(ebiten.KeyBackspace, false)
	modal.Type("x")
	modal.Key(ebiten.KeyEnd, false)
	modal.Key(ebiten.KeyDelete, false)
	assert.Equal(t, "Axa", modal.Text(0))

	assert.False(t, modal.Submit())
	assert.Equal(t, "Needed", modal.Problem(1))
	assert.Equal(t, 1, modal.Focused(), "the first wrong field is focused")

	modal.Type("2026-13-01")
	modal.Key(ebiten.KeyTab, false)
	assert.Equal(t, "A date as 2026-12-10", modal.Problem(1), "checked as it is left")
	modal.Key(ebiten.KeyTab, true)
	for range 5 {
		modal.Key(ebiten.KeyBackspace, false)
	}
	modal.Type("12-10")
	assert.Empty(t, modal.Problem(1), "typing clears the problem")

	modal.Key(ebiten.KeyArrowDown, false)
	modal.Type("r")
	assert.Equal(t, "red", modal.Text(2))
	modal.Type("r")
	assert.Equal(t, "rose", modal.Text(2), "the same letter again, the next with it")
	modal.Key(ebiten.KeyArrowRight, false)
	assert.Equal(t, "any", modal.Text(2), "round again")

	modal.Key(ebiten.KeyEnter, false)
	assert.False(t, modal.IsOpen())
	assert.Equal(t, []Values{{"name": "Axa", "from": "2026-12-10", "team": "any"}}, got)
}

func TestEscapeCancels(t *testing.T) {
	modal := testModal(t)
	ran := false
	modal.Open(findForm, func(Values) { ran = true })
	modal.Key(ebiten.KeyEscape, false)
	assert.False(t, modal.IsOpen())
	assert.False(t, ran)
}

func TestMouse(t *testing.T) {
	modal := testModal(t)
	ran := false
	modal.Open(findForm, func(Values) { ran = true })
	layout := modal.layOut()
	choice := layout.fields[2]
	modal.Click(choice.Min.Add(stdimage.Pt(5, 5)))
	assert.Equal(t, 2, modal.Focused())
	require.True(t, modal.ListOpen(), "a click on a choice opens its list")
	assert.Equal(t, coreframe.CursorPointer, modal.CursorAt(modal.listBox().Min.Add(stdimage.Pt(2, 2))))
	blue := modal.listBox().Min.Add(stdimage.Pt(5, int(1.5*modal.lineHeight())))
	modal.Click(blue)
	assert.False(t, modal.ListOpen())
	assert.Equal(t, "blue", modal.Text(2), "a click on an option picks it")

	name := layout.fields[0]
	modal.Click(name.Min.Add(stdimage.Pt(5, 5)))
	modal.Type("Bo")
	modal.Click(stdimage.Pt(name.Min.X+int(modal.inset()+modal.character()), name.Min.Y+5))
	modal.Type("-")
	assert.Equal(t, "B-o", modal.Text(0), "the cursor goes where the click was")

	modal.Click(stdimage.Pt(2, 2))
	assert.True(t, modal.IsOpen(), "a click outside keeps what was typed")
	modal.Click(layout.submit.Min.Add(stdimage.Pt(2, 2)))
	assert.True(t, modal.IsOpen(), "From is still needed")
	assert.False(t, ran)
	modal.Click(modal.layOut().cancel.Min.Add(stdimage.Pt(2, 2))) // moved down by the problem shown
	assert.False(t, modal.IsOpen())
}

func TestPastedControlsAreLeftOut(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, nil)
	modal.Type("a\tb\n")
	assert.Equal(t, "ab", modal.Text(0))
}

func TestRegister(t *testing.T) {
	modal := testModal(t)
	var window coreframe.Window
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
	modal.Type("2026-12-10")
	modal.Key(ebiten.KeyTab, false)
	modal.Type("2026-12-01")
	modal.Key(ebiten.KeyTab, false)
	assert.False(t, modal.Submit())
	assert.Equal(t, "Before From", modal.Problem(1))
	assert.Equal(t, 1, modal.Focused())
	modal.Key(ebiten.KeyBackspace, false)
	modal.Key(ebiten.KeyBackspace, false)
	modal.Type("19")
	assert.True(t, modal.Submit())
	assert.True(t, ran)
}

func TestCursor(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, nil)
	layout := modal.layOut()
	inside := func(box stdimage.Rectangle) stdimage.Point { return box.Min.Add(stdimage.Pt(2, 2)) }
	assert.Equal(t, coreframe.CursorPointer, modal.CursorAt(inside(layout.submit)))
	assert.Equal(t, coreframe.CursorPointer, modal.CursorAt(inside(layout.fields[2])), "a choice")
	assert.Equal(t, coreframe.CursorDefault, modal.CursorAt(inside(layout.fields[0])), "text: TextBox's")
	assert.True(t, modal.inField(inside(layout.fields[0])))
}

func TestDropdownKeys(t *testing.T) {
	modal := testModal(t)
	ran := false
	modal.Open(findForm, func(Values) { ran = true })
	modal.Key(ebiten.KeyTab, false)
	modal.Key(ebiten.KeyTab, false)
	modal.Type(" ")
	require.True(t, modal.ListOpen(), "space opens the list")
	modal.Key(ebiten.KeyArrowDown, false)
	modal.Key(ebiten.KeyArrowDown, false)
	assert.Equal(t, "any", modal.Text(2), "lighting an option doesn't pick it")
	modal.Key(ebiten.KeyEscape, false)
	assert.False(t, modal.ListOpen())
	assert.True(t, modal.IsOpen(), "Escape closes the list, not the form")
	assert.Equal(t, "any", modal.Text(2))

	modal.OpenList()
	modal.Type("r")
	modal.Type("r")
	modal.Key(ebiten.KeyEnter, false)
	assert.Equal(t, "rose", modal.Text(2), "letters light, Enter picks")
	assert.False(t, ran, "Enter in the list doesn't run the form")

	modal.OpenList()
	modal.Key(ebiten.KeyHome, false)
	modal.Type(" ")
	assert.Equal(t, "any", modal.Text(2), "space picks too")

	modal.OpenList()
	modal.Key(ebiten.KeyEnd, false)
	modal.Key(ebiten.KeyTab, false)
	assert.Equal(t, "rose", modal.Text(2), "Tab picks and goes on")
	assert.Equal(t, 0, modal.Focused())

	modal.OpenList()
	assert.False(t, modal.ListOpen(), "only a choice has a list")
}

func TestAClickElsewhereClosesTheList(t *testing.T) {
	modal := testModal(t)
	modal.Open(findForm, nil)
	choice := modal.layOut().fields[2].Min.Add(stdimage.Pt(5, 5))
	modal.Click(choice)
	require.True(t, modal.ListOpen())
	modal.Click(stdimage.Pt(2, 2))
	assert.False(t, modal.ListOpen())
	assert.True(t, modal.IsOpen())
	modal.Click(choice)
	modal.Click(choice)
	assert.False(t, modal.ListOpen(), "a second click on the choice closes it")
	assert.Equal(t, "any", modal.Text(2))
}

func TestStepper(t *testing.T) {
	modal := testModal(t)
	stepped := Form{Fields: []Field{{Name: "on", Kind: Choice, Picker: Stepper, Choices: []string{"on", "off", "auto"}}}}
	modal.Open(stepped, nil)
	modal.Type(" ")
	assert.False(t, modal.ListOpen(), "a stepper has no list")
	assert.Equal(t, "off", modal.Text(0), "space steps")
	modal.OpenList()
	assert.False(t, modal.ListOpen())
	box := modal.layOut().fields[0]
	modal.Click(stdimage.Pt(box.Max.X-3, box.Min.Y+3))
	assert.Equal(t, "auto", modal.Text(0), "the right half steps on")
	modal.Click(stdimage.Pt(box.Min.X+3, box.Min.Y+3))
	assert.Equal(t, "off", modal.Text(0), "the left half steps back")
	modal.Key(ebiten.KeyArrowLeft, false)
	modal.Key(ebiten.KeyArrowLeft, false)
	assert.Equal(t, "auto", modal.Text(0), "round again")
}
