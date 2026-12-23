package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zodac/LANCensus/internal/auth"
)

// SaveSession stores a new session, and forgets those that have ended.
func (s *Store) SaveSession(ctx context.Context, id []byte, one auth.Session, now time.Time) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "DELETE FROM session WHERE expires_at <= $1", now); err != nil {
			return fmt.Errorf("delete the old sessions: %w", err)
		}
		if _, err := tx.Exec(ctx, `
			INSERT INTO session (id, issuer, subject, display_name, role, expires_at) VALUES ($1, $2, $3, $4, $5, $6)`,
			id, one.Issuer, one.Subject, one.Name, string(one.Role), one.ExpiresAt); err != nil {
			return fmt.Errorf("store a session: %w", err)
		}
		return nil
	})
}

// Session returns a session that hasn't ended, or nil. One of another issuer, from earlier settings, doesn't count.
func (s *Store) Session(ctx context.Context, id []byte, issuer string, now time.Time) (*auth.Session, error) {
	var one auth.Session
	err := s.pool.QueryRow(ctx, `
		SELECT issuer, subject, display_name, role, expires_at FROM session WHERE id = $1 AND issuer = $2 AND expires_at > $3`,
		id, issuer, now).Scan(&one.Issuer, &one.Subject, &one.Name, &one.Role, &one.ExpiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // nobody is signed in, which isn't an error
	}
	if err != nil {
		return nil, fmt.Errorf("read a session: %w", err)
	}
	return &one, nil
}

// DeleteSession ends a session.
func (s *Store) DeleteSession(ctx context.Context, id []byte) error {
	if _, err := s.pool.Exec(ctx, "DELETE FROM session WHERE id = $1", id); err != nil {
		return fmt.Errorf("delete a session: %w", err)
	}
	return nil
}
