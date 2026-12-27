// Package sequence lays out sequence diagrams: participants side by side,
// their lifelines down the page, and the messages between them in order,
// with notes, activations and the blocks that say when.
package sequence

// Diagram is a sequence diagram: who takes part, and what happens, in
// order.
type Diagram struct {
	Participants []Participant
	Steps        []Step
	// Numbered numbers the messages, from 1.
	Numbered bool
}

// Participant is one who takes part: a column with its lifeline.
type Participant struct {
	ID    string
	Label string
	// Actor is a person, drawn as a figure rather than a box.
	Actor bool
}

// StepKind says what a step is.
type StepKind int

const (
	// Message is an arrow from one participant to another, or to itself.
	Message StepKind = iota
	// Note is text beside a participant, or over one or two.
	Note
	// Activate and Deactivate start and end a participant's activation:
	// a bar on its lifeline.
	Activate
	Deactivate
	// BlockStart opens a block, BlockSection starts its next part (an
	// alt's else, a par's and), and BlockEnd closes it.
	BlockStart
	BlockSection
	BlockEnd
)

// Line is how a message's line is drawn.
type Line int

const (
	Solid Line = iota
	// Dotted is a reply, as written with two dashes.
	Dotted
)

// Head is what ends a message's line.
type Head int

const (
	NoHead Head = iota
	Arrow
	// Cross is a message lost, or one that ends something.
	Cross
	// Open is an open arrow: an asynchronous message.
	Open
)

// Side is where a note is.
type Side int

const (
	RightOf Side = iota
	LeftOf
	Over
)

// BlockKind is what a block says about the steps in it.
type BlockKind int

const (
	Loop BlockKind = iota
	Alt
	Opt
	Par
	Critical
	Break
	// Rect is a plain frame around steps, to set them apart.
	Rect
)

// String is the block's name as written, and as its frame shows it.
func (kind BlockKind) String() string {
	return [...]string{"loop", "alt", "opt", "par", "critical", "break", "rect"}[kind]
}

// Step is one thing that happens, in the order written. Which fields
// count depends on its kind.
type Step struct {
	Kind StepKind
	// From and To are a message's participants, by their IDs; a note's
	// one or two, To "" for one; the participant activated or
	// deactivated, in From.
	From string
	To   string
	// Label is a message's text, a note's, a block's or a section's. A
	// "\n" breaks a line.
	Label string
	// A message's line and head; Both puts the head at both ends.
	Line Line
	Head Head
	Both bool
	// Activates and Deactivates are a message's shorthand: it activates
	// the one it goes to, or deactivates the one it comes from.
	Activates   bool
	Deactivates bool
	// Side is where a note is.
	Side Side
	// Block is a block's kind, on its start, its sections and its end.
	Block BlockKind
}
