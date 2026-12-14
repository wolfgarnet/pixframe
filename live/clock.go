package live

import (
	"fmt"
	"time"
)

// clockTick is a tick on the time axis: when, and how it is written.
type clockTick struct {
	at   time.Time
	text string
}

// clockTicks are the ticks from one time to another at round times of
// the clock where they are, the closest together that still leave room
// between labels: fits says how many labels of a step's kind fit.
func clockTicks(from time.Time, to time.Time, fits func(step time.Duration) int) []clockTick {
	span := to.Sub(from)
	if span <= 0 {
		return nil
	}
	step := niceSteps[len(niceSteps)-1]
	for _, candidate := range niceSteps {
		if int(span/candidate) <= fits(candidate) {
			step = candidate
			break
		}
	}
	var ticks []clockTick
	for at := roundUp(from, step); !at.After(to); at = at.Add(step) {
		ticks = append(ticks, clockTick{at: at, text: clockLabel(at, step)})
	}
	return ticks
}

// roundUp is the first time at or after a moment that is a whole number
// of steps into the day where it is, so ticks of three hours fall on 03:00
// and 06:00 in any zone. A day is from midnight.
func roundUp(moment time.Time, step time.Duration) time.Time {
	year, month, day := moment.Date()
	midnight := time.Date(year, month, day, 0, 0, 0, 0, moment.Location())
	into := moment.Sub(midnight)
	steps := (into + step - 1) / step
	return midnight.Add(steps * step)
}

// clockLabel writes a tick: the day at midnight, else the time, with
// seconds when the ticks are less than a minute apart.
func clockLabel(at time.Time, step time.Duration) string {
	if at.Hour() == 0 && at.Minute() == 0 && at.Second() == 0 {
		return at.Format("Jan 2")
	}
	if step < time.Minute {
		return at.Format("15:04:05")
	}
	return at.Format("15:04")
}

// clockSample is the widest a tick's label is written, for its kind of
// step, to measure how many fit.
func clockSample(step time.Duration) string {
	if step < time.Minute {
		return "00:00:00"
	}
	return "00:00"
}

// lengthWords says a length of time in words: "hour" for one, as in "the
// last hour" and "per hour", else "5 minutes" or "90 seconds", in the
// largest unit it is a whole number of.
func lengthWords(length time.Duration) string {
	units := []struct {
		size time.Duration
		name string
	}{{24 * time.Hour, "day"}, {time.Hour, "hour"}, {time.Minute, "minute"}, {time.Second, "second"}}
	for _, unit := range units {
		if length >= unit.size && length%unit.size == 0 {
			count := length / unit.size
			if count == 1 {
				return unit.name
			}
			return fmt.Sprintf("%d %ss", count, unit.name)
		}
	}
	return length.String()
}

// spanWords says a span in words, rounded when it is not a whole number
// of a unit, as one zoomed by the wheel is: "8 minutes" for 8m20s. To
// seconds under two minutes, minutes under two hours, hours under two
// days, else days.
func spanWords(span time.Duration) string {
	unit := 24 * time.Hour
	switch {
	case span < 2*time.Minute:
		unit = time.Second
	case span < 2*time.Hour:
		unit = time.Minute
	case span < 48*time.Hour:
		unit = time.Hour
	}
	return lengthWords(max(unit, span.Round(unit)))
}
