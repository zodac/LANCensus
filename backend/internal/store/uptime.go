package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

const day = 24 * time.Hour

// uptimeDays are the periods that have a percentage. The timeline covers the last, which is the longest.
var uptimeDays = [...]int{1, 7, 30, 90}

// Uptime is how much of the time a device was online.
type Uptime struct {
	Percentages []Percentage `json:"percentages"`
	Timeline    []Period     `json:"timeline"` // in order, for the longest percentage. Unknown time is left out
	Failures    []Failure    `json:"failures"` // in order, for the same time. They can overlap the timeline, which then counts
}

// Failure is a time during which scans failed, from the first to the last. The two are the same if it was only one.
type Failure struct {
	From  time.Time `json:"from"`
	Until time.Time `json:"until"`
}

// failed joins the MACs m with the failures f of the targets that have seen them. It must differ from every other alias.
const failed = `
	JOIN mac_address a ON a.mac = m.mac JOIN failure f ON f.target IN (a.target, regexp_replace(a.target, ':[^:]*$', ''), '')`

// Percentage is the share of the scanned time that a device was online, over the last days.
type Percentage struct {
	Days    int      `json:"days"`
	Percent *float64 `json:"percent"` // null: there was no scan in that time
}

// Period is a time during which a device was either online or offline.
type Period struct {
	Status Status    `json:"status"`
	From   time.Time `json:"from"`
	Until  time.Time `json:"until"`
}

// Uptime returns a device's uptime. One with several MACs is online while any of them is. A target that is being scanned counts as
// covered up to now, and not only up to its last scan. An answer counts until the next scan was due, as a scan only sees a moment: one that
// went offline was online for some time after its last answer, and before its first.
func (s *Store) Uptime(ctx context.Context, id int64, now time.Time, rules Rules) (Uptime, error) {
	rows, err := s.pool.Query(ctx, `
		WITH mac AS (
			SELECT mac, tracked_from FROM device_mac WHERE device_id = $1 AND tracked_from <= $2
		), covered AS (
			SELECT range_agg(tstzrange($4, $2) * tstzrange(m.tracked_from, NULL)
				* tstzrange(c.covered_from, CASE WHEN c.covered_until >= $3 THEN $2 ELSE c.covered_until END)) AS times
			FROM mac m JOIN mac_address a ON a.mac = m.mac JOIN coverage c ON c.target = a.target
			WHERE c.covered_from <= $2
		), online AS (
			SELECT covered.times * coalesce((
				SELECT range_agg(tstzrange(p.online_from, coalesce(p.online_until + $5::interval, $2)))
				FROM mac m JOIN presence p ON p.mac = m.mac WHERE p.online_from <= $2), '{}') AS times
			FROM covered
		)
		SELECT 'online', lower(t), upper(t) FROM online, unnest(online.times) t
		UNION ALL
		SELECT 'offline', lower(t), upper(t) FROM covered, online, unnest(covered.times - online.times) t
		ORDER BY 2`, id, now, now.Add(-rules.Grace), now.Add(-time.Duration(uptimeDays[len(uptimeDays)-1])*day), rules.Interval)
	if err != nil {
		return Uptime{}, fmt.Errorf("read the uptime: %w", err)
	}
	timeline, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Period])
	if err != nil {
		return Uptime{}, fmt.Errorf("read the uptime: %w", err)
	}
	failures, err := s.failures(ctx, id, now, rules)
	if err != nil {
		return Uptime{}, err
	}
	u := Uptime{Timeline: timeline, Failures: failures}
	for _, days := range uptimeDays {
		u.Percentages = append(u.Percentages, Percentage{days, percentOnline(timeline, now.Add(-time.Duration(days)*day))})
	}
	return u, nil
}

// failures returns when the scans of a device's targets failed. One that still fails goes on up to now.
func (s *Store) failures(ctx context.Context, id int64, now time.Time, rules Rules) ([]Failure, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT lower(t), upper(t) FROM (
			SELECT range_agg(tstzrange(began, ended, '[]')) AS times FROM (
				SELECT greatest(f.failed_from, m.tracked_from, $4) AS began, CASE WHEN f.failed_until >= $3 THEN $2 ELSE f.failed_until END AS ended
				FROM device_mac m`+failed+` WHERE m.device_id = $1 AND m.tracked_from IS NOT NULL) one
			WHERE began <= ended) every, unnest(every.times) t
		ORDER BY 1`, id, now, now.Add(-rules.Grace), now.Add(-time.Duration(uptimeDays[len(uptimeDays)-1])*day))
	if err != nil {
		return nil, fmt.Errorf("read the failed scans: %w", err)
	}
	failures, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Failure])
	if err != nil {
		return nil, fmt.Errorf("read the failed scans: %w", err)
	}
	return failures, nil
}

const (
	hoursShown = 24

	// shortestGap is how long a device must be offline in an hour to spoil it. Two targets are never scanned at the same moment, and
	// a gap can reach a few seconds into the next hour.
	shortestGap = time.Minute
)

// lastHours holds the hours of the last day for each device that has any presence, coverage or failure in them.
type lastHours map[int64][]Status

func (h lastHours) of(id int64) []Status {
	if h[id] == nil {
		h[id] = slices.Repeat([]Status{Unknown}, hoursShown)
	}
	return h[id]
}

// wholeHour returns when the current hour began, on the clock of the time's own zone, which can be half an hour off UTC's.
func wholeHour(now time.Time) time.Time {
	return now.Add(-time.Duration(now.Minute())*time.Minute - time.Duration(now.Second())*time.Second - time.Duration(now.Nanosecond()))
}

// readHours tells for each of the last whole hours whether a device was online, even for a single scan, and whether it was also offline for
// a part of it, or whether scans failed in an hour of which nothing else is known. An answer counts as long as in Uptime. Nil reads all devices.
func readHours(ctx context.Context, tx pgx.Tx, id *int64, now time.Time, rules Rules) (lastHours, error) {
	start := wholeHour(now).Add(-hoursShown * time.Hour) // the current hour is still being scanned, so it isn't shown
	// The offline rows are all the time that was scanned, which presence then overrules
	rows, err := tx.Query(ctx, `
		SELECT m.device_id, 'offline', greatest(c.covered_from, m.tracked_from), CASE WHEN c.covered_until >= $3 THEN $2 ELSE c.covered_until END
		FROM device_mac m JOIN mac_address a ON a.mac = m.mac JOIN coverage c ON c.target = a.target
		WHERE ($1::bigint IS NULL OR m.device_id = $1) AND c.covered_until > $4 AND m.tracked_from IS NOT NULL
		UNION ALL
		SELECT m.device_id, 'online', p.online_from, coalesce(p.online_until, CASE WHEN EXISTS (
			SELECT FROM mac_address a JOIN coverage c ON c.target = a.target WHERE a.mac = m.mac AND c.covered_until >= $3)
			THEN $2 ELSE m.last_seen END, p.online_from)
		FROM device_mac m JOIN presence p ON p.mac = m.mac
		WHERE ($1::bigint IS NULL OR m.device_id = $1) AND (p.online_until IS NULL OR p.online_until >= $5)
		UNION ALL
		SELECT m.device_id, 'failed', greatest(f.failed_from, m.tracked_from), CASE WHEN f.failed_until >= $3 THEN $2 ELSE f.failed_until END
		FROM device_mac m`+failed+`
		WHERE ($1::bigint IS NULL OR m.device_id = $1) AND f.failed_until >= $4 AND m.tracked_from IS NOT NULL`,
		id, now, now.Add(-rules.Grace), start, start.Add(-rules.Interval))
	if err != nil {
		return nil, err
	}
	coverage, scanned, online, failures := map[int64][]Period{}, map[int64][]Period{}, map[int64][]Period{}, map[int64][]Period{}
	var (
		deviceID int64
		p        Period
	)
	if _, err = pgx.ForEachRow(rows, []any{&deviceID, &p.Status, &p.From, &p.Until}, func() error {
		if p.Until.Before(p.From) {
			return nil
		}
		if p.Status == Failed {
			failures[deviceID] = append(failures[deviceID], p)
			return nil
		}
		// It was scanned whenever it was online, too
		scanned[deviceID] = append(scanned[deviceID], p)
		if p.Status == Online {
			online[deviceID] = append(online[deviceID], p)
		} else {
			coverage[deviceID] = append(coverage[deviceID], p)
		}
		return nil
	}); err != nil {
		return nil, err
	}
	for id := range online {
		online[id] = append(online[id], credits(online[id], coverage[id], rules.Interval)...)
	}
	hours := lastHours{}
	for id := range failures {
		fillHours(hours.of(id), scanned[id], online[id], failures[id], start)
	}
	for id := range scanned {
		fillHours(hours.of(id), scanned[id], online[id], failures[id], start)
	}
	return hours, nil
}

// credits returns the time after each online period that also counts as online: up to the interval, but only while it was scanned.
func credits(online, scanned []Period, interval time.Duration) []Period {
	var after []Period
	for _, p := range online {
		for _, s := range scanned {
			from, until := p.Until, p.Until.Add(interval)
			if s.From.After(from) {
				from = s.From
			}
			if s.Until.Before(until) {
				until = s.Until
			}
			if until.After(from) {
				// Its very end isn't in it, or one that ends on the hour would count for the next hour too
				after = append(after, Period{Online, from, until.Add(-time.Nanosecond)})
			}
		}
	}
	return after
}

// fillHours sets the status of each hour from the start on. The periods can be in any order and overlap, as those of several MACs do.
func fillHours(hours []Status, scanned, online, failures []Period, start time.Time) {
	byStart := func(a, b Period) int { return a.From.Compare(b.From) }
	slices.SortFunc(scanned, byStart)
	slices.SortFunc(online, byStart)
	for i := range hours {
		from := start.Add(time.Duration(i) * time.Hour)
		until := from.Add(time.Hour)
		touches := func(p Period) bool { return !p.Until.Before(from) && p.From.Before(until) }
		switch {
		case !slices.ContainsFunc(scanned, touches):
			if slices.ContainsFunc(failures, touches) {
				hours[i] = Failed
			}
		case !slices.ContainsFunc(online, touches):
			hours[i] = Offline
		case covered(scanned, from, until)-covered(online, from, until) >= shortestGap:
			hours[i] = Partial
		default:
			hours[i] = Online
		}
	}
}

// covered returns how much of a time is in at least one of the periods, which are in the order of their starts.
func covered(periods []Period, from, until time.Time) time.Duration {
	var total time.Duration
	for _, p := range periods {
		if p.From.After(from) {
			from = p.From
		}
		end := p.Until
		if end.After(until) {
			end = until
		}
		if end.After(from) {
			total += end.Sub(from)
			from = end
		}
	}
	return total
}

func percentOnline(timeline []Period, since time.Time) *float64 {
	var online, covered time.Duration
	for _, p := range timeline {
		from := p.From
		if from.Before(since) {
			from = since
		}
		length := max(p.Until.Sub(from), 0)
		covered += length
		if p.Status == Online {
			online += length
		}
	}
	if covered == 0 {
		return nil
	}
	return new(100 * (online.Seconds() / covered.Seconds())) // in this order, as it gives exactly 100
}

// Prune deletes the presence, coverage and failures from before a time. Coverage that goes on after it is cut there: where presence is
// gone, coverage would make a device look offline. Only the scan loop may call it, as that also extends the coverage.
func (s *Store) Prune(ctx context.Context, before time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, sql := range []string{
			"DELETE FROM presence WHERE online_until < $1",
			"DELETE FROM coverage WHERE covered_until < $1",
			"UPDATE coverage SET covered_from = $1 WHERE covered_from < $1",
			"DELETE FROM failure WHERE failed_until < $1",
		} {
			if _, err := tx.Exec(ctx, sql, before); err != nil {
				return fmt.Errorf("delete old uptime data: %w", err)
			}
		}
		return nil
	})
}
