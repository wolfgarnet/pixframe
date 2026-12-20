// Package shell reads a command line as a shell would split it, for a
// command set as text in options and run without a shell.
package shell

import (
	"errors"
	"fmt"
	"strings"
)

// Split splits a command into words as a shell does: spaces part them,
// and '…' or "…" keep spaces in. Nothing else is a shell's: no
// variables, globs or pipes, as the words are run without one.
func Split(command string) ([]string, error) {
	var words []string
	var word strings.Builder
	quote := rune(0)
	inWord := false
	for _, character := range command {
		switch {
		case quote != 0 && character == quote:
			quote = 0
		case quote != 0:
			word.WriteRune(character)
		case character == '\'' || character == '"':
			quote, inWord = character, true
		case character == ' ' || character == '\t':
			if inWord {
				words = append(words, word.String())
				word.Reset()
				inWord = false
			}
		default:
			word.WriteRune(character)
			inWord = true
		}
	}
	if quote != 0 {
		return nil, fmt.Errorf("command %q: a quote isn't closed", command)
	}
	if inWord {
		words = append(words, word.String())
	}
	if len(words) == 0 {
		return nil, errors.New("no command")
	}
	return words, nil
}
