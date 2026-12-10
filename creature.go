package coreframe

import (
	"time"
)

// creatureFrame is how long each frame of the working creature shows.
const creatureFrame = 150 * time.Millisecond

// creatureBlink is every how many frames the creature blinks, for one frame.
const creatureBlink = 30

// creatureFlutter is every how many frames the creature's hem flutters,
// slow enough to stay calm.
const creatureFlutter = 4

// creatureRipple is the body between the arms, frame by frame: small
// folds, one then two, shifting as cloth does.
var creatureRipple = []string{"  ,   ", " .  , ", "   .  ", " ,  . "}

// creatureWidth is the creature's width in characters: every frame is
// this wide, so the text beside it stays put.
const creatureWidth = 9

// creature is a small ghost, looking towards the text to its right,
// blinking now and then, its hem fluttering and its body rippling, as lines
// of text. elapsed picks the frame. It is
// meant to be calm to look at while work goes on.
func creature(elapsed time.Duration) []string {
	frame := int(elapsed / creatureFrame)
	eyes := "  (.o.o) " // the pupils to the right, towards the text
	if frame%creatureBlink == creatureBlink-1 {
		eyes = "  ( - -) "
	}
	hem := "  `~^~^' "
	if frame/creatureFlutter%2 == 1 {
		hem = "  `^~^~' "
	}
	// With the hem, as one flutter.
	ripple := creatureRipple[frame/creatureFlutter%len(creatureRipple)]
	// The body puffs out past the head, the hem in again.
	return []string{"   .--.  ", eyes, " (" + ripple + ")", hem}
}
