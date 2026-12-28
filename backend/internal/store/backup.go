package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	backupFormat  = "lancensus-backup"
	backupVersion = 9 // since 9, a device can have an item in an inventory
	oldestBackup  = 7 // those before are from before the first release
)

// Backup is everything about the devices except when each was online. It has their last addresses too, as after a loss not every
// device may be back on the network. Device types, owners and rooms are named, not numbered, as another database numbers them differently.
//
// Raise backupVersion with every new field, as an older program refuses one that it doesn't know, and then says why.
type Backup struct {
	Format      string             `json:"format"`
	Version     int                `json:"version"`
	CreatedAt   time.Time          `json:"createdAt"`
	DeviceTypes []BackupDeviceType `json:"deviceTypes"`
	Owners      []BackupLabel      `json:"owners"`
	Rooms       []BackupLabel      `json:"rooms"`
	Devices     []BackupDevice     `json:"devices"`
}

// BackupDeviceType is a device type in a backup.
type BackupDeviceType struct {
	Name   string `json:"name"`
	Icon   string `json:"icon"`
	Colour string `json:"colour"`
}

// BackupLabel is an owner or a room in a backup.
type BackupLabel struct {
	Name   string `json:"name"`
	Colour string `json:"colour"`
}

// BackupDevice is a device in a backup.
type BackupDevice struct {
	Name       string      `json:"name"`
	DeviceType string      `json:"deviceType"` // empty: none
	Owner      string      `json:"owner"`      // empty: none
	Room       string      `json:"room"`       // empty: none
	VendorName string      `json:"vendorName"` // empty: those of its MACs
	DNSName    string      `json:"dnsName"`    // empty: those of its MACs
	Notes      string      `json:"notes"`
	Known      bool        `json:"known"`
	Muted      bool        `json:"muted"`
	Inventory  *BackupItem `json:"inventory"` // nil: it has none
	MACs       []BackupMAC `json:"macs"`
}

// BackupItem is the item that a device is linked to, in a backup.
type BackupItem struct {
	Tool string `json:"tool"`
	Item string `json:"item"`
}

// BackupMAC is one of the network cards of a device in a backup.
type BackupMAC struct {
	MAC       string          `json:"mac"`
	Vendor    string          `json:"vendor"`
	DNSName   string          `json:"dnsName"`
	FirstSeen *time.Time      `json:"firstSeen"`
	LastSeen  *time.Time      `json:"lastSeen"`
	Addresses []BackupAddress `json:"addresses"`
}

// BackupAddress is the last IP address of a MAC on one target.
type BackupAddress struct {
	Target   string    `json:"target"`
	IP       string    `json:"ip"`
	LastSeen time.Time `json:"lastSeen"`
}

// CheckBackup tells whether a file is a backup that this program can read.
func CheckBackup(format string, version int) error {
	if format != backupFormat {
		return InvalidError("this isn't a LANCensus backup")
	}
	if version < oldestBackup {
		return InvalidError("this backup is from a version of LANCensus that is too old to import")
	}
	if version > backupVersion {
		return InvalidError("this backup is from a newer version of LANCensus: update this one first")
	}
	return nil
}

// Backup returns the device types, owners, rooms and devices.
func (s *Store) Backup(ctx context.Context, now time.Time) (Backup, error) {
	b := Backup{Format: backupFormat, Version: backupVersion, CreatedAt: now.UTC().Truncate(time.Second)}
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, "SELECT name, icon, colour FROM device_type ORDER BY lower(name), id")
		if err != nil {
			return err
		}
		if b.DeviceTypes, err = pgx.CollectRows(rows, pgx.RowToStructByPos[BackupDeviceType]); err != nil {
			return err
		}
		if b.Owners, err = backupLabels(ctx, tx, Owner); err != nil {
			return err
		}
		if b.Rooms, err = backupLabels(ctx, tx, Room); err != nil {
			return err
		}
		b.Devices, err = backupDevices(ctx, tx)
		return err
	})
	if err != nil {
		return Backup{}, fmt.Errorf("read a backup: %w", err)
	}
	return b, nil
}

func backupLabels(ctx context.Context, tx pgx.Tx, kind LabelKind) ([]BackupLabel, error) {
	rows, err := tx.Query(ctx, "SELECT name, colour FROM "+kind.table()+" ORDER BY lower(name), id")
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[BackupLabel])
}

// backupAddresses returns the addresses of each MAC.
func backupAddresses(ctx context.Context, tx pgx.Tx) (map[string][]BackupAddress, error) {
	rows, err := tx.Query(ctx, "SELECT mac::text, target, host(ip), last_seen FROM mac_address ORDER BY mac, target")
	if err != nil {
		return nil, err
	}
	addresses := map[string][]BackupAddress{}
	var (
		mac string
		a   BackupAddress
	)
	_, err = pgx.ForEachRow(rows, []any{&mac, &a.Target, &a.IP, &a.LastSeen}, func() error {
		addresses[mac] = append(addresses[mac], a)
		return nil
	})
	return addresses, err
}

func backupDevices(ctx context.Context, tx pgx.Tx) ([]BackupDevice, error) {
	addresses, err := backupAddresses(ctx, tx)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT d.id, d.name, coalesce(c.name, ''), coalesce(o.name, ''), coalesce(r.name, ''), d.vendor_name, d.dns_name, d.notes, d.known, d.muted,
			coalesce(i.tool, ''), coalesce(i.item, ''), m.mac::text, m.vendor, m.dns_name, m.first_seen, m.last_seen
		FROM device d JOIN device_mac m ON m.device_id = d.id
		LEFT JOIN device_type c ON c.id = d.device_type_id LEFT JOIN owner o ON o.id = d.owner_id
		LEFT JOIN room r ON r.id = d.room_id LEFT JOIN inventory_item i ON i.device_id = d.id
		ORDER BY d.id, m.mac`)
	if err != nil {
		return nil, err
	}
	devices := []BackupDevice{} // never null in the file
	var (
		id, before int64
		d          BackupDevice
		m          BackupMAC
		item       BackupItem
	)
	into := []any{
		&id, &d.Name, &d.DeviceType, &d.Owner, &d.Room, &d.VendorName, &d.DNSName, &d.Notes, &d.Known, &d.Muted,
		&item.Tool, &item.Item, &m.MAC, &m.Vendor, &m.DNSName, &m.FirstSeen, &m.LastSeen,
	}
	_, err = pgx.ForEachRow(rows, into, func() error {
		if id != before {
			before = id
			one := d
			if item.Tool != "" {
				one.Inventory = &BackupItem{Tool: item.Tool, Item: item.Item}
			}
			devices = append(devices, one)
		}
		last := &devices[len(devices)-1]
		one := m
		one.Addresses = append([]BackupAddress{}, addresses[m.MAC]...) // never null either
		last.MACs = append(last.MACs, one)
		return nil
	})
	return devices, err
}
