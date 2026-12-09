package palette

import (
	"go/build"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMatch(t *testing.T) {
	testCases := []struct {
		name      string
		query     string
		candidate string
		ok        bool
		positions []int
	}{
		{"empty matches all", "", "anything", true, nil},
		{"in order", "nf", "Next file", true, []int{0, 5}},
		{"case ignored", "NEXT", "next change", true, []int{0, 1, 2, 3}},
		{"out of order fails", "fn", "Next nothing", false, nil},
		{"longer than the name fails", "abcdef", "abc", false, nil},
		{"word starts win over the middle", "fo", "Open or close all folds", true, []int{18, 19}},
		{"a run wins over scattered", "send", "Send review", true, []int{0, 1, 2, 3}},
		{"camel case starts a word", "cv", "codeView", true, []int{0, 4}},
		{"after a slash starts a word", "rg", "cmd/rows/go", true, []int{4, 9}},
		{"runes, not bytes", "æø", "blå æble øl", true, []int{4, 9}},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			_, positions, ok := Match(testCase.query, testCase.candidate)
			assert.Equal(t, testCase.ok, ok)
			assert.Equal(t, testCase.positions, positions)
		})
	}
}

func TestMatchRanks(t *testing.T) {
	score := func(query string, candidate string) int {
		value, _, ok := Match(query, candidate)
		require.True(t, ok, "%q in %q", query, candidate)
		return value
	}
	testCases := []struct {
		name   string
		query  string
		better string
		worse  string
	}{
		{"word starts", "nc", "Next change", "Unchecked rencontre"},
		{"consecutive", "fold", "Open or close all folds", "Find one line, then done"},
		{"shorter, all else equal", "send", "Send review", "Send review as a draft"},
		{"the start", "re", "Reload", "Pull requests"},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			assert.Greater(t, score(testCase.query, testCase.better), score(testCase.query, testCase.worse))
		})
	}
}

func TestOnlyTheStandardLibrary(t *testing.T) {
	found, err := build.ImportDir(".", 0)
	require.NoError(t, err)
	for _, imported := range found.Imports {
		assert.False(t, strings.Contains(strings.SplitN(imported, "/", 2)[0], "."), "%s is not in the standard library", imported)
	}
}

func TestMatchPath(t *testing.T) {
	_, positions, ok := MatchPath("rows", "codeview/rows.go")
	require.True(t, ok)
	assert.Equal(t, []int{9, 10, 11, 12}, positions, "in the name, placed in the whole path")

	_, positions, ok = MatchPath("cvr", "codeview/rows.go")
	require.True(t, ok, "across folders when the name alone doesn't match")
	assert.Equal(t, []int{0, 4, 9}, positions)

	name, _, _ := MatchPath("rows", "codeview/rows.go")
	folder, _, _ := MatchPath("rows", "rows/view.go")
	assert.Greater(t, name, folder, "the file's name before a folder's")
	shallow, _, _ := MatchPath("rows", "rows.go")
	assert.Greater(t, shallow, name, "the shallower path first")

	_, _, ok = MatchPath("zz", "a/b.go")
	assert.False(t, ok)
}
