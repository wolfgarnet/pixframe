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
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/widgets"
)

// richRows are one row of each of the richer values.
var richRows = []Row{
	{Name: "wait", Label: "Wait", Kind: Duration, Value: "20s", Fallback: "30s"},
	{Name: "sign", Label: "Sign", Kind: Colour, Value: "#c0392b"},
	{Name: "discount", Label: "Discount", Kind: Slider, Value: "2.5", Min: 0, Max: 50, Step: 0.5},
	{Name: "staff", Label: "Staff", Kind: Integer, Value: "4", Min: 1, Max: 500},
	{Name: "vat", Label: "VAT", Kind: Decimal, Inherits: &Inherited{From: "Country", Value: "25"}},
	{Name: "open", Label: "Open", Kind: Toggle, Inherits: &Inherited{From: "Country", Value: Yes}},
}

func richSheet(t *testing.T) (*Sheet, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	sheet := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face}, richRows)
	var changes []string
	sheet.OnChange = func(path string, value string) { changes = append(changes, path+"="+value) }
	sheet.SetLocation(stdimage.Rect(0, 0, 500, 400))
	return sheet, &changes
}

func TestChecks(t *testing.T) {
	cases := []struct {
		row     Row
		typed   string
		value   string
		problem string
	}{
		{Row{Kind: Duration}, "1m 30s", "1m30s", ""},
		{Row{Kind: Duration}, "90s", "1m30s", ""},
		{Row{Kind: Duration}, "soon", "soon", "A duration, as 20s or 1m30s"},
		{Row{Kind: Duration, Required: true}, " ", "", "Needed"},
		{Row{Kind: Colour}, "#C0392B", "#c0392b", ""},
		{Row{Kind: Colour}, "red", "red", "A colour, as #rrggbb"},
		{Row{Kind: Slider, Min: 0, Max: 50, Step: 0.5}, "2,7", "2.5", ""},
		{Row{Kind: Slider, Min: 0, Max: 50, Step: 0.5}, "60", "60", "From 0 to 50"},
		{Row{Kind: Slider, Min: 0, Max: 10}, "3.333", "3.3", ""},
		{Row{Kind: Integer, Min: 1, Max: 500}, "0", "0", "From 1 to 500"},
		{Row{Kind: Integer, Min: 1, Max: 500}, "12", "12", ""},
		{Row{Kind: Decimal}, "-4", "-4", ""},
		{Row{Kind: Slider, Min: 0, Max: 10, Check: func(value string) string {
			if value == "7.0" {
				return "Not 7"
			}
			return ""
		}}, "7", "7", "Not 7"}, // checked as it is kept, "7.0"
	}
	for _, each := range cases {
		t.Run(each.typed, func(t *testing.T) {
			value, problem := each.row.check(each.typed)
			assert.Equal(t, each.problem, problem)
			assert.Equal(t, each.value, value)
		})
	}
}

func TestSlider(t *testing.T) {
	sheet, changes := richSheet(t)
	sheet.Mark("discount")
	sheet.Key(ebiten.KeyArrowRight, none)
	sheet.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{Shift: true})
	assert.Equal(t, []string{"discount=3.0", "discount=0.0"}, *changes, "← → step, Shift ten steps, within the bounds")

	index := slices.Index(sheet.Shown(), "discount")
	track := sheet.sliderTrack(index)
	sheet.Pointer(stdimage.Pt(track.Min.X+track.Dx()/2, track.Min.Y), true)
	assert.Equal(t, "discount", sheet.Sliding())
	sheet.Slide(stdimage.Pt(track.Max.X+50, track.Min.Y))
	assert.Len(t, *changes, 2, "not told while dragged")
	sheet.Render(ebiten.NewImage(500, 400))
	sheet.Release()
	assert.Equal(t, "discount=50.0", (*changes)[2], "told when let go")
	assert.Equal(t, "A number from 0 to 50, in steps of 0.5; ← → move it", sheet.Help())
	assert.Equal(t, pixframe.CursorPointer, sheet.CursorAt(track.Min))

	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "discount", sheet.Editing(), "Enter types it")
}

func TestColour(t *testing.T) {
	sheet, changes := richSheet(t)
	var window pixframe.Window
	sheet.Register(&window)
	sheet.Mark("sign")
	sheet.Activate()
	require.Equal(t, "sign", sheet.Picking())
	assert.NotNil(t, window.TopOverlay(), "the picker is over the window")
	sheet.Picker().Set(0, 0.9)
	sheet.Escape()
	assert.Empty(t, sheet.Picking())
	assert.Empty(t, *changes, "Escape puts back what was there")

	sheet.Activate()
	sheet.Picker().Set(0, 0.9)
	sheet.KeepColour()
	require.Len(t, *changes, 1)
	value, _ := sheet.Value("sign")
	assert.NotEqual(t, "#c0392b", value)
	assert.Regexp(t, "^#[0-9a-f]{6}$", value)

	typeIn(sheet, "#00ff00")
	assert.Equal(t, "sign", sheet.Editing(), "a character types a colour")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "sign=#00ff00", (*changes)[1])
}

func TestFallbackAndInheriting(t *testing.T) {
	sheet, changes := richSheet(t)
	var window pixframe.Window
	sheet.Register(&window)
	sheet.Mark("wait")
	assert.Equal(t, "A duration, as 20s or 1m30s · Delete unsets it", sheet.Help())
	sheet.Key(ebiten.KeyDelete, none)
	assert.Equal(t, []string{"wait="}, *changes)
	assert.Equal(t, "A duration, as 20s or 1m30s · not set, it is 30s", sheet.Help())

	sheet.Mark("vat")
	assert.Equal(t, "Override", sheet.entries[sheet.marked].buttonLabel())
	assert.Equal(t, "A number, as 12.50 · from Country until overridden", sheet.Help())
	button := sheet.buttonBox(sheet.marked)
	require.False(t, button.Empty())
	sheet.Pointer(button.Min.Add(stdimage.Pt(2, 2)), true)
	assert.Equal(t, "vat", sheet.Editing(), "Override edits it, from what it inherits")
	assert.Equal(t, "25", sheet.Field())
	typeIn(sheet, "12")
	sheet.Key(ebiten.KeyEnter, none)
	assert.Equal(t, "vat=12", (*changes)[1])
	assert.Equal(t, "Reset", sheet.entries[sheet.marked].buttonLabel())
	sheet.Pointer(sheet.buttonBox(sheet.marked).Min.Add(stdimage.Pt(2, 2)), true)
	assert.Equal(t, "vat=", (*changes)[2], "Reset empties it")

	sheet.Mark("open")
	sheet.Activate()
	assert.Equal(t, "open=false", (*changes)[3], "a toggle flips from what it inherits")
	sheet.Override("open")
	assert.Len(t, *changes, 4, "only an empty row is overridden")
	sheet.Reset("open")
	sheet.Override("open")
	assert.Equal(t, []string{"open=", "open=true"}, (*changes)[4:])

	sheet.Render(ebiten.NewImage(500, 400))
}
