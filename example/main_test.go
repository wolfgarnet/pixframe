package main

import (
	"testing"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/detail"
	"github.com/wolfgarnet/goreview/coreframe/look"
)

// TestBuilds makes the example's window without opening it.
func TestBuilds(t *testing.T) {
	for name, theme := range map[string]look.Theme{"dark": look.Dark, "light": look.Light} {
		t.Run(name, func(t *testing.T) {
			example, err := newExample(theme, 1)
			require.NoError(t, err)
			assert.Len(t, example.list.Entries(), 4)
			example.press()
			assert.Equal(t, "Pressed 1 times", example.count.Label)
			require.NoError(t, example.window.Update())
		})
	}
}

func TestMenuAndStatusBar(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	assert.Equal(t, "Picked: apple", example.status.Left)

	example.menus.OpenMenu(1, true)
	example.menus.Key(ebiten.KeyArrowDown)
	example.menus.Key(ebiten.KeyArrowDown)
	example.menus.Key(ebiten.KeyArrowRight)
	example.menus.Key(ebiten.KeyArrowDown)
	example.menus.Key(ebiten.KeyEnter) // View, Fruit, banana
	assert.Equal(t, "banana", example.list.SelectedEntry())
	assert.Equal(t, "Picked: banana", example.status.Left)

	example.startWork()
	example.window.CancelBlock()
	text, role := example.status.Shown()
	assert.Equal(t, "Cancelled", text, "the window's notices show in the status bar")
	assert.Equal(t, "notice", role)
}

func TestHelpFromTheMenu(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	example.menus.OpenMenu(3, true)
	example.menus.Key(ebiten.KeyEnter)
	assert.True(t, example.help.IsOpen())
	assert.Contains(t, example.help.Shown(), "light the menu bar")
	require.NoError(t, example.window.Update())
	assert.True(t, example.help.IsOpen(), "the tick it opened doesn't close it")
}

func TestDetailsFollowLinks(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	example.openLink(detail.Link{Kind: "fruit", ID: "cherry"})
	assert.Equal(t, "Fruit: cherry", example.details.Title())
	example.details.Key(ebiten.KeyEnter) // the first link: the plant
	assert.Equal(t, "Plant: cherry tree", example.details.Title())
	example.details.Key(ebiten.KeyEnter) // and back to the fruit, on top
	assert.Equal(t, 3, example.details.Depth())
	example.details.Key(ebiten.KeyEscape)
	example.details.Key(ebiten.KeyEscape)
	assert.Equal(t, "Fruit: cherry", example.details.Title(), "Escape goes back one at a time")
	assert.True(t, example.window.TakesKeys())
}

func TestSalesLinkToTheirFruit(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	assert.Len(t, example.sales.Shown(), 2000)
	example.sales.Key(ebiten.KeyArrowRight)
	example.sales.Key(ebiten.KeyArrowRight) // the fruit
	example.sales.Key(ebiten.KeyEnter)
	assert.Equal(t, "Fruit: apple", example.details.Title())
}

func TestAboutIsAnOverlay(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	example.openAbout()
	assert.Equal(t, "You picked apple.", example.aboutText.Label)
	assert.NotNil(t, example.window.TopOverlay())
	assert.True(t, example.window.TakesKeys())
}

func TestWorkBlocksUntilCancelled(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	example.startWork()
	assert.Equal(t, "Working", example.window.BlockedMessage())

	example.window.CancelBlock() // Escape
	assert.Empty(t, example.window.BlockedMessage(), "the window back at once")
	deadline := time.Now().Add(10 * time.Second)
	for example.working != nil {
		require.True(t, time.Now().Before(deadline), "the work did not stop")
		require.NoError(t, example.window.Update())
		time.Sleep(time.Millisecond)
	}
	assert.Equal(t, "Stopped", example.count.Label)
	assert.Equal(t, "Cancelled", example.window.Notices.Notice())
}

func TestFindSales(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	example.openFind()
	require.True(t, example.finder.IsOpen())
	example.finder.Type("c") // the fruit: cherry
	example.finder.Key(ebiten.KeyTab, false)
	example.finder.Type("n") // the market: North
	example.finder.Key(ebiten.KeyTab, false)
	example.finder.Type("2026-01-10")
	example.finder.Key(ebiten.KeyTab, false)
	example.finder.Type("2026-01-05")
	assert.False(t, example.finder.Submit(), "To before From")
	assert.Equal(t, "Before From", example.finder.Problem(3))
	for range 2 {
		example.finder.Key(ebiten.KeyBackspace, false)
	}
	example.finder.Type("20")
	require.True(t, example.finder.Submit())
	for _, index := range example.sales.Shown() {
		cells := example.sales.Rows()[index].Cells
		assert.Equal(t, "cherry", cells[1].Text)
		assert.Equal(t, "North", cells[2].Text)
	}
	assert.NotEmpty(t, example.sales.Shown())
	assert.Contains(t, example.window.Notices.Notice(), "Found")

	example.openFind()
	assert.Equal(t, "cherry", example.finder.Text(0), "starts from what was asked last")
	example.finder.Close()
	example.showAll()
	assert.Len(t, example.sales.Shown(), 2000)
}

func TestExportSales(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	var copied string
	example.exporter.Options.Copy = func(value string) error {
		copied = value
		return nil
	}
	example.sales.SetFilter("S-00001")
	example.exporter.Open()
	require.True(t, example.finder.Submit())
	assert.Equal(t, "Day,Fruit,Market,Kilos,Price,Sales,Sale\n2026-01-01,apple,North,1.25,2.00,1,S-00001\n", copied)
	assert.Equal(t, "Copied 1 row as CSV", example.window.Notices.Notice())
}

func TestNoDetailsOpenAtTheStart(t *testing.T) {
	example, err := newExample(look.Dark, 1)
	require.NoError(t, err)
	for range 3 {
		require.NoError(t, example.window.Update())
	}
	assert.False(t, example.details.IsOpen(), "the fruit the example picks itself opens nothing")
}
