// Package testdb gives tests a database of their own. It isn't part of the program.
package testdb

import (
	"context"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Empty returns a pool on an empty schema, dropped after the test. The gate sets TEST_PG_CONNECT.
func Empty(t *testing.T) *pgxpool.Pool {
	t.Helper()
	address := os.Getenv("TEST_PG_CONNECT")
	if address == "" {
		t.Skip("TEST_PG_CONNECT isn't set: run .github/scripts/lint_and_tests.sh go:test")
	}
	config, err := pgxpool.ParseConfig(address)
	if err != nil {
		t.Fatal(err)
	}
	schema := pgx.Identifier{strings.ToLower(t.Name())}.Sanitize()
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(t.Context(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err = pool.Exec(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
	})
	return pool
}
