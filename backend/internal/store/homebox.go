package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zodac/LANCensus/internal/homebox"
)

const mostHomeboxFields = 100

// HomeboxItem is the item that a device is linked to, as it was when it was last read.
type HomeboxItem struct {
	homebox.Item

	ID        string
	FetchedAt *time.Time // nil: it has to be read again
}

// HomeboxFields returns the keys of the fields to show.
func (s *Store) HomeboxFields(ctx context.Context) ([]string, error) {
	var fields []string
	if err := s.pool.QueryRow(ctx, "SELECT fields FROM homebox").Scan(&fields); err != nil {
		return nil, fmt.Errorf("read the Homebox fields: %w", err)
	}
	return fields, nil
}

// SetHomeboxFields chooses the fields to show, in this order. The values of the old ones are forgotten at once, and every item is read again when it
// is next shown.
func (s *Store) SetHomeboxFields(ctx context.Context, fields []string) error {
	if len(fields) > mostHomeboxFields {
		return InvalidError(fmt.Sprintf("choose at most %d fields", mostHomeboxFields))
	}
	for i, field := range fields {
		if err := validText("field", field, longestName+len("custom:")); err != nil {
			return err
		}
		if !homebox.ValidKey(field) {
			return InvalidError(fmt.Sprintf("there is no field %q", field))
		}
		if slices.Contains(fields[:i], field) {
			return InvalidError(fmt.Sprintf("the field %q is there twice", field))
		}
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "UPDATE homebox SET fields = $1", append([]string{}, fields...)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE homebox_item SET content = jsonb_set(content, '{values}', '[]'), fetched_at = NULL`)
		return err
	})
	if err != nil {
		return fmt.Errorf("change the Homebox fields: %w", err)
	}
	return nil
}

// HomeboxItem returns the item of a device, without its thumbnails. ErrNotFound: the device has none, or doesn't exist.
func (s *Store) HomeboxItem(ctx context.Context, device int64) (HomeboxItem, error) {
	var item HomeboxItem
	err := s.pool.QueryRow(ctx, "SELECT item::text, content, fetched_at FROM homebox_item WHERE device_id = $1", device).
		Scan(&item.ID, &item.Item, &item.FetchedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return HomeboxItem{}, ErrNotFound
	}
	if err != nil {
		return HomeboxItem{}, fmt.Errorf("read a Homebox item: %w", err)
	}
	return item, nil
}

// HomeboxThumbnail returns the thumbnail of a photo of a device's item.
func (s *Store) HomeboxThumbnail(ctx context.Context, device int64, photo string) ([]byte, error) {
	if !homebox.ValidID(photo) {
		return nil, ErrNotFound
	}
	var content []byte
	err := s.pool.QueryRow(ctx, "SELECT content FROM homebox_thumbnail WHERE device_id = $1 AND photo = $2::text::uuid", device, photo).Scan(&content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read a thumbnail: %w", err)
	}
	return content, nil
}

// LinkHomebox links a device to an item that was just read, instead of any other.
func (s *Store) LinkHomebox(ctx context.Context, device int64, item HomeboxItem) error {
	return s.saveHomebox(ctx, device, item, `
		INSERT INTO homebox_item (device_id, item, content, fetched_at) VALUES ($1, $2::text::uuid, $3, $4)
		ON CONFLICT (device_id) DO UPDATE SET item = excluded.item, content = excluded.content, fetched_at = excluded.fetched_at`)
}

// RefreshHomebox replaces the copy of an item. ErrNotFound: the device was linked to another one meanwhile, or to none.
func (s *Store) RefreshHomebox(ctx context.Context, device int64, item HomeboxItem) error {
	return s.saveHomebox(ctx, device, item,
		"UPDATE homebox_item SET content = $3, fetched_at = $4 WHERE device_id = $1 AND item = $2::text::uuid")
}

func (s *Store) saveHomebox(ctx context.Context, device int64, item HomeboxItem, query string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, query, device, item.ID, item.Item, item.FetchedAt)
		if isCode(err, foreignKeyViolation) {
			return ErrNotFound
		}
		if err = changed(result.RowsAffected(), err, "save a Homebox item"); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM homebox_thumbnail WHERE device_id = $1", device); err != nil {
			return fmt.Errorf("delete the old thumbnails: %w", err)
		}
		for photo, content := range item.Thumbnails {
			if _, err = tx.Exec(ctx, "INSERT INTO homebox_thumbnail (device_id, photo, content) VALUES ($1, $2::text::uuid, $3)",
				device, photo, content); err != nil {
				return fmt.Errorf("save a thumbnail: %w", err)
			}
		}
		return nil
	})
}

// UnlinkHomebox forgets the item of a device.
func (s *Store) UnlinkHomebox(ctx context.Context, device int64) error {
	result, err := s.pool.Exec(ctx, "DELETE FROM homebox_item WHERE device_id = $1", device)
	return changed(result.RowsAffected(), err, "unlink a Homebox item")
}

// restoreHomebox links a device to an item, or to none. A copy of the same item stays.
func restoreHomebox(ctx context.Context, tx pgx.Tx, device int64, item string) error {
	if _, err := tx.Exec(ctx, "DELETE FROM homebox_item WHERE device_id = $1 AND item::text <> $2", device, item); err != nil {
		return err
	}
	if item == "" {
		return nil
	}
	_, err := tx.Exec(ctx, "INSERT INTO homebox_item (device_id, item) VALUES ($1, $2::text::uuid) ON CONFLICT DO NOTHING", device, item)
	return err
}
