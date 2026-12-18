package command

// Fit is how a label too wide for its row is cut, keeping what matters
// in sight.
type Fit int

const (
	// FitEnd cuts the end: "Open or close all thre…".
	FitEnd Fit = iota
	// FitStart cuts the start, keeping a path's file name: "…/view/rows.go".
	FitStart
	// FitMatch keeps the first Prefix runes (a line's place) and shows the
	// rest around the first match: "a.go:12  …x := fetch(ctx, …".
	FitMatch
)

// matchLead is how many runes before a match stay in sight with FitMatch.
const matchLead = 8

// fitLabel cuts a label to columns runes with "…" where it cut, and moves
// the matched positions with it, dropping those cut away.
func fitLabel(label string, positions []int, columns int, fit Fit, prefix int) (string, []int) {
	runes := []rune(label)
	if len(runes) <= columns || columns < 2 {
		return label, positions
	}
	// shown maps each rune kept to where it was, -1 for "…".
	var shown []int
	span := func(from int, to int) {
		for at := from; at < to; at++ {
			shown = append(shown, at)
		}
	}
	first := -1
	for _, position := range positions {
		if position >= prefix && (first < 0 || position < first) {
			first = position
		}
	}
	switch {
	case fit == FitStart:
		shown = append(shown, -1)
		span(len(runes)-(columns-1), len(runes))
	case fit == FitMatch && prefix+matchLead+3 <= columns && first >= columns-1:
		// The match is past the cut: show the text from a little before it.
		span(0, prefix)
		start := max(prefix, first-matchLead)
		room := columns - prefix - 1
		shown = append(shown, -1)
		if start+room < len(runes) {
			span(start, start+room-1)
			shown = append(shown, -1)
		} else {
			span(len(runes)-room, len(runes))
		}
	default:
		span(0, columns-1)
		shown = append(shown, -1)
	}
	placed := map[int]int{}
	result := make([]rune, len(shown))
	for index, from := range shown {
		if from < 0 {
			result[index] = '…'
			continue
		}
		result[index] = runes[from]
		placed[from] = index
	}
	var moved []int
	for _, position := range positions {
		if at, ok := placed[position]; ok {
			moved = append(moved, at)
		}
	}
	return string(result), moved
}
