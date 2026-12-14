package live

import (
	"image/color"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// clock is a time that tests move on by hand.
type clock struct {
	mutex sync.Mutex
	at    time.Time
}

func (fake *clock) now() time.Time {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.at
}

func (fake *clock) move(by time.Duration) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.at = fake.at.Add(by)
}

var noon = time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

// testCounts are counts by the second, kept for a minute, on a clock at
// noon.
func testCounts() (*Counts, *clock) {
	fake := &clock{at: noon}
	return NewCounts(CountsOptions{Bucket: time.Second, Keep: time.Minute, Now: fake.now}), fake
}

func TestDefaults(t *testing.T) {
	counts := NewCounts(CountsOptions{})
	assert.Equal(t, time.Second, counts.Bucket())
	assert.Equal(t, time.Hour, counts.Keep())
	assert.WithinDuration(t, time.Now(), counts.Now(), time.Minute)
}

func TestRecordCountsByBucket(t *testing.T) {
	counts, _ := testCounts()
	counts.Record("errors", noon)
	counts.Record("errors", noon.Add(300*time.Millisecond))
	counts.RecordN("errors", noon.Add(-time.Second), 2.5)
	counts.Record("errors", noon.Add(-time.Minute)) // too old: dropped
	counts.Record("errors", noon.Add(time.Hour))    // ahead: counts now

	got := counts.Stretches(noon, 3*time.Second, time.Second)
	assert.Equal(t, noon.Add(-2*time.Second), got.Start)
	assert.Equal(t, 3, got.Count)
	assert.True(t, got.Filling)
	require.Len(t, got.Series, 1)
	assert.Equal(t, []float64{0, 2.5, 3}, got.Series[0].Values)
	assert.InDelta(t, 5.5, got.Series[0].Total, 1e-9)
}

func TestTheRingForgetsWhatIsTooOld(t *testing.T) {
	counts, fake := testCounts()
	counts.Record("errors", noon)
	fake.move(59 * time.Second)
	assert.InDelta(t, 1, counts.Stretches(fake.now(), time.Minute, time.Minute).Series[0].Total, 1e-9, "still kept")

	fake.move(time.Second)
	assert.Zero(t, counts.Stretches(fake.now(), 2*time.Minute, time.Minute).Series[0].Total, "past Keep, though its place is not yet reused")

	// The same place in the ring, a turn later: the old count is not
	// added to the new.
	counts.Record("errors", fake.now())
	got := counts.Stretches(fake.now(), time.Second, time.Second)
	assert.Equal(t, []float64{1}, got.Series[0].Values)
}

func TestStretchesLineUpWithTheClock(t *testing.T) {
	counts, _ := testCounts()
	for second := range 20 { // 11:59:40 to 11:59:59
		counts.Record("hits", noon.Add(time.Duration(second-20)*time.Second))
	}
	got := counts.Stretches(noon.Add(5*time.Second), 30*time.Second, 10*time.Second)
	assert.Equal(t, noon.Add(-20*time.Second), got.Start, "11:59:40, 11:59:50 and 12:00:00")
	assert.Equal(t, 10*time.Second, got.Step)
	assert.Equal(t, []float64{10, 10, 0}, got.Series[0].Values)
	assert.True(t, got.Filling)
	assert.Equal(t, noon.Add(10*time.Second), got.End())

	past := counts.Stretches(noon.Add(-20*time.Second), 20*time.Second, 10*time.Second)
	assert.False(t, past.Filling, "looking back, every stretch is done")
}

func TestAStepIsWholeBuckets(t *testing.T) {
	counts := NewCounts(CountsOptions{Bucket: 10 * time.Second, Now: func() time.Time { return noon }})
	assert.Equal(t, 10*time.Second, counts.Stretches(noon, time.Minute, time.Second).Step)
	assert.Equal(t, 20*time.Second, counts.Stretches(noon, time.Minute, 15*time.Second).Step)
}

func TestSeriesOrder(t *testing.T) {
	counts, _ := testCounts()
	counts.Record("info", noon)
	counts.Record("warnings", noon)
	counts.Declare("errors", color.White)
	counts.Declare("warnings", nil)
	counts.Declare("errors", color.Black)
	assert.Equal(t, []string{"errors", "warnings", "info"}, counts.Names())
	got := counts.Stretches(noon, time.Second, time.Second)
	assert.Equal(t, color.Black, got.Series[0].Colour, "declared again: its colour changes, its place does not")
	assert.Equal(t, []float64{0}, got.Series[0].Values, "declared before any event")
}

func TestStepFor(t *testing.T) {
	for _, test := range []struct {
		span   time.Duration
		bucket time.Duration
		want   time.Duration
	}{
		{time.Hour, time.Second, 30 * time.Second},
		{5 * time.Minute, time.Second, 5 * time.Second},
		{6 * time.Hour, time.Second, 5 * time.Minute},
		{time.Minute, time.Second, time.Second},
		{time.Minute, 10 * time.Second, 10 * time.Second},
		{time.Hour, 7 * time.Second, 35 * time.Second},
		{1000 * time.Hour, time.Second, 12 * time.Hour},
		{2000 * time.Hour, time.Second, 24 * time.Hour},
		{10000 * time.Hour, time.Second, 10000 * time.Hour / 120},
	} {
		t.Run(test.span.String()+" by "+test.bucket.String(), func(t *testing.T) {
			assert.Equal(t, test.want, StepFor(test.span, test.bucket, 120))
		})
	}
}

func TestBeforeTheEpoch(t *testing.T) {
	assert.Equal(t, int64(-1), floorDivide(-1, 10))
	assert.Equal(t, int64(-1), floorDivide(-10, 10))
	assert.Equal(t, int64(0), floorDivide(9, 10))
	old := time.Date(1960, 1, 1, 0, 0, 0, 500, time.UTC)
	counts := NewCounts(CountsOptions{Now: func() time.Time { return old }})
	counts.Record("old", old)
	assert.Equal(t, []float64{1}, counts.Stretches(old, time.Second, time.Second).Series[0].Values)
}

// Many goroutines record while the graph reads; run with -race.
func TestRecordFromManyGoroutines(t *testing.T) {
	counts, fake := testCounts()
	var group sync.WaitGroup
	for worker := range 8 {
		group.Add(1)
		go func() {
			defer group.Done()
			for range 1000 {
				counts.Record([]string{"a", "b"}[worker%2], fake.now())
			}
		}()
	}
	group.Add(1)
	go func() {
		defer group.Done()
		for range 100 {
			counts.Stretches(fake.now(), time.Minute, 10*time.Second)
			counts.Names()
		}
	}()
	group.Wait()
	got := counts.Stretches(noon, time.Second, time.Second)
	require.Len(t, got.Series, 2)
	assert.InDelta(t, 8000, got.Series[0].Total+got.Series[1].Total, 1e-9)
}

func TestTotals(t *testing.T) {
	counts, fake := testCounts()
	counts.Record("errors", noon.Add(-30*time.Second))
	counts.Record("errors", noon.Add(-5*time.Second))
	counts.RecordN("info", noon, 3)
	fake.move(time.Second)
	assert.Equal(t, map[string]float64{"errors": 2, "info": 3}, counts.Totals(noon.Add(-time.Minute), fake.now().Add(time.Second)))
	assert.Equal(t, map[string]float64{"errors": 1, "info": 3}, counts.Totals(noon.Add(-10*time.Second), fake.now()), "to is not counted")
	assert.Equal(t, map[string]float64{"errors": 1, "info": 0}, counts.Totals(noon.Add(-10*time.Second), noon))
}
