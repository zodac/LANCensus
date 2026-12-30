package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// Alert is a device to send a notification about, as it has been offline for long, or returned after such a notification.
type Alert struct {
	Device   int64
	Name     string // may be empty
	MAC      string
	IP       string // may be empty
	Online   bool
	LastSeen time.Time
}

// OfflineRules decide which offline devices are told about.
type OfflineRules struct {
	Rules

	After time.Duration // since the device was last seen
	Tell  bool          // false: none are, now or later
}

// Alerts returns the devices to send a notification about, and remembers that it did. What was sent is stored, so a restart neither repeats
// a notification nor loses one. A device is offline only after enough missed scans, even just after a gap in scanning. Only known devices
// that aren't muted are told about. The others are remembered as skipped, so that a changed setting doesn't bring up old news.
func (s *Store) Alerts(ctx context.Context, now time.Time, rules OfflineRules) ([]Alert, error) {
	var alerts []Alert
	err := s.membership(ctx, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			WITH address AS (
				SELECT m.device_id, min(a.missed) AS missed FROM device_mac m JOIN mac_address a ON a.mac = m.mac
				WHERE a.target IN (SELECT target FROM coverage WHERE covered_until >= $2)
				GROUP BY m.device_id
			), state AS (
				SELECT d.id, d.offline_alert AS before,
					EXISTS (SELECT FROM device_mac m JOIN presence p ON p.mac = m.mac WHERE m.device_id = d.id AND p.online_until IS NULL) AS online,
					address.missed >= $1
						AND (SELECT max(last_seen) <= $3 FROM device_mac WHERE device_id = d.id) AS silent
				FROM device d LEFT JOIN address ON address.device_id = d.id
			), changed AS (
				UPDATE device d SET offline_alert =
					CASE WHEN s.online THEN 'none' WHEN $4 AND d.known AND NOT d.muted THEN 'sent' ELSE 'skipped' END
				FROM state s
				WHERE s.id = d.id AND CASE WHEN s.before = 'none' THEN s.silent AND NOT s.online ELSE s.online END
				RETURNING d.id, d.name, d.dns_name, s.online,
					CASE WHEN s.online THEN s.before = 'sent' AND NOT d.muted ELSE d.offline_alert = 'sent' END AS tell
			)
			SELECT c.id, coalesce(nullif(c.name, ''), nullif(c.dns_name, ''), m.dns_name), m.mac::text, coalesce(m.ip, ''), c.online, m.last_seen
			FROM changed c CROSS JOIN LATERAL (
				SELECT m.mac, m.dns_name, host(a.ip) AS ip, m.last_seen
				FROM device_mac m LEFT JOIN mac_address a ON a.mac = m.mac
				WHERE m.device_id = c.id AND m.last_seen IS NOT NULL ORDER BY a.last_seen DESC NULLS LAST, a.ip LIMIT 1) m
			WHERE c.tell ORDER BY c.id`, rules.Missed, now.Add(-rules.Grace), now.Add(-rules.After), rules.Tell)
		if err != nil {
			return err
		}
		alerts, err = pgx.CollectRows(rows, pgx.RowToStructByPos[Alert])
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("find the devices that are offline or returned: %w", err)
	}
	return alerts, nil
}

// Unsent forgets that devices were told about as offline, as the notification reached nobody. A later call of Alerts returns them again if they
// are still offline, and one that has returned since isn't told about.
func (s *Store) Unsent(ctx context.Context, devices []int64) error {
	if _, err := s.pool.Exec(ctx, "UPDATE device SET offline_alert = 'none' WHERE id = ANY ($1) AND offline_alert = 'sent'", devices); err != nil {
		return fmt.Errorf("forget unsent notifications: %w", err)
	}
	return nil
}
