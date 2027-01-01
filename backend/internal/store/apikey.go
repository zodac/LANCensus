package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/zodac/LANCensus/internal/auth"
)

// APIKeys returns the keys that scripts use the API with, without those that weren't made. They are never logged.
func (s *Store) APIKeys(ctx context.Context) (map[auth.Access]string, error) {
	rows, err := s.pool.Query(ctx, "SELECT access, value FROM api_key")
	if err != nil {
		return nil, fmt.Errorf("read the API keys: %w", err)
	}
	keys := make(map[auth.Access]string)
	var access auth.Access
	var key string
	if _, err = pgx.ForEachRow(rows, []any{&access, &key}, func() error {
		keys[access] = key
		return nil
	}); err != nil {
		return nil, fmt.Errorf("read the API keys: %w", err)
	}
	return keys, nil
}

// SetAPIKey replaces the key with this access, so that the old one no longer works.
func (s *Store) SetAPIKey(ctx context.Context, access auth.Access, key string) error {
	if _, err := s.pool.Exec(ctx, `
		INSERT INTO api_key (access, value) VALUES ($1, $2) ON CONFLICT (access) DO UPDATE SET value = excluded.value`, access, key); err != nil {
		return fmt.Errorf("store the API key: %w", err)
	}
	return nil
}

// DeleteAPIKey ends the key with this access, if there is one.
func (s *Store) DeleteAPIKey(ctx context.Context, access auth.Access) error {
	if _, err := s.pool.Exec(ctx, "DELETE FROM api_key WHERE access = $1", access); err != nil {
		return fmt.Errorf("delete the API key: %w", err)
	}
	return nil
}
