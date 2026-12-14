// Package live graphs events as they happen: time along the bottom,
// moving with the clock, and how many events fell in each stretch of it up
// the side. The app records events into Counts from any goroutine; the
// framework keeps their history and shows it.
package live

import (
	"image/color"
	"slices"
	"sync"
	"time"
)

// CountsOptions say how finely events are counted and for how long.
type CountsOptions struct {
	// Bucket is the finest stretch of time counted; one second when
	// zero. A graph shows whole buckets, so it is the finest a graph
	// can zoom to.
	Bucket time.Duration
	// Keep is how far back history goes; an hour when zero. Memory is
	// Keep / Bucket numbers a series.
	Keep time.Duration
	// Now is the clock, for tests; time.Now when nil.
	Now func() time.Time
}

// Counts are events counted by series into buckets of time. Recording is
// safe from any goroutine: it is the one thing in the framework that is,
// so background work can count without a channel and a poll.
type Counts struct {
	mutex   sync.Mutex
	bucket  time.Duration
	buckets int64
	now     func() time.Time
	series  []*series
	byName  map[string]*series
}

// series is one series' buckets, kept in a ring: a bucket's place is its
// number modulo the ring's length, and numbers says which bucket each
// place holds, so a place left from an earlier turn reads as empty and
// nothing needs clearing as time goes on.
type series struct {
	name     string
	colour   color.Color
	declared bool
	values   []float64
	numbers  []int64
}

// NewCounts makes counts with no events.
func NewCounts(options CountsOptions) *Counts {
	if options.Bucket <= 0 {
		options.Bucket = time.Second
	}
	if options.Keep <= 0 {
		options.Keep = time.Hour
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	return &Counts{
		bucket:  options.Bucket,
		buckets: max(1, int64((options.Keep+options.Bucket-1)/options.Bucket)),
		now:     options.Now,
		byName:  map[string]*series{},
	}
}

// Bucket is the finest stretch of time counted.
func (counts *Counts) Bucket() time.Duration { return counts.bucket }

// Keep is how far back history goes, in whole buckets.
func (counts *Counts) Keep() time.Duration { return time.Duration(counts.buckets) * counts.bucket }

// Now is the time on the counts' clock.
func (counts *Counts) Now() time.Time { return counts.now() }

// Record counts one event in a series at a time.
func (counts *Counts) Record(name string, at time.Time) { counts.RecordN(name, at, 1) }

// RecordN counts an amount in a series at a time, as bytes sent. An event
// older than Keep is dropped; one in the future, from a clock ahead of
// ours, counts now.
func (counts *Counts) RecordN(name string, at time.Time, amount float64) {
	counts.mutex.Lock()
	defer counts.mutex.Unlock()
	current := counts.number(counts.now())
	number := min(counts.number(at), current)
	if number <= current-counts.buckets {
		return
	}
	target := counts.seriesOf(name)
	place := counts.place(number)
	if target.numbers[place] != number {
		target.numbers[place], target.values[place] = number, 0
	}
	target.values[place] += amount
}

// Declare puts a series before those only recorded, in the order
// declared, with its own colour; nil keeps its slot's colour. A series
// can be declared before any event, so it shows in the legend at once.
func (counts *Counts) Declare(name string, colour color.Color) {
	counts.mutex.Lock()
	defer counts.mutex.Unlock()
	target := counts.seriesOf(name)
	target.colour = colour
	if target.declared {
		return
	}
	target.declared = true
	// Declared series go first, in the order declared.
	index := slices.Index(counts.series, target)
	counts.series = slices.Delete(counts.series, index, index+1)
	at := slices.IndexFunc(counts.series, func(other *series) bool { return !other.declared })
	if at < 0 {
		at = len(counts.series)
	}
	counts.series = slices.Insert(counts.series, at, target)
}

// Names are the series' names, declared ones first.
func (counts *Counts) Names() []string {
	counts.mutex.Lock()
	defer counts.mutex.Unlock()
	names := make([]string, len(counts.series))
	for index, each := range counts.series {
		names[index] = each.name
	}
	return names
}

// seriesOf is a series by name, made when new. The mutex is held.
func (counts *Counts) seriesOf(name string) *series {
	if found, ok := counts.byName[name]; ok {
		return found
	}
	made := &series{name: name, values: make([]float64, counts.buckets), numbers: make([]int64, counts.buckets)}
	for place := range made.numbers {
		// No bucket has this number, so every place reads as empty.
		made.numbers[place] = emptyBucket
	}
	counts.byName[name] = made
	counts.series = append(counts.series, made)
	return made
}

// emptyBucket marks a place that holds no bucket yet.
const emptyBucket = -1 << 63

// number is the bucket that holds a moment: buckets are counted from the
// Unix epoch, so they line up with the wall clock.
func (counts *Counts) number(at time.Time) int64 {
	return floorDivide(at.UnixNano(), int64(counts.bucket))
}

// place is where a bucket is kept in the ring.
func (counts *Counts) place(number int64) int64 {
	place := number % counts.buckets
	if place < 0 {
		place += counts.buckets
	}
	return place
}

// value is a series' count in a bucket, zero when not kept.
func (counts *Counts) value(target *series, number int64) float64 {
	place := counts.place(number)
	if target.numbers[place] != number {
		return 0
	}
	return target.values[place]
}

// floorDivide divides, rounding down, so times before 1970 fall in the
// bucket before, not after.
func floorDivide(value int64, by int64) int64 {
	quotient := value / by
	if value%by != 0 && (value < 0) != (by < 0) {
		quotient--
	}
	return quotient
}
