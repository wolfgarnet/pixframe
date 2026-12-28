package sequence

import (
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"

	"github.com/wolfgarnet/pixframe/camera"
)

// Render is part of ebitenui's widget interface: frames under the rest,
// then lifelines, bars, messages, notes and the participants' boxes.
func (view *View) Render(screen *ebiten.Image) {
	view.widget.Render(screen)
	rect := view.widget.Rect
	if rect.Empty() {
		return
	}
	canvas := screen.SubImage(rect).(*ebiten.Image)
	theme := view.kit.Theme
	if view.problem != "" || len(view.laid.Participants) == 0 {
		message := view.problem
		if message == "" {
			message = "Nothing to show"
		}
		view.drawText(canvas, message, *view.face, float64(rect.Min.X)+16*view.kit.Factor(), float64(rect.Min.Y)+16*view.kit.Factor(), theme.Dim)
		return
	}
	lit := view.lit()
	view.drawFrames(canvas)
	scale := view.kit.Factor() * view.camera.Zoom
	for place, placed := range view.laid.Participants {
		colour := view.strength(lit, place, theme.Dim)
		top, bottom := view.toScreen(Point{X: placed.X, Y: placed.LineTop}), view.toScreen(Point{X: placed.X, Y: placed.LineBottom})
		view.dashes(top, bottom, 5*scale, 4*scale)
		view.stroke(canvas, colour, max(1, scale))
	}
	for _, placed := range view.laid.Bars {
		view.path.Reset()
		box := view.screenBox(placed.Box)
		rectangle(&view.path, box)
		view.fill(canvas, theme.Raised)
		view.stroke(canvas, theme.Dim, max(1, scale))
	}
	for place, step := range view.diagram.Steps {
		switch step.Kind {
		case Message:
			view.drawMessage(canvas, place, lit)
		case Note:
			view.drawNote(canvas, place)
		}
	}
	for place := range view.laid.Participants {
		view.drawParticipant(canvas, place, lit)
	}
}

// lit is what stands out: the participant hovered and its messages, or
// the message hovered and its two ends; nil while nothing is hovered.
func (view *View) lit() map[string]bool {
	switch {
	case view.hovered >= 0:
		return map[string]bool{view.diagram.Participants[view.hovered].ID: true}
	case view.hoveredStep >= 0:
		step := view.diagram.Steps[view.hoveredStep]
		return map[string]bool{step.From: true, step.To: true}
	}
	return nil
}

// strength is a participant's colour: the accent when lit, faded while
// something else is.
func (view *View) strength(lit map[string]bool, place int, colour color.Color) color.Color {
	switch {
	case lit == nil:
		return colour
	case lit[view.diagram.Participants[place].ID]:
		return view.kit.Theme.Accent
	}
	return faded(colour, 0.4)
}

// messageColour is a message's colour: the accent when it or a
// participant it touches is hovered, faded while something else is.
func (view *View) messageColour(place int) color.Color {
	theme := view.kit.Theme
	step := view.diagram.Steps[place]
	switch {
	case view.hoveredStep == place:
		return theme.Accent
	case view.hovered >= 0:
		id := view.diagram.Participants[view.hovered].ID
		if step.From == id || step.To == id {
			return theme.Accent
		}
		return faded(theme.Text, 0.35)
	case view.hoveredStep >= 0:
		return faded(theme.Text, 0.35)
	}
	return theme.Text
}

// faded is a colour less strong, for what doesn't stand out.
func faded(colour color.Color, share float64) color.Color {
	red, green, blue, alpha := colour.RGBA()
	return color.NRGBA{R: uint8(red >> 8), G: uint8(green >> 8), B: uint8(blue >> 8), A: uint8(float64(alpha>>8) * share)}
}

// drawParticipant draws a participant's box, at the top and, on a long
// diagram, at the bottom; an actor as a figure over its name.
func (view *View) drawParticipant(canvas *ebiten.Image, place int, lit map[string]bool) {
	theme := view.kit.Theme
	participant := view.diagram.Participants[place]
	placed := view.laid.Participants[place]
	scale := view.kit.Factor() * view.camera.Zoom
	border := view.strength(lit, place, theme.Accent)
	if lit == nil {
		border = theme.Dim
	}
	for _, box := range []Box{placed.Top, placed.Bottom} {
		if box.Width == 0 {
			continue
		}
		screen := view.screenBox(box)
		face := view.faces.At(view.camera.Zoom)
		lines := strings.Split(participant.Label, "\n")
		height := float64(len(lines)) * camera.LineHeight(face)
		if participant.Actor {
			view.drawFigure(canvas, screen, screen.Height-height-DefaultSpacing.Pad*scale, border, scale)
		} else {
			view.path.Reset()
			rounded(&view.path, screen, 4*scale)
			view.fill(canvas, theme.Raised)
			view.stroke(canvas, border, max(1, 1.2*scale))
		}
		top := screen.Y + screen.Height - height - DefaultSpacing.Pad*scale
		view.drawLines(canvas, lines, face, screen.X, top, screen.Width, theme.Text)
	}
}

// drawFigure draws an actor: a head, a body, arms and legs, in the room
// above its name.
func (view *View) drawFigure(canvas *ebiten.Image, box Box, room float64, colour color.Color, scale float64) {
	middle := float32(box.X + box.Width/2)
	top := float32(box.Y)
	size := float32(min(room, FigureHeight*scale))
	head := size * 0.18
	view.path.Reset()
	view.path.Arc(middle, top+head+1, head, 0, 2*math.Pi, vector.Clockwise)
	view.path.Close()
	neck, hips := top+2*head+1, top+size*0.62
	view.path.MoveTo(middle, neck)
	view.path.LineTo(middle, hips)
	view.path.MoveTo(middle-size*0.3, neck+size*0.12)
	view.path.LineTo(middle+size*0.3, neck+size*0.12)
	view.path.MoveTo(middle, hips)
	view.path.LineTo(middle-size*0.25, top+size*0.95)
	view.path.MoveTo(middle, hips)
	view.path.LineTo(middle+size*0.25, top+size*0.95)
	view.stroke(canvas, colour, max(1, 1.4*float64(scale)))
}

// drawMessage draws a message: its line, its head, its label and its
// number.
func (view *View) drawMessage(canvas *ebiten.Image, place int, lit map[string]bool) {
	step := view.diagram.Steps[place]
	placed := view.laid.Steps[place]
	colour := view.messageColour(place)
	scale := view.kit.Factor() * view.camera.Zoom
	width := max(1, 1.4*scale)
	from, to := view.toScreen(placed.From), view.toScreen(placed.To)
	points := []Point{from, to}
	if placed.Self {
		right := from.X + loopWidth*scale
		points = []Point{from, {X: right, Y: from.Y}, {X: right, Y: to.Y}, to}
	}
	if step.Line == Dotted {
		view.path.Reset()
		for index := 1; index < len(points); index++ {
			view.addDashes(points[index-1], points[index], 4*scale, 3*scale)
		}
	} else {
		view.path.Reset()
		view.path.MoveTo(float32(points[0].X), float32(points[0].Y))
		for _, point := range points[1:] {
			view.path.LineTo(float32(point.X), float32(point.Y))
		}
	}
	view.stroke(canvas, colour, width)
	view.drawHead(canvas, points[len(points)-2], points[len(points)-1], step.Head, colour, width, scale)
	if step.Both {
		view.drawHead(canvas, points[1], points[0], step.Head, colour, width, scale)
	}
	face := view.faces.At(view.camera.Zoom)
	label := view.screenBox(placed.Label)
	view.drawLines(canvas, strings.Split(step.Label, "\n"), face, label.X, label.Y, label.Width, colour)
	if placed.Number > 0 {
		view.drawNumber(canvas, from, placed.Number, colour, scale)
	}
}

// drawHead ends a line from one point at another: an arrow, an open
// arrow, a cross, or nothing.
func (view *View) drawHead(canvas *ebiten.Image, from Point, end Point, head Head, colour color.Color, width float64, scale float64) {
	angle := math.Atan2(end.Y-from.Y, end.X-from.X)
	size := 8 * scale
	tip := func(turn float64) (float32, float32) {
		return float32(end.X + size*math.Cos(angle+turn)), float32(end.Y + size*math.Sin(angle+turn))
	}
	view.path.Reset()
	switch head {
	case Arrow:
		view.path.MoveTo(float32(end.X), float32(end.Y))
		view.path.LineTo(tip(math.Pi * 5 / 6))
		view.path.LineTo(tip(-math.Pi * 5 / 6))
		view.path.Close()
		view.fill(canvas, colour)
	case Open:
		x, y := tip(math.Pi * 5 / 6)
		view.path.MoveTo(x, y)
		view.path.LineTo(float32(end.X), float32(end.Y))
		view.path.LineTo(tip(-math.Pi * 5 / 6))
		view.stroke(canvas, colour, width)
	case Cross:
		arm := float32(size * 0.6)
		x, y := float32(end.X), float32(end.Y)
		view.path.MoveTo(x-arm, y-arm)
		view.path.LineTo(x+arm, y+arm)
		view.path.MoveTo(x-arm, y+arm)
		view.path.LineTo(x+arm, y-arm)
		view.stroke(canvas, colour, width)
	}
}

// drawNumber draws a message's number in a circle at its start.
func (view *View) drawNumber(canvas *ebiten.Image, at Point, number int, colour color.Color, scale float64) {
	radius := 8 * scale
	view.path.Reset()
	view.path.Arc(float32(at.X), float32(at.Y), float32(radius), 0, 2*math.Pi, vector.Clockwise)
	view.path.Close()
	view.fill(canvas, colour)
	face := view.faces.At(view.camera.Zoom * 0.8)
	value := strconv.Itoa(number)
	view.drawText(canvas, value, face, at.X-text.Advance(value, face)/2, at.Y-camera.LineHeight(face)/2, view.kit.Theme.Background)
}

// drawNote draws a note: its box, tinted, and its text centred.
func (view *View) drawNote(canvas *ebiten.Image, place int) {
	theme := view.kit.Theme
	placed := view.laid.Steps[place]
	scale := view.kit.Factor() * view.camera.Zoom
	box := view.screenBox(placed.Box)
	view.path.Reset()
	rectangle(&view.path, box)
	view.fill(canvas, theme.Background)
	view.fill(canvas, faded(theme.Match, 0.35))
	view.stroke(canvas, faded(theme.Match, 0.8), max(1, scale))
	label := view.screenBox(placed.Label)
	view.drawLines(canvas, strings.Split(view.diagram.Steps[place].Label, "\n"), view.faces.At(view.camera.Zoom), box.X, label.Y, box.Width, theme.Text)
}

// drawFrames draws the blocks' frames, their kind in a tab at the top
// left, their text beside it, and their sections' dashed lines.
func (view *View) drawFrames(canvas *ebiten.Image) {
	theme := view.kit.Theme
	scale := view.kit.Factor() * view.camera.Zoom
	face := view.faces.At(view.camera.Zoom)
	pad := DefaultSpacing.Pad * scale
	for place, step := range view.diagram.Steps {
		placed := view.laid.Steps[place]
		switch step.Kind {
		case BlockStart:
			frame := view.screenBox(placed.Box)
			view.path.Reset()
			rectangle(&view.path, frame)
			if step.Block == Rect {
				view.fill(canvas, faded(theme.Accent, 0.08))
			}
			view.stroke(canvas, faded(theme.Dim, 0.8), max(1, scale))
			if step.Block == Rect {
				continue
			}
			kind := step.Block.String()
			tab := Box{X: frame.X, Y: frame.Y, Width: text.Advance(kind, face) + 2*pad, Height: camera.LineHeight(face) + pad}
			view.path.Reset()
			rectangle(&view.path, tab)
			view.fill(canvas, theme.HeaderBackground)
			view.stroke(canvas, faded(theme.Dim, 0.8), max(1, scale))
			view.drawText(canvas, kind, face, tab.X+pad, tab.Y+pad/2, theme.Dim)
			if step.Label != "" {
				view.drawText(canvas, "["+strings.ReplaceAll(step.Label, "\n", " ")+"]", face, tab.X+tab.Width+pad, tab.Y+pad/2, theme.Dim)
			}
		case BlockSection:
			line := view.screenBox(placed.Box)
			view.path.Reset()
			view.addDashes(Point{X: line.X, Y: line.Y}, Point{X: line.X + line.Width, Y: line.Y}, 5*scale, 4*scale)
			view.stroke(canvas, faded(theme.Dim, 0.8), max(1, scale))
			if step.Label != "" {
				label := view.screenBox(placed.Label)
				written := "[" + strings.ReplaceAll(step.Label, "\n", " ") + "]"
				view.drawText(canvas, written, face, label.X+label.Width/2-text.Advance(written, face)/2, label.Y, theme.Dim)
			}
		}
	}
}

// screenBox is a box of the layout on the screen.
func (view *View) screenBox(box Box) Box {
	corner := view.toScreen(Point{X: box.X, Y: box.Y})
	return Box{X: corner.X, Y: corner.Y, Width: box.Width * view.camera.Zoom, Height: box.Height * view.camera.Zoom}
}

// dashes starts the path afresh with dashes between two points.
func (view *View) dashes(from Point, to Point, dash float64, gap float64) {
	view.path.Reset()
	view.addDashes(from, to, dash, gap)
}

// addDashes adds dashes between two points to the path.
func (view *View) addDashes(from Point, to Point, dash float64, gap float64) {
	length := math.Hypot(to.X-from.X, to.Y-from.Y)
	if length == 0 || dash <= 0 {
		return
	}
	for done := 0.0; done < length; done += dash + gap {
		end := min(length, done+dash)
		view.path.MoveTo(float32(from.X+(to.X-from.X)*done/length), float32(from.Y+(to.Y-from.Y)*done/length))
		view.path.LineTo(float32(from.X+(to.X-from.X)*end/length), float32(from.Y+(to.Y-from.Y)*end/length))
	}
}

// rectangle adds a box's outline to a path.
func rectangle(path *vector.Path, box Box) {
	left, top := float32(box.X), float32(box.Y)
	right, bottom := float32(box.X+box.Width), float32(box.Y+box.Height)
	path.MoveTo(left, top)
	path.LineTo(right, top)
	path.LineTo(right, bottom)
	path.LineTo(left, bottom)
	path.Close()
}

// rounded adds a box with rounded corners to a path.
func rounded(path *vector.Path, box Box, corner float64) {
	corner = min(corner, box.Width/2, box.Height/2)
	left, top := float32(box.X), float32(box.Y)
	right, bottom := float32(box.X+box.Width), float32(box.Y+box.Height)
	size := float32(corner)
	path.MoveTo(left+size, top)
	path.LineTo(right-size, top)
	path.ArcTo(right, top, right, top+size, size)
	path.LineTo(right, bottom-size)
	path.ArcTo(right, bottom, right-size, bottom, size)
	path.LineTo(left+size, bottom)
	path.ArcTo(left, bottom, left, bottom-size, size)
	path.LineTo(left, top+size)
	path.ArcTo(left, top, left+size, top, size)
	path.Close()
}

func (view *View) fill(canvas *ebiten.Image, colour color.Color) {
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(colour)
	vector.FillPath(canvas, &view.path, nil, options)
}

func (view *View) stroke(canvas *ebiten.Image, colour color.Color, width float64) {
	options := &vector.DrawPathOptions{AntiAlias: true}
	options.ColorScale.ScaleWithColor(colour)
	vector.StrokePath(canvas, &view.path, &vector.StrokeOptions{
		Width: float32(width), LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound,
	}, options)
}

// drawLines draws lines of text, each centred in a width from left.
func (view *View) drawLines(canvas *ebiten.Image, lines []string, face text.Face, left float64, top float64, width float64, colour color.Color) {
	height := camera.LineHeight(face)
	for index, line := range lines {
		view.drawText(canvas, line, face, left+(width-text.Advance(line, face))/2, top+float64(index)*height, colour)
	}
}

func (view *View) drawText(canvas *ebiten.Image, value string, face text.Face, left float64, top float64, colour color.Color) {
	if strings.TrimSpace(value) == "" {
		return
	}
	view.options.GeoM.Reset()
	view.options.GeoM.Translate(math.Round(left), math.Round(top))
	view.options.ColorScale.Reset()
	view.options.ColorScale.ScaleWithColor(colour)
	text.Draw(canvas, value, face, &view.options)
}
