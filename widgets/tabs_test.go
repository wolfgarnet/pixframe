package widgets

import (
	"testing"

	"github.com/ebitenui/ebitenui/event"
	"github.com/ebitenui/ebitenui/widget"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// page is a page to show, known by its pointer.
func page() *widget.Container { return widget.NewContainer() }

// shownPage is the page in the tabs now.
func shownPage(tabs *Tabs) widget.PreferredSizeLocateableWidget {
	children := tabs.page.Children()
	if len(children) == 0 {
		return nil
	}
	return children[0]
}

func TestTabs(t *testing.T) {
	kit := testKit(t)
	var told []string
	tabs := kit.Tabs(func(value string) { told = append(told, value) })
	first, second := page(), page()
	tabs.Add(Tab{Label: "Sales", Value: "sales", Page: first})
	tabs.Add(Tab{Label: "Stock", Value: "stock", Page: second})
	tabs.Add(Tab{Label: "Again", Value: "sales", Page: page()})

	assert.Equal(t, "sales", tabs.Value(), "the first added is shown")
	assert.Same(t, first, shownPage(tabs))
	assert.Len(t, tabs.tabBar.Children(), 2, "a value added twice is one tab")
	assert.Len(t, tabs.bars.Children(), 1, "no groups, no group row")
	assert.Empty(t, tabs.Group())
	assert.Empty(t, told, "the first shown isn't a change")

	tabs.buttons[1].Click()
	event.ExecuteDeferred() // ebitenui fires a click's handlers later
	assert.Equal(t, "stock", tabs.Value())
	assert.Same(t, second, shownPage(tabs), "only the page shown is in the tree")
	assert.Len(t, tabs.page.Children(), 1)
	assert.Equal(t, []string{"stock"}, told)

	tabs.Pick("stock")
	tabs.Pick("nothing")
	assert.Equal(t, []string{"stock"}, told, "no change, nothing told")

	tabs.Show("sales")
	assert.Equal(t, "sales", tabs.Value())
	assert.Equal(t, []string{"stock"}, told, "Show tells nothing")

	tabs.Step(-1)
	assert.Equal(t, "stock", tabs.Value(), "wraps round")
	tabs.Step(1)
	assert.Equal(t, "sales", tabs.Value())

	tabs.SetTooltip("stock", "What is in store")
	assert.Len(t, tabs.buttons[1].GetWidget().ToolTips, 1)
}

func TestTabGroups(t *testing.T) {
	kit := testKit(t)
	tabs := kit.Tabs(nil)
	tabs.Add(Tab{Label: "Sales", Value: "sales", Group: "Shop", Page: page()})
	tabs.Add(Tab{Label: "Stock", Value: "stock", Group: "Shop", Page: page()})
	tabs.Add(Tab{Label: "Staff", Value: "staff", Group: "People", Page: page()})
	tabs.Add(Tab{Label: "Notes", Value: "notes", Page: page()})

	require.Len(t, tabs.bars.Children(), 2, "a group row above the tabs")
	assert.Equal(t, "Shop", tabs.Group())
	for value, want := range map[string]bool{"sales": true, "stock": true, "staff": false, "notes": true} {
		assert.Equal(t, want, tabs.Shown(value), "%s: the group's tabs, and those in none", value)
	}

	tabs.Pick("stock")
	tabs.Pick("staff")
	assert.Equal(t, "People", tabs.Group(), "a tab shows its group")
	assert.False(t, tabs.Shown("sales"))
	assert.True(t, tabs.Shown("notes"), "a tab in no group is never lost")

	tabs.Pick("notes")
	assert.Equal(t, "People", tabs.Group(), "a tab in no group leaves the group as it was")

	tabs.groupKeys[0].Click()
	event.ExecuteDeferred()
	assert.Equal(t, "stock", tabs.Value(), "a group goes back to its tab last shown")
	assert.Equal(t, "Shop", tabs.Group())

	tabs.Step(1)
	assert.Equal(t, "staff", tabs.Value(), "steps cross groups")
}
