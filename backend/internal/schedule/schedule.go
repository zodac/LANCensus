// Package schedule works out when to scan, from a length of time or a cron schedule.
package schedule

import (
	"errors"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/robfig/cron/v3"
)

const (
	shortest = time.Second
	longest  = 24 * time.Hour // a cron schedule can wait for longer
	slack    = 10 * time.Second

	firstLookBack = time.Hour
	lastLookBack  = 5 * 365 * 24 * time.Hour

	timesCompared = 10 // of a cron schedule, for its interval
)

// Four digits, so that no length overflows.
var lengthOfTime = regexp.MustCompile(`^(\d{1,4})([smhd])$`)

var errInvalid = errors.New("must be a time from 1s to 24h, such as 30s, 2m or 1h, or a cron schedule, such as @hourly or */15 * * * *")

// Schedule tells when to scan. Parse makes one.
type Schedule struct {
	every time.Duration // 0: at the times in cron
	cron  cron.Schedule
	text  string // what cron was read from
}

// Length reads a time such as 30s, 5m, 12h or 7d.
func Length(text string) (time.Duration, bool) {
	units := map[string]time.Duration{"s": time.Second, "m": time.Minute, "h": time.Hour, "d": 24 * time.Hour}
	parts := lengthOfTime.FindStringSubmatch(text)
	if parts == nil {
		return 0, false
	}
	count, err := strconv.Atoi(parts[1])
	return time.Duration(count) * units[parts[2]], err == nil
}

// Every returns a schedule that waits this long after each scan.
func Every(wait time.Duration) Schedule {
	return Schedule{every: wait}
}

// Parse reads a length of time or a cron schedule.
func Parse(text string) (Schedule, error) {
	if wait, ok := Length(text); ok {
		if wait < shortest || wait > longest {
			return Schedule{}, errInvalid
		}
		return Every(wait), nil
	}
	// The library's own forms: a length of time has one form here, and the time zone is a setting
	if strings.HasPrefix(text, "@every") || strings.Contains(text, "=") {
		return Schedule{}, errInvalid
	}
	parsed, err := cron.ParseStandard(text)
	if err != nil {
		return Schedule{}, errInvalid
	}
	if parsed.Next(time.Now()).IsZero() {
		return Schedule{}, errors.New("is a cron schedule that never comes, such as 30 February")
	}
	return Schedule{cron: parsed, text: text}, nil
}

// String returns the schedule as SCAN_INTERVAL has it. A length of time is in its largest whole unit, so 60s is 1m.
func (s Schedule) String() string {
	switch {
	case s.cron != nil:
		return s.text
	case s.every%time.Hour == 0:
		return strconv.Itoa(int(s.every/time.Hour)) + "h"
	case s.every%time.Minute == 0:
		return strconv.Itoa(int(s.every/time.Minute)) + "m"
	default:
		return strconv.Itoa(int(s.every/time.Second)) + "s"
	}
}

// Next returns when to scan after a scan that ended now.
func (s Schedule) Next(now time.Time) time.Time {
	if s.cron == nil {
		return now.Add(s.every)
	}
	next := s.cron.Next(now)
	if next.IsZero() { // nothing within the five years that the library looks ahead
		return now.Add(lastLookBack)
	}
	return next
}

// Interval returns the usual time between two scans. For a cron schedule it is the shortest of the next few, so that a planned pause, such
// as a night, doesn't count.
func (s Schedule) Interval(now time.Time) time.Duration {
	if s.cron == nil {
		return s.every
	}
	interval, at := lastLookBack, s.cron.Next(now)
	for range timesCompared {
		next := s.cron.Next(at)
		if at.IsZero() || next.IsZero() {
			break
		}
		interval, at = min(interval, next.Sub(at)), next
	}
	return interval
}

// Grace returns the longest gap before now that still counts as scanning without a break, when this many scans may be missed
// and a round of them takes this long. An ordinary delay is never taken for a gap.
func (s Schedule) Grace(now time.Time, missed int, round time.Duration) time.Duration {
	if s.cron == nil {
		cycle := s.every + round
		return time.Duration(missed)*cycle + cycle/2 + slack
	}
	// The times can be unevenly spaced, as with office hours only, so count back over the real ones
	return now.Sub(s.before(now, missed+1)) + time.Duration(missed+1)*round + slack
}

// before returns the start of the last count scheduled times up to now. The library only looks forward, so this starts
// further and further back until there are enough.
func (s Schedule) before(now time.Time, count int) time.Time {
	for back := firstLookBack; back < lastLookBack; back *= 2 {
		latest := make([]time.Time, count) // a ring
		found := 0
		for at := s.cron.Next(now.Add(-back)); !at.IsZero() && !at.After(now); at = s.cron.Next(at) {
			latest[found%count] = at
			found++
		}
		if found >= count {
			return latest[found%count]
		}
	}
	return now.Add(-lastLookBack)
}
