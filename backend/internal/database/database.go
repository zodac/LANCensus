// Package database connects to PostgreSQL and brings its tables up to date.
package database

import (
	"context"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

const (
	retryEvery     = 2 * time.Second
	attemptTimeout = 5 * time.Second

	// migrationLock is any number that no other program using the same database would pick.
	migrationLock = 0x4c414e43 // "LANC"
)

// Open connects to the database, trying again until patience runs out, as the database often starts beside the app.
func Open(ctx context.Context, config *pgxpool.Config, patience time.Duration) (*pgxpool.Pool, error) {
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("prepare the database connection: %w", err)
	}
	deadline := time.Now().Add(patience)
	for {
		if err = ping(ctx, pool); err == nil {
			return pool, nil
		}
		if ctx.Err() != nil || time.Now().Add(retryEvery).After(deadline) {
			pool.Close()
			return nil, fmt.Errorf("connect to PostgreSQL: %w", err)
		}
		slog.Warn("PostgreSQL isn't answering yet, trying again", "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(retryEvery):
		}
	}
}

func ping(ctx context.Context, pool *pgxpool.Pool) error {
	ctx, cancel := context.WithTimeout(ctx, attemptTimeout)
	defer cancel()
	return pool.Ping(ctx)
}

// Migrate applies each migration that the database doesn't have yet. All of them succeed or none do.
func Migrate(ctx context.Context, pool *pgxpool.Pool) error {
	files, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("read the migrations: %w", err)
	}
	return migrate(ctx, pool, files)
}

func migrate(ctx context.Context, pool *pgxpool.Pool, files fs.FS) error {
	names, err := fs.Glob(files, "*.sql") // sorted
	if err != nil {
		return fmt.Errorf("list the migrations: %w", err)
	}
	return pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		current, err := prepare(ctx, tx)
		if err != nil {
			return err
		}
		if current > len(names) {
			return fmt.Errorf("the database is at version %d, newer than this program's %d: use a newer LANCensus", current, len(names))
		}
		return applyNew(ctx, tx, files, names, current)
	})
}

// applyNew runs the migrations that the database doesn't have yet.
func applyNew(ctx context.Context, tx pgx.Tx, files fs.FS, names []string, current int) error {
	for i, name := range names {
		version, err := versionOf(name)
		if err != nil {
			return err
		}
		if version != i+1 {
			return fmt.Errorf("migration %s should be number %d", name, i+1)
		}
		if version <= current {
			continue
		}
		if err := apply(ctx, tx, files, name, version); err != nil {
			return fmt.Errorf("migration %s: %w", name, err)
		}
		slog.Debug("Applied a database migration", "name", name)
	}
	return nil
}

// prepare lets no other copy migrate at the same time, and returns the version of the database.
func prepare(ctx context.Context, tx pgx.Tx) (int, error) {
	// Held until the transaction ends, so that two copies starting together don't both migrate
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", migrationLock); err != nil {
		return 0, fmt.Errorf("lock the migrations: %w", err)
	}
	if _, err := tx.Exec(ctx, `CREATE TABLE IF NOT EXISTS schema_migration (
		version    integer     PRIMARY KEY,
		applied_at timestamptz NOT NULL DEFAULT now()
	)`); err != nil {
		return 0, fmt.Errorf("create the migration table: %w", err)
	}
	var current int
	if err := tx.QueryRow(ctx, "SELECT coalesce(max(version), 0) FROM schema_migration").Scan(&current); err != nil {
		return 0, fmt.Errorf("read the database's version: %w", err)
	}
	return current, nil
}

func versionOf(name string) (int, error) {
	number, _, _ := strings.Cut(name, "_")
	version, err := strconv.Atoi(number)
	if err != nil {
		return 0, fmt.Errorf("migration %s doesn't start with a number", name)
	}
	return version, nil
}

func apply(ctx context.Context, tx pgx.Tx, files fs.FS, name string, version int) error {
	sql, err := fs.ReadFile(files, name)
	if err != nil {
		return fmt.Errorf("read it: %w", err)
	}
	if _, err = tx.Exec(ctx, string(sql)); err != nil {
		return fmt.Errorf("run it: %w", err)
	}
	if _, err = tx.Exec(ctx, "INSERT INTO schema_migration (version) VALUES ($1)", version); err != nil {
		return fmt.Errorf("record it: %w", err)
	}
	return nil
}
