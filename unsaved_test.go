package pixframe

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/widgets"
)

func TestQuittingAsksWhileUnsaved(t *testing.T) {
	var window Window
	var unsaved []string
	window.Unsaved = func() []string { return unsaved }

	window.Quit()
	assert.ErrorIs(t, window.Update(), ebiten.Termination, "nothing unsaved: it quits")

	window = Window{Unsaved: func() []string { return unsaved }}
	unsaved = []string{"Notes"}
	window.Quit()
	require.NoError(t, window.Update())
	require.NotNil(t, window.Asking(), "it asks first")
	assert.Equal(t, "Quit without saving?", window.Asking().Title)
	assert.Equal(t, "Notes has changes that are not saved. Quitting now loses them.", window.Asking().Text)
	assert.True(t, window.TakesKeys(), "the question takes the keys")
	assert.False(t, window.Quitting())

	window.Answer(false)
	assert.Nil(t, window.Asking())
	require.NoError(t, window.Update(), "Stay keeps it going")

	window.Quit()
	require.NoError(t, window.Update())
	window.Answer(true)
	assert.ErrorIs(t, window.Update(), ebiten.Termination, "Quit quits")
}

func TestQuitNowDoesntAsk(t *testing.T) {
	window := Window{Unsaved: func() []string { return []string{"Notes"} }}
	window.QuitNow()
	assert.ErrorIs(t, window.Update(), ebiten.Termination)
}

func TestTheQuestionIsOverTheOverlays(t *testing.T) {
	var window Window
	open := true
	window.AddOverlay(Overlay{Open: func() bool { return open }, Update: func() {}, Draw: func(*ebiten.Image) {}})
	ran := false
	window.Ask(widgets.Question{Title: "Sure?"}, func() { ran = true })
	top := window.TopOverlay()
	require.NotNil(t, top)
	assert.Same(t, window.askOverlay, top)
	window.Draw(ebiten.NewImage(400, 300))
	window.Answer(true)
	assert.True(t, ran)
	assert.NotSame(t, window.askOverlay, window.TopOverlay(), "the overlay under it again")
}

func TestConfirmUnsaved(t *testing.T) {
	var unsaved []string
	window := Window{Unsaved: func() []string { return unsaved }}
	went := 0
	window.ConfirmUnsaved("Open another file?", "Open", func() { went++ })
	assert.Equal(t, 1, went, "nothing unsaved: at once")
	assert.Nil(t, window.Asking())

	unsaved = []string{"Notes", "report.csv"}
	window.ConfirmUnsaved("Open another file?", "Open", func() { went++ })
	require.NotNil(t, window.Asking())
	assert.Equal(t, "These have changes that are not saved: Notes, report.csv. Going on loses them.", window.Asking().Text)
	assert.Equal(t, "Open", window.Asking().Yes)
	assert.True(t, window.Asking().Risky)
	window.Answer(true)
	assert.Equal(t, 2, went)
}

func TestTitle(t *testing.T) {
	var unsaved []string
	window := Window{Unsaved: func() []string { return unsaved }}
	assert.Empty(t, window.Title())
	window.SetTitle("app — notes.txt")
	assert.Equal(t, "app — notes.txt", window.Title())
	unsaved = []string{"Notes"}
	assert.Equal(t, UnsavedMark+"app — notes.txt", window.Title())
	for range titleTicks {
		require.NoError(t, window.Update())
	}
	assert.Equal(t, UnsavedMark+"app — notes.txt", window.shownTitle, "the window follows")
}
