// Package clip is the system clipboard, failing soft: when the clipboard
// cannot be reached (no display, no X11 library), copying and pasting return
// an error to show in the window, and nothing else breaks.
package clip

import (
	"fmt"

	"golang.design/x/clipboard"
)

// Clipboard reads and writes text on the system clipboard.
type Clipboard struct {
	err error
}

// Open starts the clipboard. It never fails: an unavailable clipboard is
// remembered and reported by Write and Read.
func Open() *Clipboard {
	if err := clipboard.Init(); err != nil {
		return &Clipboard{err: fmt.Errorf("clipboard unavailable: %w", err)}
	}
	return &Clipboard{}
}

// Write puts text on the clipboard. On X11 the text is served by this
// process, so it is gone once the tool exits, unless a clipboard manager
// has taken a copy.
func (board *Clipboard) Write(text string) error {
	if board.err != nil {
		return board.err
	}
	clipboard.Write(clipboard.FmtText, []byte(text))
	return nil
}

// Read is the clipboard's text, "" when it holds none.
func (board *Clipboard) Read() (string, error) {
	if board.err != nil {
		return "", board.err
	}
	return string(clipboard.Read(clipboard.FmtText)), nil
}
