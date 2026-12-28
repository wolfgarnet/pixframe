// Package document shows Markdown as blocks in a column, scrolled as one:
// text and code as the renderer writes them, and Mermaid flowcharts,
// sequence diagrams and charts drawn between them. Links can be clicked, and the app
// says what they open.
package document

import (
	"errors"
	stdimage "image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/ebitenui/ebitenui/widget"
	"github.com/hajimehoshi/ebiten/v2"

	"github.com/wolfgarnet/pixframe/chart"
	chartmermaid "github.com/wolfgarnet/pixframe/chart/mermaid"
	"github.com/wolfgarnet/pixframe/graph"
	"github.com/wolfgarnet/pixframe/graph/mermaid"
	"github.com/wolfgarnet/pixframe/look"
	"github.com/wolfgarnet/pixframe/markdown"
	"github.com/wolfgarnet/pixframe/sequence"
	sequencemermaid "github.com/wolfgarnet/pixframe/sequence/mermaid"
	"github.com/wolfgarnet/pixframe/widgets"
)

// knownKinds says which Mermaid diagrams a document draws, for a block of
// another kind.
const knownKinds = "not a flowchart, sequence diagram, pie or xychart"

// Sizes at scale 1: the room around the column and between blocks, and
// the least a diagram is given.
const (
	padAcross    = 12
	padDown      = 8
	between      = 6
	leastDiagram = 120
	// diagramRoom is room around a diagram's layout inside its view.
	diagramRoom = 24
	// mostChart is the most a chart is given: it has no height of its
	// own, and past this it is no easier to read.
	mostChart = 280
)

// wholeShare is the most of the document's height a diagram zoomed in
// takes, so some of the text around it still shows.
const wholeShare = 0.9

// DefaultDiagramShare is the most of the document's height a diagram
// takes, when DiagramShare is zero.
const DefaultDiagramShare = 0.6

// Document is Markdown shown as blocks. Make it with New, and place it.
type Document struct {
	*widgets.Scroll
	kit    widgets.Kit
	column *widget.Container
	// OnLink opens what a clicked link names, as written. Without it,
	// links show and do nothing.
	OnLink func(target string)
	// DiagramShare is the most of the document's height a diagram takes;
	// a larger one fits inside, to pan and zoom.
	DiagramShare float64
	// Style is the renderer's colours, asked each time the text is shown;
	// the theme's when nil.
	Style  func() markdown.Style
	source string
	shown  []*shownBlock
	// anchor is the block at the top before a change of scale, to scroll
	// back to once laid out at the new.
	anchor *anchor
	// width and height are the room the blocks were last sized for.
	width  int
	height int
}

// shownBlock is a block and what shows it: a text, or a diagram's view in
// a box of its height.
type shownBlock struct {
	block   markdown.Block
	text    *widget.Text
	targets []string
	view    *graph.View
	// sequence shows a sequence diagram, in place of view.
	sequence *sequence.View
	// chart shows a pie or an xychart, in place of view.
	chart *chart.View
	box   *widgets.FixedHeight
	// problem says why a diagram is shown as code.
	problem string
}

// New makes an empty document.
func New(kit widgets.Kit) *Document {
	document := &Document{kit: kit}
	document.column = widget.NewContainer(widget.ContainerOpts.Layout(widget.NewRowLayout(
		widget.RowLayoutOpts.Direction(widget.DirectionVertical),
		widget.RowLayoutOpts.Spacing(int(between*kit.Factor())),
		widget.RowLayoutOpts.Padding(kit.Insets(padAcross, padAcross, padDown, padDown)),
	)))
	document.Scroll = kit.Scroll(document.column)
	widgets.Keep(kit, document, func(target *Document, _ float64) { target.rescaled() })
	return document
}

// anchor is a block, and how far down it the top of the view was, as a
// share of its height; laid says the blocks were laid out since.
type anchor struct {
	block  int
	within float64
	laid   bool
}

// rescaled follows a change of the kit's scale, as a zoom's: the text is
// measured and wrapped again, the diagrams sized again, and the block at
// the top kept there.
func (document *Document) rescaled() {
	document.anchor = document.topBlock()
	widgets.Relayout(document.column)
	document.size(true)
}

// topBlock is the block at the top of the view; nil for none.
func (document *Document) topBlock() *anchor {
	top := document.GetWidget().Rect.Min.Y
	for index, shown := range document.shown {
		rect := shown.widget().GetWidget().Rect
		if rect.Max.Y > top && rect.Dy() > 0 {
			return &anchor{block: index, within: max(0, float64(top-rect.Min.Y)/float64(rect.Dy()))}
		}
	}
	return nil
}

// widget is what shows a block: its diagram's box, or its text.
func (shown *shownBlock) widget() widget.PreferredSizeLocateableWidget {
	if shown.box != nil {
		return shown.box
	}
	return shown.text
}

// Render draws the document; after it, blocks moved by a change of scale
// are where they now are, for the anchor.
func (document *Document) Render(screen *ebiten.Image) {
	document.Scroll.Render(screen)
	if document.anchor != nil {
		document.anchor.laid = true
	}
}

// keepAnchor scrolls the block that was at the top back there, once the
// blocks are laid out at the new scale.
func (document *Document) keepAnchor() {
	kept := document.anchor
	if kept == nil || !kept.laid {
		return
	}
	document.anchor = nil
	if kept.block >= len(document.shown) {
		return
	}
	rect := document.shown[kept.block].widget().GetWidget().Rect
	at := rect.Min.Y + int(math.Round(kept.within*float64(rect.Dy())))
	document.ScrollBy(at - document.GetWidget().Rect.Min.Y)
}

// Source is the Markdown shown.
func (document *Document) Source() string { return document.source }

// SetText shows Markdown. Text that starts as the text before did, as an
// answer arriving does, keeps the scroll where it was, and blocks that
// didn't change keep their views, panned and zoomed as they were.
func (document *Document) SetText(source string) {
	document.show(source, document.source != "" && strings.HasPrefix(source, document.source))
}

// show makes the blocks of a source, the diagrams unchanged kept, and the
// scroll where it was, or at the top.
func (document *Document) show(source string, keep bool) {
	offset := document.Offset()
	document.source = source
	kept := map[string]*shownBlock{}
	for _, shown := range document.shown {
		if shown.box != nil {
			kept[shown.block.Source] = shown
		}
	}
	document.shown = nil
	document.column.RemoveChildren()
	for _, block := range markdown.Blocks(source) {
		shown := kept[block.Source]
		if block.Kind != markdown.DiagramBlock || shown == nil {
			shown = document.make(block)
		}
		delete(kept, block.Source)
		document.shown = append(document.shown, shown)
		if shown.box != nil {
			document.column.AddChild(shown.box)
		} else {
			document.column.AddChild(shown.text)
		}
	}
	document.size(true)
	if keep {
		document.ScrollBy(offset - document.Offset())
	} else {
		document.ScrollBy(-document.Offset())
	}
}

// Restyle shows the text again in the theme as it is now, its links'
// colours too, the scroll kept.
func (document *Document) Restyle() {
	document.show(document.source, true)
}

// make makes what shows a block: a diagram's view, or a text, a diagram
// that can't be read shown as its code with the reason.
func (document *Document) make(block markdown.Block) *shownBlock {
	shown := &shownBlock{block: block}
	if block.Kind == markdown.DiagramBlock {
		drawn, err := document.diagram(shown)
		if err == nil {
			holder := widget.NewContainer(
				widget.ContainerOpts.Layout(widget.NewGridLayout(
					widget.GridLayoutOpts.Columns(1),
					widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
				)),
				widget.ContainerOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
			)
			holder.AddChild(drawn)
			shown.box = &widgets.FixedHeight{Container: holder}
			return shown
		}
		shown.problem = "The diagram can't be drawn: " + err.Error()
	}
	label, targets := document.render(shown)
	shown.targets = targets
	theme := document.kit.Theme
	shown.text = widget.NewText(
		widget.TextOpts.Text(label, document.kit.MonoFace(), theme.Text),
		widget.TextOpts.ProcessBBCode(true),
		widget.TextOpts.LinkColor(&widget.TextLinkColor{Idle: theme.Link, Hover: theme.Accent}),
		widget.TextOpts.LinkClickedHandler(func(args *widget.LinkEventArgs) {
			document.click(shown, args.Id)
		}),
		widget.TextOpts.WidgetOpts(widget.WidgetOpts.LayoutData(widget.RowLayoutData{Stretch: true})),
	)
	return shown
}

// diagram makes a diagram block's view: a flowchart's graph, a
// sequence diagram's, or a chart. One of none of the kinds, or with a
// mistake, is the error.
func (document *Document) diagram(shown *shownBlock) (widget.PreferredSizeLocateableWidget, error) {
	flowchart, err := mermaid.Parse(shown.block.Source)
	if err == nil {
		view := graph.New(document.kit)
		view.Embedded, view.IgnoreKeys = true, true
		view.SetGraph(flowchart)
		if problem := view.Problem(); problem != "" {
			return nil, errors.New(problem)
		}
		shown.view = view
		return view, nil
	}
	if !errors.Is(err, mermaid.ErrNotFlowchart) {
		return nil, err
	}
	diagram, sequenceErr := sequencemermaid.Parse(shown.block.Source)
	if errors.Is(sequenceErr, sequencemermaid.ErrNotSequence) {
		parsed, chartErr := chartmermaid.Parse(shown.block.Source)
		if errors.Is(chartErr, chartmermaid.ErrNotChart) {
			// None of the kinds: the chart's word for it names the kind
			// found, and the kinds known.
			return nil, errors.New(strings.Replace(chartErr.Error(), chartmermaid.ErrNotChart.Error(), knownKinds, 1))
		}
		if chartErr != nil {
			return nil, chartErr
		}
		// The wheel and the keys stay the page's: the chart's zoom is off.
		view := chart.New(document.kit)
		view.IgnoreKeys = true
		view.SetChart(parsed)
		shown.chart = view
		return view, nil
	}
	if sequenceErr != nil {
		return nil, sequenceErr
	}
	view := sequence.New(document.kit)
	view.Embedded, view.IgnoreKeys = true, true
	view.SetDiagram(diagram)
	if problem := view.Problem(); problem != "" {
		return nil, errors.New(problem)
	}
	shown.sequence = view
	return view, nil
}

// render is a text block's BBCode and its links' targets; a diagram that
// can't be read is its fenced code under the reason.
func (document *Document) render(shown *shownBlock) (string, []string) {
	var targets []string
	style := styleOf(document.kit.Theme)
	if document.Style != nil {
		style = document.Style()
	}
	style.Targets = &targets
	source := shown.block.Source
	if shown.problem != "" {
		source = "```mermaid\n" + source + "\n```"
	}
	rendered := markdown.Render(source, style)
	if shown.problem != "" {
		rendered = markdown.Text(shown.problem, style.Dim) + "\n" + rendered
	}
	return rendered, targets
}

// styleOf is the renderer's colours in a theme.
func styleOf(theme *look.Theme) markdown.Style {
	hex := func(colour color.Color) string { return look.Format(colour)[:7] }
	return markdown.Style{
		Heading: hex(theme.Highlight), Strong: hex(theme.Strong), Emphasis: hex(theme.Accent),
		Code: hex(theme.Accent), Link: hex(theme.Link), Dim: hex(theme.Dim),
	}
}

// click opens a link of a text by its ID, its place among the targets.
func (document *Document) click(shown *shownBlock, id string) {
	place, err := strconv.Atoi(id)
	if err != nil || place < 0 || place >= len(shown.targets) || document.OnLink == nil {
		return
	}
	document.OnLink(shown.targets[place])
}

// Links are the targets of the links shown, in order.
func (document *Document) Links() []string {
	var targets []string
	for _, shown := range document.shown {
		targets = append(targets, shown.targets...)
	}
	return targets
}

// Click opens the link with a place among Links, as a click on it does.
func (document *Document) Click(place int) {
	for _, shown := range document.shown {
		if place < len(shown.targets) {
			document.click(shown, strconv.Itoa(place))
			return
		}
		place -= len(shown.targets)
	}
}

// Shown is the text shown, block after block, its colours' codes in it;
// a flowchart is "[diagram: N nodes]", a sequence diagram "[sequence: N
// participants, M messages]".
func (document *Document) Shown() string {
	var parts []string
	for _, shown := range document.shown {
		if shown.view != nil {
			parts = append(parts, "[diagram: "+strconv.Itoa(len(shown.view.Graph().Nodes))+" nodes]")
			continue
		}
		if shown.chart != nil {
			parts = append(parts, chartShown(shown.chart.Chart()))
			continue
		}
		if shown.sequence != nil {
			diagram := shown.sequence.Diagram()
			messages := 0
			for _, step := range diagram.Steps {
				if step.Kind == sequence.Message {
					messages++
				}
			}
			parts = append(parts, "[sequence: "+strconv.Itoa(len(diagram.Participants))+" participants, "+strconv.Itoa(messages)+" messages]")
			continue
		}
		parts = append(parts, shown.text.Label)
	}
	return strings.Join(parts, "\n\n")
}

// chartShown is a chart as Shown writes it: "[chart: pie, 4 slices]",
// or "[chart: bars, 3 series, 12 categories]"; places for numbers.
func chartShown(shown chart.Chart) string {
	if shown.Kind.Slices() {
		return "[chart: " + shown.Kind.String() + ", " + strconv.Itoa(len(shown.Series)) + " slices]"
	}
	places := map[string]bool{}
	for _, series := range shown.Series {
		for _, point := range series.Points {
			places[point.Label+"\x00"+strconv.FormatFloat(point.X, 'g', -1, 64)] = true
		}
	}
	along := " categories]"
	if shown.X == chart.Numbers {
		along = " places]"
	}
	return "[chart: " + shown.Kind.String() + ", " + strconv.Itoa(len(shown.Series)) + " series, " + strconv.Itoa(len(places)) + along
}

// DiagramAt says a flowchart or a sequence diagram is under a point:
// there Ctrl+wheel zooms the diagram, so an app zooming the text leaves
// it be. A chart doesn't zoom, so it isn't one.
func (document *Document) DiagramAt(point stdimage.Point) bool {
	for _, shown := range document.shown {
		if (shown.view != nil || shown.sequence != nil) && point.In(shown.box.GetWidget().Rect) {
			return true
		}
	}
	return false
}

// Charts are the views of the charts shown, in order.
func (document *Document) Charts() []*chart.View {
	var views []*chart.View
	for _, shown := range document.shown {
		if shown.chart != nil {
			views = append(views, shown.chart)
		}
	}
	return views
}

// Sequences are the views of the sequence diagrams shown, in order.
func (document *Document) Sequences() []*sequence.View {
	var views []*sequence.View
	for _, shown := range document.shown {
		if shown.sequence != nil {
			views = append(views, shown.sequence)
		}
	}
	return views
}

// Diagrams are the views of the flowcharts shown, in order.
func (document *Document) Diagrams() []*graph.View {
	var views []*graph.View
	for _, shown := range document.shown {
		if shown.view != nil {
			views = append(views, shown.view)
		}
	}
	return views
}

// Update sizes the blocks to the room the document has, before they are
// laid out, and lets them follow the mouse.
func (document *Document) Update(update *widget.UpdateObject) {
	document.size(false)
	document.keepAnchor()
	document.Scroll.Update(update)
	document.follow()
}

// follow gives a diagram zoomed in or out the height it now takes.
func (document *Document) follow() {
	changed := false
	for _, shown := range document.shown {
		if shown.box == nil {
			continue
		}
		if height := document.diagramHeight(shown); height != shown.box.Height {
			shown.box.Height = height
			changed = true
		}
	}
	if changed {
		document.column.RequestRelayout()
	}
}

// diagramHeight is the height of a diagram's box: as tall as its layout,
// between the least and its share of the document's height; zoomed in
// past its fit and taller than that, as tall as it is drawn, up to most
// of the document's height, so the text around it moves rather than hide
// it.
func (document *Document) diagramHeight(shown *shownBlock) int {
	rect := document.GetWidget().Rect
	factor := document.kit.Factor()
	room := 2 * diagramRoom * factor
	share := document.DiagramShare
	if share == 0 {
		share = DefaultDiagramShare
	}
	most, whole := share*float64(rect.Dy()), wholeShare*float64(rect.Dy())
	if rect.Dy() == 0 {
		most, whole = 400*factor, 400*factor
	}
	if shown.chart != nil {
		// A chart has no height of its own: its share, up to its most.
		return int(math.Ceil(max(leastDiagram*factor, min(most, mostChart*factor))))
	}
	var wanted, drawn float64
	if shown.view != nil {
		wanted = shown.view.Layout().Height + room
		if shown.view.Zoom() > shown.view.Fitted() {
			drawn = shown.view.Layout().Height*shown.view.Zoom() + room
		}
	} else {
		// Read down, at the size its width allows.
		laid := shown.sequence.Layout()
		width := document.columnWidth()
		zoom := 1.0
		if laid.Width > 0 && width > 0 {
			zoom = min(1, (width-room)/laid.Width)
		}
		wanted = laid.Height*zoom + room
		if shown.sequence.Zoom() > shown.sequence.Fitted() {
			drawn = laid.Height*shown.sequence.Zoom() + room
		}
	}
	height := max(leastDiagram*factor, min(most, wanted))
	if drawn > height {
		height = min(max(whole, height), drawn)
	}
	return int(math.Ceil(height))
}

// columnWidth is the room across for the text, the bar at the right
// taking some too.
func (document *Document) columnWidth() float64 {
	factor := document.kit.Factor()
	return float64(document.GetWidget().Rect.Dx()) - 2*padAcross*factor - 10*factor
}

// size wraps the text to the column's width and gives each diagram its
// height; again only when the room changed, or always.
func (document *Document) size(always bool) {
	rect := document.GetWidget().Rect
	if !always && rect.Dx() == document.width && rect.Dy() == document.height {
		return
	}
	document.width, document.height = rect.Dx(), rect.Dy()
	width := document.columnWidth()
	for _, shown := range document.shown {
		if shown.text != nil {
			shown.text.MaxWidth = max(0, width)
			continue
		}
		shown.box.Height = document.diagramHeight(shown)
	}
	document.column.RequestRelayout()
}
