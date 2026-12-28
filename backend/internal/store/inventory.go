package store

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zodac/LANCensus/internal/inventory"
)

const mostInventoryFields = 100

// InventoryItem is the item that a device is linked to, as it was when it was last read. Each function here is for the items of one tool, and
// those of another are as if there were none.
type InventoryItem struct {
	inventory.Item

	ID        string
	FetchedAt *time.Time // nil: it has to be read again
}

// InventoryFields returns the keys of the fields to show, or nil if nobody chose any yet.
func (s *Store) InventoryFields(ctx context.Context, tool string) ([]string, error) {
	var fields []string
	err := s.pool.QueryRow(ctx, "SELECT fields FROM inventory_fields WHERE tool = $1", tool).Scan(&fields)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, fmt.Errorf("read the inventory's fields: %w", err)
	}
	return fields, nil
}

// SetInventoryFields chooses the fields to show, in this order. The values of the old ones are forgotten at once, and every item is read again when
// it is next shown.
func (s *Store) SetInventoryFields(ctx context.Context, tool string, fields []string) error {
	if len(fields) > mostInventoryFields {
		return InvalidError(fmt.Sprintf("choose at most %d fields", mostInventoryFields))
	}
	for i, field := range fields {
		if err := validText("field", field, longestName+len("custom:")); err != nil {
			return err
		}
		if slices.Contains(fields[:i], field) {
			return InvalidError(fmt.Sprintf("the field %q is there twice", field))
		}
	}
	err := pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO inventory_fields (tool, fields) VALUES ($1, $2) ON CONFLICT (tool) DO UPDATE SET fields = excluded.fields`,
			tool, append([]string{}, fields...)); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `UPDATE inventory_item SET content = jsonb_set(content, '{values}', '[]'), fetched_at = NULL WHERE tool = $1`, tool)
		return err
	})
	if err != nil {
		return fmt.Errorf("change the inventory's fields: %w", err)
	}
	return nil
}

// InventoryItem returns the item of a device, without its thumbnails. ErrNotFound: the device has none, or doesn't exist.
func (s *Store) InventoryItem(ctx context.Context, tool string, device int64) (InventoryItem, error) {
	var item InventoryItem
	err := s.pool.QueryRow(ctx, "SELECT item, content, fetched_at FROM inventory_item WHERE device_id = $1 AND tool = $2", device, tool).
		Scan(&item.ID, &item.Item, &item.FetchedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return InventoryItem{}, ErrNotFound
	}
	if err != nil {
		return InventoryItem{}, fmt.Errorf("read an inventory item: %w", err)
	}
	return item, nil
}

// InventoryThumbnail returns the thumbnail of a photo of a device's item.
func (s *Store) InventoryThumbnail(ctx context.Context, tool string, device int64, photo string) ([]byte, error) {
	var content []byte
	err := s.pool.QueryRow(ctx, `
		SELECT t.content FROM inventory_thumbnail t JOIN inventory_item i ON i.device_id = t.device_id
		WHERE t.device_id = $1 AND t.photo = $2 AND i.tool = $3`, device, photo, tool).Scan(&content)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("read a thumbnail: %w", err)
	}
	return content, nil
}

// LinkInventory links a device to an item that was just read, instead of any other.
func (s *Store) LinkInventory(ctx context.Context, tool string, device int64, item InventoryItem) error {
	return s.saveInventory(ctx, tool, device, item, `
		INSERT INTO inventory_item (device_id, tool, item, content, fetched_at) VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (device_id) DO UPDATE
		SET tool = excluded.tool, item = excluded.item, content = excluded.content, fetched_at = excluded.fetched_at`)
}

// RefreshInventory replaces the copy of an item. ErrNotFound: the device was linked to another one meanwhile, or to none.
func (s *Store) RefreshInventory(ctx context.Context, tool string, device int64, item InventoryItem) error {
	return s.saveInventory(ctx, tool, device, item,
		"UPDATE inventory_item SET content = $4, fetched_at = $5 WHERE device_id = $1 AND tool = $2 AND item = $3")
}

func (s *Store) saveInventory(ctx context.Context, tool string, device int64, item InventoryItem, query string) error {
	return pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, query, device, tool, item.ID, item.Item, item.FetchedAt)
		if isCode(err, foreignKeyViolation) {
			return ErrNotFound
		}
		if err = changed(result.RowsAffected(), err, "save an inventory item"); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, "DELETE FROM inventory_thumbnail WHERE device_id = $1", device); err != nil {
			return fmt.Errorf("delete the old thumbnails: %w", err)
		}
		for photo, content := range item.Thumbnails {
			if _, err = tx.Exec(ctx, "INSERT INTO inventory_thumbnail (device_id, photo, content) VALUES ($1, $2, $3)",
				device, photo, content); err != nil {
				return fmt.Errorf("save a thumbnail: %w", err)
			}
		}
		return nil
	})
}

// UnlinkInventory forgets the item of a device.
func (s *Store) UnlinkInventory(ctx context.Context, tool string, device int64) error {
	result, err := s.pool.Exec(ctx, "DELETE FROM inventory_item WHERE device_id = $1 AND tool = $2", device, tool)
	return changed(result.RowsAffected(), err, "unlink an inventory item")
}

// BackupItem is the item that a device is linked to, in a backup.
type BackupItem struct {
	Tool string `json:"tool"`
	Item string `json:"item"`
}

func (b *BackupItem) check() error {
	if b != nil && (!inventory.ValidID(b.Tool) || !inventory.ValidID(b.Item)) {
		return InvalidError(fmt.Sprintf("its inventory item %q in %q isn't an ID", b.Item, b.Tool))
	}
	return nil
}

// restoreInventory links a device to an item, or to none. A copy of the same item stays.
func restoreInventory(ctx context.Context, tx pgx.Tx, device int64, item *BackupItem) error {
	if item == nil {
		_, err := tx.Exec(ctx, "DELETE FROM inventory_item WHERE device_id = $1", device)
		return err
	}
	if _, err := tx.Exec(ctx, "DELETE FROM inventory_item WHERE device_id = $1 AND (tool, item) <> ($2, $3)",
		device, item.Tool, item.Item); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, "INSERT INTO inventory_item (device_id, tool, item) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING",
		device, item.Tool, item.Item)
	return err
}
