package browser

import (
	stdimage "image"
	"reflect"
	"unicode"
	"unicode/utf8"

	"github.com/ebitenui/ebitenui/widget"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/code"
	"github.com/wolfgarnet/pixframe/diff"
	"github.com/wolfgarnet/pixframe/syntax/units"
	"github.com/wolfgarnet/pixframe/tree"
	"github.com/wolfgarnet/pixframe/widgets"
)

// Source is where files come from. What is left out, too large or kept from
// being read is its own to say: an error of Read is shown in the file's
// place.
type Source interface {
	// List says which files there are. It is called on a goroutine of its
	// own, as it can take a while.
	List() (List, error)
	// Read reads a file listed, while the window waits.
	Read(path string) (Content, error)
}

// Content is what is shown of a file: its text, or a change to it.
type Content struct {
	Text string
	// Change is shown when set, as Options say, and Text isn't.
	Change  *diff.File
	Options code.DiffOptions
}

// source is the text units are found in.
func (content Content) source() string {
	if content.Change != nil {
		return content.Change.Text(diff.New).Source
	}
	return content.Text
}

// DefaultWidth is the tree's width before it is dragged and scaled.
const DefaultWidth = 300

// Layout is what is placed around the parts; the zero value is right for
// most.
type Layout struct {
	// Width is the tree's, before scaling; DefaultWidth for 0.
	Width int
	// Above and Below are the app's own, over and under the code; nil for
	// none.
	Above widget.PreferredSizeLocateableWidget
	Below widget.PreferredSizeLocateableWidget
}

// Browser is a tree of files with the code of the one picked beside it. Make
// it with New, place its Container, register it, and Open a source.
type Browser struct {
	Container *widget.Container
	Files     *Files
	View      *code.View
	// OnPick is told of what the user picks in the tree, once it is shown.
	OnPick func(pick Pick)
	// OnShow is told of each file shown, however it came to be; of "" when
	// going back to where none was.
	OnShow func(path string)
	// OnList is told when the files were listed, or could not be.
	OnList func()

	source  Source
	listing *listing
	listed  bool
	problem error
	shown   string
	content Content
	unread  error
	trail   code.Trail[code.Place]
	// pending is the state to put once the files are listed.
	pending *State
}

// listing is a list on its way.
type listing struct{ done chan listed }

type listed struct {
	list List
	err  error
}

// State is how the user has the browser: plain data, to keep between runs.
type State struct {
	Files tree.State `json:"files"`
	// Shown is the file on show, "" for none, and Code where in it.
	Shown string     `json:"shown,omitempty"`
	Code  code.State `json:"code"`
}

// New makes a browser with no files.
func New(kit widgets.Kit, layout Layout) *Browser {
	browser := &Browser{Files: NewFiles(kit), View: code.New(kit)}
	browser.Files.Outline = browser.outline
	browser.Files.OnPick = browser.picked
	browser.Files.Tree.Keys = func() bool { return !browser.View.HasKeys() }
	browser.View.OnBack = func() { browser.Back() }
	browser.View.OnForward = func() { browser.Forward() }

	width, factor := layout.Width, kit.Factor()
	if width == 0 {
		width = DefaultWidth
	}
	filled := func(child widget.PreferredSizeLocateableWidget) *widget.Container {
		holder := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
			widget.GridLayoutOpts.Columns(1), widget.GridLayoutOpts.Stretch([]bool{true}, []bool{true}),
		)))
		holder.AddChild(child)
		return holder
	}
	side := widgets.NewSideWidth(filled(browser.Files.Tree), int(float64(width)*factor), int(8*factor), factor, kit.Theme)
	widgets.Keep(kit, side, func(target *widgets.SideWidth, scale float64) { target.Rescale(scale) })

	var around []widget.PreferredSizeLocateableWidget
	var stretch []bool
	for _, each := range []widget.PreferredSizeLocateableWidget{layout.Above, browser.View, layout.Below} {
		if each != nil {
			around, stretch = append(around, each), append(stretch, each == widget.PreferredSizeLocateableWidget(browser.View))
		}
	}
	right := widget.NewContainer(widget.ContainerOpts.Layout(widget.NewGridLayout(
		widget.GridLayoutOpts.Columns(1), widget.GridLayoutOpts.Stretch([]bool{true}, stretch),
	)))
	right.AddChild(around...)
	browser.Container = widget.NewContainer(widget.ContainerOpts.Layout(kit.GridLayout(8, 0,
		widget.GridLayoutOpts.Columns(2), widget.GridLayoutOpts.Stretch([]bool{false, true}, []bool{true}),
	)))
	browser.Container.AddChild(side, right)
	browser.empty()
	return browser
}

// Register gives the browser its keys and mouse, and has it take the files
// once they are listed.
func (browser *Browser) Register(window *pixframe.Window) {
	browser.Files.Tree.Register(window)
	browser.View.Register(window)
	window.AddPoll(browser.poll)
}

// RegisterOver is Register for a browser in an overlay of the app's. What the
// window has under its overlays gives them its keys and mouse; a browser in
// the top one is to have them. The overlay asks Escape before it closes, and
// gives CursorAt as its cursor.
func (browser *Browser) RegisterOver(window *pixframe.Window) { window.AddPoll(browser.poll) }

// Escape clears the tree's filter, and says whether there was one.
func (browser *Browser) Escape() bool { return browser.Files.Tree.Escape() }

// CursorAt is the mouse cursor over the tree.
func (browser *Browser) CursorAt(point stdimage.Point) pixframe.Cursor {
	return browser.Files.Tree.CursorAt(point)
}

// Open shows the files of a source, and forgets those before; nil for none.
func (browser *Browser) Open(source Source) {
	browser.source, browser.listing, browser.listed, browser.problem, browser.pending = source, nil, false, nil, nil
	browser.trail.Clear()
	browser.Files.Tree.SetState(tree.State{Sort: -1})
	browser.Files.SetFiles(List{})
	browser.empty()
	browser.list()
}

// Reload lists the files again, and reads the one on show, as they may have
// changed. What is open and where the reader is stay.
func (browser *Browser) Reload() {
	browser.list()
	browser.Refresh()
}

// Renew is Reload with the same files from another source, as a diff read
// again.
func (browser *Browser) Renew(source Source) {
	browser.source, browser.listing = source, nil
	browser.Reload()
}

func (browser *Browser) list() {
	if browser.source == nil || browser.listing != nil {
		return
	}
	source, started := browser.source, &listing{done: make(chan listed, 1)}
	browser.listing = started
	go func() {
		list, err := source.List()
		started.done <- listed{list: list, err: err}
	}()
}

// Listing says that the files are being listed.
func (browser *Browser) Listing() bool { return browser.listing != nil }

// Problem is why the files could not be listed, nil when they were.
func (browser *Browser) Problem() error { return browser.problem }

func (browser *Browser) poll() {
	if browser.listing == nil {
		return
	}
	select {
	case done := <-browser.listing.done:
		browser.listing = nil
		browser.take(done)
	default:
	}
}

func (browser *Browser) take(done listed) {
	browser.problem = done.err
	if done.err != nil {
		if browser.shown == "" {
			browser.View.SetNotice("", sentence(done.err))
		}
	} else {
		if browser.shown == "" {
			browser.empty() // of a problem before
		}
		// Listed the same, nothing is made again: what is open stays as is.
		if !browser.listed || !reflect.DeepEqual(browser.Files.List(), done.list) {
			browser.Files.SetFiles(done.list)
		}
		browser.listed = true
		if browser.pending != nil {
			state := *browser.pending
			browser.pending = nil
			browser.SetState(state)
		}
		if picked, _ := browser.Files.Picked(); browser.shown != "" && picked.Path != browser.shown {
			browser.Files.Show(browser.shown) // it wasn't listed before
		}
	}
	if browser.OnList != nil {
		browser.OnList()
	}
}

// Shown is the path of the file on show, "" for none.
func (browser *Browser) Shown() string { return browser.shown }

// Unread is why the file on show could not be read, nil when it was.
func (browser *Browser) Unread() error { return browser.unread }

// Show shows a file, and picks it in the tree. One shown before can be gone
// back to. It says false for one that can't be read, which says why in its
// place.
func (browser *Browser) Show(path string) bool {
	browser.Files.Show(path)
	return browser.goTo(path)
}

// goTo shows a file, the one on show kept to go back to.
func (browser *Browser) goTo(path string) bool {
	browser.leaves(path)
	return browser.show(path)
}

// leaves keeps the place in the file on show, when another is to be.
func (browser *Browser) leaves(path string) {
	if browser.shown != "" && browser.shown != path {
		browser.trail.Push(browser.View.Place())
	}
}

func (browser *Browser) show(path string) bool {
	content, err := browser.read(path)
	browser.shown = path
	browser.put(content, err)
	if browser.OnShow != nil {
		browser.OnShow(path)
	}
	return err == nil
}

func (browser *Browser) read(path string) (Content, error) {
	if browser.source == nil {
		return Content{}, errNone
	}
	return browser.source.Read(path)
}

func (browser *Browser) put(content Content, err error) {
	browser.content, browser.unread = content, err
	switch {
	case err != nil:
		browser.View.SetNotice(browser.shown, sentence(err))
	case content.Change != nil:
		browser.View.SetDiff(content.Change, content.Options)
	default:
		browser.View.SetText(browser.shown, content.Text)
	}
}

// Clear shows no file. The one that was shown can be gone back to.
func (browser *Browser) Clear() {
	browser.leaves("")
	browser.empty()
}

func (browser *Browser) empty() {
	browser.shown, browser.content, browser.unread = "", Content{}, nil
	browser.View.SetNotice("", "")
}

// Refresh reads the file on show again, and says whether it had changed. The
// reader stays where they are in it.
func (browser *Browser) Refresh() bool {
	if browser.shown == "" {
		return false
	}
	content, err := browser.read(browser.shown)
	if err == nil && browser.unread == nil && reflect.DeepEqual(content, browser.content) {
		return false
	}
	state := browser.View.State()
	browser.put(content, err)
	browser.View.SetState(state)
	return true
}

// Back goes to the file shown before, and Forward to the one gone back from;
// false when there is none.
func (browser *Browser) Back() bool {
	return browser.follow(browser.trail.Back(browser.View.Place()))
}

func (browser *Browser) Forward() bool {
	return browser.follow(browser.trail.Forward(browser.View.Place()))
}

func (browser *Browser) follow(place code.Place, ok bool) bool {
	if !ok {
		return false
	}
	if place.Name == "" {
		browser.empty() // as it was between two files
		if browser.OnShow != nil {
			browser.OnShow("")
		}
		return true
	}
	browser.Files.Show(place.Name)
	browser.show(place.Name)
	browser.View.Restore(place)
	return true
}

func (browser *Browser) picked(pick Pick) {
	if !pick.Folder {
		if pick.Path != browser.shown {
			browser.goTo(pick.Path)
		}
		if pick.Unit == nil {
			browser.View.Unpick()
		} else if first, last, ok := browser.now(*pick.Unit); ok {
			browser.View.Pick(first, last)
		}
	}
	if browser.OnPick != nil {
		browser.OnPick(pick)
	}
}

// now is where a unit listed is in the file on show, which may have changed
// since.
func (browser *Browser) now(listed units.Unit) (first int, last int, found bool) {
	for _, each := range units.Outline(browser.shown, browser.content.source()) {
		if each.Name == listed.Name && (!found || each.First <= listed.First) {
			first, last, found = each.First, each.Last, true
		}
	}
	return first, last, found
}

func (browser *Browser) outline(path string) []units.Unit {
	content, err := browser.read(path)
	if err != nil {
		return nil // picking the file says why
	}
	return units.Outline(path, content.source())
}

// State is how the user has the browser now; while the files are being
// listed, the state given for them.
func (browser *Browser) State() State {
	if browser.pending != nil {
		return *browser.pending
	}
	return State{Files: browser.Files.State(), Shown: browser.shown, Code: browser.View.State()}
}

// SetState puts the browser as a State has it, once the files are listed. A
// file that is no more isn't shown.
func (browser *Browser) SetState(state State) {
	if !browser.listed {
		browser.pending = &state
		return
	}
	browser.Files.SetState(state.Files)
	if !browser.Files.Has(state.Shown) {
		return
	}
	browser.Files.Show(state.Shown)
	browser.show(state.Shown)
	browser.View.SetState(state.Code)
}

// Leave takes the browser from show, where the app puts something else in
// its place: it takes neither the mouse nor the keys then.
func (browser *Browser) Leave() {
	browser.Files.Leave()
	browser.View.SetLocation(stdimage.Rectangle{})
}

// Actions are what can be done with the files, and with the changes of the
// one on show.
func (browser *Browser) Actions() []pixframe.Action {
	return append([]pixframe.Action{
		{Name: "Read again", Run: browser.Reload},
		{Name: "Back", Run: func() { browser.Back() }},
		{Name: "Forward", Run: func() { browser.Forward() }},
		{Name: "Filter files", Run: browser.Files.Tree.StartFilter},
		{Name: "Fold all folders", Run: browser.Files.Tree.FoldAll},
	}, browser.View.Actions()...)
}

func leave(shown *tree.Tree) {
	shown.Escape()
	shown.SetLocation(stdimage.Rectangle{})
}

// sentence is an error as it is shown by itself.
func sentence(err error) string {
	text := err.Error()
	first, size := utf8.DecodeRuneInString(text)
	return string(unicode.ToUpper(first)) + text[size:]
}
