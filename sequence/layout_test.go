package sequence

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// measure sizes text as a fixed face would: 8 across a character, 16
// down a line.
func measure(text string) Size {
	widest, lines := 0, 1
	current := 0
	for _, character := range text {
		if character == '\n' {
			lines++
			current = 0
			continue
		}
		current++
		widest = max(widest, current)
	}
	return Size{Width: 8 * float64(widest), Height: 16 * float64(lines)}
}

func lay(t *testing.T, diagram Diagram) Layout {
	t.Helper()
	layout, err := Lay(diagram, measure, Spacing{})
	require.NoError(t, err)
	return layout
}

func people(names ...string) []Participant {
	var participants []Participant
	for _, name := range names {
		participants = append(participants, Participant{ID: name, Label: name})
	}
	return participants
}

func overlaps(one Box, other Box) bool {
	return one.X < other.X+other.Width && other.X < one.X+one.Width && one.Y < other.Y+other.Height && other.Y < one.Y+one.Height
}

func inside(outer Box, inner Box) bool {
	return inner.X >= outer.X && inner.Y >= outer.Y && inner.X+inner.Width <= outer.X+outer.Width && inner.Y+inner.Height <= outer.Y+outer.Height
}

func TestColumnsHoldTheirLabels(t *testing.T) {
	long := "a message much longer than the boxes are wide"
	layout := lay(t, Diagram{
		Participants: people("A", "B", "C", "D"),
		Steps: []Step{
			{Kind: Message, From: "A", To: "B", Label: long, Head: Arrow},
			{Kind: Message, From: "D", To: "B", Label: "back over two gaps, wider still than both", Line: Dotted, Head: Arrow},
			{Kind: Message, From: "C", To: "D", Label: "short"},
		},
	})
	xs := []float64{}
	for _, placed := range layout.Participants {
		xs = append(xs, placed.X)
	}
	assert.IsIncreasing(t, xs, "in the order given")
	for place, step := range layout.Steps {
		low, high := min(step.From.X, step.To.X), max(step.From.X, step.To.X)
		assert.GreaterOrEqual(t, step.Label.X, low, "message %d's label between its ends", place)
		assert.LessOrEqual(t, step.Label.X+step.Label.Width, high, "message %d's label between its ends", place)
		assert.Less(t, step.Label.Y+step.Label.Height, step.From.Y, "above its line")
	}
	assert.Greater(t, layout.Steps[0].To.X, layout.Steps[0].From.X, "A to B goes right")
	assert.Less(t, layout.Steps[1].To.X, layout.Steps[1].From.X, "D to B goes left")
	for place := 1; place < len(layout.Steps); place++ {
		assert.Greater(t, layout.Steps[place].Label.Y, layout.Steps[place-1].From.Y, "rows in order")
	}
	for place := 1; place < len(layout.Participants); place++ {
		assert.False(t, overlaps(layout.Participants[place-1].Top, layout.Participants[place].Top), "boxes apart")
	}
	assert.Zero(t, layout.Participants[0].Bottom.Width, "a short diagram: boxes at the top only")
	assert.InDelta(t, 0, layout.Participants[0].Top.X, 0.001, "laid out from 0")
}

func TestActivations(t *testing.T) {
	layout := lay(t, Diagram{
		Participants: people("A", "B"),
		Steps: []Step{
			{Kind: Message, From: "A", To: "B", Label: "go", Head: Arrow, Activates: true},
			{Kind: Activate, From: "B"},
			{Kind: Message, From: "B", To: "A", Label: "inner"},
			{Kind: Deactivate, From: "B"},
			{Kind: Message, From: "B", To: "A", Label: "back", Head: Arrow, Deactivates: true},
		},
	})
	require.Len(t, layout.Bars, 2)
	outer, inner := layout.Bars[0].Box, layout.Bars[1].Box
	assert.Equal(t, "B", layout.Bars[0].Participant)
	assert.Greater(t, inner.X, outer.X, "a nested bar steps right")
	assert.InDelta(t, layout.Steps[0].From.Y, outer.Y, 0.001, "from the message that activates")
	assert.InDelta(t, layout.Steps[4].From.Y, outer.Y+outer.Height, 0.001, "to the one that deactivates")
	assert.InDelta(t, outer.X, layout.Steps[0].To.X, 0.001, "the message ends at the bar's side")
	assert.InDelta(t, outer.X, layout.Steps[4].From.X, 0.001, "and leaves from it")
}

func TestMessageToItself(t *testing.T) {
	layout := lay(t, Diagram{
		Participants: people("A", "B"),
		Steps: []Step{
			{Kind: Message, From: "A", To: "A", Label: "think it over for a while", Head: Arrow},
			{Kind: Message, From: "A", To: "B", Label: "then"},
		},
	})
	self := layout.Steps[0]
	assert.True(t, self.Self)
	assert.Greater(t, self.To.Y, self.From.Y, "it comes back below")
	assert.Less(t, self.Label.X+self.Label.Width, layout.Participants[1].X, "its label clear of the next lifeline")
	assert.Greater(t, layout.Steps[1].Label.Y, self.To.Y, "the next row below the loop")
}

func TestNotesOnEverySide(t *testing.T) {
	layout := lay(t, Diagram{
		Participants: people("A", "B", "C"),
		Steps: []Step{
			{Kind: Note, Side: LeftOf, From: "A", Label: "left of the first"},
			{Kind: Note, Side: RightOf, From: "C", Label: "right of the last"},
			{Kind: Note, Side: RightOf, From: "A", Label: "between A and B, wide"},
			{Kind: Note, Side: Over, From: "B", Label: "over B, wider than its box"},
			{Kind: Note, Side: Over, From: "A", To: "C", Label: "over all"},
		},
	})
	x := func(place int) float64 { return layout.Participants[place].X }
	notes := layout.Steps
	assert.Less(t, notes[0].Box.X+notes[0].Box.Width, x(0))
	assert.GreaterOrEqual(t, notes[0].Box.X, 0.0, "inside the layout")
	assert.Greater(t, notes[1].Box.X, x(2))
	assert.LessOrEqual(t, notes[1].Box.X+notes[1].Box.Width, layout.Width)
	assert.Greater(t, notes[2].Box.X, x(0))
	assert.Less(t, notes[2].Box.X+notes[2].Box.Width, x(1), "clear of B's lifeline")
	assert.Less(t, notes[3].Box.X, x(1))
	assert.Greater(t, notes[3].Box.X+notes[3].Box.Width, x(1))
	assert.Greater(t, notes[3].Box.X, x(0), "clear of A's lifeline")
	assert.Less(t, notes[3].Box.X+notes[3].Box.Width, x(2), "and C's")
	assert.Less(t, notes[4].Box.X, x(0))
	assert.Greater(t, notes[4].Box.X+notes[4].Box.Width, x(2), "over every lifeline")
	for _, note := range notes {
		assert.True(t, inside(note.Box, note.Label), "the text in its box")
	}
	for place := 1; place < len(notes); place++ {
		assert.False(t, overlaps(notes[place-1].Box, notes[place].Box), "notes apart")
	}
}

func TestBlocksHoldTheirSteps(t *testing.T) {
	layout := lay(t, Diagram{
		Participants: people("A", "B", "C"),
		Steps: []Step{
			{Kind: BlockStart, Block: Loop, Label: "every minute"},
			{Kind: BlockStart, Block: Alt, Label: "is fine"},
			{Kind: Message, From: "A", To: "B", Label: "ok"},
			{Kind: BlockSection, Block: Alt, Label: "is not"},
			{Kind: Message, From: "A", To: "B", Label: "not"},
			{Kind: BlockEnd, Block: Alt},
			{Kind: Message, From: "B", To: "C", Label: "after"},
			{Kind: BlockEnd, Block: Loop},
		},
	})
	loop, alt := layout.Steps[0].Box, layout.Steps[1].Box
	assert.True(t, inside(loop, alt), "the inner frame inside the outer")
	assert.Greater(t, alt.X, loop.X)
	assert.Greater(t, alt.Y, loop.Y)
	assert.Less(t, alt.X+alt.Width, layout.Participants[2].X, "the alt holds A and B only")
	for _, place := range []int{2, 4} {
		message := layout.Steps[place]
		assert.True(t, alt.Contains(message.From) && alt.Contains(message.To), "message %d in its frame", place)
		assert.True(t, inside(alt, message.Label))
	}
	assert.True(t, loop.Contains(layout.Steps[6].To), "the message after the alt in the loop")
	assert.Greater(t, layout.Steps[6].Label.Y, alt.Y+alt.Height, "below the alt")
	section := layout.Steps[3]
	assert.Equal(t, alt.X, section.Box.X, "the section's line across its frame")
	assert.Equal(t, alt.Width, section.Box.Width)
	assert.Greater(t, section.Box.Y, layout.Steps[2].From.Y, "between the two messages")
	assert.Less(t, section.Box.Y, layout.Steps[4].Label.Y)
	assert.True(t, inside(loop, layout.Steps[0].Label), "the heading in its frame")
}

func TestLongDiagramShowsItsBoxesAtTheBottom(t *testing.T) {
	diagram := Diagram{Participants: people("A", "B"), Numbered: true}
	for range mirrorAfter + 1 {
		diagram.Steps = append(diagram.Steps, Step{Kind: Message, From: "A", To: "B", Label: "again"})
	}
	layout := lay(t, diagram)
	bottom := layout.Participants[0].Bottom
	assert.Positive(t, bottom.Width)
	assert.InDelta(t, layout.Height, bottom.Y+bottom.Height, 0.001)
	assert.InDelta(t, bottom.Y, layout.Participants[0].LineBottom, 0.001, "the lifeline down to it")
	assert.Equal(t, 1, layout.Steps[0].Number)
	assert.Equal(t, mirrorAfter+1, layout.Steps[mirrorAfter].Number)
}

func TestLayoutErrors(t *testing.T) {
	tests := []struct {
		name    string
		diagram Diagram
		want    string
	}{
		{"unknown", Diagram{Participants: people("A"), Steps: []Step{{Kind: Message, From: "A", To: "B"}}}, "no such participant"},
		{"twice", Diagram{Participants: people("A", "A")}, "two participants"},
		{"unended", Diagram{Participants: people("A"), Steps: []Step{{Kind: BlockStart}}}, "a block with no end"},
		{"unstarted", Diagram{Participants: people("A"), Steps: []Step{{Kind: BlockEnd}}}, "an end with no block"},
		{"not active", Diagram{Participants: people("A"), Steps: []Step{{Kind: Deactivate, From: "A"}}}, "not active"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Lay(test.diagram, measure, Spacing{})
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
		})
	}
	empty, err := Lay(Diagram{}, measure, Spacing{})
	require.NoError(t, err)
	assert.Zero(t, empty.Width)
}
