package store

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"github.com/jackc/pgx/v5"
)

// Rules decide when a silent device counts as offline.
type Rules struct {
	Missed int           // successful scans in a row
	Grace  time.Duration // the longest gap in scanning that changes nothing
}

// Sighting is a MAC address that answered a scan.
type Sighting struct {
	MAC    string
	IP     netip.Addr
	Vendor string
}

// Recorded is what a scan changed.
type Recorded struct {
	New   []Sighting // each created a device
	Moved []Sighting // new, or at another address than before
}

// closeEnded ends the presence of each MAC that no target can still vouch for: each one that has seen it has either missed it
// too often, or hasn't been scanned for longer than the grace period. It ended when the MAC was last seen, not now.
const closeEnded = `
	UPDATE presence p SET online_until = greatest(m.last_seen, p.online_from)
	FROM device_mac m
	WHERE m.mac = p.mac AND p.online_until IS NULL AND NOT EXISTS (
		SELECT FROM mac_address a
		WHERE a.mac = p.mac AND a.missed < $1
			AND EXISTS (SELECT FROM coverage c WHERE c.target = a.target AND c.covered_until >= $2))`

// Settle ends the presence of devices whose targets have gone unscanned for too long. A failed scan calls only this.
func (s *Store) Settle(ctx context.Context, at time.Time, rules Rules) error {
	if _, err := s.pool.Exec(ctx, closeEnded, rules.Missed, at.Add(-rules.Grace)); err != nil {
		return fmt.Errorf("end presence: %w", err)
	}
	return nil
}

// Record stores a successful scan of a target. Each MAC may be in seen only once.
func (s *Store) Record(ctx context.Context, target string, at time.Time, seen []Sighting, rules Rules) (Recorded, error) {
	var recorded Recorded
	err := s.membership(ctx, func(tx pgx.Tx) error {
		recorded = Recorded{}
		return record(ctx, tx, target, at, seen, rules, &recorded)
	})
	if err != nil {
		return Recorded{}, fmt.Errorf("store the scan of %s: %w", target, err)
	}
	return recorded, nil
}

func record(ctx context.Context, tx pgx.Tx, target string, at time.Time, seen []Sighting, rules Rules, recorded *Recorded) error {
	macs, ips, makers := make([]string, len(seen)), make([]string, len(seen)), make([]string, len(seen))
	for i, one := range seen {
		macs[i], ips[i], makers[i] = one.MAC, one.IP.String(), one.Vendor
	}
	limit := at.Add(-rules.Grace)

	// First, while the coverage still shows the gap before this scan
	if _, err := tx.Exec(ctx, closeEnded, rules.Missed, limit); err != nil {
		return fmt.Errorf("end presence: %w", err)
	}
	if err := cover(ctx, tx, target, at, limit); err != nil {
		return err
	}
	if err := findChanges(ctx, tx, target, seen, macs, recorded); err != nil {
		return err
	}
	for _, one := range recorded.New {
		if _, err := tx.Exec(ctx, `
			WITH d AS (INSERT INTO device DEFAULT VALUES RETURNING id)
			INSERT INTO device_mac (mac, device_id) SELECT $1::text::macaddr, id FROM d`, one.MAC); err != nil {
			return fmt.Errorf("create a device: %w", err)
		}
	}

	for _, step := range []struct {
		what, sql string
		args      []any
	}{
		{"update the MACs", `
			UPDATE device_mac m SET vendor = s.vendor, first_seen = coalesce(m.first_seen, $3), last_seen = greatest(m.last_seen, $3),
				tracked_from = coalesce(m.tracked_from, $3)
			FROM unnest($1::text[], $2::text[]) AS s (mac, vendor) WHERE m.mac = s.mac::macaddr`, []any{macs, makers, at}},
		{"update the addresses", `
			INSERT INTO mac_address (mac, target, ip, last_seen)
			SELECT s.mac::macaddr, $3, s.ip::inet, $4 FROM unnest($1::text[], $2::text[]) AS s (mac, ip)
			ON CONFLICT (mac, target) DO UPDATE SET ip = excluded.ip, last_seen = excluded.last_seen, missed = 0`, []any{macs, ips, target, at}},
		{"start presence", `
			INSERT INTO presence (mac, online_from)
			SELECT s::macaddr, $2 FROM unnest($1::text[]) AS s
			WHERE NOT EXISTS (SELECT FROM presence p WHERE p.mac = s::macaddr AND p.online_until IS NULL)
			ON CONFLICT DO NOTHING`, []any{macs, at}},
		{"count the missed scans", `
			UPDATE mac_address SET missed = missed + 1
			WHERE target = $2 AND missed < $3 AND mac <> ALL ($1::text[]::macaddr[])`, []any{macs, target, rules.Missed}},
		{"end presence", closeEnded, []any{rules.Missed, limit}},
	} {
		if _, err := tx.Exec(ctx, step.sql, step.args...); err != nil {
			return fmt.Errorf("%s: %w", step.what, err)
		}
	}
	return nil
}

// cover extends the target's latest period of coverage, or starts another after a gap.
func cover(ctx context.Context, tx pgx.Tx, target string, at, limit time.Time) error {
	extended, err := tx.Exec(ctx, `
		UPDATE coverage SET covered_until = greatest(covered_until, $2)
		WHERE target = $1 AND covered_until >= $3
			AND covered_from = (SELECT max(covered_from) FROM coverage WHERE target = $1)`, target, at, limit)
	if err == nil && extended.RowsAffected() == 0 {
		_, err = tx.Exec(ctx, "INSERT INTO coverage VALUES ($1, $2, $2) ON CONFLICT DO NOTHING", target, at)
	}
	if err != nil {
		return fmt.Errorf("update the coverage: %w", err)
	}
	return nil
}

// findChanges compares a scan with what is stored.
func findChanges(ctx context.Context, tx pgx.Tx, target string, seen []Sighting, macs []string, recorded *Recorded) error {
	rows, err := tx.Query(ctx, `
		SELECT m.mac::text, coalesce(host(a.ip), '')
		FROM device_mac m LEFT JOIN mac_address a ON a.mac = m.mac AND a.target = $2
		WHERE m.mac = ANY ($1::text[]::macaddr[])`, macs, target)
	if err != nil {
		return fmt.Errorf("find the known MACs: %w", err)
	}
	known := map[string]string{}
	var mac, ip string
	if _, err = pgx.ForEachRow(rows, []any{&mac, &ip}, func() error {
		known[mac] = ip
		return nil
	}); err != nil {
		return fmt.Errorf("find the known MACs: %w", err)
	}
	for _, one := range seen {
		before, exists := known[one.MAC]
		if !exists {
			recorded.New = append(recorded.New, one)
		}
		if before != one.IP.String() {
			recorded.Moved = append(recorded.Moved, one)
		}
	}
	return nil
}

// SetDNSName stores the name that DNS gives a MAC's address. A device without a name takes it.
func (s *Store) SetDNSName(ctx context.Context, mac, name string) error {
	if err := validText("DNS name", name, longestName); err != nil {
		return err
	}
	if _, err := s.pool.Exec(ctx, `
		WITH m AS (UPDATE device_mac SET dns_name = $2 WHERE mac = $1::text::macaddr RETURNING device_id)
		UPDATE device d SET name = $2 FROM m WHERE d.id = m.device_id AND d.name = '' AND NOT d.known`, mac, name); err != nil {
		return fmt.Errorf("store a DNS name: %w", err)
	}
	return nil
}
