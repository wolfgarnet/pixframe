package undock

import (
	"io"

	"github.com/wolfgarnet/pixframe/widgets"
)

// Loop opens viewers in this process, for tests: no process starts and no
// window opens. Give it to a Host with UseLoop; then each Open waits for
// Next to build its viewer.
type Loop struct {
	kinds     *Kinds
	options   ServeOptions
	clipboard widgets.Clipboard
	// waiting are the viewers' ends of the windows opened, not built.
	waiting []*channel
}

// NewLoop makes a loop that builds viewers with kinds, as Serve would.
func NewLoop(kinds *Kinds, options ServeOptions, clipboard widgets.Clipboard) *Loop {
	return &Loop{kinds: kinds, options: options, clipboard: clipboard}
}

// UseLoop has the host open its viewers in loop, from now on. With no
// window running, they cascade from the desktop's corner.
func (host *Host) UseLoop(loop *Loop) {
	host.start = loop.start
	host.position = func() (int, int) { return 0, 0 }
}

func (loop *Loop) start() (connection, error) {
	viewerReads, appWrites := io.Pipe()
	appReads, viewerWrites := io.Pipe()
	loop.waiting = append(loop.waiting, newChannel(viewerReads, viewerWrites))
	return connection{reader: appReads, writer: appWrites, wait: func() error { return nil }}, nil
}

// Next builds the viewer opened first and not built yet, as Serve does,
// without running its window: a test updates it. It is nil, with why,
// when the viewer can't be built; the app is told, as by a viewer.
func (loop *Loop) Next() (*Viewer, error) {
	if len(loop.waiting) == 0 {
		return nil, errClosed
	}
	link := loop.waiting[0]
	loop.waiting = loop.waiting[1:]
	viewer, _, err := open(loop.kinds, link, loop.options, loop.clipboard)
	return viewer, err
}
