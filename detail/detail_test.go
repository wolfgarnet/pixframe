package detail

import (
	stdimage "image"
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

// employee is a detail with a plain field, two links, and a section.
var employee = Detail{Title: "Employee", Sections: []Section{
	{Fields: []Field{
		{Label: "Name", Value: "Ada"},
		{Label: "Company", Value: "Acme", Link: &Link{Kind: "company", ID: "c1"}},
	}},
	{Name: "Employments", Fields: []Field{
		{Label: "Since", Value: "2026-01-01", Link: &Link{Kind: "employment", ID: "e1"}},
	}},
}}

// testStack is a stack in a 1000 by 800 window that shows what a link
// points to by its ID, recording the links opened.
func testStack(t *testing.T) (*Stack, *[]Link) {
	t.Helper()
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	stack := New(widgets.Kit{Theme: &theme, Scale: 1, Text: &face})
	stack.Bounds = func() stdimage.Rectangle { return stdimage.Rect(0, 0, 1000, 800) }
	var opened []Link
	stack.OnLink = func(link Link) {
		opened = append(opened, link)
		stack.Show(Detail{Title: link.ID, Sections: []Section{{Fields: []Field{{Label: "ID", Value: link.ID}}}}})
	}
	return stack, &opened
}

func TestKeysFollowLinksAndComeBack(t *testing.T) {
	stack, opened := testStack(t)
	stack.Show(employee)
	picked, ok := stack.Picked()
	require.True(t, ok)
	assert.Equal(t, "Company", picked.Label, "the first link is picked")

	stack.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Equal(t, []Link{{Kind: "company", ID: "c1"}}, *opened)
	assert.Equal(t, 2, stack.Depth(), "on top of the employee")
	assert.Equal(t, "c1", stack.Title())

	stack.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.Equal(t, "Employee", stack.Title(), "Escape goes back one")
	stack.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	stack.Key(ebiten.KeyArrowDown, pixframe.Modifiers{})
	picked, _ = stack.Picked()
	assert.Equal(t, "Since", picked.Label, "the arrows stop at the last field")
	stack.Key(ebiten.KeyArrowUp, pixframe.Modifiers{})
	stack.Key(ebiten.KeyArrowUp, pixframe.Modifiers{})
	stack.Key(ebiten.KeyEnter, pixframe.Modifiers{})
	assert.Len(t, *opened, 1, "a plain field opens nothing")

	stack.Key(ebiten.KeyEscape, pixframe.Modifiers{})
	assert.False(t, stack.IsOpen())
}

// recorder is a clipboard that keeps what was copied.
type recorder struct{ copies []string }

func (clipboard *recorder) Write(value string) error {
	clipboard.copies = append(clipboard.copies, value)
	return nil
}

func (clipboard *recorder) Read() (string, error) { return "", nil }

func TestCopy(t *testing.T) {
	stack, _ := testStack(t)
	clipboard := &recorder{}
	stack.kit.Clipboard = clipboard
	var window pixframe.Window
	stack.Register(&window)
	stack.Show(employee)
	stack.Key(ebiten.KeyC, pixframe.Modifiers{Control: true})
	assert.Equal(t, []string{"Acme"}, clipboard.copies)
	assert.Equal(t, "Copied “Acme”", window.Notices.Notice())
	assert.True(t, stack.IsOpen(), "C alone does nothing; with Ctrl it copies")
}

func TestMouse(t *testing.T) {
	stack, opened := testStack(t)
	stack.Show(employee)
	top := stack.modals[0]
	stack.layOut(top)
	// Title, gap, Name, Company: the company's line is the fourth.
	company := stdimage.Pt(top.box.Min.X+40, top.box.Min.Y+int(stack.padding()+3.5*stack.lineHeight()))
	require.Equal(t, 1, stack.fieldAt(top, company))

	stack.Pointer(company, true, false, pixframe.Modifiers{})
	stack.Pointer(company, false, true, pixframe.Modifiers{})
	assert.Equal(t, []Link{{Kind: "company", ID: "c1"}}, *opened, "a click on a link opens it")

	stack.Pointer(stdimage.Pt(5, 5), true, false, pixframe.Modifiers{})
	assert.Equal(t, 1, stack.Depth(), "a press outside closes the top one")
}

func TestLongValuesWrap(t *testing.T) {
	stack, _ := testStack(t)
	long := ""
	for range 60 {
		long += "word "
	}
	stack.Show(Detail{Title: "Note", Sections: []Section{{Fields: []Field{{Label: "Text", Value: long}, {Label: "After", Value: "x"}}}}})
	top := stack.modals[0]
	stack.layOut(top)
	assert.Greater(t, top.fields[1]-top.fields[0], 1, "the long value takes more than one line")
}

func TestRegister(t *testing.T) {
	stack, _ := testStack(t)
	var window pixframe.Window
	stack.Register(&window)
	assert.Nil(t, window.TopOverlay())
	stack.Show(employee)
	assert.NotNil(t, window.TopOverlay())
	require.NoError(t, window.Update())
	assert.Equal(t, 1, stack.Depth())
}

func TestCursor(t *testing.T) {
	stack, _ := testStack(t)
	stack.Show(employee)
	top := stack.modals[0]
	stack.layOut(top)
	line := func(number float64) stdimage.Point {
		return stdimage.Pt(top.box.Min.X+40, top.box.Min.Y+int(stack.padding()+number*stack.lineHeight()))
	}
	assert.Equal(t, pixframe.CursorDefault, stack.CursorAt(line(2.5)), "Name is plain")
	assert.Equal(t, pixframe.CursorPointer, stack.CursorAt(line(3.5)), "Company links")
}

func TestCopiesTheOutValue(t *testing.T) {
	stack, _ := testStack(t)
	clipboard := &recorder{}
	stack.kit.Clipboard = clipboard
	stack.Show(Detail{Title: "Employee", Sections: []Section{{Fields: []Field{
		{Label: "Name", Value: "Ada Lovelace", Out: "A** L*******", Link: &Link{Kind: "employee", ID: "e1"}},
	}}}})
	stack.Copy()
	assert.Equal(t, []string{"A** L*******"}, clipboard.copies)
}

// A field with Copy has a copy icon after its value: the hand shows over
// it, and a click on it copies the field, its Out value when it has one,
// rather than opening its link.
func TestCopyIcon(t *testing.T) {
	stack, opened := testStack(t)
	clipboard := &recorder{}
	stack.kit.Clipboard = clipboard
	var window pixframe.Window
	stack.Register(&window)
	stack.Show(Detail{Title: "Employee", Sections: []Section{{Fields: []Field{
		{Label: "Name", Value: "Ada Lovelace", Out: "A** L*******", Copy: true},
		{Label: "Company", Value: "c1", Link: &Link{Kind: "company", ID: "c1"}, Copy: true},
		{Label: "Note", Value: "plain"},
	}}}})
	top := stack.modals[0]
	stack.layOut(top)
	assert.True(t, stack.copyBox(top, 2).Empty(), "no icon without Copy")

	name := stack.copyBox(top, 0)
	require.False(t, name.Empty())
	middle := name.Min.Add(stdimage.Pt(name.Dx()/2, name.Dy()/2))
	assert.Equal(t, pixframe.CursorPointer, stack.CursorAt(middle))
	stack.Pointer(middle, true, false, pixframe.Modifiers{})
	stack.Pointer(middle, false, true, pixframe.Modifiers{})
	assert.Equal(t, []string{"A** L*******"}, clipboard.copies)

	company := stack.copyBox(top, 1)
	middle = company.Min.Add(stdimage.Pt(company.Dx()/2, company.Dy()/2))
	stack.Pointer(middle, true, false, pixframe.Modifiers{})
	stack.Pointer(middle, false, true, pixframe.Modifiers{})
	assert.Equal(t, []string{"A** L*******", "c1"}, clipboard.copies)
	assert.Empty(t, *opened, "the icon copies; it does not open the link")
	assert.Equal(t, "Copied “c1”", window.Notices.Notice())

	screen := ebiten.NewImage(1000, 800)
	stack.draw(screen) // draws the icons without failing
}

// The title's bar spans the box's top while the title shows, and is gone
// once it scrolls away.
func TestTitleBar(t *testing.T) {
	stack, _ := testStack(t)
	stack.Show(employee)
	shown := stack.modals[0]
	stack.layOut(shown)
	bar := stack.titleBar(shown)
	assert.Equal(t, shown.box.Min, bar.Min)
	assert.Equal(t, shown.box.Max.X, bar.Max.X)
	assert.Greater(t, float64(bar.Dy()), stack.lineHeight(), "the title's line and some")
	shown.top = 1
	assert.True(t, stack.titleBar(shown).Empty())
}

// A section's heading has a rule from past its text to the box's padding;
// a gap has none.
func TestHeadingRule(t *testing.T) {
	stack, _ := testStack(t)
	stack.Show(employee)
	shown := stack.modals[0]
	stack.layOut(shown)
	rule := stack.headingRule(shown, "Employments", 100)
	assert.Equal(t, shown.box.Max.X-int(stack.padding()), rule.Max.X)
	assert.Greater(t, float64(rule.Min.X), float64(shown.box.Min.X)+stack.padding(), "after the heading")
	assert.Equal(t, 1, rule.Dy())
	assert.True(t, stack.headingRule(shown, "", 100).Empty())
}

// The rounded looks are made once, and again when the theme's colours
// change in place.
func TestLooksFollowTheTheme(t *testing.T) {
	stack, _ := testStack(t)
	first := stack.currentLooks()
	assert.Same(t, first.panel, stack.currentLooks().panel, "kept")
	*stack.kit.Theme = look.Light
	assert.NotSame(t, first.panel, stack.currentLooks().panel, "made again in the new colours")
}

// A field's tags are drawn in front of its value, on its first line only,
// and the field copies as its value alone.
func TestTags(t *testing.T) {
	stack, _ := testStack(t)
	clipboard := &recorder{}
	stack.kit.Clipboard = clipboard
	stack.Show(Detail{Title: "Company", Sections: []Section{{Fields: []Field{
		{Label: "ID", Value: "c1", Tags: []string{"frozen", "resent"}, Link: &Link{Kind: "company", ID: "c1"}},
	}}}})
	top := stack.modals[0]
	stack.layOut(top)
	first := top.lines[top.fields[0]]
	assert.Equal(t, []widgets.TagSpan{{Text: "["}, {Text: "frozen", Tag: true}, {Text: ", "}, {Text: "resent", Tag: true}, {Text: "] "}}, first.tags)
	assert.Equal(t, "c1", first.value)
	stack.Copy()
	assert.Equal(t, []string{"c1"}, clipboard.copies)
	stack.draw(ebiten.NewImage(1000, 800))
}
