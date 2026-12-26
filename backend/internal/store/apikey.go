package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

// APIKey returns the key that scripts use the API with, or nothing if none was made. It is never logged.
func (s *Store) APIKey(ctx context.Context) (string, error) {
	var key string
	err := s.pool.QueryRow(ctx, "SELECT value FROM api_key").Scan(&key)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", fmt.Errorf("read the API key: %w", err)
	}
	return key, nil
}

// SetAPIKey replaces the key, so that the old one no longer works.
func (s *Store) SetAPIKey(ctx context.Context, key string) error {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO api_key (value) VALUES ($1) ON CONFLICT (once) DO UPDATE SET value = excluded.value`, key); err != nil {
		return fmt.Errorf("store the API key: %w", err)
	}
	return nil
}
