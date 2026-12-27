package mermaid

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/graph"
)

// edges are a graph's edges as "from>to", with their labels and kinds.
func edges(read graph.Graph) []string {
	var found []string
	for _, edge := range read.Edges {
		written := edge.From + ">" + edge.To
		if edge.Label != "" {
			written += " " + edge.Label
		}
		if edge.Dashed {
			written += " dashed"
		}
		if edge.Thick {
			written += " thick"
		}
		if edge.Bare {
			written += " bare"
		}
		found = append(found, written)
	}
	return found
}

func TestDirections(t *testing.T) {
	tests := map[string]graph.Direction{
		"graph TD": graph.TopToBottom, "graph TB": graph.TopToBottom, "flowchart": graph.TopToBottom,
		"flowchart LR": graph.LeftToRight, "graph RL": graph.RightToLeft, "graph BT": graph.BottomToTop,
	}
	for header, direction := range tests {
		read, err := Parse(header + "\n  A --> B\n")
		require.NoError(t, err, header)
		assert.Equal(t, direction, read.Direction, header)
	}
}

func TestShapes(t *testing.T) {
	read, err := Parse(`flowchart LR
    plain
    box[A box]
    round(Rounded)
    stadium([Stadium])
    circle((Circle))
    decision{Is it?}
    hexagon{{Six}}
    sub[[Routine]]
    database[(Data)]
    flag>Flag]
    quoted["A (quoted) [label]"]
    lines[One<br>two<br/>three]`)
	require.NoError(t, err)
	want := []graph.Node{
		{ID: "plain", Label: "plain", Shape: graph.Square},
		{ID: "box", Label: "A box", Shape: graph.Square},
		{ID: "round", Label: "Rounded", Shape: graph.Rounded},
		{ID: "stadium", Label: "Stadium", Shape: graph.Stadium},
		{ID: "circle", Label: "Circle", Shape: graph.Circle},
		{ID: "decision", Label: "Is it?", Shape: graph.Diamond},
		{ID: "hexagon", Label: "Six", Shape: graph.Diamond},
		{ID: "sub", Label: "Routine", Shape: graph.Square},
		{ID: "database", Label: "Data", Shape: graph.Square},
		{ID: "flag", Label: "Flag", Shape: graph.Square},
		{ID: "quoted", Label: "A (quoted) [label]", Shape: graph.Square},
		{ID: "lines", Label: "One\ntwo\nthree", Shape: graph.Square},
	}
	assert.Equal(t, want, read.Nodes)
}

func TestLinks(t *testing.T) {
	read, err := Parse(`graph TD
    A --> B
    B --- C
    C -.-> D
    D ==> E
    E -- yes --> F
    F -->|no| G
    G -. maybe .-> H
    H == sure ==> I
    I --o J
    J <--> K
    K ---->|long| L`)
	require.NoError(t, err)
	assert.Equal(t, []string{
		"A>B", "B>C bare", "C>D dashed", "D>E thick", "E>F yes", "F>G no",
		"G>H maybe dashed", "H>I sure thick", "I>J", "J>K", "K>L long",
	}, edges(read))
}

func TestChainsAndAmpersands(t *testing.T) {
	read, err := Parse("graph LR\n  a --> b --> c\n  a & b --> c & d; d --> e")
	require.NoError(t, err)
	assert.Equal(t, []string{"a>b", "b>c", "a>c", "a>d", "b>c", "b>d", "d>e"}, edges(read))
	assert.Len(t, read.Nodes, 5)
}

func TestLabelsGivenAgain(t *testing.T) {
	read, err := Parse("graph TD\n  A --> B\n  A[Start] --> C{Choose}\n  A --> D")
	require.NoError(t, err)
	assert.Equal(t, "Start", read.Nodes[0].Label, "text given later replaces the ID")
	assert.Equal(t, graph.Square, read.Nodes[0].Shape)
	assert.Equal(t, graph.Diamond, read.Nodes[2].Shape)
}

func TestSubgraphs(t *testing.T) {
	read, err := Parse(`flowchart TB
    start --> a1
    subgraph one [First flow]
        a1 --> a2
        subgraph inner
            direction LR
            a3
        end
    end
    subgraph "Second flow"
        b1 --> b2
    end
    a2 --> b1`)
	require.NoError(t, err)
	assert.Equal(t, []graph.Cluster{
		{ID: "one", Label: "First flow", Nodes: []string{"a1", "a2"}},
		{ID: "inner", Label: "inner", Nodes: []string{"a3"}, Parent: "one"},
		{ID: "Second flow", Label: "Second flow", Nodes: []string{"b1", "b2"}},
	}, read.Clusters)
	_, err = graph.Lay(read, func(graph.Node) graph.Size { return graph.Size{Width: 60, Height: 20} }, graph.Spacing{})
	assert.NoError(t, err, "it lays out")
}

func TestStylingIsLeftOut(t *testing.T) {
	read, err := Parse(`graph LR
    %% a comment
    A:::warm --> B
    classDef warm fill:#f96
    class B warm
    style A fill:#bbf,stroke:#333
    linkStyle 0 stroke:#ff3
    click A "https://example.com" "A tip"`)
	require.NoError(t, err)
	assert.Equal(t, []string{"A>B"}, edges(read))
	assert.Len(t, read.Nodes, 2)
}

func TestErrors(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		problem string
	}{
		{"empty", "%% nothing\n", "an empty diagram"},
		{"another kind", "sequenceDiagram\n  A->>B: hi", "line 1: a sequenceDiagram: not a flowchart"},
		{"no direction known", "graph XY\nA-->B", "line 1: expected graph or flowchart"},
		{"a broken link", "graph TD\n  A --> B\n  A -x B", "line 3: expected a link (-->, ---, -.->, ==>), found \"-x B\""},
		{"no node after a link", "graph TD\n  A -->", "line 2: expected a node, found \"the end of the line\""},
		{"an open bracket", "graph TD\n  A[open --> B", "line 2: node A: expected ] to close ["},
		{"an end too many", "graph TD\n  A --> B\n  end", "line 3: end with no subgraph"},
		{"a subgraph not ended", "graph TD\n  subgraph one\n  A", "subgraph \"one\" has no end"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			_, err := Parse(test.source)
			assert.ErrorContains(t, err, test.problem)
		})
	}
	_, err := Parse("pie\n  \"a\": 1")
	assert.ErrorIs(t, err, ErrNotFlowchart)
}
