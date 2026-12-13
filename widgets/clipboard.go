package widgets

import (
	"fmt"
	"strings"

	"github.com/wolfgarnet/goreview/coreframe/notice"
)

// Clipboard is where parts copy to and paste from. The system's is
// clip.Open(); tests give one of their own, so they never touch it.
type Clipboard interface {
	Write(value string) error
	Read() (string, error)
}

// copiedColumns is how much of a copied value a notice repeats.
const copiedColumns = 40

// Copy puts a value on the kit's clipboard and says so in notices, or
// says why not. Notices may be nil: then nothing is said. A copy that
// fails is a passing notice, not a problem: the person can try again, and
// a problem would stay, hiding every notice after it.
func (kit Kit) Copy(value string, notices *notice.Board) {
	say := func(message string) {
		if notices != nil {
			notices.Notify(message)
		}
	}
	if kit.Clipboard == nil {
		say("Not copied: no clipboard")
		return
	}
	if err := kit.Clipboard.Write(value); err != nil {
		say("Not copied: " + err.Error())
		return
	}
	say(fmt.Sprintf("Copied “%s”", summary(value, copiedColumns)))
}

// Paste is the kit's clipboard's text, or "" when there is none or it
// can't be read: a paste that fails pastes nothing.
func (kit Kit) Paste() string {
	if kit.Clipboard == nil {
		return ""
	}
	value, err := kit.Clipboard.Read()
	if err != nil {
		return ""
	}
	return value
}

// summary is a value's first line, cut to columns characters with …, as
// a notice repeats it between quotes, so it reads as what was copied.
func summary(value string, columns int) string {
	columns = max(columns, 1)
	first, rest, more := strings.Cut(strings.TrimSpace(value), "\n")
	runes := []rune(first)
	if len(runes) > columns {
		return string(runes[:columns-1]) + "…"
	}
	if more && strings.TrimSpace(rest) != "" {
		return first + " …"
	}
	return first
}
