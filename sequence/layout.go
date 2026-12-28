package sequence

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Size is a label's size, as the widget measures it.
type Size struct {
	Width  float64
	Height float64
}

// Point is a place in the layout, from its top left.
type Point struct {
	X float64
	Y float64
}

// Box is a place with a size: its top left, its width and its height.
type Box struct {
	X      float64
	Y      float64
	Width  float64
	Height float64
}

// Contains says a point is in the box.
func (box Box) Contains(point Point) bool {
	return point.X >= box.X && point.X <= box.X+box.Width && point.Y >= box.Y && point.Y <= box.Y+box.Height
}

// Spacing is the room the layout leaves.
type Spacing struct {
	// Column is the least gap between two participants' boxes.
	Column float64
	// Row is the gap between one step and the next.
	Row float64
	// Pad is the room around a label in its box.
	Pad float64
	// Scale sizes the rest: bars, loops, frames' margins and actors'
	// figures; 1 when zero.
	Scale float64
}

// DefaultSpacing is the room left when a Spacing field is zero.
var DefaultSpacing = Spacing{Column: 32, Row: 10, Pad: 6}

// The sizes at scale 1.
const (
	// barWidth is an activation bar's width; nested ones step right by
	// half.
	barWidth = 10.0
	// loopWidth and loopHeight are how far a message to itself goes
	// right, and down.
	loopWidth  = 28.0
	loopHeight = 18.0
	// frameMargin is the room between a block's frame and what is in it.
	frameMargin = 10.0
	// FigureHeight is the height an actor's figure takes above its label.
	FigureHeight = 30.0
)

// mirrorAfter is how many steps a diagram has before its participants
// show again at the bottom.
const mirrorAfter = 10

// Layout is a diagram laid out.
type Layout struct {
	// Participants are placed in the diagram's order.
	Participants []PlacedParticipant
	// Steps are placed in the diagram's order.
	Steps []PlacedStep
	// Bars are the activations, in the order they start.
	Bars []Bar
	// Width and Height hold all of it.
	Width  float64
	Height float64
}

// PlacedParticipant is a participant placed: its box at the top, again
// at the bottom on a long diagram, and its lifeline between.
type PlacedParticipant struct {
	ID  string
	Top Box
	// Bottom has no width when the participant shows at the top only.
	Bottom Box
	// X is its lifeline's place across; the lifeline runs from LineTop
	// to LineBottom.
	X          float64
	LineTop    float64
	LineBottom float64
}

// PlacedStep is a step placed. Which fields count depends on its kind.
type PlacedStep struct {
	// From and To are a message's ends. A message to itself goes right
	// from From and comes back to To, below it.
	From Point
	To   Point
	Self bool
	// Number is a message's number when the diagram is numbered, from 1.
	Number int
	// Label is the box of a message's text, a note's, a block's kind and
	// text in its frame's corner, or a section's.
	Label Box
	// Box is a note's box, or a block's frame on its start. A section's
	// is its dividing line: no height, across its frame.
	Box Box
}

// Bar is an activation: a bar on a lifeline.
type Bar struct {
	Participant string
	Box         Box
}

var errUnknownParticipant = errors.New("no such participant")

// Lay lays a diagram out. measure gives a label's size; the layout adds
// the room around it.
func Lay(diagram Diagram, measure func(text string) Size, spacing Spacing) (Layout, error) {
	if spacing.Column == 0 {
		spacing.Column = DefaultSpacing.Column
	}
	if spacing.Row == 0 {
		spacing.Row = DefaultSpacing.Row
	}
	if spacing.Pad == 0 {
		spacing.Pad = DefaultSpacing.Pad
	}
	if spacing.Scale == 0 {
		spacing.Scale = 1
	}
	pad := spacing.Pad
	scale := spacing.Scale
	bar, loopWidth, loopHeight := barWidth*scale, loopWidth*scale, loopHeight*scale
	frameMargin, figure := frameMargin*scale, FigureHeight*scale
	column := map[string]int{}
	for place, participant := range diagram.Participants {
		if _, ok := column[participant.ID]; ok {
			return Layout{}, fmt.Errorf("laying out the diagram: two participants are %q", participant.ID)
		}
		column[participant.ID] = place
	}
	if err := check(diagram, column); err != nil {
		return Layout{}, err
	}
	count := len(diagram.Participants)
	layout := Layout{Participants: make([]PlacedParticipant, count), Steps: make([]PlacedStep, len(diagram.Steps))}
	if count == 0 {
		return layout, nil
	}
	sizes := make([]Size, len(diagram.Steps))
	for place, step := range diagram.Steps {
		if step.Label != "" && step.Kind != BlockEnd && step.Kind != Activate && step.Kind != Deactivate {
			sizes[place] = measure(step.Label)
		}
	}

	// The boxes: each as wide as its label, all as tall as the tallest.
	boxes := make([]Size, count)
	tall := 0.0
	for place, participant := range diagram.Participants {
		size := measure(participant.Label)
		boxes[place] = Size{Width: size.Width + 4*pad, Height: size.Height + 2*pad}
		if participant.Actor {
			boxes[place].Height += figure
		}
		tall = max(tall, boxes[place].Height)
	}

	// Across: the distance between neighbours' lifelines, at least the
	// boxes' halves and a gap, then as each step needs.
	gaps := make([]float64, count-1)
	for place := range gaps {
		gaps[place] = boxes[place].Width/2 + spacing.Column + boxes[place+1].Width/2
	}
	// The room outside the first and last lifelines.
	left, right := boxes[0].Width/2, boxes[count-1].Width/2
	type need struct {
		from, to int
		room     float64
	}
	var needs []need
	widen := func(from int, to int, room float64) {
		switch {
		case from < 0:
			left = max(left, room)
		case to >= count:
			right = max(right, room)
		case from < to:
			needs = append(needs, need{from, to, room})
		}
	}
	for place, step := range diagram.Steps {
		size := sizes[place]
		switch step.Kind {
		case Message:
			from, to := column[step.From], column[step.To]
			if from == to {
				widen(from, from+1, bar+loopWidth+size.Width+3*pad)
				continue
			}
			widen(min(from, to), max(from, to), size.Width+2*pad+2*bar)
		case Note:
			width := size.Width + 2*pad
			first := column[step.From]
			switch {
			case step.Side == RightOf:
				widen(first, first+1, bar+width+2*pad)
			case step.Side == LeftOf:
				widen(first-1, first, bar+width+2*pad)
			case step.To == "" || column[step.To] == first:
				widen(first-1, first, width/2+pad)
				widen(first, first+1, width/2+pad)
			default:
				low, high := min(first, column[step.To]), max(first, column[step.To])
				widen(low, high, width-2*pad)
			}
		}
	}
	// The nearest spans first, so a wide one adds only what its
	// neighbours' needs left short, spread over its gaps.
	slices.SortStableFunc(needs, func(one need, other need) int { return (one.to - one.from) - (other.to - other.from) })
	for _, wanted := range needs {
		have := 0.0
		for place := wanted.from; place < wanted.to; place++ {
			have += gaps[place]
		}
		if short := wanted.room - have; short > 0 {
			for place := wanted.from; place < wanted.to; place++ {
				gaps[place] += short / float64(wanted.to-wanted.from)
			}
		}
	}
	xs := make([]float64, count)
	xs[0] = left
	for place := 1; place < count; place++ {
		xs[place] = xs[place-1] + gaps[place-1]
	}

	// Down: the boxes, then each step in turn.
	for place := range diagram.Participants {
		layout.Participants[place] = PlacedParticipant{
			ID:  diagram.Participants[place].ID,
			Top: Box{X: xs[place] - boxes[place].Width/2, Y: 0, Width: boxes[place].Width, Height: tall},
			X:   xs[place], LineTop: tall,
		}
	}
	y := tall + 2*spacing.Row
	// The open activations of each participant, their places in Bars.
	active := make([][]int, count)
	activate := func(place int, at float64) {
		depth := len(active[place])
		layout.Bars = append(layout.Bars, Bar{
			Participant: diagram.Participants[place].ID,
			Box:         Box{X: xs[place] - bar/2 + float64(depth)*bar/2, Y: at, Width: bar},
		})
		active[place] = append(active[place], len(layout.Bars)-1)
	}
	deactivate := func(place int, at float64) {
		last := len(active[place]) - 1
		box := &layout.Bars[active[place][last]].Box
		box.Height = max(at-box.Y, spacing.Row)
		active[place] = active[place][:last]
	}
	// side is where a message leaves or reaches a lifeline: its bars'
	// edge facing the way it goes.
	side := func(place int, rightward bool) float64 {
		depth := len(active[place])
		if depth == 0 {
			return xs[place]
		}
		if rightward {
			return xs[place] + bar/2 + float64(depth-1)*bar/2
		}
		return xs[place] - bar/2
	}
	// lastLine is the last message's line: activations start and end
	// there.
	lastLine := y
	// frames are the blocks open, the place of their starts, and what
	// is in each so far, across.
	type frame struct {
		start       int
		left, right float64
	}
	var frames []frame
	hold := func(low float64, high float64) {
		if len(frames) > 0 {
			open := &frames[len(frames)-1]
			open.left, open.right = min(open.left, low), max(open.right, high)
		}
	}
	number := 0
	for place, step := range diagram.Steps {
		size := sizes[place]
		placed := &layout.Steps[place]
		switch step.Kind {
		case Message:
			if diagram.Numbered {
				number++
				placed.Number = number
			}
			from, to := column[step.From], column[step.To]
			line := y + size.Height + pad
			if step.Label == "" {
				line = y
			}
			if from == to {
				start := side(from, true)
				placed.Self = true
				placed.From = Point{X: start, Y: line}
				if step.Activates {
					activate(to, line+loopHeight)
				}
				placed.To = Point{X: side(to, true), Y: line + loopHeight}
				placed.Label = Box{X: start + pad, Y: line - size.Height - pad/2, Width: size.Width, Height: size.Height}
				hold(xs[from], start+max(loopWidth, pad+size.Width))
				lastLine = line + loopHeight
				y = lastLine + 2*spacing.Row
			} else {
				rightward := to > from
				if step.Activates {
					activate(to, line)
				}
				placed.From = Point{X: side(from, rightward), Y: line}
				placed.To = Point{X: side(to, !rightward), Y: line}
				middle := (placed.From.X + placed.To.X) / 2
				placed.Label = Box{X: middle - size.Width/2, Y: line - size.Height - pad/2, Width: size.Width, Height: size.Height}
				hold(min(xs[from], xs[to]), max(xs[from], xs[to]))
				lastLine = line
				y = line + 2*spacing.Row
			}
			if step.Deactivates {
				deactivate(from, lastLine)
			}
		case Note:
			width, height := size.Width+2*pad, size.Height+2*pad
			first := column[step.From]
			var box Box
			switch {
			case step.Side == RightOf:
				box = Box{X: side(first, true) + pad, Width: width}
			case step.Side == LeftOf:
				box = Box{X: side(first, false) - pad - width, Width: width}
			case step.To == "" || column[step.To] == first:
				box = Box{X: xs[first] - width/2, Width: width}
			default:
				low, high := xs[min(first, column[step.To])], xs[max(first, column[step.To])]
				span := max(width, high-low+2*pad)
				box = Box{X: (low+high)/2 - span/2, Width: span}
			}
			box.Y, box.Height = y, height
			placed.Box = box
			placed.Label = Box{X: box.X + (box.Width-size.Width)/2, Y: y + pad, Width: size.Width, Height: size.Height}
			hold(box.X, box.X+box.Width)
			y += height + spacing.Row
		case Activate:
			activate(column[step.From], lastLine)
		case Deactivate:
			deactivate(column[step.From], lastLine)
		case BlockStart:
			frames = append(frames, frame{start: place, left: math.Inf(1), right: math.Inf(-1)})
			placed.Box = Box{Y: y}
			heading := measure(step.Block.String())
			placed.Label = Box{Y: y + pad/2, Width: heading.Width + 2*pad + max(0, size.Width+pad), Height: max(heading.Height, size.Height)}
			y += placed.Label.Height + pad + 2*spacing.Row
		case BlockSection:
			placed.Box = Box{Y: y}
			placed.Label = Box{Y: y + pad/2, Width: size.Width, Height: size.Height}
			y += size.Height + pad + 2*spacing.Row
		case BlockEnd:
			open := frames[len(frames)-1]
			frames = frames[:len(frames)-1]
			start := &layout.Steps[open.start]
			if math.IsInf(open.left, 1) { // nothing in it: as wide as its heading
				open.left, open.right = xs[0], xs[0]
			}
			frameLeft := open.left - frameMargin
			width := max(open.right+frameMargin-frameLeft, start.Label.Width+2*pad)
			start.Box.X, start.Box.Width = frameLeft, width
			start.Box.Height = y - start.Box.Y
			start.Label.X = frameLeft + pad
			// Its sections' lines across it, their labels in the middle.
			for inside := open.start + 1; inside < place; inside++ {
				if diagram.Steps[inside].Kind != BlockSection || depthAt(diagram.Steps, open.start, inside) != 1 {
					continue
				}
				section := &layout.Steps[inside]
				section.Box.X, section.Box.Width = frameLeft, width
				section.Label.X = frameLeft + (width-section.Label.Width)/2
			}
			hold(frameLeft, frameLeft+width)
			y += spacing.Row
		}
	}
	for place := range active {
		for len(active[place]) > 0 {
			deactivate(place, y)
		}
	}
	bottom := y
	for place := range layout.Participants {
		placed := &layout.Participants[place]
		placed.LineBottom = bottom
		if len(diagram.Steps) > mirrorAfter {
			placed.Bottom = Box{X: placed.Top.X, Y: bottom, Width: placed.Top.Width, Height: tall}
		}
	}
	layout.fit(loopWidth)
	return layout, nil
}

// depthAt is how deep a step is inside the block starting at start: 1
// for its own steps.
func depthAt(steps []Step, start int, at int) int {
	depth := 0
	for place := start; place < at; place++ {
		switch steps[place].Kind {
		case BlockStart:
			depth++
		case BlockEnd:
			depth--
		}
	}
	return depth
}

// check finds what a diagram names that isn't there, and blocks that
// don't match.
func check(diagram Diagram, column map[string]int) error {
	known := func(id string) error {
		if _, ok := column[id]; !ok {
			return fmt.Errorf("laying out the diagram: %q: %w", id, errUnknownParticipant)
		}
		return nil
	}
	depth := 0
	for _, step := range diagram.Steps {
		switch step.Kind {
		case Message:
			if err := errors.Join(known(step.From), known(step.To)); err != nil {
				return err
			}
		case Note, Activate, Deactivate:
			if err := known(step.From); err != nil {
				return err
			}
			if step.Kind == Note && step.To != "" {
				if err := known(step.To); err != nil {
					return err
				}
			}
		case BlockStart:
			depth++
		case BlockSection:
			if depth == 0 {
				return errors.New("laying out the diagram: a section outside a block")
			}
		case BlockEnd:
			if depth == 0 {
				return errors.New("laying out the diagram: an end with no block")
			}
			depth--
		}
	}
	if depth > 0 {
		return errors.New("laying out the diagram: a block with no end")
	}
	actives := map[string]int{}
	for _, step := range diagram.Steps {
		switch {
		case step.Kind == Activate:
			actives[step.From]++
		case step.Kind == Message && step.Activates:
			actives[step.To]++
		}
		if step.Kind == Deactivate || step.Kind == Message && step.Deactivates {
			if actives[step.From] == 0 {
				return fmt.Errorf("laying out the diagram: %s deactivated while not active", step.From)
			}
			actives[step.From]--
		}
	}
	return nil
}

// fit moves everything so the layout starts at 0, 0, and measures it.
func (layout *Layout) fit(loopWidth float64) {
	left, top := math.Inf(1), math.Inf(1)
	right, bottom := math.Inf(-1), math.Inf(-1)
	take := func(box Box) {
		if box.Width == 0 && box.Height == 0 {
			return
		}
		left, top = min(left, box.X), min(top, box.Y)
		right, bottom = max(right, box.X+box.Width), max(bottom, box.Y+box.Height)
	}
	for _, placed := range layout.Participants {
		take(placed.Top)
		take(placed.Bottom)
	}
	for _, placed := range layout.Steps {
		take(placed.Box)
		take(placed.Label)
		if placed.Self {
			take(Box{X: placed.From.X, Y: placed.From.Y, Width: loopWidth, Height: placed.To.Y - placed.From.Y})
		}
	}
	for _, placed := range layout.Bars {
		take(placed.Box)
	}
	if math.IsInf(left, 1) {
		return
	}
	move := func(box *Box) {
		if box.Width != 0 || box.Height != 0 {
			box.X -= left
			box.Y -= top
		}
	}
	for place := range layout.Participants {
		placed := &layout.Participants[place]
		move(&placed.Top)
		move(&placed.Bottom)
		placed.X -= left
		placed.LineTop -= top
		placed.LineBottom -= top
	}
	for place := range layout.Steps {
		placed := &layout.Steps[place]
		move(&placed.Box)
		move(&placed.Label)
		placed.From = Point{X: placed.From.X - left, Y: placed.From.Y - top}
		placed.To = Point{X: placed.To.X - left, Y: placed.To.Y - top}
	}
	for place := range layout.Bars {
		move(&layout.Bars[place].Box)
	}
	layout.Width, layout.Height = right-left, bottom-top
}
