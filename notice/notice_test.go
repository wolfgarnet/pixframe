package notice

import (
	"testing"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/stretchr/testify/assert"
)

func TestNoticeShowsForItsTime(t *testing.T) {
	var board Board
	assert.False(t, board.Fresh(), "empty at first")

	board.Notify("Saved")
	for range Showing*ebiten.TPS() - 1 {
		board.Tick()
	}
	assert.True(t, board.Fresh(), "one update left")
	board.Tick()
	assert.False(t, board.Fresh())
	assert.Equal(t, "Saved", board.Notice(), "the last message stays readable")

	board.Tick()
	assert.False(t, board.Fresh(), "and the count stops at none")
}

func TestProblemStaysUntilCleared(t *testing.T) {
	var board Board
	board.SetProblem("Not saved")
	for range 10 * ebiten.TPS() {
		board.Tick()
	}
	assert.Equal(t, "Not saved", board.Problem(), "time doesn't clear a problem")
	board.SetProblem("")
	assert.Empty(t, board.Problem())
}
