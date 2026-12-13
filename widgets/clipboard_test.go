package widgets

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/wolfgarnet/goreview/coreframe/notice"
)

// board is a clipboard in memory; failing makes it refuse.
type board struct {
	value   string
	failing bool
}

func (clipboard *board) Write(value string) error {
	if clipboard.failing {
		return errors.New("no display")
	}
	clipboard.value = value
	return nil
}

func (clipboard *board) Read() (string, error) {
	if clipboard.failing {
		return "", errors.New("no display")
	}
	return clipboard.value, nil
}

func TestCopy(t *testing.T) {
	clipboard := &board{}
	var notices notice.Board
	kit := Kit{Clipboard: clipboard}
	kit.Copy("S-00042", &notices)
	assert.Equal(t, "S-00042", clipboard.value)
	assert.Equal(t, "Copied “S-00042”", notices.Notice())
	assert.Equal(t, "S-00042", kit.Paste())

	clipboard.failing = true
	kit.Copy("x", &notices)
	assert.Equal(t, "Not copied: no display", notices.Notice())
	assert.Empty(t, notices.Problem(), "a failed copy is no problem that stays")
	assert.Empty(t, kit.Paste(), "a paste that fails pastes nothing")

	clipboard.failing = false
	kit.Copy("y", &notices)
	assert.Equal(t, "Copied “y”", notices.Notice(), "the next copy that works shows")
	assert.Empty(t, notices.Problem())

	notices.SetProblem("the app's own")
	clipboard.failing = true
	kit.Copy("z", &notices)
	assert.Equal(t, "the app's own", notices.Problem(), "an app's problem is left as it is")

	Kit{}.Copy("x", &notices)
	assert.Equal(t, "Not copied: no clipboard", notices.Notice())
	Kit{}.Copy("x", nil) // says nothing, and doesn't fail
}

func TestSummary(t *testing.T) {
	tests := []struct {
		value string
		want  string
	}{
		{"short", "short"},
		{"one\ntwo", "one …"},
		{"one\n", "one"},
		{"abcdefghij", "abcd…"},
	}
	for _, test := range tests {
		t.Run(test.value, func(t *testing.T) {
			assert.Equal(t, test.want, summary(test.value, 5))
		})
	}
	assert.Equal(t, "…", summary("abc", 0), "no room: no crash")
}
