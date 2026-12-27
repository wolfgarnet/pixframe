// Package mermaid reads a Mermaid flowchart into a graph: its direction,
// nodes and their shapes, edges and their labels, and subgraphs as
// clusters. Styling (classDef, class, style, linkStyle, click) is read
// and left out, so a flowchart that has it still draws, in the theme's
// colours. Other kinds of diagram are an error that names them.
package mermaid

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/wolfgarnet/pixframe/graph"
)

// ErrNotFlowchart is a diagram of another kind than a flowchart.
var ErrNotFlowchart = errors.New("not a flowchart")

var (
	headerPattern   = regexp.MustCompile(`^(graph|flowchart)(\s+(TD|TB|LR|RL|BT))?\s*$`)
	kindPattern     = regexp.MustCompile(`^([A-Za-z][A-Za-z-]*)`)
	idPattern       = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.]*`)
	linkPattern     = regexp.MustCompile(`^<?(-{2,}|={2,}|-\.+-)([>ox]?)`)
	textLinkPattern = regexp.MustCompile(`^<?(--|==|-\.)\s+(.*?)\s+(-{2,}[>ox]?|={2,}[>ox]?|\.-+[>ox]?)`)
	breakPattern    = regexp.MustCompile(`(?i)<br\s*/?>`)
	classPattern    = regexp.MustCompile(`^:::[A-Za-z0-9_-]+`)
)

// ignored are the statements read and left out: styling and clicks.
var ignored = []string{"classDef", "class", "style", "linkStyle", "click", "direction"}

// shapes are a node's brackets, opening and closing, and the shape they
// draw, the longer openings first.
var shapes = []struct {
	open  string
	close string
	shape graph.Shape
}{
	{"([", "])", graph.Stadium},
	{"((", "))", graph.Circle},
	{"[[", "]]", graph.Square},
	{"[(", ")]", graph.Square},
	{"{{", "}}", graph.Diamond},
	{"[", "]", graph.Square},
	{"(", ")", graph.Rounded},
	{"{", "}", graph.Diamond},
	{">", "]", graph.Square},
}

// parser holds what is read so far.
type parser struct {
	graph graph.Graph
	nodes map[string]int
	// open are the subgraphs being read, the outermost first, by their
	// places in the graph's clusters.
	open []int
	line int
}

// Parse reads a flowchart.
func Parse(source string) (graph.Graph, error) {
	reader := &parser{nodes: map[string]int{}}
	headed := false
	for number, line := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n") {
		reader.line = number + 1
		for _, statement := range statements(line) {
			statement = strings.TrimSpace(statement)
			if statement == "" || strings.HasPrefix(statement, "%%") {
				continue
			}
			if !headed {
				if err := reader.header(statement); err != nil {
					return graph.Graph{}, err
				}
				headed = true
				continue
			}
			if err := reader.statement(statement); err != nil {
				return graph.Graph{}, err
			}
		}
	}
	if !headed {
		return graph.Graph{}, errors.New("an empty diagram: it starts with graph or flowchart and a direction")
	}
	if len(reader.open) > 0 {
		return graph.Graph{}, fmt.Errorf("subgraph %q has no end", reader.graph.Clusters[reader.open[len(reader.open)-1]].ID)
	}
	return reader.graph, nil
}

// statements are a line's statements: split at semicolons outside quotes
// and brackets.
func statements(line string) []string {
	var found []string
	depth, quoted, start := 0, false, 0
	for index, character := range line {
		switch {
		case character == '"':
			quoted = !quoted
		case quoted:
		case strings.ContainsRune("[({", character):
			depth++
		case strings.ContainsRune("])}", character):
			depth = max(0, depth-1)
		case character == ';' && depth == 0:
			found = append(found, line[start:index])
			start = index + 1
		}
	}
	return append(found, line[start:])
}

// header reads the first statement: the kind of diagram and its direction.
func (reader *parser) header(statement string) error {
	match := headerPattern.FindStringSubmatch(statement)
	if match == nil {
		kind := kindPattern.FindString(statement)
		if kind != "" && kind != "graph" && kind != "flowchart" {
			return fmt.Errorf("line %d: a %s: %w", reader.line, kind, ErrNotFlowchart)
		}
		return fmt.Errorf("line %d: expected graph or flowchart and a direction (TD, TB, LR, RL, BT), found %q", reader.line, statement)
	}
	switch match[3] {
	case "LR":
		reader.graph.Direction = graph.LeftToRight
	case "RL":
		reader.graph.Direction = graph.RightToLeft
	case "BT":
		reader.graph.Direction = graph.BottomToTop
	default:
		reader.graph.Direction = graph.TopToBottom
	}
	return nil
}

// statement reads a statement after the header.
func (reader *parser) statement(statement string) error {
	word := kindPattern.FindString(statement)
	rest := strings.TrimSpace(statement[len(word):])
	switch {
	case word == "end" && rest == "":
		if len(reader.open) == 0 {
			return fmt.Errorf("line %d: end with no subgraph to end", reader.line)
		}
		reader.open = reader.open[:len(reader.open)-1]
		return nil
	case word == "subgraph":
		return reader.subgraph(rest)
	}
	for _, name := range ignored {
		if word == name && (rest == "" || statement[len(word)] == ' ' || statement[len(word)] == '\t') {
			return nil
		}
	}
	return reader.chain(statement)
}

// subgraph opens a cluster: "id", "id [title]", or a title alone, which
// is its ID too.
func (reader *parser) subgraph(rest string) error {
	id, title := rest, rest
	if open := strings.IndexByte(rest, '['); open > 0 && strings.HasSuffix(rest, "]") {
		id, title = strings.TrimSpace(rest[:open]), rest[open+1:len(rest)-1]
	}
	title = label(title)
	if id == "" || strings.HasPrefix(id, "\"") {
		id = title
	}
	if id == "" {
		return fmt.Errorf("line %d: a subgraph needs a name", reader.line)
	}
	for _, cluster := range reader.graph.Clusters {
		if cluster.ID == id {
			return fmt.Errorf("line %d: two subgraphs are %q", reader.line, id)
		}
	}
	cluster := graph.Cluster{ID: id, Label: title}
	if len(reader.open) > 0 {
		cluster.Parent = reader.graph.Clusters[reader.open[len(reader.open)-1]].ID
	}
	reader.graph.Clusters = append(reader.graph.Clusters, cluster)
	reader.open = append(reader.open, len(reader.graph.Clusters)-1)
	return nil
}

// chain reads nodes and the links between them: "a --> b & c -- yes --> d".
func (reader *parser) chain(statement string) error {
	rest := statement
	previous, err := reader.joined(&rest)
	if err != nil {
		return err
	}
	for {
		rest = strings.TrimSpace(rest)
		if rest == "" {
			return nil
		}
		edge, ok := reader.link(&rest)
		if !ok {
			return fmt.Errorf("line %d: expected a link (-->, ---, -.->, ==>), found %q", reader.line, rest)
		}
		next, err := reader.joined(&rest)
		if err != nil {
			return err
		}
		for _, from := range previous {
			for _, to := range next {
				made := edge
				made.From, made.To = from, to
				reader.graph.Edges = append(reader.graph.Edges, made)
			}
		}
		previous = next
	}
}

// joined reads nodes joined by &.
func (reader *parser) joined(rest *string) ([]string, error) {
	var ids []string
	for {
		id, err := reader.node(rest)
		if err != nil {
			return nil, err
		}
		ids = append(ids, id)
		trimmed := strings.TrimSpace(*rest)
		if !strings.HasPrefix(trimmed, "&") {
			return ids, nil
		}
		*rest = trimmed[1:]
	}
}

// node reads a node: its ID, then its text in the brackets of its shape,
// if any. Text given again replaces the first.
func (reader *parser) node(rest *string) (string, error) {
	text := strings.TrimSpace(*rest)
	id := idPattern.FindString(text)
	if id == "" {
		found := text
		if found == "" {
			found = "the end of the line"
		}
		return "", fmt.Errorf("line %d: expected a node, found %q", reader.line, found)
	}
	text = text[len(id):]
	shape, written, given := graph.Square, id, false
	for _, candidate := range shapes {
		if !strings.HasPrefix(text, candidate.open) {
			continue
		}
		inner := text[len(candidate.open):]
		end := -1
		if strings.HasPrefix(inner, "\"") {
			if closing := strings.IndexByte(inner[1:], '"'); closing >= 0 && strings.HasPrefix(inner[closing+2:], candidate.close) {
				end = closing + 2
			}
		} else {
			end = strings.Index(inner, candidate.close)
		}
		if end < 0 {
			return "", fmt.Errorf("line %d: node %s: expected %s to close %s", reader.line, id, candidate.close, candidate.open)
		}
		shape, written, given = candidate.shape, label(inner[:end]), true
		text = inner[end+len(candidate.close):]
		break
	}
	text = classPattern.ReplaceAllString(text, "")
	*rest = text
	place, known := reader.nodes[id]
	if !known {
		reader.nodes[id] = len(reader.graph.Nodes)
		reader.graph.Nodes = append(reader.graph.Nodes, graph.Node{ID: id, Label: written, Shape: shape})
	} else if given {
		reader.graph.Nodes[place].Label, reader.graph.Nodes[place].Shape = written, shape
	}
	if len(reader.open) > 0 {
		cluster := &reader.graph.Clusters[reader.open[len(reader.open)-1]]
		cluster.Nodes = append(cluster.Nodes, id)
	}
	return id, nil
}

// link reads a link and its text, if any: "-->", "-- text -->",
// "-->|text|". Dots dash it, equals signs thicken it, and one with no
// arrow end is bare.
func (reader *parser) link(rest *string) (graph.Edge, bool) {
	text := *rest
	var edge graph.Edge
	var body string
	if match := textLinkPattern.FindStringSubmatch(text); match != nil {
		body = match[1] + match[3]
		edge.Label = label(match[2])
		text = text[len(match[0]):]
	} else if match := linkPattern.FindStringSubmatch(text); match != nil {
		body = match[0]
		text = text[len(match[0]):]
	} else {
		return graph.Edge{}, false
	}
	edge.Dashed = strings.Contains(body, ".")
	edge.Thick = strings.Contains(body, "=")
	edge.Bare = !strings.HasSuffix(body, ">") && !strings.HasSuffix(body, "o") && !strings.HasSuffix(body, "x")
	trimmed := strings.TrimLeft(text, " \t")
	if strings.HasPrefix(trimmed, "|") {
		if closing := strings.IndexByte(trimmed[1:], '|'); closing >= 0 {
			edge.Label = label(trimmed[1 : closing+1])
			text = trimmed[closing+2:]
		}
	}
	*rest = text
	return edge, true
}

// label is text as written in a node or on a link: quotes taken off, and
// <br> a new line.
func label(text string) string {
	text = strings.TrimSpace(text)
	if len(text) >= 2 && strings.HasPrefix(text, "\"") && strings.HasSuffix(text, "\"") {
		text = text[1 : len(text)-1]
	}
	return breakPattern.ReplaceAllString(text, "\n")
}
