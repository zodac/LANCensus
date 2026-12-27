package store

import (
	"context"
	"time"
)

// PortScan is what the port scans of a device found. Each only replaces the open ports in its own range.
type PortScan struct {
	At   time.Time `json:"at"`   // when the last one ended
	From uint16    `json:"from"` // its range
	To   uint16    `json:"to"`
	Open []uint16  `json:"open"` // also those that an earlier scan found outside that range, the lowest first
}

// SavePortScan stores the open ports that a finished scan found between two ports, both included.
func (s *Store) SavePortScan(ctx context.Context, id int64, scan PortScan) error {
	result, err := s.pool.Exec(ctx, `
		UPDATE device SET ports_scanned_at = $2, ports_from = $3, ports_to = $4, open_ports = ARRAY(
			SELECT port FROM unnest(open_ports) AS port WHERE port NOT BETWEEN $3 AND $4
			UNION SELECT unnest($5::integer[]) ORDER BY 1)
		WHERE id = $1`, id, scan.At, scan.From, scan.To, scan.Open)
	return changed(result.RowsAffected(), err, "save a port scan")
}
