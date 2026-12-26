package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/zodac/LANCensus/internal/config"
)

const longestAddress = 2000

// SeedNotifications stores the notification settings of a new instance, and tells whether it did. From then on they are changed in the app.
func (s *Store) SeedNotifications(ctx context.Context, n config.Notifications) (bool, error) {
	result, err := s.pool.Exec(ctx, "INSERT INTO notification (url, tag, events, offline_hours) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING",
		n.URL, n.Tag, n.Events, n.OfflineHours)
	if err != nil {
		return false, fmt.Errorf("store the notification settings: %w", err)
	}
	return result.RowsAffected() > 0, nil
}

// Notifications returns the notification settings. Their address can hold a password, so it is only for administrators, and never logged.
func (s *Store) Notifications(ctx context.Context) (config.Notifications, error) {
	return readNotifications(ctx, s.pool, "")
}

func readNotifications(ctx context.Context, db querier, lock string) (config.Notifications, error) {
	var n config.Notifications
	err := db.QueryRow(ctx, "SELECT url, tag, events, offline_hours FROM notification"+lock).Scan(&n.URL, &n.Tag, &n.Events, &n.OfflineHours)
	if err != nil {
		return config.Notifications{}, fmt.Errorf("read the notification settings: %w", err)
	}
	return n, nil
}

// NotificationChanges are the settings to change. Nil leaves one alone.
type NotificationChanges struct {
	URL          *string // empty: notifications are off
	Tag          *string
	Events       *[]config.Event
	OfflineHours *int
}

// UpdateNotifications changes the notification settings, and returns all of them.
func (s *Store) UpdateNotifications(ctx context.Context, c NotificationChanges) (config.Notifications, error) {
	var n config.Notifications
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		var err error
		if n, err = readNotifications(ctx, tx, " FOR UPDATE"); err != nil {
			return err
		}
		if c.URL != nil {
			n.URL = strings.TrimSpace(*c.URL)
		}
		if c.Tag != nil {
			n.Tag = strings.TrimSpace(*c.Tag)
		}
		if c.Events != nil {
			n.Events = append([]config.Event{}, *c.Events...) // never nil, which would be null
			slices.Sort(n.Events)
			n.Events = slices.Compact(n.Events)
		}
		if c.OfflineHours != nil {
			n.OfflineHours = *c.OfflineHours
		}
		if err = CheckNotifications(n); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "UPDATE notification SET url = $1, tag = $2, events = $3, offline_hours = $4",
			n.URL, n.Tag, n.Events, n.OfflineHours); err != nil {
			return fmt.Errorf("change the notification settings: %w", err)
		}
		return nil
	})
	return n, err
}

// CheckNotifications refuses settings that can't work.
func CheckNotifications(n config.Notifications) error {
	if n.URL != "" && !config.ValidAddress(n.URL) {
		return InvalidError("the address must be a full one starting with http:// or https://")
	}
	if n.OfflineHours < 1 || n.OfflineHours > config.LongestOffline {
		return InvalidError(fmt.Sprintf("the hours must be a whole number from 1 to %d", config.LongestOffline))
	}
	for _, event := range n.Events {
		if !slices.Contains(config.Events, event) {
			return InvalidError(fmt.Sprintf("there is no notification about %q", event))
		}
	}
	return errors.Join(validText("address", n.URL, longestAddress), validText("tag", n.Tag, longestName))
}
