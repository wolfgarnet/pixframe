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

// marketRows are a name, a group and a list of markets.
func marketRows() []Row {
	market := func(name string, city string) Row {
		return Row{Rows: []Row{{Name: "name", Value: name}, {Name: "city", Value: city}}}
	}
	return []Row{
		{Name: "name", Label: "Name", Value: "Fruit & Co"},
		{Name: "contact", Label: "Contact", Kind: Group, Rows: []Row{
			{Name: "phone", Label: "Phone", Value: "555"},
			{Name: "email", Label: "Email"},
		}},
		{Name: "markets", Label: "Markets", Kind: List, Open: true,
			Rows:      []Row{market("North", "Aarhus"), market("Harbour", "Aalborg")},
			Template:  []Row{{Name: "name", Label: "Name"}, {Name: "city", Label: "City"}},
			ItemLabel: func(item form.Values) string { return "Market · " + item["name"] }},
	}
}

func treeSheet(t *testing.T) (*Sheet, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	sheet := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face}, marketRows())
	var changes []string
	sheet.OnChange = func(path string, value string) { changes = append(changes, path+"="+value) }
	sheet.SetLocation(stdimage.Rect(0, 0, 500, 600))
	return sheet, &changes
}

func TestGroupsFold(t *testing.T) {
	sheet, _ := treeSheet(t)
	assert.Equal(t, []string{"name", "contact", "markets", "markets.0", "markets.1", "markets+"}, sheet.Shown(),
		"a group starts folded unless open; items too")
	sheet.Key(ebiten.KeyArrowDown, none)
	sheet.Key(ebiten.KeyArrowRight, none)
	assert.Equal(t, []string{"name", "contact", "contact.phone", "contact.email", "markets"}, sheet.Shown()[:5])
	sheet.Key(ebiten.KeyArrowRight, none)
	assert.Equal(t, "contact.phone", sheet.Marked(), "→ on an open group goes into it")
	sheet.Key(ebiten.KeyArrowLeft, none)
	assert.Equal(t, "contact", sheet.Marked(), "← goes to the group a row is in")
	sheet.Key(ebiten.KeyArrowLeft, none)
	assert.False(t, sheet.IsOpen("contact"), "← folds an open group")
	sheet.Key(ebiten.KeyEnter, none)
	assert.True(t, sheet.IsOpen("contact"), "Enter opens it")

	assert.Equal(t, []string{"contact", "markets"}, sheet.State())
	sheet.Restore([]string{"markets.1"})
	assert.Equal(t, []string{"name", "contact", "markets"}, sheet.Shown())
	sheet.Mark("markets.1.city")
	assert.Equal(t, "markets.1.city", sheet.Marked(), "marking opens what it is in")
	assert.Equal(t, []string{"markets", "markets.1"}, sheet.State())

	values := sheet.Values()
	assert.Equal(t, "Aalborg", values["markets.1.city"])
	assert.Equal(t, "2", values["markets"], "a list's value is its count")
	assert.NotContains(t, values, "contact", "a group has no value")
	assert.Equal(t, "555", sheet.Rows()[1].Rows[0].Value)
}

func TestListsAddAndRemove(t *testing.T) {
	sheet, changes := treeSheet(t)
	var window pixframe.Window
	sheet.Register(&window)
	sheet.markRow(5)
	assert.Equal(t, "markets+", sheet.Marked())
	sheet.Activate()
	assert.Equal(t, []string{"markets=3"}, *changes)
	assert.Equal(t, "markets.2.name", sheet.Marked(), "the new item's first row marked")
	assert.Equal(t, []string{"markets", "markets.2.name", "markets.2.city"}, sheet.Modified(), "new rows are modified")
	typeIn(sheet, "South")
	sheet.Key(ebiten.KeyEnter, none)
	sheet.Mark("markets.2")
	assert.Equal(t, "Market · South", sheet.entries[sheet.marked].label())

	sheet.Mark("markets.0")
	sheet.Key(ebiten.KeyDelete, none)
	require.NotNil(t, window.Asking(), "an item with values is asked about")
	assert.Equal(t, "Remove Market · North?", window.Asking().Title)
	window.Answer(true)
	assert.Equal(t, "markets=2", (*changes)[len(*changes)-1])
	assert.Equal(t, "Market · Harbour", sheet.entries[sheet.marked].label(), "the next item marked")
	assert.Equal(t, "markets.0", sheet.Marked(), "items renumbered")
	value, _ := sheet.Value("markets.1.name")
	assert.Equal(t, "South", value)

	sheet.Add("markets")
	sheet.Remove("markets.2")
	assert.Nil(t, window.Asking(), "an empty item goes at once")
	assert.Equal(t, "2", sheet.Values()["markets"])

	sheet.MarkSaved()
	assert.Empty(t, sheet.Modified())
}

func TestFind(t *testing.T) {
	sheet, _ := treeSheet(t)
	sheet.Key(ebiten.KeyF, pixframe.Modifiers{Control: true})
	require.True(t, sheet.Finding())
	assert.True(t, sheet.Focused())
	typeIn(sheet, "PHO")
	assert.Equal(t, []string{"contact", "contact.phone"}, sheet.Shown(), "a find opens the groups the rows are in")
	assert.False(t, sheet.IsOpen("contact"), "but leaves the folds as they were")
	sheet.Key(ebiten.KeyEnter, none)
	assert.False(t, sheet.Finding())
	assert.Equal(t, "contact", sheet.Marked())

	sheet.Find("harbour")
	assert.Equal(t, []string{"markets", "markets.1", "markets.1.name", "markets.1.city"}, sheet.Shown(),
		"a group found shows what is in it")
	sheet.Find("nothing")
	assert.Empty(t, sheet.Shown())
	assert.Equal(t, -1, sheet.marked)

	sheet.Find("email")
	assert.True(t, sheet.Escape(), "Escape clears the find")
	assert.Empty(t, sheet.Query())
	assert.Len(t, sheet.Shown(), 6)

	sheet.Pointer(sheet.findBox().Min.Add(stdimage.Pt(4, 4)), true)
	assert.True(t, sheet.Finding(), "a click on the field finds")
	assert.Equal(t, pixframe.CursorText, sheet.CursorAt(sheet.findBox().Min.Add(stdimage.Pt(4, 4))))
}

func TestHeadingsByMouse(t *testing.T) {
	sheet, _ := treeSheet(t)
	var window pixframe.Window
	sheet.Register(&window)
	heading := func(index int) stdimage.Point { return sheet.rowBox(index).Min.Add(stdimage.Pt(20, 4)) }
	assert.Equal(t, pixframe.CursorPointer, sheet.CursorAt(heading(1)))
	sheet.Pointer(heading(1), true)
	assert.True(t, sheet.IsOpen("contact"), "a click on a heading opens it")
	sheet.Pointer(heading(1), true)
	assert.False(t, sheet.IsOpen("contact"))

	remove := sheet.removeBox(4).Min.Add(stdimage.Pt(2, 2))
	sheet.Pointer(remove, false)
	assert.True(t, sheet.hoveredRemove)
	sheet.Pointer(remove, true)
	require.NotNil(t, window.Asking())
	window.Answer(false)
	assert.Equal(t, "2", sheet.Values()["markets"], "kept")

	sheet.Pointer(heading(5), true)
	assert.Equal(t, "3", sheet.Values()["markets"], "a click on + Add adds")
	sheet.markRow(slices.Index(sheet.Shown(), "markets+"))
	assert.Equal(t, "Adds an item to Markets", sheet.Help())

	screen := ebiten.NewImage(500, 600)
	sheet.Render(screen)
	sheet.Find("zzz")
	sheet.Render(screen)
}
