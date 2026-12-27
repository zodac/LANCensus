// Package store reads and writes devices, device types, owners, rooms and what the scans find.
package store

import (
	"context"
	"errors"
	"fmt"
	"net"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zodac/LANCensus/internal/arp"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/untrusted"
)

// ErrNotFound means that something doesn't exist.
var ErrNotFound = errors.New("not found")

// InvalidError is a request that can never work. Its text is for the user.
type InvalidError string

// Error returns the text.
func (e InvalidError) Error() string { return string(e) }

// ConflictError is a request that doesn't fit the current state. Its text is for the user.
type ConflictError string

// Error returns the text.
func (e ConflictError) Error() string { return string(e) }

const (
	longestName  = config.LongestLabel // of devices and everything else too
	longestNotes = 10_000

	// membershipLock is held by everything that creates, joins or removes devices, so that a scan and a person never do so at
	// the same moment. It must differ from the migrations' lock.
	membershipLock = 0x4c414e44
)

// Store is the database.
type Store struct {
	pool *pgxpool.Pool
}

// New returns a Store.
func New(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

// Ping checks the connection.
func (s *Store) Ping(ctx context.Context) error {
	return s.pool.Ping(ctx)
}

// membership runs changes to which devices exist and which MACs they have.
func (s *Store) membership(ctx context.Context, change func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", membershipLock); err != nil {
			return fmt.Errorf("lock: %w", err)
		}
		return change(tx)
	})
}

// ParseMAC checks a MAC address, and returns it in lower case with colons.
func ParseMAC(text string) (string, error) {
	mac, err := net.ParseMAC(strings.TrimSpace(text))
	if err != nil || !arp.ValidMAC(mac) {
		return "", InvalidError("that isn't a device's MAC address, such as 00:11:22:AA:BB:CC")
	}
	return mac.String(), nil
}

// IsRandomised tells whether a device made its MAC address up, as phones do for privacy: a maker never sets this bit.
func IsRandomised(mac string) bool {
	parsed, err := net.ParseMAC(mac)
	return err == nil && parsed[0]&2 != 0
}

// validText refuses what PostgreSQL can't store, and anything unreasonably long.
func validText(what, text string, longest int) error {
	if !utf8.ValidString(text) || strings.ContainsRune(text, 0) {
		return InvalidError("the " + what + " holds a character that can't be stored")
	}
	if utf8.RuneCountInString(text) > longest {
		return InvalidError(fmt.Sprintf("the %s is longer than %d characters", what, longest))
	}
	return nil
}

// validHost checks a DNS name. It becomes a link, so it must be the name of a host, or empty.
func validHost(name string) error {
	if name != "" && !untrusted.IsHost(name) {
		return InvalidError("the DNS name can only have letters, digits, hyphens and underscores, with dots between them")
	}
	return validText("DNS name", name, longestName)
}

func isCode(err error, code string) bool {
	databaseError, ok := errors.AsType[*pgconn.PgError](err)
	return ok && databaseError.Code == code
}

const (
	uniqueViolation     = "23505"
	foreignKeyViolation = "23503"
)

// colours are the names of the preset colours of device types, owners and rooms. The interface gives each a shade for its dark and light
// themes. Any other colour is a code, such as #1e90ff.
var colours = []string{"sky", "violet", "amber", "green", "pink", "teal", "orange", "indigo", "lime", "red"}

var customColour = regexp.MustCompile(`^#[0-9a-f]{6}$`)
