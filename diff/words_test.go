package diff

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// marked writes text with the ranges in brackets.
func marked(text string, ranges []Range) string {
	var builder strings.Builder
	offset := 0
	for _, changed := range ranges {
		builder.WriteString(text[offset:changed.Start])
		builder.WriteString("[" + text[changed.Start:changed.End] + "]")
		offset = changed.End
	}
	builder.WriteString(text[offset:])
	return builder.String()
}

func TestWordsBetween(t *testing.T) {
	testCases := []struct {
		name    string
		old     string
		new     string
		wantOld string
		wantNew string
	}{
		{name: "renamed identifier", old: "\treturn count + 1", new: "\treturn total + 1",
			wantOld: "\treturn [count] + 1", wantNew: "\treturn [total] + 1"},
		{name: "added argument", old: "call(a)", new: "call(a, b)",
			wantOld: "call(a)", wantNew: "call(a[, b])"},
		{name: "removed word", old: "if ok && ready {", new: "if ready {",
			wantOld: "if [ok && ]ready {", wantNew: "if ready {"},
		{name: "whitespace only", old: "a b", new: "a  b",
			wantOld: "a[ ]b", wantNew: "a[  ]b"},
		{name: "words match whole, not in part", old: "counter := 0", new: "count := 0",
			wantOld: "[counter] := 0", wantNew: "[count] := 0"},
		{name: "too different to mark", old: "x := compute(a, b)", new: "return nil, err",
			wantOld: "x := compute(a, b)", wantNew: "return nil, err"},
		{name: "unicode", old: "name := \"blåbær\"", new: "name := \"jordbær\"",
			wantOld: "name := \"[blåbær]\"", wantNew: "name := \"[jordbær]\""},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			oldRanges, newRanges, _ := wordsBetween(testCase.old, testCase.new, wordBudget)
			assert.Equal(t, testCase.wantOld, marked(testCase.old, oldRanges))
			assert.Equal(t, testCase.wantNew, marked(testCase.new, newRanges))
		})
	}
}

func TestWordsBetweenSkipsLongLines(t *testing.T) {
	long := strings.Repeat("a ", maximumWordTokens)
	oldRanges, newRanges, _ := wordsBetween(long+"x", long+"y", wordBudget)
	assert.Nil(t, oldRanges)
	assert.Nil(t, newRanges)
}

func TestWordsPairsLinesInOrder(t *testing.T) {
	lines := []Line{
		{Kind: Context, Text: "same"},
		{Kind: Removed, Text: "alpha one"},
		{Kind: Removed, Text: "beta two"},
		{Kind: Removed, Text: "gamma three"},
		{Kind: Added, Text: "alpha uno"},
		{Kind: Added, Text: "beta dos"},
	}
	changes := []Change{{First: 1, Last: 5}}

	words := Words(lines, changes)

	assert.Nil(t, words[0], "unchanged lines have no words marked")
	assert.Equal(t, "alpha [one]", marked(lines[1].Text, words[1]))
	assert.Equal(t, "alpha [uno]", marked(lines[4].Text, words[4]))
	assert.Equal(t, "beta [two]", marked(lines[2].Text, words[2]))
	assert.Equal(t, "beta [dos]", marked(lines[5].Text, words[5]))
	assert.Nil(t, words[3], "a removed line without a partner is wholly removed")
}

func TestWordsStopsAtTheBudget(t *testing.T) {
	// Each pair costs 5 x 5 comparisons; the budget is 20 million, so a
	// million pairs run out of it.
	var lines []Line
	const pairs = 1_000_000
	for range pairs {
		lines = append(lines, Line{Kind: Removed, Text: "a b c"})
	}
	for range pairs {
		lines = append(lines, Line{Kind: Added, Text: "a b d"})
	}
	words := Words(lines, []Change{{First: 0, Last: len(lines) - 1}})
	assert.NotNil(t, words[0], "early pairs are marked")
	assert.Nil(t, words[pairs-1], "the last pairs are past the budget")
}
