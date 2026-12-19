package chart

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/wolfgarnet/pixframe/look"
)

func TestKinds(t *testing.T) {
	for _, kind := range Kinds() {
		parsed, err := ParseKind(kind.String())
		require.NoError(t, err)
		assert.Equal(t, kind, parsed)
	}
	parsed, err := ParseKind("  Stacked   Bars ")
	require.NoError(t, err)
	assert.Equal(t, StackedBars, parsed)
	_, err = ParseKind("radar")
	assert.ErrorContains(t, err, "not a chart")
	assert.True(t, Donut.Slices())
	assert.False(t, Bars.Slices())
}

func TestNice(t *testing.T) {
	tests := []struct {
		name      string
		low, high float64
		count     int
		want      Scale
		ticks     []float64
		labels    []string
	}{
		{"round already", 0, 100, 6, Scale{0, 100, 20}, []float64{0, 20, 40, 60, 80, 100}, []string{"0", "20", "40", "60", "80", "100"}},
		{"ragged ends", 3, 97, 6, Scale{0, 100, 20}, nil, nil},
		{"fifths", 0.1, 0.9, 6, Scale{0, 1, 0.2}, []float64{0, 0.2, 0.4, 0.6, 0.8, 1}, []string{"0", "0.2", "0.4", "0.6", "0.8", "1.0"}},
		{"negative", -42, 17, 5, Scale{-60, 20, 20}, []float64{-60, -40, -20, 0, 20}, []string{"-60", "-40", "-20", "0", "20"}},
		{"thousands", 0, 1_200_000, 5, Scale{0, 1_250_000, 250_000}, nil, []string{"0", "250k", "500k", "750k", "1000k", "1250k"}},
		{"millions", 0, 42_000_000, 5, Scale{0, 50_000_000, 10_000_000}, nil, []string{"0", "10M", "20M", "30M", "40M", "50M"}},
		{"under ten thousand in full", 0, 7_500, 4, Scale{0, 7_500, 2_500}, nil, []string{"0", "2500", "5000", "7500"}},
		{"not shortened to fractions", 0, 8_400, 5, Scale{0, 10_000, 2_500}, nil, []string{"0", "2500", "5000", "7500", "10000"}},
		{"thousands, not fractions of millions", 0, 12_000_000, 5, Scale{0, 12_500_000, 2_500_000}, nil, []string{"0", "2500k", "5000k", "7500k", "10000k", "12500k"}},
		{"quarters of one", 0, 1, 5, Scale{0, 1, 0.25}, nil, []string{"0", "0.25", "0.50", "0.75", "1.00"}},
		{"one value", 50, 50, 5, Scale{45, 55, 5}, nil, nil},
		{"zero alone", 0, 0, 5, Scale{-1, 1, 0.5}, nil, nil},
		{"backwards", 10, 0, 6, Scale{0, 10, 2}, nil, nil},
		{"no number", math.NaN(), 5, 5, Scale{0, 1, 0.2}, nil, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			scale := Nice(test.low, test.high, test.count)
			assert.InDelta(t, test.want.Low, scale.Low, 1e-9)
			assert.InDelta(t, test.want.High, scale.High, 1e-9)
			assert.InDelta(t, test.want.Step, scale.Step, 1e-9)
			if test.ticks != nil {
				assert.Equal(t, test.ticks, scale.Ticks())
			}
			if test.labels != nil {
				assert.Equal(t, test.labels, scale.Labels())
			}
		})
	}
}

func TestTicksAreRound(t *testing.T) {
	// 0.1 added up drifts to 0.30000000000000004; ticks mustn't.
	scale := Nice(0, 0.7, 8)
	for _, tick := range scale.Ticks() {
		assert.Equal(t, roundTo(tick, 1), tick)
	}
}

func TestWithZero(t *testing.T) {
	low, high := WithZero(20, 80)
	assert.Equal(t, []float64{0, 80}, []float64{low, high})
	low, high = WithZero(-5, -1)
	assert.Equal(t, []float64{-5, 0}, []float64{low, high})
}

func TestAt(t *testing.T) {
	scale := Scale{Low: 0, High: 100, Step: 20}
	assert.Equal(t, 10.0, scale.At(0, 10, 210))
	assert.Equal(t, 110.0, scale.At(50, 10, 210))
	// Upwards, as a Y axis: the low end at the bottom.
	assert.Equal(t, 200.0, scale.At(0, 200, 0))
	assert.Equal(t, 0.0, scale.At(100, 200, 0))
	assert.Equal(t, 5.0, Scale{Low: 3, High: 3}.At(3, 0, 10))
}

func TestFormatValue(t *testing.T) {
	tests := []struct {
		value float64
		want  string
	}{
		{0, "0"},
		{999, "999"},
		{1000, "1 000"},
		{1234567.5, "1 234 567.5"},
		{-12345.25, "-12 345.25"},
		{0.123456, "0.1235"},
	}
	for _, test := range tests {
		t.Run(test.want, func(t *testing.T) {
			assert.Equal(t, test.want, FormatValue(test.value))
		})
	}
}

func TestBands(t *testing.T) {
	bands := Bands(4, 0, 400, 0.2)
	require.Len(t, bands, 4)
	assert.InDelta(t, 10, bands[0].Start, 1e-9)
	assert.InDelta(t, 80, bands[0].Width, 1e-9)
	assert.InDelta(t, 50, bands[0].Middle(), 1e-9)
	assert.InDelta(t, 350, bands[3].Middle(), 1e-9)
	assert.Nil(t, Bands(0, 0, 400, 0.2))

	parts := bands[0].Split(3, 2)
	require.Len(t, parts, 3)
	assert.InDelta(t, 10, parts[0].Start, 1e-9)
	assert.InDelta(t, 76.0/3, parts[0].Width, 1e-9)
	last := parts[2]
	assert.InDelta(t, 90, last.Start+last.Width, 1e-9)
}

func TestEvery(t *testing.T) {
	tests := []struct {
		name        string
		count, fits int
		want        int
	}{
		{"all fit", 12, 12, 1},
		{"every other", 12, 6, 2},
		{"quarters", 24, 8, 3},
		{"half years", 36, 6, 6},
		{"years", 48, 4, 12},
		{"several years", 120, 4, 36},
		{"nothing fits", 5, 0, 6},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			assert.Equal(t, test.want, Every(test.count, test.fits))
		})
	}
}

func TestPeriodsAcrossZones(t *testing.T) {
	winter := time.FixedZone("CET", 3600)
	summer := time.FixedZone("CEST", 7200)
	chart := Chart{Kind: Bars, X: Times, Period: Month, Series: []Series{{Name: "Runs", Points: []Point{
		{Time: time.Date(2026, 1, 10, 8, 0, 0, 0, winter), Y: 1},
		{Time: time.Date(2026, 3, 30, 0, 30, 0, 0, summer), Y: 2},                    // still March by the calendar there
		{Time: time.Date(2026, 3, 2, 8, 0, 0, 0, time.FixedZone("CET", 3600)), Y: 4}, // CET again, another location
	}}}}
	labels, place := chart.categoriesOf()
	assert.Equal(t, []string{"2026-01", "2026-02", "2026-03"}, labels)
	for _, point := range chart.Series[0].Points {
		at, ok := place(point)
		require.True(t, ok, "%s falls in a period", point.Time)
		assert.Equal(t, labels[at], point.Time.Format("2006-01"))
	}
}

func TestPeriods(t *testing.T) {
	moment := time.Date(2026, time.November, 17, 13, 45, 0, 0, time.UTC)
	tests := []struct {
		period Period
		start  time.Time
		next   time.Time
		label  string
	}{
		{Day, time.Date(2026, 11, 17, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC), "2026-11-17"},
		{Week, time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC), "2026 W47"},
		{Month, time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), "2026-11"},
		{Quarter, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "2026 Q4"},
		{Year, time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "2026"},
	}
	for _, test := range tests {
		t.Run(test.period.String(), func(t *testing.T) {
			assert.Equal(t, test.start, test.period.Start(moment))
			assert.Equal(t, test.next, test.period.Next(moment))
			assert.Equal(t, test.label, test.period.Label(moment))
			parsed, err := ParsePeriod(test.period.String())
			require.NoError(t, err)
			assert.Equal(t, test.period, parsed)
		})
	}
	weeks := []struct {
		name   string
		moment time.Time
		start  time.Time
		label  string
	}{
		{"a Monday starts its week", time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), "2026 W47"},
		{"a Sunday ends it", time.Date(2026, 11, 22, 23, 59, 0, 0, time.UTC), time.Date(2026, 11, 16, 0, 0, 0, 0, time.UTC), "2026 W47"},
		{"a week across the new year is the year of its Thursday", time.Date(2027, 1, 2, 12, 0, 0, 0, time.UTC), time.Date(2026, 12, 28, 0, 0, 0, 0, time.UTC), "2026 W53"},
		{"a week starting in the old year can be the new year's first", time.Date(2025, 12, 31, 12, 0, 0, 0, time.UTC), time.Date(2025, 12, 29, 0, 0, 0, 0, time.UTC), "2026 W01"},
		{"in the moment's own location", time.Date(2026, 11, 16, 0, 30, 0, 0, time.FixedZone("CET", 3600)), time.Date(2026, 11, 16, 0, 0, 0, 0, time.FixedZone("CET", 3600)), "2026 W47"},
	}
	for _, test := range weeks {
		t.Run(test.name, func(t *testing.T) {
			assert.True(t, test.start.Equal(Week.Start(test.moment)), "start %s", Week.Start(test.moment))
			assert.Equal(t, test.label, Week.Label(Week.Start(test.moment)))
		})
	}

	_, err := ParsePeriod("fortnight")
	assert.ErrorContains(t, err, "not a period")

	first := time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC)
	last := time.Date(2026, 4, 2, 0, 0, 0, 0, time.UTC)
	starts := Month.Periods(first, last, 100)
	require.Len(t, starts, 4, "January to April, February with no data included")
	assert.Equal(t, time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC), starts[1])
	assert.Equal(t, starts, Month.Periods(last, first, 100))
	assert.Len(t, Day.Periods(first, last, 10), 10)
	assert.Len(t, Week.Periods(first, last, 100), 10, "weeks from 2026-01-31 (W05) to 2026-04-02 (W14)")
}

func TestSummarize(t *testing.T) {
	tests := []struct {
		name   string
		values []float64
		want   Summary
	}{
		{"one value", []float64{7}, Summary{Count: 1, Low: 7, Q1: 7, Median: 7, Q3: 7, High: 7, Mean: 7}},
		{"odd count", []float64{5, 1, 3, 2, 4}, Summary{Count: 5, Low: 1, Q1: 2, Median: 3, Q3: 4, High: 5, Mean: 3}},
		{"between values", []float64{1, 2, 3, 4}, Summary{Count: 4, Low: 1, Q1: 1.75, Median: 2.5, Q3: 3.25, High: 4, Mean: 2.5}},
		{"outliers", []float64{-50, 10, 11, 12, 13, 14, 100}, Summary{Count: 7, Low: 10, Q1: 10.5, Median: 12, Q3: 13.5, High: 14, Mean: 110.0 / 7, Outliers: []float64{-50, 100}}},
		{"no numbers skipped", []float64{math.NaN(), 2, math.Inf(1), 4}, Summary{Count: 2, Low: 2, Q1: 2.5, Median: 3, Q3: 3.5, High: 4, Mean: 3}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			summary, ok := Summarize(test.values)
			require.True(t, ok)
			assert.InDelta(t, test.want.Mean, summary.Mean, 1e-9)
			summary.Mean = test.want.Mean
			assert.Equal(t, test.want, summary)
		})
	}
	_, ok := Summarize([]float64{math.NaN()})
	assert.False(t, ok)

	summary, _ := Summarize([]float64{-50, 10, 11, 12, 13, 14, 100})
	low, high := summary.Reach()
	assert.Equal(t, []float64{-50, 100}, []float64{low, high})
}

type ownColours struct{ colours []color.Color }

func (theme ownColours) SeriesColours() []color.Color { return theme.colours }

func TestPalette(t *testing.T) {
	assert.Equal(t, lightSeries, DefaultPalette(look.Light.Background))
	assert.Equal(t, darkSeries, DefaultPalette(look.Dark.Background))
	assert.Equal(t, darkSeries, Palette(look.Dark, look.Dark.Background), "the framework's theme has none of its own")

	own := []color.Color{hex(0x112233)}
	assert.Equal(t, own, Palette(ownColours{own}, look.Dark.Background))
	assert.Equal(t, darkSeries, Palette(ownColours{}, look.Dark.Background), "an empty set falls back")

	palette := DefaultPalette(look.Light.Background)
	palette[0] = color.Black
	assert.NotEqual(t, color.Black, lightSeries[0], "a palette is a copy")

	assert.Equal(t, lightSeries[2], Colour(Series{}, 2, lightSeries))
	assert.Equal(t, color.White, Colour(Series{Colour: color.White}, 2, lightSeries))
	assert.NotNil(t, Colour(Series{}, 0, nil))
}

// The thresholds a palette's neighbours must clear, in OKLab ΔE ×100: far
// enough apart to read as two colours, and still apart under the commonest
// colour blindness.
const (
	seenApart      = 15.0
	colourBlindGap = 8.0
)

// Machado, Oliveira and Fernandes (2009) at full severity, on linear RGB.
var colourBlindness = map[string][3][3]float64{
	"protanopia": {
		{0.152286, 1.052583, -0.204868},
		{0.114503, 0.786281, 0.099216},
		{-0.003882, -0.048116, 1.051998},
	},
	"deuteranopia": {
		{0.367322, 0.860646, -0.227968},
		{0.280085, 0.672501, 0.047413},
		{-0.011820, 0.042940, 0.968881},
	},
}

func TestPaletteNeighboursApart(t *testing.T) {
	sets := map[string][]color.Color{"light": lightSeries, "dark": darkSeries}
	for name, set := range sets {
		t.Run(name, func(t *testing.T) {
			require.Len(t, set, Slots)
			for index := 1; index < len(set); index++ {
				first, second := set[index-1], set[index]
				assert.GreaterOrEqual(t, look.Difference(first, second), seenApart, "slots %d and %d", index, index+1)
				for blindness, matrix := range colourBlindness {
					seen := look.Difference(simulate(first, matrix), simulate(second, matrix))
					assert.GreaterOrEqual(t, seen, colourBlindGap, "slots %d and %d under %s", index, index+1, blindness)
				}
			}
		})
	}
}

// simulate is a colour as an eye with a colour blindness sees it.
func simulate(colour color.Color, matrix [3][3]float64) color.Color {
	value := color.NRGBAModel.Convert(colour).(color.NRGBA)
	linear := [3]float64{toLinear(value.R), toLinear(value.G), toLinear(value.B)}
	var seen [3]uint8
	for row := range 3 {
		mixed := matrix[row][0]*linear[0] + matrix[row][1]*linear[1] + matrix[row][2]*linear[2]
		seen[row] = fromLinear(max(0, min(1, mixed)))
	}
	return color.NRGBA{seen[0], seen[1], seen[2], 0xff}
}

func toLinear(channel uint8) float64 {
	value := float64(channel) / 255
	if value <= 0.04045 {
		return value / 12.92
	}
	return math.Pow((value+0.055)/1.055, 2.4)
}

func fromLinear(value float64) uint8 {
	if value <= 0.0031308 {
		value *= 12.92
	} else {
		value = 1.055*math.Pow(value, 1/2.4) - 0.055
	}
	return uint8(math.Round(value * 255))
}
