package coreframe

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCreature(t *testing.T) {
	head := "   .--.  "
	blinks, hems, bodies := 0, map[string]bool{}, map[string]bool{}
	for frame := 0; frame < 3*creatureBlink; frame++ {
		lines := creature(time.Duration(frame) * creatureFrame)
		require.Len(t, lines, 4)
		for _, line := range lines {
			assert.Len(t, []rune(line), creatureWidth, "as wide in every frame, so the text beside it stays put")
		}
		assert.Equal(t, head, lines[0])
		bodies[lines[2]] = true
		if lines[1] == "  ( - -) " {
			blinks++
		} else {
			assert.Equal(t, "  (.o.o) ", lines[1], "looking right, at the text")
		}
		hems[lines[3]] = true
	}
	assert.Equal(t, 3, blinks, "it blinks once in a while, one frame at a time")
	assert.Equal(t, map[string]bool{"  `~^~^' ": true, "  `^~^~' ": true}, hems, "the hem flutters")
	assert.Equal(t, creature(0)[3], creature((creatureFlutter - 1) * creatureFrame)[3], "slowly: the same for a while")
	assert.NotEqual(t, creature(0)[3], creature(creatureFlutter * creatureFrame)[3])
	assert.Equal(t, map[string]bool{" (  ,   )": true, " ( .  , )": true, " (   .  )": true, " ( ,  . )": true}, bodies, "the body ripples")
	for frame := 1; frame < 3*creatureBlink; frame++ {
		before := creature(time.Duration(frame-1) * creatureFrame)
		now := creature(time.Duration(frame) * creatureFrame)
		assert.Equal(t, before[2] != now[2], before[3] != now[3], "frame %d: body and hem move together", frame)
	}
}
