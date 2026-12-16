package sheet

import (
	stdimage "image"
	"slices"
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/fonts"
	"github.com/wolfgarnet/pixframe/form"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

var none = pixframe.Modifiers{}

// shopRows are a shop's settings, one of each kind.
var shopRows = []Row{
	{Name: "name", Label: "Name", Value: "Fruit & Co", Required: true, Description: "What the shop is called"},
	{Name: "staff", Label: "Staff", Kind: Integer, Value: "4"},
	{Name: "discount", Label: "Discount", Kind: Decimal, Value: "2.50"},
	{Name: "opened", Label: "Opened", Kind: Date, Value: "2020-03-01"},
	{Name: "code", Label: "Code", Kind: ID, Value: "fc-1", ReadOnly: true},
	{Name: "currency", Label: "Currency", Kind: Choice, Value: "EUR", Choices: []string{"DKK", "EUR", "SEK"}},
	{Name: "markets", Label: "Markets", Kind: Checklist, Value: form.JoinPicked("North"), Choices: []string{"North", "South", "Harbour"}},
	{Name: "open", Label: "Open", Kind: Toggle, Value: Yes},
}

func testSheet(t *testing.T) (*Sheet, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	sheet := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face}, shopRows)
	var changes []string
	sheet.OnChange = func(path string, value string) { changes = append(changes, path+"="+value) }
	sheet.SetLocation(stdimage.Rect(0, 0, 500, 400))
	return sheet, &changes
}

func typeIn(sheet *Sheet, typed string) {
	for _, character := range typed {
		sheet.Typed(character)
	}
}

func TestEditingATypedValue(t *testing.T) {
	sheet, changes := testSheet(t)
	assert.Equal(t, "name", sheet.Marked(), "the first row marked")
	sheet.Key(ebiten.KeyArrowDown, none)
	sheet.Key(ebiten.KeyEnter, none)
	require.Equal(t, "staff", sheet.Editing())
	assert.Equal(t, "4", sheet.Field())
	typeIn(sheet, "x")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "A whole number", sheet.Problem("staff"), "checked as a form checks")
	assert.Equal(t, "staff", sheet.Editing(), "a wrong value stays in its field")
	sheet.Key(ebiten.KeyBackspace, none)
	assert.Empty(t, sheet.Problem("staff"), "editing clears the problem")
	typeIn(sheet, "12")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Empty(t, sheet.Editing())
	assert.Equal(t, []string{"staff=12"}, *changes)
	assert.Equal(t, []string{"staff"}, sheet.Modified())

	sheet.Key(ebiten.KeyEnter, none)
	sheet.Key(ebiten.KeyEnter, none)
	assert.Len(t, *changes, 1, "committing the same value tells nothing")

	sheet.Key(ebiten.KeyArrowDown, none)
	typeIn(sheet, "3,75") // a character opens the field afresh
	assert.Equal(t, "3,75", sheet.Field())
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "discount=3.75", (*changes)[1], "the form's checks tidy the value")

	sheet.Key(ebiten.KeyEnter, none)
	typeIn(sheet, "9")
	sheet.Escape()
	assert.Empty(t, sheet.Editing())
	value, _ := sheet.Value("discount")
	assert.Equal(t, "3.75", value, "Escape puts back what was there")
}

func TestTabMovesBetweenTypedRows(t *testing.T) {
	sheet, changes := testSheet(t)
	sheet.Key(ebiten.KeyEnter, none)
	sheet.Key(ebiten.KeyTab, none)
	assert.Equal(t, "staff", sheet.Editing())
	sheet.Key(ebiten.KeyTab, pixframe.Modifiers{Shift: true})
	assert.Equal(t, "name", sheet.Editing())
	sheet.Key(ebiten.KeyTab, pixframe.Modifiers{Shift: true})
	assert.Equal(t, "opened", sheet.Editing(), "round again, past what is read only or picked")
	sheet.Key(ebiten.KeyA, pixframe.Modifiers{Control: true})
	sheet.Key(ebiten.KeyDelete, none)
	sheet.Key(ebiten.KeyTab, none)
	assert.Equal(t, "name", sheet.Editing(), "an empty date that isn't needed is fine, and Tab goes on, round again")
	assert.Empty(t, sheet.Problem("opened"))
	assert.Equal(t, []string{"opened="}, *changes)
}

func TestARequiredRow(t *testing.T) {
	sheet, _ := testSheet(t)
	sheet.Key(ebiten.KeyEnter, none)
	sheet.Key(ebiten.KeyBackspace, none)
	sheet.Key(ebiten.KeyArrowDown, none)
	assert.Equal(t, "Needed", sheet.Problem("name"))
	assert.Equal(t, "name", sheet.Marked(), "it can't be left")
	sheet.Focus(false)
	assert.Empty(t, sheet.Editing(), "losing the keys puts it back")
	value, _ := sheet.Value("name")
	assert.Equal(t, "Fruit & Co", value)
}

func TestChoicesChecklistsAndToggles(t *testing.T) {
	sheet, changes := testSheet(t)
	sheet.Mark("currency")
	typeIn(sheet, "s")
	assert.Equal(t, []string{"currency=SEK"}, *changes, "a letter picks the next choice with it")
	sheet.Key(ebiten.KeyEnter, none)
	require.Equal(t, "currency", sheet.Editing())
	sheet.Key(ebiten.KeyHome, none)
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "currency=DKK", (*changes)[1])
	assert.Empty(t, sheet.Editing(), "picking closes the list")

	sheet.Mark("markets")
	typeIn(sheet, " ")
	require.Equal(t, "markets", sheet.Editing())
	sheet.Key(ebiten.KeyArrowDown, none)
	typeIn(sheet, " ")
	assert.Equal(t, []string{"North", "South"}, sheet.Values().Picked("markets"), "space ticks")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Empty(t, sheet.Editing())

	sheet.Mark("open")
	typeIn(sheet, " ")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, []string{"currency=SEK", "currency=DKK", "markets=" + form.JoinPicked("North", "South"), "open=false", "open=true"}, *changes)

	sheet.Mark("code")
	sheet.Key(ebiten.KeyEnter, none)
	typeIn(sheet, "x")
	assert.Empty(t, sheet.Editing(), "a read-only row isn't edited")
}

func TestModifiedAndSaved(t *testing.T) {
	sheet, _ := testSheet(t)
	sheet.Mark("open")
	sheet.Activate()
	assert.Equal(t, []string{"open"}, sheet.Modified())
	sheet.Activate()
	assert.Empty(t, sheet.Modified(), "edited back, no longer marked")
	sheet.Activate()
	sheet.MarkSaved()
	assert.Empty(t, sheet.Modified())
	sheet.Set("staff", "9")
	assert.Equal(t, []string{"staff"}, sheet.Modified(), "a value set from outside is judged against the saved one")
	assert.Equal(t, "9", sheet.Values()["staff"])
	_, ok := sheet.Value("nothing")
	assert.False(t, ok)
}

func TestMouse(t *testing.T) {
	sheet, changes := testSheet(t)
	inValue := func(path string) stdimage.Point {
		return sheet.valueBox(slices.Index(sheet.Shown(), path)).Min.Add(stdimage.Pt(4, 4))
	}
	sheet.Pointer(inValue("open"), true)
	assert.True(t, sheet.Focused(), "a press gives the sheet the keys")
	assert.Equal(t, []string{"open=false"}, *changes, "a press flips a toggle")
	assert.Equal(t, pixframe.CursorPointer, sheet.CursorAt(inValue("open")))
	assert.Equal(t, pixframe.CursorText, sheet.CursorAt(inValue("staff")))
	assert.Equal(t, pixframe.CursorDefault, sheet.CursorAt(inValue("code")), "read only")

	sheet.Pointer(inValue("currency"), true)
	require.Equal(t, "currency", sheet.Editing())
	option := sheet.listBox().Min.Add(stdimage.Pt(4, int(sheet.lineHeight()*2.5)))
	sheet.Pointer(option, false)
	assert.Equal(t, 2, sheet.option, "moving lights an option")
	sheet.Pointer(option, true)
	assert.Equal(t, "currency=SEK", (*changes)[1])

	sheet.Pointer(inValue("staff"), true)
	require.Equal(t, "staff", sheet.Editing())
	typeIn(sheet, "0")
	sheet.Pointer(inValue("name"), true)
	assert.Equal(t, "staff=40", (*changes)[2], "a press elsewhere commits")
	assert.Equal(t, "name", sheet.Editing())
	sheet.Pointer(stdimage.Pt(900, 900), true)
	assert.False(t, sheet.Focused(), "a press outside lets the keys go")
	assert.Empty(t, sheet.Editing())

	sheet.Pointer(sheet.rowBox(1).Min.Add(stdimage.Pt(4, 4)), false)
	assert.Equal(t, "A whole number", sheet.Help(), "the help is the row under the mouse's")
}

func TestHelpAndScrolling(t *testing.T) {
	sheet, _ := testSheet(t)
	assert.Equal(t, "What the shop is called · needed", sheet.Help())
	sheet.Mark("code")
	assert.Equal(t, "An ID, without spaces · shown only", sheet.Help())

	sheet.SetLocation(stdimage.Rect(0, 0, 400, sheet.findHeight()+sheet.rowHeight()*3+sheet.helpHeight()))
	sheet.Key(ebiten.KeyEnd, none)
	assert.Equal(t, "open", sheet.Marked())
	assert.Positive(t, sheet.offset, "scrolled to the row marked")
	box := sheet.rowBox(sheet.marked)
	assert.LessOrEqual(t, box.Max.Y, sheet.area().Max.Y)
	sheet.Scroll(-10_000)
	assert.Zero(t, sheet.offset)

	screen := ebiten.NewImage(400, 400)
	sheet.Render(screen)
	sheet.Mark("staff")
	sheet.Activate()
	typeIn(sheet, "x")
	sheet.Key(ebiten.KeyEnter, none)
	sheet.Render(screen)
	sheet.Escape()
	sheet.Mark("markets")
	sheet.Activate()
	sheet.Render(screen)
}

func TestRegister(t *testing.T) {
	sheet, _ := testSheet(t)
	var window pixframe.Window
	sheet.Register(&window)
	assert.False(t, window.TakesKeys())
	sheet.Focus(true)
	assert.True(t, window.TakesKeys(), "focused, it takes the keys")
	sheet.Activate()
	assert.True(t, window.Escape(), "Escape closes the field")
	assert.True(t, window.Escape(), "then lets the keys go")
	assert.False(t, sheet.Focused())
	assert.False(t, window.Escape())
	w, h := sheet.PreferredSize()
	assert.Zero(t, w)
	assert.Equal(t, sheet.findHeight()+len(shopRows)*sheet.rowHeight()+sheet.helpHeight(), h)
}

// Longer than its room, the sheet has a bar at its right: the rows give
// it room, and dragged it scrolls them.
func TestScrollBar(t *testing.T) {
	sheet, _ := testSheet(t)
	assert.False(t, sheet.span().Needed(), "all the rows fit")
	sheet.SetLocation(stdimage.Rect(0, 0, 400, sheet.findHeight()+sheet.rowHeight()*3+sheet.helpHeight()))
	span := sheet.span()
	require.True(t, span.Needed())
	assert.Equal(t, span.Track.Min.X, sheet.rowBox(0).Max.X, "the rows end where the bar starts")
	thumb := sheet.bar.Thumb(span)
	assert.Equal(t, pixframe.CursorPointer, sheet.CursorAt(thumb.Min))
	sheet.Pointer(thumb.Min.Add(stdimage.Pt(1, 1)), true)
	assert.False(t, sheet.Focused(), "the bar doesn't take the keys")
	sheet.DragBar(stdimage.Pt(thumb.Min.X, span.Track.Max.Y+50))
	assert.Equal(t, sheet.contentHeight()-sheet.area().Dy(), sheet.offset, "dragged to the end")
	sheet.Render(ebiten.NewImage(400, 400))
}
