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
}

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
// covered up to now, and not only up to its last scan.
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
				SELECT range_agg(tstzrange(p.online_from, coalesce(p.online_until, $2)))
				FROM mac m JOIN presence p ON p.mac = m.mac WHERE p.online_from <= $2), '{}') AS times
			FROM covered
		)
		SELECT 'online', lower(t), upper(t) FROM online, unnest(online.times) t
		UNION ALL
		SELECT 'offline', lower(t), upper(t) FROM covered, online, unnest(covered.times - online.times) t
		ORDER BY 2`, id, now, now.Add(-rules.Grace), now.Add(-time.Duration(uptimeDays[len(uptimeDays)-1])*day))
	if err != nil {
		return Uptime{}, fmt.Errorf("read the uptime: %w", err)
	}
	timeline, err := pgx.CollectRows(rows, pgx.RowToStructByPos[Period])
	if err != nil {
		return Uptime{}, fmt.Errorf("read the uptime: %w", err)
	}
	u := Uptime{Timeline: timeline}
	for _, days := range uptimeDays {
		u.Percentages = append(u.Percentages, Percentage{days, percentOnline(timeline, now.Add(-time.Duration(days)*day))})
	}
	return u, nil
}

const hoursShown = 24

// lastHours holds the hours of the last day for each device that has any presence or coverage in them.
type lastHours map[int64][]Status

func (h lastHours) of(id int64) []Status {
	if h[id] == nil {
		h[id] = slices.Repeat([]Status{Unknown}, hoursShown)
	}
	return h[id]
}

// readHours tells for each of the last hours whether a device was online at least once, even for a single scan. Nil reads all devices.
func readHours(ctx context.Context, tx pgx.Tx, id *int64, now, limit time.Time) (lastHours, error) {
	start := now.Add(-hoursShown * time.Hour)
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
		WHERE ($1::bigint IS NULL OR m.device_id = $1) AND (p.online_until IS NULL OR p.online_until >= $4)`, id, now, limit, start)
	if err != nil {
		return nil, err
	}
	hours := lastHours{}
	var (
		deviceID int64
		p        Period
	)
	_, err = pgx.ForEachRow(rows, []any{&deviceID, &p.Status, &p.From, &p.Until}, func() error {
		device := hours.of(deviceID)
		for i := range device {
			from := start.Add(time.Duration(i) * time.Hour)
			within := p.From.Before(from.Add(time.Hour)) || (i == hoursShown-1 && !p.From.After(now))
			if within && !p.Until.Before(from) && !p.Until.Before(p.From) && device[i] != Online {
				device[i] = p.Status
			}
		}
		return nil
	})
	return hours, err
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

// Prune deletes the presence and coverage from before a time. Coverage that goes on after it is cut there: where presence is
// gone, coverage would make a device look offline. Only the scan loop may call it, as that also extends the coverage.
func (s *Store) Prune(ctx context.Context, before time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		for _, sql := range []string{
			"DELETE FROM presence WHERE online_until < $1",
			"DELETE FROM coverage WHERE covered_until < $1",
			"UPDATE coverage SET covered_from = $1 WHERE covered_from < $1",
		} {
			if _, err := tx.Exec(ctx, sql, before); err != nil {
				return fmt.Errorf("delete old uptime data: %w", err)
			}
		}
		return nil
	})
}

// Alert is a device with alerts on that went offline or returned.
type Alert struct {
	Name     string
	MAC      string
	IP       string // may be empty
	Online   bool
	LastSeen time.Time
}

// Alerts returns the devices to send an alert about, and remembers that it did. What was last sent is stored, so a restart neither
// repeats an alert nor loses one. A device is offline only after enough missed scans, even just after a gap in scanning.
func (s *Store) Alerts(ctx context.Context, now time.Time, rules Rules) ([]Alert, error) {
	var alerts []Alert
	err := s.membership(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH address AS (
				SELECT m.device_id, a.missed FROM device_mac m JOIN mac_address a ON a.mac = m.mac
				WHERE EXISTS (SELECT FROM coverage c WHERE c.target = a.target AND c.covered_until >= $2)
			), state AS (
				SELECT d.id,
					EXISTS (SELECT FROM device_mac m JOIN presence p ON p.mac = m.mac WHERE m.device_id = d.id AND p.online_until IS NULL) AS online,
					(SELECT min(missed) >= $1 FROM address WHERE device_id = d.id) AS silent
				FROM device d WHERE d.alerts
			), changed AS (
				UPDATE device d SET alerted_offline = NOT d.alerted_offline FROM state s
				WHERE s.id = d.id AND CASE WHEN d.alerted_offline THEN s.online ELSE s.silent AND NOT s.online END
				RETURNING d.id, d.name, s.online
			)
			SELECT c.name, m.mac::text, coalesce(m.ip, ''), c.online, m.last_seen
			FROM changed c CROSS JOIN LATERAL (
				SELECT m.mac, host(a.ip) AS ip, m.last_seen
				FROM device_mac m LEFT JOIN mac_address a ON a.mac = m.mac
				WHERE m.device_id = c.id AND m.last_seen IS NOT NULL ORDER BY a.last_seen DESC NULLS LAST, a.ip LIMIT 1) m
			ORDER BY c.id`, rules.Missed, now.Add(-rules.Grace))
		if err != nil {
			return err
		}
		alerts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Alert])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("find the devices to alert about: %w", err)
	}
	return alerts, nil
}
