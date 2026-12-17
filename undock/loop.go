package undock

import (
	"errors"
	"io"
	"os"

	"github.com/wolfgarnet/pixframe/widgets"
)

// Loop opens viewers in this process, for tests: no process starts and no
// window opens. Give it to a Host with UseLoop; then each Open waits for
// Next to build its viewer.
type Loop struct {
	kinds     *Kinds
	options   ServeOptions
	clipboard widgets.Clipboard
	// waiting are the windows opened, not built.
	waiting []waiting
}

// waiting is a window opened: its end of the channel, and the extra files
// it was given.
type waiting struct {
	channel *channel
	extra   []*os.File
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

func (loop *Loop) start(extra []*os.File) (connection, error) {
	viewerReads, appWrites := io.Pipe()
	appReads, viewerWrites := io.Pipe()
	// The files are the app's to close once it has started the viewer:
	// the loop keeps copies, as a process would.
	var kept []*os.File
	for _, file := range extra {
		copied, err := duplicate(file)
		if err != nil {
			return connection{}, err
		}
		kept = append(kept, copied)
	}
	loop.waiting = append(loop.waiting, waiting{channel: newChannel(viewerReads, viewerWrites), extra: kept})
	return connection{reader: appReads, writer: appWrites, wait: func() error { return nil }}, nil
}

// Next builds the viewer opened first and not built yet, as Serve does,
// without running its window: a test updates it. It is nil, with why,
// when the viewer can't be built; the app is told, as by a viewer.
func (loop *Loop) Next() (*Viewer, error) {
	if len(loop.waiting) == 0 {
		return nil, errClosed
	}
	next := loop.waiting[0]
	loop.waiting = loop.waiting[1:]
	memory := func(size int) ([]byte, error) {
		if len(next.extra) == 0 {
			return nil, errors.New("started with no frames' memory")
		}
		defer next.extra[0].Close()
		return mapMemory(next.extra[0], size)
	}
	viewer, _, err := open(loop.kinds, next.channel, loop.options, loop.clipboard, memory)
	return viewer, err
}
