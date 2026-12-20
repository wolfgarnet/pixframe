package browser

import (
	"context"
	"path/filepath"
	"sync/atomic"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/imagefs"
)

// loading is an image being read: its result comes on done, and read and
// total say how far it has come, from the goroutine reading.
type loading struct {
	source string
	cancel context.CancelFunc
	done   chan loaded
	block  *pixframe.Block
	read   atomic.Int64
	total  atomic.Int64
}

type loaded struct {
	image *imagefs.Image
	err   error
}

// Open opens an image from a path, an archive or a layout's folder, off
// the window's goroutine: the window is blocked meanwhile, saying how far
// it has come, and Escape cancels it. The image shown stays until the new
// one is read. Without a window registered, it reads at once.
func (browser *Browser) Open(path string) {
	if browser.window == nil {
		if err := browser.loadNow(path); err != nil {
			browser.foot.Label = "Not opened: " + err.Error()
		}
		return
	}
	browser.cancelLoading()
	ctx, cancel := context.WithCancel(context.Background())
	started := &loading{source: path, cancel: cancel, done: make(chan loaded, 1)}
	options := browser.loadOptions()
	options.Progress = func(read int64, total int64) {
		started.read.Store(read)
		started.total.Store(total)
	}
	started.block = browser.window.Block("Opening "+filepath.Base(path), pixframe.BlockOptions{
		Cancel: browser.cancelLoading,
		Progress: func() (int, int) {
			// In kilobytes, so the counts read as sizes do.
			return int(started.read.Load() / 1024), int(started.total.Load() / 1024)
		},
	})
	browser.loading = started
	go func() {
		image, err := imagefs.Load(ctx, path, options)
		started.done <- loaded{image: image, err: err}
	}()
}

// poll takes in an image read, or says why it wasn't.
func (browser *Browser) poll() {
	started := browser.loading
	if started == nil {
		return
	}
	select {
	case result := <-started.done:
		browser.loading = nil
		started.cancel()
		browser.window.EndBlock(started.block)
		if result.err != nil {
			browser.window.Notices.Notify("Not opened: " + result.err.Error())
			return
		}
		browser.source = started.source
		browser.show(result.image)
	default:
	}
}

// Loading says whether an image is being read.
func (browser *Browser) Loading() bool { return browser.loading != nil }
