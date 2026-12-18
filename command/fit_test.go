package command

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestFitLabel(t *testing.T) {
	tests := []struct {
		name          string
		label         string
		positions     []int
		columns       int
		fit           Fit
		prefix        int
		want          string
		wantPositions []int
	}{
		{"fits", "Next file", []int{0}, 20, FitEnd, 0, "Next file", []int{0}},
		{"end cut", "Open or close all threads", []int{0, 20}, 10, FitEnd, 0, "Open or c…", []int{0}},
		{"start cut keeps the name", "codeview/deep/rows.go", []int{14, 15}, 10, FitStart, 0, "…p/rows.go", []int{3, 4}},
		{"match in sight: end cut", "a.go:1  fetch it all and then some", []int{8, 9}, 20, FitMatch, 8, "a.go:1  fetch it al…", []int{8, 9}},
		{
			"match past the cut: the text from before it", "a.go:1  " + "aaaaaaaaaaaaaaaaaaaa fetch bbbbbbbbbbbbbbb", []int{29, 30}, 30, FitMatch, 8,
			"a.go:1  …aaaaaaa fetch bbbbbb…", []int{17, 18},
		},
		{
			"match near the end", "a.go:1  " + "aaaaaaaaaaaaaaaaaaaaaaaaaaaa fetch", []int{37}, 24, FitMatch, 8,
			"a.go:1  …aaaaaaaaa fetch", []int{19},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			shown, positions := fitLabel(test.label, test.positions, test.columns, test.fit, test.prefix)
			assert.Equal(t, test.want, shown)
			assert.LessOrEqual(t, len([]rune(shown)), test.columns)
			assert.Equal(t, test.wantPositions, positions)
		})
	}
}

func TestDoubleShift(t *testing.T) {
	// Each step is a tick: S Shift held, . released, x another key held,
	// X Shift and another key held.
	tests := []struct {
		name  string
		ticks string
		want  bool
	}{
		{"two quick taps", "SS..SS.", true},
		{"one tap", "SS......", false},
		{"first held too long", "SSSSSSSSSSSSSSSSSSSSS..SS.", false},
		{"second held too long", "SS..SSSSSSSSSSSSSSSSSSSSS.", false},
		{"too slow between: the second is a new first", "SS" + "...................." + "SS..SS.", true},
		{"another key spoils it", "SS..xSS.", false},
		{"Shift held for a letter, then one tap", "SSXSS..SS.", false},
		{"Shift held for a letter, then a double tap", "SSXSS..SS..SS.", true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var tap doubleShift
			fired := false
			for tick, state := range test.ticks {
				if tap.update(tick, state == 'S' || state == 'X', state != 'x' && state != 'X') {
					fired = true
				}
			}
			assert.Equal(t, test.want, fired)
		})
	}
}

func TestRemember(t *testing.T) {
	keys := remember([]string{"a", "b", "c"}, "b")
	assert.Equal(t, []string{"b", "a", "c"}, keys)
	for index := range 30 {
		keys = remember(keys, string(rune('d'+index)))
	}
	assert.Len(t, keys, recentKept)
}
