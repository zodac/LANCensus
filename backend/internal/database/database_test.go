package database

import (
	"context"
	"os"
	"strings"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// emptySchema returns a pool on a schema of its own, dropped after the test. The gate provides TEST_PG_CONNECT.
func emptySchema(t *testing.T) *pgxpool.Pool {
	t.Helper()
	address := os.Getenv("TEST_PG_CONNECT")
	if address == "" {
		t.Skip("TEST_PG_CONNECT isn't set: run .github/scripts/lint_and_tests.sh go")
	}
	config, err := pgxpool.ParseConfig(address)
	if err != nil {
		t.Fatal(err)
	}
	schema := pgx.Identifier{strings.ToLower(t.Name())}.Sanitize()
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := Open(t.Context(), config, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = pool.Exec(t.Context(), "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); err != nil {
			t.Error(err)
		}
		pool.Close()
	})
	return pool
}

func version(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var version int
	if err := pool.QueryRow(t.Context(), "SELECT max(version) FROM schema_migration").Scan(&version); err != nil {
		t.Fatal(err)
	}
	return version
}

func migrations(sql ...string) fstest.MapFS {
	files := fstest.MapFS{}
	for i, s := range sql {
		files["000"+string(rune('1'+i))+"_x.sql"] = &fstest.MapFile{Data: []byte(s)}
	}
	return files
}

func TestMigrateTwice(t *testing.T) {
	pool := emptySchema(t)
	for range 2 {
		if err := Migrate(t.Context(), pool); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMigrateTogether(t *testing.T) {
	pool := emptySchema(t)
	var group sync.WaitGroup
	for range 4 {
		group.Go(func() {
			if err := Migrate(t.Context(), pool); err != nil {
				t.Error(err)
			}
		})
	}
	group.Wait()
}

func TestOnlyNewMigrationsRun(t *testing.T) {
	pool := emptySchema(t)
	if err := migrate(t.Context(), pool, migrations("CREATE TABLE a ()")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), pool, migrations("CREATE TABLE a ()", "CREATE TABLE b ()")); err != nil {
		t.Fatal(err)
	}
	if got := version(t, pool); got != 2 {
		t.Errorf("version %d, want 2", got)
	}
}

func TestFailedMigrationChangesNothing(t *testing.T) {
	pool := emptySchema(t)
	if err := migrate(t.Context(), pool, migrations("CREATE TABLE a ()")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), pool, migrations("", "CREATE TABLE b ()", "nonsense")); err == nil {
		t.Fatal("a broken migration passed")
	}
	if got := version(t, pool); got != 1 {
		t.Errorf("version %d, want 1", got)
	}
	var exists bool
	if err := pool.QueryRow(t.Context(), "SELECT to_regclass('b') IS NOT NULL").Scan(&exists); err != nil || exists {
		t.Errorf("table b exists: %t, error %v", exists, err)
	}
}

func TestNewerDatabaseIsRefused(t *testing.T) {
	pool := emptySchema(t)
	if err := migrate(t.Context(), pool, migrations("", "")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), pool, migrations("")); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("got %v", err)
	}
}

func TestMisnumberedMigrationIsRefused(t *testing.T) {
	pool := emptySchema(t)
	for _, name := range []string{"0002_x.sql", "x.sql"} {
		if err := migrate(t.Context(), pool, fstest.MapFS{name: &fstest.MapFile{}}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestSchemaRules(t *testing.T) {
	pool := emptySchema(t)
	if err := Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"INSERT INTO category (name, icon, colour) VALUES ('Phone', 'phone', 'sky')",
		"INSERT INTO device (name, category_id) VALUES ('a/b', 1), ('other', NULL)",
		"INSERT INTO device_mac (mac, device_id) VALUES ('AA:BB:CC:00:11:22', 1)",
		"INSERT INTO mac_address VALUES ('aa:bb:cc:00:11:22', 'eth0', '192.168.1.1', now())",
		"INSERT INTO presence VALUES ('aa:bb:cc:00:11:22', now())",
	} {
		if _, err := pool.Exec(t.Context(), sql); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	for name, sql := range map[string]string{
		"the same MAC in another case": "INSERT INTO device_mac (mac, device_id) VALUES ('aa:bb:cc:00:11:22', 2)",
		"a second open presence":       "INSERT INTO presence VALUES ('aa:bb:cc:00:11:22', now() + interval '1 hour')",
		"an IPv6 address":              "INSERT INTO mac_address VALUES ('aa:bb:cc:00:11:22', 'eth1', 'fd00::1', now())",
	} {
		if _, err := pool.Exec(t.Context(), sql); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}

	// Deleting a category keeps its devices; deleting a device removes everything about its MACs
	if _, err := pool.Exec(t.Context(), "DELETE FROM category"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), "DELETE FROM device WHERE name = 'a/b' AND category_id IS NULL"); err != nil {
		t.Fatal(err)
	}
	var left int
	if err := pool.QueryRow(t.Context(),
		"SELECT (SELECT count(*) FROM device_mac) + (SELECT count(*) FROM mac_address) + (SELECT count(*) FROM presence)").Scan(&left); err != nil || left != 0 {
		t.Errorf("%d rows left, error %v", left, err)
	}
}

func TestOpenGivesUp(t *testing.T) {
	config, err := pgxpool.ParseConfig("postgres://u:hunter2@127.0.0.1:1/db")
	if err != nil {
		t.Fatal(err)
	}
	pool, err := Open(t.Context(), config, 0)
	if err == nil {
		pool.Close()
		t.Fatal("connected to nothing")
	}
	if strings.Contains(err.Error(), "hunter2") {
		t.Errorf("the password is in the error: %v", err)
	}
}
