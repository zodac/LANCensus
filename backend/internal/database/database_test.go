package database

import (
	"io/fs"
	"strings"
	"sync"
	"testing"
	"testing/fstest"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zodac/LANCensus/internal/testdb"
)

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
	pool := testdb.Empty(t)
	for range 2 {
		if err := Migrate(t.Context(), pool); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMigrateTogether(t *testing.T) {
	pool := testdb.Empty(t)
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
	pool := testdb.Empty(t)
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

// A database from before the settings were used only once is not filled again, and a new one is.
func TestSeededUpgrade(t *testing.T) {
	for _, test := range []struct {
		name, before string
		want         int
	}{{"new", "SELECT", 0}, {"used", "INSERT INTO category (name, icon, colour, from_environment) VALUES ('Phone', 'smartphone', 'sky', true)", 1}} {
		t.Run(test.name, func(t *testing.T) {
			pool := testdb.Empty(t)
			old := fstest.MapFS{}
			names, err := fs.Glob(migrationFiles, "migrations/000[1-6]_*.sql")
			if err != nil || len(names) != 6 {
				t.Fatalf("got %q, error %v", names, err)
			}
			for _, name := range names {
				content, err := fs.ReadFile(migrationFiles, name)
				if err != nil {
					t.Fatal(err)
				}
				old[strings.TrimPrefix(name, "migrations/")] = &fstest.MapFile{Data: content}
			}
			if err = migrate(t.Context(), pool, old); err != nil {
				t.Fatal(err)
			}
			if _, err = pool.Exec(t.Context(), test.before); err != nil {
				t.Fatal(err)
			}
			if err = Migrate(t.Context(), pool); err != nil {
				t.Fatal(err)
			}
			var got int
			if err = pool.QueryRow(t.Context(), "SELECT count(*) FROM seeded").Scan(&got); err != nil || got != test.want {
				t.Errorf("after %q: got %d, want %d, error %v", test.before, got, test.want, err)
			}
		})
	}
}

func TestFailedMigrationChangesNothing(t *testing.T) {
	pool := testdb.Empty(t)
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
	pool := testdb.Empty(t)
	if err := migrate(t.Context(), pool, migrations("", "")); err != nil {
		t.Fatal(err)
	}
	if err := migrate(t.Context(), pool, migrations("")); err == nil || !strings.Contains(err.Error(), "newer") {
		t.Errorf("got %v", err)
	}
}

func TestMisnumberedMigrationIsRefused(t *testing.T) {
	pool := testdb.Empty(t)
	for _, name := range []string{"0002_x.sql", "x.sql"} {
		if err := migrate(t.Context(), pool, fstest.MapFS{name: &fstest.MapFile{}}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

func TestSchemaRules(t *testing.T) {
	pool := testdb.Empty(t)
	if err := Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	for _, sql := range []string{
		"INSERT INTO device_type (name, icon, colour) VALUES ('Phone', 'phone', 'sky')",
		"INSERT INTO device (name, device_type_id) VALUES ('a/b', 1), ('other', NULL)",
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

	// Deleting a device type keeps its devices; deleting a device removes everything about its MACs
	if _, err := pool.Exec(t.Context(), "DELETE FROM device_type"); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(t.Context(), "DELETE FROM device WHERE name = 'a/b' AND device_type_id IS NULL"); err != nil {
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

// Devices that were offline for long before there were notifications about it aren't news after the upgrade.
func TestOfflineAlertUpgrade(t *testing.T) {
	pool := testdb.Empty(t)
	old := fstest.MapFS{}
	names, err := fs.Glob(migrationFiles, "migrations/000[1-9]_*.sql")
	if err != nil || len(names) != 9 {
		t.Fatalf("got %q, error %v", names, err)
	}
	for _, name := range names {
		content, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[strings.TrimPrefix(name, "migrations/")] = &fstest.MapFile{Data: content}
	}
	if err = migrate(t.Context(), pool, old); err != nil {
		t.Fatal(err)
	}
	// 1 is long gone, 2 went a moment ago, 3 is online though the app was stopped for days, and 4 was never seen
	if _, err = pool.Exec(t.Context(), `
		INSERT INTO device (alerts) VALUES (true), (true), (true), (true);
		INSERT INTO device_mac (mac, device_id, first_seen, last_seen) VALUES
			('02:00:00:00:00:01', 1, now() - interval '9 days', now() - interval '3 days'), ('02:00:00:00:00:02', 2, now(), now()),
			('02:00:00:00:00:03', 3, now() - interval '9 days', now() - interval '3 days'), ('02:00:00:00:00:04', 4, NULL, NULL);
		INSERT INTO presence (mac, online_from) VALUES ('02:00:00:00:00:03', now() - interval '9 days')`); err != nil {
		t.Fatal(err)
	}
	if err = Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	var got string
	if err = pool.QueryRow(t.Context(), "SELECT string_agg(offline_alert || ' ' || muted, ', ' ORDER BY id) FROM device").Scan(&got); err != nil {
		t.Fatal(err)
	}
	if want := "skipped false, none false, none false, skipped false"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
}
