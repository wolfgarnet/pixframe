package help

import (
	"regexp"
	"strings"
	"testing"

	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/goreview/coreframe/fonts"
	"github.com/wolfgarnet/goreview/coreframe/look"
	"github.com/wolfgarnet/goreview/coreframe/widgets"
)

var sections = []Section{
	{"Anywhere", []Key{{"? or F1", "this help"}, {"ctrl+q", "quit"}}},
	{"Moving", []Key{{"[ / ]", "previous / next file"}, {"n", "next change"}}},
}

func TestText(t *testing.T) {
	theme := look.Dark
	tests := []struct {
		name     string
		filter   string
		contains []string
		lacks    []string
	}{
		{"every section", "", []string{"Anywhere", "Moving", "next change"}, nil},
		{"filtered by what a key does", "quit", []string{"Anywhere", "quit"}, []string{"Moving"}},
		{"filtered by section, ignoring case", "MOVING", []string{"Moving", "next change"}, []string{"Anywhere"}},
		{"nothing matches", "zzzz", []string{"No key matches"}, []string{"Anywhere"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			shown := Text(&theme, sections, test.filter)
			for _, want := range test.contains {
				assert.Contains(t, shown, want)
			}
			for _, unwanted := range test.lacks {
				assert.NotContains(t, shown, unwanted)
			}
		})
	}
}

func TestKeysLineUp(t *testing.T) {
	theme := look.Dark
	tags := regexp.MustCompile(`\[/?color[^\]]*\]`)
	starts := map[int]bool{}
	for _, line := range strings.Split(Text(&theme, sections, ""), "\n") {
		if !strings.HasPrefix(line, "  ") {
			continue // a heading or a gap
		}
		plain := []rune(tags.ReplaceAllString(line, ""))
		start := 2
		for plain[start] != ' ' || plain[start+1] != ' ' {
			start++
		}
		for plain[start] == ' ' {
			start++
		}
		starts[start] = true
	}
	assert.Len(t, starts, 1, "what keys do starts in one column")
}

func TestPage(t *testing.T) {
	plain, err := fonts.Face(0, 12)
	require.NoError(t, err)
	face := text.Face(plain)
	theme := look.Dark
	page := New(widgets.Kit{Theme: &theme, Scale: 1}, &face, sections)
	assert.False(t, page.IsOpen())
	page.Open()
	assert.True(t, page.Overlay().Open())
	assert.Contains(t, page.Shown(), "Moving")
	page.Close()
	assert.False(t, page.IsOpen())
}
