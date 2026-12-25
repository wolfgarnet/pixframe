package menu

import (
	stdimage "image"
	"image/color"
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

// testBar is a bar of two menus, File and View, View with a submenu, laid
// out along the top of an 800 by 600 window. ran collects what ran.
func testBar(t *testing.T) (*Bar, *[]string) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	var ran []string
	run := func(name string) func() { return func() { ran = append(ran, name) } }
	bar := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face}, []Menu{
		{Name: "&File", Items: []Item{
			Action(pixframe.Action{Name: "Open", Key: "ctrl+o", Run: run("open")}),
			Separator,
			{Name: "Quit", Key: "ctrl+q", Run: run("quit")},
		}},
		{Name: "&View", Items: []Item{
			{Name: "Zoom", Items: []Item{
				{Name: "In", Run: run("in")},
				{Name: "Out", Run: run("out")},
			}},
			{Name: "Refresh", Run: run("refresh")},
		}},
	})
	_, height := bar.PreferredSize()
	bar.SetLocation(stdimage.Rect(0, 0, 800, height))
	return bar, &ran
}

func TestLetter(t *testing.T) {
	tests := []struct {
		name string
		want rune
	}{
		{"&File", 'f'},
		{"Fi&le", 'l'},
		{"View", 'v'},
		{"", 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, Letter(test.name))
		})
	}
}

func TestNextItemPassesSeparators(t *testing.T) {
	items := []Item{{Name: "A"}, Separator, {Name: "B"}}
	tests := []struct {
		name      string
		from      int
		direction int
		want      int
	}{
		{"first down from none", -1, 1, 0},
		{"last up from none", -1, -1, 2},
		{"over a separator", 0, 1, 2},
		{"round from the end", 2, 1, 0},
		{"round from the start", 0, -1, 2},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, nextItem(items, test.from, test.direction))
		})
	}
	assert.Equal(t, -1, nextItem([]Item{Separator}, -1, 1), "nothing to pick")
}

func TestKeys(t *testing.T) {
	bar, ran := testBar(t)
	bar.OpenMenu(0, true)
	assert.Equal(t, "Open", bar.Selected(), "opened by a key: the first item picked")

	bar.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	assert.Equal(t, "Quit", bar.Selected(), "over the separator")
	bar.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	assert.Equal(t, "Zoom", bar.Selected(), "on to the next menu")

	bar.Key(ebiten.KeyArrowRight, pixframe.Modifiers{})
	assert.Equal(t, "In", bar.Selected(), "into the submenu")
	bar.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.Equal(t, "Zoom", bar.Selected(), "Escape closes one level")
	bar.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, "In", bar.Selected(), "Enter opens a submenu")
	bar.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	bar.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, []string{"out"}, *ran)
	assert.False(t, bar.IsOpen(), "running an item closes the menus")

	bar.OpenMenu(1, true)
	bar.Key(ebiten.KeyArrowLeft, pixframe.Modifiers{})
	assert.Equal(t, "Open", bar.Selected(), "back to the menu before")
	bar.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.False(t, bar.IsOpen())
}

func TestMouse(t *testing.T) {
	bar, ran := testBar(t)
	view := bar.titles()[1]
	bar.OpenMenu(0, false)
	assert.Empty(t, bar.Selected(), "opened by a click: nothing picked")

	bar.Pointer(view.Min.Add(stdimage.Pt(2, 2)), false, false, pixframe.Modifiers{})
	require.Equal(t, 1, bar.open, "hovering another name opens its menu")

	bar.place()
	zoom := bar.levels[0].box.Min.Add(stdimage.Pt(4, 4))
	bar.Pointer(zoom, false, false, pixframe.Modifiers{})
	require.Len(t, bar.levels, 2, "hovering a submenu's item opens it")

	out := bar.levels[1].box.Min.Add(stdimage.Pt(4, int(bar.rowHeight())+4))
	bar.Pointer(out, true, false, pixframe.Modifiers{})
	bar.Pointer(out, false, true, pixframe.Modifiers{})
	assert.Equal(t, []string{"out"}, *ran, "a press and release on an item runs it")
	assert.False(t, bar.IsOpen())

	bar.OpenMenu(0, false)
	bar.Pointer(stdimage.Pt(700, 500), true, false, pixframe.Modifiers{})
	assert.False(t, bar.IsOpen(), "a press outside closes the menus")
}

func TestARestingMouseLeavesTheKeysPick(t *testing.T) {
	bar, _ := testBar(t)
	bar.OpenMenu(0, true)
	bar.place()
	quit := bar.levels[0].box.Min.Add(stdimage.Pt(4, int(bar.rowHeight()+bar.separatorHeight())+4))
	bar.Pointer(quit, false, false, pixframe.Modifiers{})
	require.Equal(t, "Quit", bar.Selected())
	bar.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	bar.Pointer(quit, false, false, pixframe.Modifiers{})
	assert.Equal(t, "Open", bar.Selected(), "the mouse didn't move")
}

func TestRegister(t *testing.T) {
	bar, _ := testBar(t)
	var window pixframe.Window
	bar.Register(&window)
	assert.Nil(t, window.TopOverlay())
	bar.OpenMenu(0, true)
	assert.NotNil(t, window.TopOverlay(), "an open menu is an overlay")
	assert.True(t, window.TakesKeys())
}

func TestAltTap(t *testing.T) {
	tests := []struct {
		name  string
		ticks [][2]bool // Alt down, anything else down
		want  bool
	}{
		{"pressed and let go", [][2]bool{{true, false}, {true, false}, {false, false}}, true},
		{"a shortcut on the way", [][2]bool{{true, false}, {true, true}, {false, false}}, false},
		{"pressed with another key", [][2]bool{{true, true}, {false, false}}, false},
		{"let go with another key", [][2]bool{{true, false}, {false, true}}, false},
		{"never pressed", [][2]bool{{false, false}, {false, false}}, false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var tap altTap
			tapped := false
			for _, tick := range test.ticks {
				tapped = tap.update(tick[0], tick[1])
			}
			assert.Equal(t, test.want, tapped)
		})
	}
}

func TestLettersInAMenu(t *testing.T) {
	bar, ran := testBar(t)
	bar.OpenMenu(0, false)
	bar.Typed('Q')
	assert.Equal(t, []string{"quit"}, *ran, "the one item with that letter runs, whatever its case")
	assert.False(t, bar.IsOpen())

	bar.OpenMenu(1, true)
	bar.Typed('z')
	assert.Equal(t, "In", bar.Selected(), "a submenu's letter opens it")
	bar.Typed('x')
	assert.Equal(t, "In", bar.Selected(), "no item with that letter: nothing")
	bar.Typed('o')
	assert.Equal(t, []string{"quit", "out"}, *ran)
}

func TestLettersPickInTurnWhenShared(t *testing.T) {
	bar, ran := testBar(t)
	bar.SetMenus([]Menu{{Name: "File", Items: []Item{{Name: "Save"}, {Name: "S&how"}, {Name: "Sort"}, {Name: "Export"}}}})
	bar.OpenMenu(0, false)
	bar.Typed('s')
	assert.Equal(t, "Save", bar.Selected())
	bar.Typed('s')
	assert.Equal(t, "Sort", bar.Selected(), "Show is picked by h")
	bar.Typed('s')
	assert.Equal(t, "Save", bar.Selected(), "round again")
	assert.Empty(t, *ran, "with several, none runs")
	bar.Typed('h')
	assert.False(t, bar.IsOpen())
}

func TestArmedBar(t *testing.T) {
	bar, _ := testBar(t)
	var window pixframe.Window
	bar.Register(&window)
	bar.Arm()
	assert.True(t, bar.Armed())
	assert.NotNil(t, window.TopOverlay(), "lit, the bar has the input")

	bar.Typed('v')
	assert.Equal(t, 1, bar.open, "a menu's letter opens it")
	assert.False(t, bar.Armed())

	bar.Close()
	bar.Arm()
	bar.Typed('q')
	assert.False(t, bar.Armed(), "a letter no menu has puts the bar out")
	assert.False(t, bar.IsOpen())
}

func TestCursor(t *testing.T) {
	bar, _ := testBar(t)
	title := bar.titles()[0]
	assert.Equal(t, pixframe.CursorPointer, bar.CursorAt(title.Min.Add(stdimage.Pt(2, 2))))
	assert.Equal(t, pixframe.CursorDefault, bar.CursorAt(stdimage.Pt(title.Min.X+2, title.Max.Y+200)))
	bar.OpenMenu(0, false)
	bar.place()
	list := bar.levels[0].box
	assert.Equal(t, pixframe.CursorPointer, bar.CursorAt(list.Min.Add(stdimage.Pt(4, 4))), "an item")
}

// The bar is in the theme's panel colours, unless it has its own: then its
// names and the lines under their letters are in its text colour.
func TestBarColours(t *testing.T) {
	bar, _ := testBar(t)
	theme := bar.kit.Theme
	background, ink, underline := bar.colours()
	assert.Equal(t, theme.HeaderBackground, background)
	assert.Equal(t, theme.Text, ink)
	assert.Equal(t, theme.Dim, underline)

	green, white := color.NRGBA{0x1f, 0x82, 0x34, 0xff}, color.NRGBA{0xff, 0xff, 0xff, 0xff}
	bar.Background, bar.Text = green, white
	background, ink, underline = bar.colours()
	assert.Equal(t, color.Color(green), background)
	assert.Equal(t, color.Color(white), ink)
	assert.Equal(t, color.Color(white), underline)
}

func TestActions(t *testing.T) {
	ran := ""
	run := func(name string) func() { return func() { ran = name } }
	actions := Actions([]Menu{
		{Name: "&File", Items: []Item{
			Action(pixframe.Action{Name: "Save", Key: "ctrl+s", Run: run("save")}),
			Separator,
			{Name: "&Recent", Items: []Item{{Name: "notes.txt", Run: run("notes")}}},
		}},
		{Name: "&View", Items: []Item{{Name: "Nothing to run"}}},
	})
	require.Len(t, actions, 2)
	assert.Equal(t, "Save", actions[0].Name)
	assert.Equal(t, "ctrl+s", actions[0].Key)
	assert.Equal(t, "Recent: notes.txt", actions[1].Name, "by the submenu's name, without its &")
	actions[1].Run()
	assert.Equal(t, "notes", ran)
}

// An item that is off shows, and nothing picks it: not the keys, its
// letter or the mouse, on the bar or in a pop-up.
func TestAnItemThatIsOff(t *testing.T) {
	bar, _ := testBar(t)
	var ran []string
	items := []Item{
		{Name: "Undo", Off: true, Run: func() { ran = append(ran, "undo") }},
		{Name: "Copy", Run: func() { ran = append(ran, "copy") }},
	}
	bar.SetMenus([]Menu{{Name: "Edit", Items: items}})
	bar.OpenMenu(0, true)
	assert.Equal(t, "Copy", bar.Selected(), "the keys pass it")
	bar.Typed('u')
	assert.True(t, bar.IsOpen())
	bar.place()
	point := bar.levels[0].box.Min.Add(stdimage.Pt(4, 4))
	bar.Pointer(point, true, false, pixframe.Modifiers{})
	bar.Pointer(point, false, true, pixframe.Modifiers{})
	assert.True(t, bar.IsOpen(), "a click on it does nothing")
	assert.Empty(t, bar.Selected())
	assert.Equal(t, pixframe.CursorDefault, bar.CursorAt(point))
	bar.draw(ebiten.NewImage(800, 600))

	popup := NewPopup(bar.kit)
	popup.Open(items, stdimage.Pt(10, 10), window, true)
	assert.Equal(t, "Copy", popup.Selected())
	point = popup.Box().Min.Add(stdimage.Pt(4, 4))
	popup.Pointer(point, true, false, pixframe.Modifiers{})
	popup.Pointer(point, false, true, pixframe.Modifiers{})
	assert.True(t, popup.IsOpen())
	assert.Equal(t, pixframe.CursorDefault, popup.CursorAt(point))
	assert.Empty(t, ran)
	assert.Len(t, Actions([]Menu{{Name: "Edit", Items: items}}), 1)
}
