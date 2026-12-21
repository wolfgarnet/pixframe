package browser

import (
	"context"
	"io/fs"
	"path/filepath"
	"sync/atomic"

	"github.com/wolfgarnet/pixframe"
	"github.com/wolfgarnet/pixframe/imagefs"
)

// job is work going on off the window's goroutine, behind a block: what
// it gives back is run on the window's goroutine by the poll. read and
// total say how far it has come, in bytes, when it can tell.
type job struct {
	// opening is the path or reference of an image being opened, "" for
	// other work.
	opening string
	cancel  context.CancelFunc
	done    chan func()
	block   *pixframe.Block
	read    atomic.Int64
	total   atomic.Int64
	// message is what the block says next, nil for no change.
	message atomic.Pointer[string]
}

// say has the block say what the work does now.
func (started *job) say(message string) { started.message.Store(&message) }

// progress is for work to say how far it has come.
func (started *job) progress(read int64, total int64) {
	started.read.Store(read)
	started.total.Store(total)
}

// start runs work behind a block saying message: Escape cancels it. What
// work gives back runs on the window's goroutine once it is done. Work
// already going on is cancelled. Without a window, work runs at once.
func (browser *Browser) start(message string, opening string, work func(ctx context.Context, started *job) func()) {
	browser.cancelJob()
	ctx, cancel := context.WithCancel(context.Background())
	started := &job{opening: opening, cancel: cancel, done: make(chan func(), 1)}
	if browser.window == nil {
		finish := work(ctx, started)
		cancel()
		finish()
		return
	}
	started.block = browser.window.Block(message, pixframe.BlockOptions{
		Cancel: browser.cancelJob,
		Progress: func() (int, int) {
			// In kilobytes, so the counts read as sizes do.
			return int(started.read.Load() / 1024), int(started.total.Load() / 1024)
		},
	})
	browser.job = started
	go func() { started.done <- work(ctx, started) }()
}

// poll runs what finished work gave back.
func (browser *Browser) poll() {
	browser.pollListing()
	started := browser.job
	if started == nil {
		return
	}
	if message := started.message.Swap(nil); message != nil && started.block != nil {
		started.block.Message = *message
	}
	select {
	case finish := <-started.done:
		browser.job = nil
		started.cancel()
		browser.window.EndBlock(started.block)
		finish()
	default:
	}
}

// cancelJob stops work going on.
func (browser *Browser) cancelJob() {
	if browser.job == nil {
		return
	}
	browser.job.cancel()
	if browser.window != nil {
		browser.window.EndBlock(browser.job.block)
	}
	browser.job = nil
}

// Busy says whether work goes on: an image opened, a file read or saved.
func (browser *Browser) Busy() bool { return browser.job != nil }

// Loading says whether an image is being opened.
func (browser *Browser) Loading() bool { return browser.job != nil && browser.job.opening != "" }

// Open opens an image from a path, an archive or a layout's folder, off
// the window's goroutine: the window is blocked meanwhile, saying how far
// it has come, and Escape cancels it. The image shown stays until the new
// one is read; one that can't be read is a notice. Without a window
// registered, it reads at once.
func (browser *Browser) Open(path string) {
	options := browser.loadOptions()
	browser.start("Opening "+filepath.Base(path), path, func(ctx context.Context, started *job) func() {
		options.Progress = started.progress
		image, err := imagefs.Load(ctx, path, options)
		return func() {
			if err != nil {
				browser.problem("Not opened: " + err.Error())
				return
			}
			top, rootErr := rootOf(image, browser.options.Root)
			if rootErr != nil {
				image.Close()
				browser.problem("Not opened: " + rootErr.Error())
				return
			}
			browser.source = path
			browser.top = top
			browser.show(image)
			if !browser.applyPending(path) {
				browser.startIn(browser.startFolder(image.Config.User, image.Config.WorkingDir, func() []byte {
					passwd, _ := fs.ReadFile(image.FS(), "etc/passwd")
					return passwd
				}))
			}
		}
	})
}

// problem says what went wrong: as a notice, or with no window, at the
// foot.
func (browser *Browser) problem(message string) {
	if browser.window != nil {
		browser.window.Notices.Notify(message)
		return
	}
	browser.foot.Label = message
}

// say tells the user something done.
func (browser *Browser) say(message string) {
	if browser.window != nil {
		browser.window.Notices.Notify(message)
	}
}
