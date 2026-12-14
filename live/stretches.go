package live

import (
	"image/color"
	"time"
)

// Stretches are counts over a span of time, cut into stretches of one
// length that line up with the wall clock: what a graph draws.
type Stretches struct {
	// Start is when the first stretch starts; Step is a stretch's length.
	Start time.Time
	Step  time.Duration
	Count int
	// Filling says the last stretch holds now, so it is still counting.
	Filling bool
	Series  []SeriesCounts
}

// SeriesCounts are one series' counts, a stretch each, and their total.
type SeriesCounts struct {
	Name   string
	Colour color.Color
	Values []float64
	Total  float64
	// rest says the series is those past the colours, folded into one.
	rest bool
}

// StretchStart is when a stretch starts.
func (stretches Stretches) StretchStart(index int) time.Time {
	return stretches.Start.Add(time.Duration(index) * stretches.Step)
}

// End is when the last stretch ends.
func (stretches Stretches) End() time.Time { return stretches.StretchStart(stretches.Count) }

// Stretches are the counts over the span that ends at end, in stretches
// of step: the last holds end, and as many go before it as cover the
// span. A step is made a whole number of buckets, one at least.
func (counts *Counts) Stretches(end time.Time, span time.Duration, step time.Duration) Stretches {
	step = max(counts.bucket, (step+counts.bucket-1)/counts.bucket*counts.bucket)
	count := max(1, int((span+step-1)/step))
	last := floorDivide(end.UnixNano(), int64(step))
	first := last - int64(count) + 1
	start := time.Unix(0, first*int64(step)).In(end.Location())
	perStretch := int64(step / counts.bucket)

	counts.mutex.Lock()
	defer counts.mutex.Unlock()
	now := counts.now()
	current := counts.number(now)
	oldest := current - counts.buckets + 1
	result := Stretches{Start: start, Step: step, Count: count}
	lastStart := start.Add(time.Duration(count-1) * step)
	result.Filling = !now.Before(lastStart) && now.Before(lastStart.Add(step))
	for _, each := range counts.series {
		values := make([]float64, count)
		total := 0.0
		for index := range values {
			from := counts.number(start.Add(time.Duration(index) * step))
			for number := max(from, oldest); number < from+perStretch && number <= current; number++ {
				values[index] += counts.value(each, number)
			}
			total += values[index]
		}
		result.Series = append(result.Series, SeriesCounts{Name: each.name, Colour: each.colour, Values: values, Total: total})
	}
	return result
}

// niceSteps are the stretch lengths a graph picks from: each reads as a
// round time.
var niceSteps = []time.Duration{
	time.Second, 2 * time.Second, 5 * time.Second, 10 * time.Second, 15 * time.Second, 30 * time.Second,
	time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute, 30 * time.Minute,
	time.Hour, 2 * time.Hour, 3 * time.Hour, 6 * time.Hour, 12 * time.Hour, 24 * time.Hour,
}

// StepFor is the stretch length that cuts a span into about as many
// stretches as asked, or fewer: the shortest round length that does,
// and a whole number of buckets.
func StepFor(span time.Duration, bucket time.Duration, stretches int) time.Duration {
	wanted := span / time.Duration(max(1, stretches))
	for _, step := range niceSteps {
		if step >= wanted && step >= bucket && step%bucket == 0 {
			return step
		}
	}
	// Past a day, or with a bucket no round length divides: whole
	// buckets, as few as cover what was wanted.
	return max(bucket, (wanted+bucket-1)/bucket*bucket)
}

// Totals are each series' count from one time up to another, by name:
// what a graph's title adds up. Whole buckets are counted, those that
// hold from up to the one before to.
func (counts *Counts) Totals(from time.Time, to time.Time) map[string]float64 {
	counts.mutex.Lock()
	defer counts.mutex.Unlock()
	current := counts.number(counts.now())
	first := max(counts.number(from), current-counts.buckets+1)
	last := min(counts.number(to)-1, current)
	totals := make(map[string]float64, len(counts.series))
	for _, each := range counts.series {
		total := 0.0
		for number := first; number <= last; number++ {
			total += counts.value(each, number)
		}
		totals[each.name] = total
	}
	return totals
}
