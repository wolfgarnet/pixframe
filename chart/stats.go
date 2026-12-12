package chart

import (
	"math"
	"slices"
)

// Summary is a box plot's numbers: the middle half of the values in the
// box, the median across it, whiskers out to the furthest values within
// one and a half box lengths, and the values past them as outliers.
type Summary struct {
	Count               int
	Low, Q1, Median, Q3 float64
	High                float64
	Mean                float64
	Outliers            []float64
}

// whiskerReach is how far past the box, in box lengths, a value is still
// within the whiskers.
const whiskerReach = 1.5

// Summarize works a box plot's numbers out from raw values, leaving out
// values that are no number. False when none is left.
func Summarize(values []float64) (Summary, bool) {
	sorted := make([]float64, 0, len(values))
	sum := 0.0
	for _, value := range values {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			continue
		}
		sorted = append(sorted, value)
		sum += value
	}
	if len(sorted) == 0 {
		return Summary{}, false
	}
	slices.Sort(sorted)
	summary := Summary{
		Count:  len(sorted),
		Q1:     quantile(sorted, 0.25),
		Median: quantile(sorted, 0.5),
		Q3:     quantile(sorted, 0.75),
		Mean:   sum / float64(len(sorted)),
	}
	reach := whiskerReach * (summary.Q3 - summary.Q1)
	lowest, highest := summary.Q1-reach, summary.Q3+reach
	summary.Low, summary.High = summary.Q1, summary.Q3
	for _, value := range sorted {
		if value < lowest || value > highest {
			summary.Outliers = append(summary.Outliers, value)
			continue
		}
		summary.Low = min(summary.Low, value)
		summary.High = max(summary.High, value)
	}
	return summary, true
}

// quantile is the value a fraction of the way through sorted values,
// between the two nearest when it falls between them, as spreadsheets
// work it out.
func quantile(sorted []float64, fraction float64) float64 {
	place := fraction * float64(len(sorted)-1)
	below := int(math.Floor(place))
	if below+1 >= len(sorted) {
		return sorted[len(sorted)-1]
	}
	return sorted[below] + (place-float64(below))*(sorted[below+1]-sorted[below])
}

// Reach is the smallest and largest value the summary draws, outliers
// included, for the scale.
func (summary Summary) Reach() (float64, float64) {
	low, high := summary.Low, summary.High
	for _, outlier := range summary.Outliers {
		low, high = min(low, outlier), max(high, outlier)
	}
	return low, high
}
