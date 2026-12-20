package chart

import (
	"math"
	"strconv"
	"strings"
)

// Scale is a stretch of numbers with round ends and a round step between
// ticks, laid on a stretch of pixels.
type Scale struct {
	Low, High, Step float64
}

// Nice is a scale over low to high with round ends and about count ticks,
// stepping 1, 2, 2.5 or 5 times a power of ten: of those, the step whose
// ticks come nearest count while leaving least of the scale empty, the
// fewer ticks when two are as good. Ends that are equal are spread apart,
// so a single value still has a scale around it.
func Nice(low float64, high float64, count int) Scale {
	if math.IsNaN(low) || math.IsInf(low, 0) || math.IsNaN(high) || math.IsInf(high, 0) {
		return Scale{Low: 0, High: 1, Step: 0.2}
	}
	if low > high {
		low, high = high, low
	}
	if low == high {
		spread := math.Abs(low) / 10
		if spread == 0 {
			spread = 1
		}
		low, high = low-spread, high+spread
	}
	count = max(2, count)
	power := math.Pow(10, math.Floor(math.Log10((high-low)/float64(count-1))))
	var best Scale
	bestScore := math.Inf(1)
	for _, size := range []float64{power / 10, power, 10 * power} {
		for _, multiple := range []float64{1, 2, 2.5, 5} {
			if multiple == 2.5 && size == 1 {
				continue // a step of 2.5 puts fractions on whole numbers
			}
			step := multiple * size
			places := decimalsOf(step)
			scale := Scale{
				Low:  roundTo(math.Floor(low/step)*step, places),
				High: roundTo(math.Ceil(high/step)*step, places),
				Step: step,
			}
			ticks := math.Round((scale.High-scale.Low)/step) + 1
			// A tick too many or too few costs as much as half the scale
			// left empty.
			empty := 1 - (high-low)/(scale.High-scale.Low)
			score := math.Abs(ticks-float64(count)) + 2*empty
			if score < bestScore-1e-9 || math.Abs(score-bestScore) <= 1e-9 && step > best.Step {
				best, bestScore = scale, score
			}
		}
	}
	return best
}

// WithZero widens low to high to take in zero, as bars and areas start
// from it.
func WithZero(low float64, high float64) (float64, float64) {
	return min(low, 0), max(high, 0)
}

// Ticks are the scale's round values, from Low to High: the multiples of
// Step within them, as a zoomed scale's ends needn't be round.
func (scale Scale) Ticks() []float64 {
	if scale.Step <= 0 {
		return []float64{scale.Low}
	}
	places := scale.decimals()
	// A step's millionth of slack, so ends that are multiples count.
	slack := scale.Step * 1e-6
	first := math.Ceil((scale.Low-slack)/scale.Step) * scale.Step
	count := int(math.Floor((scale.High+slack-first)/scale.Step)) + 1
	ticks := make([]float64, max(count, 0))
	for index := range ticks {
		ticks[index] = roundTo(first+float64(index)*scale.Step, places)
	}
	return ticks
}

// At is where a value falls on a stretch of pixels from start to end:
// start for Low, end for High. Start may be past end, as a Y axis is
// drawn upwards.
func (scale Scale) At(value float64, start float64, end float64) float64 {
	if scale.High == scale.Low {
		return (start + end) / 2
	}
	return start + (value-scale.Low)/(scale.High-scale.Low)*(end-start)
}

// decimals is how many decimals the step needs.
func (scale Scale) decimals() int {
	return decimalsOf(scale.Step)
}

// decimalsOf is how many decimals a round step needs: none for 1 or more,
// two for 0.05 and 0.25.
func decimalsOf(step float64) int {
	for places := range 10 {
		if math.Abs(roundTo(step, places)-step) < 1e-9*math.Max(1, math.Abs(step)) {
			return places
		}
	}
	return 10
}

func roundTo(value float64, places int) float64 {
	power := math.Pow(10, float64(places))
	rounded := math.Round(value*power) / power
	if rounded == 0 {
		return 0 // not -0
	}
	return rounded
}

// suffixes shorten large ticks: a scale reaching 10 000 may count in
// thousands, 10 million in millions, 10 billion in billions.
var suffixes = []struct {
	from    float64
	divisor float64
	suffix  string
}{
	{1e10, 1e9, "G"},
	{1e7, 1e6, "M"},
	{1e4, 1e3, "k"},
}

// Labels are the ticks as an axis writes them: all with the same
// decimals, large ones shortened alike, so they line up and read at a
// glance. A scale is shortened only as far as its step stays whole, so
// 250k stays 250k rather than 0.25M, and 2500 isn't 2.5k.
func (scale Scale) Labels() []string {
	reach := max(math.Abs(scale.Low), math.Abs(scale.High))
	divisor, suffix := 1.0, ""
	for _, size := range suffixes {
		if reach >= size.from && decimalsOf(scale.Step/size.divisor) == 0 {
			divisor, suffix = size.divisor, size.suffix
			break
		}
	}
	places := decimalsOf(scale.Step / divisor)
	ticks := scale.Ticks()
	labels := make([]string, len(ticks))
	for index, tick := range ticks {
		if tick == 0 {
			labels[index] = "0"
			continue
		}
		labels[index] = strconv.FormatFloat(roundTo(tick/divisor, places), 'f', places, 64) + suffix
	}
	return labels
}

// FormatValue writes a value as a tooltip shows it when the chart has no
// Format of its own: thousands set apart, and only the decimals it has, up
// to four.
func FormatValue(value float64) string {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return strconv.FormatFloat(value, 'f', -1, 64)
	}
	text := strconv.FormatFloat(roundTo(value, 4), 'f', -1, 64)
	sign := ""
	if strings.HasPrefix(text, "-") {
		sign, text = "-", text[1:]
	}
	whole, fraction, hasFraction := strings.Cut(text, ".")
	var grouped strings.Builder
	for index, digit := range whole {
		if index > 0 && (len(whole)-index)%3 == 0 {
			grouped.WriteByte(' ')
		}
		grouped.WriteRune(digit)
	}
	if hasFraction {
		return sign + grouped.String() + "." + fraction
	}
	return sign + grouped.String()
}

// Band is a category's stretch of pixels.
type Band struct {
	Start, Width float64
}

// Middle is the band's centre, where a line's point or a label sits.
func (band Band) Middle() float64 { return band.Start + band.Width/2 }

// Bands split start to end into count bands of the same width, a gap
// between them and half a gap at each end. gap is a fraction of a band's
// step, 0 to 1.
func Bands(count int, start float64, end float64, gap float64) []Band {
	if count <= 0 {
		return nil
	}
	gap = max(0, min(0.9, gap))
	step := (end - start) / float64(count)
	width := step * (1 - gap)
	bands := make([]Band, count)
	for index := range bands {
		bands[index] = Band{Start: start + float64(index)*step + (step-width)/2, Width: width}
	}
	return bands
}

// Split divides a band into count side by side, gap pixels between them,
// for grouped bars: a bar a series.
func (band Band) Split(count int, gap float64) []Band {
	if count <= 0 {
		return nil
	}
	gap = max(0, min(gap, band.Width/float64(count)/2))
	width := (band.Width - gap*float64(count-1)) / float64(count)
	parts := make([]Band, count)
	for index := range parts {
		parts[index] = Band{Start: band.Start + float64(index)*(width+gap), Width: width}
	}
	return parts
}

// Every is how many categories apart labels go so they don't crowd: 1 for
// every one, when fits labels fit along the axis. Steps are 1, 2, 3, 4, 6
// and 12, which suit months, then multiples of 12.
func Every(count int, fits int) int {
	fits = max(1, fits)
	for _, step := range []int{1, 2, 3, 4, 6, 12} {
		if (count+step-1)/step <= fits {
			return step
		}
	}
	years := (count + 12*fits - 1) / (12 * fits)
	return 12 * years
}
