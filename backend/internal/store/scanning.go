package store

import (
	"context"
	"fmt"

	"github.com/zodac/LANCensus/internal/schedule"
)

// SeedScanInterval stores when a new instance scans, and tells whether it did. From then on it is changed in the app.
func (s *Store) SeedScanInterval(ctx context.Context, interval schedule.Schedule) (bool, error) {
	result, err := s.pool.Exec(ctx, "INSERT INTO scanning (interval) VALUES ($1) ON CONFLICT DO NOTHING", interval.String())
	if err != nil {
		return false, fmt.Errorf("store the scan interval: %w", err)
	}
	return result.RowsAffected() > 0, nil
}

// ScanInterval returns when to scan.
func (s *Store) ScanInterval(ctx context.Context) (schedule.Schedule, error) {
	var text string
	if err := s.pool.QueryRow(ctx, "SELECT interval FROM scanning").Scan(&text); err != nil {
		return schedule.Schedule{}, fmt.Errorf("read the scan interval: %w", err)
	}
	interval, err := schedule.Parse(text)
	if err != nil {
		return schedule.Schedule{}, fmt.Errorf("the stored scan interval %q %w", text, err)
	}
	return interval, nil
}

// SetScanInterval changes when to scan.
func (s *Store) SetScanInterval(ctx context.Context, interval schedule.Schedule) error {
	if _, err := s.pool.Exec(ctx, "UPDATE scanning SET interval = $1", interval.String()); err != nil {
		return fmt.Errorf("change the scan interval: %w", err)
	}
	return nil
}
