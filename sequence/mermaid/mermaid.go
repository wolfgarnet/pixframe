// Package mermaid reads a Mermaid sequence diagram into a
// sequence.Diagram. Styling, titles and links are read and left out.
package mermaid

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/wolfgarnet/pixframe/sequence"
)

// ErrNotSequence is a diagram of another kind than a sequence diagram.
var ErrNotSequence = errors.New("not a sequence diagram")

var (
	kindPattern        = regexp.MustCompile(`^([A-Za-z][A-Za-z-]*)`)
	participantPattern = regexp.MustCompile(`^(participant|actor)\s+(.+?)(?:\s+as\s+(.+))?$`)
	// A message: who from, the arrow, + or -, who to, and its text. The
	// longer arrows first, so -->> isn't read as -->.
	messagePattern = regexp.MustCompile(`^([^:]+?)\s*(<<-->>|<<->>|-->>|->>|--x|-x|--\)|-\)|-->|->)\s*([+-]?)\s*([^:]+?)\s*(?::(.*))?$`)
	notePattern    = regexp.MustCompile(`(?i)^note\s+(left of|right of|over)\s+([^:]+?)\s*:(.*)$`)
	breakPattern   = regexp.MustCompile(`(?i)<br\s*/?>`)
)

// blocks are the words that open a block.
var blocks = map[string]sequence.BlockKind{
	"loop": sequence.Loop, "alt": sequence.Alt, "opt": sequence.Opt, "par": sequence.Par,
	"critical": sequence.Critical, "break": sequence.Break, "rect": sequence.Rect,
}

// sections are the words that start a block's next part, and the block
// each belongs in.
var sections = map[string]sequence.BlockKind{"else": sequence.Alt, "and": sequence.Par, "option": sequence.Critical}

// ignored are the statements read and left out.
var ignored = []string{"title", "accTitle", "accDescr", "link", "links", "properties", "details", "destroy"}

// parser holds what is read so far.
type parser struct {
	diagram sequence.Diagram
	known   map[string]int
	// open are the blocks being read, the innermost last: a box, or a
	// block of the diagram, with the line it started on.
	open []opened
	// active counts each participant's activations open.
	active map[string]int
	line   int
}

type opened struct {
	box   bool
	block sequence.BlockKind
	line  int
}

// Parse reads a sequence diagram.
func Parse(source string) (sequence.Diagram, error) {
	reader := &parser{known: map[string]int{}, active: map[string]int{}}
	headed := false
	for number, line := range strings.Split(strings.ReplaceAll(source, "\r\n", "\n"), "\n") {
		reader.line = number + 1
		// A written semicolon is kept from splitting the line.
		line = strings.ReplaceAll(line, "#59;", semicolon)
		for _, statement := range strings.Split(line, ";") {
			statement = strings.TrimSpace(statement)
			if statement == "" || strings.HasPrefix(statement, "%%") {
				continue
			}
			if !headed {
				if statement != "sequenceDiagram" {
					kind := kindPattern.FindString(statement)
					if kind != "" {
						return sequence.Diagram{}, fmt.Errorf("line %d: a %s: %w", reader.line, kind, ErrNotSequence)
					}
					return sequence.Diagram{}, fmt.Errorf("line %d: expected sequenceDiagram, found %q", reader.line, statement)
				}
				headed = true
				continue
			}
			if err := reader.statement(statement); err != nil {
				return sequence.Diagram{}, fmt.Errorf("line %d: %w", reader.line, err)
			}
		}
	}
	if !headed {
		return sequence.Diagram{}, errors.New("an empty diagram: it starts with sequenceDiagram")
	}
	if last := len(reader.open) - 1; last >= 0 {
		name := "box"
		if !reader.open[last].box {
			name = reader.open[last].block.String()
		}
		return sequence.Diagram{}, fmt.Errorf("line %d: the %s has no end", reader.open[last].line, name)
	}
	return reader.diagram, nil
}

// statement reads one statement after the header.
func (reader *parser) statement(statement string) error {
	word, rest, _ := strings.Cut(statement, " ")
	rest = strings.TrimSpace(rest)
	switch {
	case word == "autonumber":
		reader.diagram.Numbered = true
		return nil
	case word == "create":
		// A participant made part way: shown from the top here.
		return reader.statement(rest)
	case word == "box":
		reader.open = append(reader.open, opened{box: true, line: reader.line})
		return nil
	case word == "end":
		return reader.end()
	case word == "activate" || word == "deactivate":
		return reader.activation(word == "activate", rest)
	}
	for _, left := range ignored {
		if word == left || strings.HasPrefix(statement, left+":") {
			return nil
		}
	}
	if kind, ok := blocks[word]; ok {
		if kind == sequence.Rect {
			rest = "" // its colour
		}
		reader.open = append(reader.open, opened{block: kind, line: reader.line})
		reader.diagram.Steps = append(reader.diagram.Steps, sequence.Step{Kind: sequence.BlockStart, Block: kind, Label: text(rest)})
		return nil
	}
	if kind, ok := sections[word]; ok {
		last := len(reader.open) - 1
		if last < 0 || reader.open[last].box || reader.open[last].block != kind {
			return fmt.Errorf("%s outside an %s block", word, kind)
		}
		reader.diagram.Steps = append(reader.diagram.Steps, sequence.Step{Kind: sequence.BlockSection, Block: kind, Label: text(rest)})
		return nil
	}
	if match := participantPattern.FindStringSubmatch(statement); match != nil {
		reader.participant(match[2], match[3], match[1] == "actor")
		return nil
	}
	if match := notePattern.FindStringSubmatch(statement); match != nil {
		return reader.note(strings.ToLower(match[1]), match[2], match[3])
	}
	if match := messagePattern.FindStringSubmatch(statement); match != nil {
		return reader.message(match)
	}
	return fmt.Errorf("a message, a note or a block, found %q", statement)
}

// participant names one taking part, in the order first named; named
// again, its label and kind are the last given.
func (reader *parser) participant(id string, label string, actor bool) {
	id = strings.TrimSpace(id)
	place := reader.named(id)
	if label != "" {
		reader.diagram.Participants[place].Label = text(label)
	}
	reader.diagram.Participants[place].Actor = actor
}

// named is a participant's place, added when first named.
func (reader *parser) named(id string) int {
	if place, ok := reader.known[id]; ok {
		return place
	}
	reader.known[id] = len(reader.diagram.Participants)
	reader.diagram.Participants = append(reader.diagram.Participants, sequence.Participant{ID: id, Label: id})
	return reader.known[id]
}

// arrows are each arrow's line and head.
var arrows = map[string]struct {
	line sequence.Line
	head sequence.Head
	both bool
}{
	"->":     {sequence.Solid, sequence.NoHead, false},
	"-->":    {sequence.Dotted, sequence.NoHead, false},
	"->>":    {sequence.Solid, sequence.Arrow, false},
	"-->>":   {sequence.Dotted, sequence.Arrow, false},
	"-x":     {sequence.Solid, sequence.Cross, false},
	"--x":    {sequence.Dotted, sequence.Cross, false},
	"-)":     {sequence.Solid, sequence.Open, false},
	"--)":    {sequence.Dotted, sequence.Open, false},
	"<<->>":  {sequence.Solid, sequence.Arrow, true},
	"<<-->>": {sequence.Dotted, sequence.Arrow, true},
}

// message reads a message: its match of messagePattern.
func (reader *parser) message(match []string) error {
	from, to := strings.TrimSpace(match[1]), strings.TrimSpace(match[4])
	reader.named(from)
	reader.named(to)
	arrow := arrows[match[2]]
	step := sequence.Step{Kind: sequence.Message, From: from, To: to, Label: text(match[5]), Line: arrow.line, Head: arrow.head, Both: arrow.both}
	switch match[3] {
	case "+":
		step.Activates = true
		reader.active[to]++
	case "-":
		if reader.active[from] == 0 {
			return fmt.Errorf("%s deactivated while not active", from)
		}
		step.Deactivates = true
		reader.active[from]--
	}
	reader.diagram.Steps = append(reader.diagram.Steps, step)
	return nil
}

// note reads a note: where it is, over whom, and its text.
func (reader *parser) note(where string, over string, label string) error {
	step := sequence.Step{Kind: sequence.Note, Label: text(label)}
	switch where {
	case "left of":
		step.Side = sequence.LeftOf
	case "right of":
		step.Side = sequence.RightOf
	default:
		step.Side = sequence.Over
	}
	names := strings.Split(over, ",")
	if len(names) > 2 || step.Side != sequence.Over && len(names) > 1 {
		return fmt.Errorf("a note %s one participant, or over one or two, found %q", where, over)
	}
	step.From = strings.TrimSpace(names[0])
	reader.named(step.From)
	if len(names) == 2 {
		step.To = strings.TrimSpace(names[1])
		reader.named(step.To)
	}
	reader.diagram.Steps = append(reader.diagram.Steps, step)
	return nil
}

// activation reads activate or deactivate.
func (reader *parser) activation(starting bool, id string) error {
	if id == "" {
		return errors.New("whom to activate or deactivate is missing")
	}
	reader.named(id)
	kind := sequence.Activate
	if starting {
		reader.active[id]++
	} else {
		if reader.active[id] == 0 {
			return fmt.Errorf("%s deactivated while not active", id)
		}
		reader.active[id]--
		kind = sequence.Deactivate
	}
	reader.diagram.Steps = append(reader.diagram.Steps, sequence.Step{Kind: kind, From: id})
	return nil
}

// end closes the innermost block or box.
func (reader *parser) end() error {
	last := len(reader.open) - 1
	if last < 0 {
		return errors.New("an end with no block")
	}
	closed := reader.open[last]
	reader.open = reader.open[:last]
	if !closed.box {
		reader.diagram.Steps = append(reader.diagram.Steps, sequence.Step{Kind: sequence.BlockEnd, Block: closed.block})
	}
	return nil
}

// semicolon stands for #59; while a line is split into statements.
const semicolon = "\x00"

// text is a label as written: <br> a new line, #59; a semicolon.
func text(written string) string {
	written = strings.TrimSpace(written)
	written = strings.ReplaceAll(written, semicolon, ";")
	return breakPattern.ReplaceAllString(written, "\n")
}
