package mermaid

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/sequence"
)

func TestParticipants(t *testing.T) {
	diagram, err := Parse("sequenceDiagram\n  participant B as Bob<br>Smith\n  actor A as Alice\n  A->>C: hi\n  participant B\n  create participant D\n  C->>D: made")
	require.NoError(t, err)
	assert.Equal(t, []sequence.Participant{
		{ID: "B", Label: "Bob\nSmith"},
		{ID: "A", Label: "Alice", Actor: true},
		{ID: "C", Label: "C"},
		{ID: "D", Label: "D"},
	}, diagram.Participants, "in the order first named; named again, the label kept")
}

func TestMessages(t *testing.T) {
	tests := []struct {
		written string
		want    sequence.Step
	}{
		{"A->B: plain", sequence.Step{From: "A", To: "B", Label: "plain", Line: sequence.Solid, Head: sequence.NoHead}},
		{"A-->B: dotted", sequence.Step{From: "A", To: "B", Label: "dotted", Line: sequence.Dotted, Head: sequence.NoHead}},
		{"A->>B: call", sequence.Step{From: "A", To: "B", Label: "call", Head: sequence.Arrow}},
		{"A-->>B: reply", sequence.Step{From: "A", To: "B", Label: "reply", Line: sequence.Dotted, Head: sequence.Arrow}},
		{"A-xB: lost", sequence.Step{From: "A", To: "B", Label: "lost", Head: sequence.Cross}},
		{"A--xB: lost", sequence.Step{From: "A", To: "B", Label: "lost", Line: sequence.Dotted, Head: sequence.Cross}},
		{"A-)B: async", sequence.Step{From: "A", To: "B", Label: "async", Head: sequence.Open}},
		{"A--)B: async", sequence.Step{From: "A", To: "B", Label: "async", Line: sequence.Dotted, Head: sequence.Open}},
		{"A<<->>B: both", sequence.Step{From: "A", To: "B", Label: "both", Head: sequence.Arrow, Both: true}},
		{"A<<-->>B: both", sequence.Step{From: "A", To: "B", Label: "both", Line: sequence.Dotted, Head: sequence.Arrow, Both: true}},
		{"A->>A: itself", sequence.Step{From: "A", To: "A", Label: "itself", Head: sequence.Arrow}},
		{"A->>+B: go", sequence.Step{From: "A", To: "B", Label: "go", Head: sequence.Arrow, Activates: true}},
		{"web server->>data-base: ask", sequence.Step{From: "web server", To: "data-base", Label: "ask", Head: sequence.Arrow}},
		{"A->>B", sequence.Step{From: "A", To: "B", Head: sequence.Arrow}},
		{"A->>B: a #59; b", sequence.Step{From: "A", To: "B", Label: "a ; b", Head: sequence.Arrow}},
	}
	for _, test := range tests {
		t.Run(test.written, func(t *testing.T) {
			diagram, err := Parse("sequenceDiagram\n" + test.written)
			require.NoError(t, err)
			require.Len(t, diagram.Steps, 1)
			assert.Equal(t, test.want, diagram.Steps[0])
		})
	}
}

func TestActivationsNotesAndBlocks(t *testing.T) {
	diagram, err := Parse(`sequenceDiagram
    autonumber
    %% a comment
    title Left out
    box Aqua Inside
    participant A
    end
    A->>+B: go; B-->>-A: back
    activate A
    deactivate A
    Note right of A: right
    Note left of B: left
    Note over A: over
    Note over A,B: both
    loop Every minute
      alt is fine
        A->>B: ok
      else is not
        A->>B: not
      end
    end
    rect rgb(200, 150, 255)
      opt maybe
        A->>B: perhaps
      end
    end
    par one
      A->>B: x
    and two
      A->>B: y
    end
    critical first
      A->>B: z
    option failing
      A->>B: w
    end
    break done
      A->>B: stop
    end`)
	require.NoError(t, err)
	assert.True(t, diagram.Numbered)
	kinds := []sequence.StepKind{}
	for _, step := range diagram.Steps {
		kinds = append(kinds, step.Kind)
	}
	message, note, start, section, closing := sequence.Message, sequence.Note, sequence.BlockStart, sequence.BlockSection, sequence.BlockEnd
	assert.Equal(t, []sequence.StepKind{
		message, message, sequence.Activate, sequence.Deactivate, note, note, note, note,
		start, start, message, section, message, closing, closing,
		start, start, message, closing, closing,
		start, message, section, message, closing,
		start, message, section, message, closing,
		start, message, closing,
	}, kinds)
	assert.True(t, diagram.Steps[0].Activates)
	assert.True(t, diagram.Steps[1].Deactivates)
	assert.Equal(t, sequence.Step{Kind: note, Side: sequence.RightOf, From: "A", Label: "right"}, diagram.Steps[4])
	assert.Equal(t, sequence.Step{Kind: note, Side: sequence.LeftOf, From: "B", Label: "left"}, diagram.Steps[5])
	assert.Equal(t, sequence.Step{Kind: note, Side: sequence.Over, From: "A", To: "B", Label: "both"}, diagram.Steps[7])
	assert.Equal(t, sequence.Step{Kind: start, Block: sequence.Loop, Label: "Every minute"}, diagram.Steps[8])
	assert.Equal(t, sequence.Step{Kind: section, Block: sequence.Alt, Label: "is not"}, diagram.Steps[11])
	assert.Equal(t, sequence.Step{Kind: start, Block: sequence.Rect}, diagram.Steps[15], "its colour left out")
	assert.Equal(t, []string{"A", "B"}, []string{diagram.Participants[0].ID, diagram.Participants[1].ID})
}

func TestErrors(t *testing.T) {
	tests := []struct {
		source string
		want   string
	}{
		{"", "an empty diagram"},
		{"graph TD\n  a --> b", "line 1: a graph: not a sequence diagram"},
		{"sequenceDiagram\n  A=>B: hi", `line 2: a message, a note or a block, found "A=>B: hi"`},
		{"sequenceDiagram\n  end", "line 2: an end with no block"},
		{"sequenceDiagram\n  loop forever\n  A->>B: hi", "line 2: the loop has no end"},
		{"sequenceDiagram\n  else no", "line 2: else outside an alt block"},
		{"sequenceDiagram\n  deactivate A", "line 2: A deactivated while not active"},
		{"sequenceDiagram\n  A-->>-B: hi", "line 2: A deactivated while not active"},
		{"sequenceDiagram\n  Note left of A,B: two", "line 2: a note left of one participant"},
	}
	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			_, err := Parse(test.source)
			require.Error(t, err)
			assert.Contains(t, err.Error(), test.want)
		})
	}
	_, err := Parse("classDiagram\n  A <|-- B")
	assert.ErrorIs(t, err, ErrNotSequence)
}

// What the parser reads, the layout lays out.
func TestParsedLaysOut(t *testing.T) {
	diagram, err := Parse("sequenceDiagram\n  actor U as User\n  U->>+App: open\n  loop retries\n    App-)Store: fetch\n    Note over App,Store: may fail\n  end\n  App-->>-U: shown")
	require.NoError(t, err)
	layout, err := sequence.Lay(diagram, func(text string) sequence.Size {
		return sequence.Size{Width: 8 * float64(len(text)), Height: 16}
	}, sequence.Spacing{})
	require.NoError(t, err)
	assert.Len(t, layout.Participants, 3)
	assert.Len(t, layout.Bars, 1)
	assert.Positive(t, layout.Width)
}
