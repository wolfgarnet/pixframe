// Package palette matches what is typed in a command line against names:
// fuzzy, ignoring case, scored so the likeliest name comes first. It uses
// only the standard library.
package palette

import (
	"unicode"
	"unicode/utf8"
)

// Scores for a matched character. A match at a word's start or right
// after the previous one beats one in a word's middle; a gap costs a
// little for each character skipped.
const (
	scoreMatch       = 16
	bonusWordStart   = 32
	bonusFirst       = 16
	bonusConsecutive = 48
	penaltyGap       = 1
	// penaltyLength favours shorter names among equal matches.
	penaltyLength = 1
)

// Match says whether every character of query appears in name in order,
// ignoring case, and if so scores it and gives the rune positions in name
// that matched, for drawing them bright. An empty query matches everything
// with score 0.
func Match(query string, name string) (int, []int, bool) {
	wanted := []rune(query)
	runes := []rune(name)
	if len(wanted) == 0 {
		return 0, nil, true
	}
	if len(wanted) > len(runes) {
		return 0, nil, false
	}
	lowerWanted := lowered(wanted)
	lowerRunes := lowered(runes)
	if !inOrder(lowerWanted, lowerRunes) {
		return 0, nil, false
	}

	// best[i][j] is the best score for the first i+1 query runes with the
	// i-th matched at rune j; from[i][j] is where the one before matched.
	const none = -1 << 30
	best := make([][]int, len(wanted))
	from := make([][]int, len(wanted))
	for index := range wanted {
		best[index] = make([]int, len(runes))
		from[index] = make([]int, len(runes))
		for at := range runes {
			best[index][at] = none
			from[index][at] = -1
		}
	}
	for at := range runes {
		if lowerRunes[at] == lowerWanted[0] {
			best[0][at] = scoreMatch + bonus(runes, at) - penaltyGap*at
		}
	}
	for index := 1; index < len(wanted); index++ {
		// The best previous match before each position, kept as we go.
		bestBefore, bestAt := none, -1
		for at := 1; at < len(runes); at++ {
			if previous := best[index-1][at-1]; previous != none && previous-penaltyGap*(at-1) > bestBefore {
				bestBefore, bestAt = previous-penaltyGap*(at-1), at-1
			}
			if lowerRunes[at] != lowerWanted[index] {
				continue
			}
			score := none
			if previous := best[index-1][at-1]; previous != none {
				score, from[index][at] = previous+scoreMatch+bonus(runes, at)+bonusConsecutive, at-1
			}
			if bestAt >= 0 {
				// bestBefore holds the gap penalty as if from position 0;
				// the true gap is at-bestAt-1.
				gapped := bestBefore + penaltyGap*bestAt - penaltyGap*(at-bestAt-1) + scoreMatch + bonus(runes, at)
				if gapped > score {
					score, from[index][at] = gapped, bestAt
				}
			}
			best[index][at] = score
		}
	}
	last := len(wanted) - 1
	score, end := none, -1
	for at := range runes {
		if best[last][at] > score {
			score, end = best[last][at], at
		}
	}
	if end < 0 {
		return 0, nil, false
	}
	positions := make([]int, len(wanted))
	for index, at := last, end; index >= 0; index-- {
		positions[index] = at
		at = from[index][at]
	}
	return score - penaltyLength*utf8.RuneCountInString(name), positions, true
}

// bonus is the extra for matching the rune at a position: at the name's
// start, or a word's.
func bonus(runes []rune, at int) int {
	if at == 0 {
		return bonusFirst + bonusWordStart
	}
	previous, current := runes[at-1], runes[at]
	switch {
	case !unicode.IsLetter(previous) && !unicode.IsDigit(previous) && (unicode.IsLetter(current) || unicode.IsDigit(current)):
		return bonusWordStart
	case unicode.IsLower(previous) && unicode.IsUpper(current):
		return bonusWordStart
	}
	return 0
}

func lowered(runes []rune) []rune {
	result := make([]rune, len(runes))
	for index, character := range runes {
		result[index] = unicode.ToLower(character)
	}
	return result
}

// inOrder is the quick check: every wanted rune appears in order.
func inOrder(wanted []rune, runes []rune) bool {
	index := 0
	for _, character := range runes {
		if index < len(wanted) && character == wanted[index] {
			index++
		}
	}
	return index == len(wanted)
}

// bonusName favours a path whose file name matches over one matched across
// its folders.
const bonusName = 64

// MatchPath matches query against a file path: against its file name
// first, which wins, else against the whole path. Positions are in the
// whole path.
func MatchPath(query string, path string) (int, []int, bool) {
	slash := -1
	for index, character := range []rune(path) {
		if character == '/' {
			slash = index
		}
	}
	name := string([]rune(path)[slash+1:])
	if score, positions, ok := Match(query, name); ok && len(query) > 0 {
		for index := range positions {
			positions[index] += slash + 1
		}
		// Scored as the whole path's length would be, so a deeper path
		// with the same name ranks below a shallower one.
		return score + bonusName - penaltyLength*(utf8.RuneCountInString(path)-utf8.RuneCountInString(name)), positions, true
	}
	return Match(query, path)
}
