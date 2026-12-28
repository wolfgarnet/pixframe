package widgets

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// Tags are drawn as "[a, b] ", the names in runs of their own; a line cut
// or wrapped short of the prefix keeps the runs it holds, and the rest of
// the line follows.
func TestTags(t *testing.T) {
	tags := []string{"resent", "frozen"}
	assert.Equal(t, "[resent, frozen] ", TagsPrefix(tags))
	assert.Empty(t, TagsPrefix(nil))
	tests := []struct {
		name  string
		line  string
		spans []TagSpan
		rest  string
	}{
		{"whole", "[resent, frozen] e1", []TagSpan{{Text: "["}, {Text: "resent", Tag: true}, {Text: ", "}, {Text: "frozen", Tag: true}, {Text: "] "}}, "e1"},
		{"cut in a name", "[resent, fro…", []TagSpan{{Text: "["}, {Text: "resent", Tag: true}, {Text: ", "}, {Text: "fro", Tag: true}}, "…"},
		{"wrapped before the space", "[resent, frozen]", []TagSpan{{Text: "["}, {Text: "resent", Tag: true}, {Text: ", "}, {Text: "frozen", Tag: true}, {Text: "]"}}, ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			spans, rest := SplitTags(test.line, tags)
			assert.Equal(t, test.spans, spans)
			assert.Equal(t, test.rest, rest)
		})
	}
}
