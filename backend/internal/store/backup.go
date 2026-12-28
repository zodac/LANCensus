package store

import (
	"cmp"
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	backupFormat  = "lancensus-backup"
	backupVersion = 9 // since 9, a device can have an item in an inventory
)

// Backup is everything about the devices except when each was online. It has their last addresses too, as after a loss not every
// device may be back on the network. Device types, owners and rooms are named, not numbered, as another database numbers them differently.
//
// Raise backupVersion with every new field, as an older program refuses one that it doesn't know, and then says why.
// Those before 7 are from before the first release, and are refused.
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

// Restored counts what a restore did.
type Restored struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
}

// CheckBackup tells whether a file is a backup that this program can read.
func CheckBackup(format string, version int) error {
	if format != backupFormat {
		return InvalidError("this isn't a LANCensus backup")
	}
	if version < 7 {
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

// check refuses a backup that was damaged or edited wrongly, before anything is stored. It also puts the MACs in their usual form.
func (b *Backup) check() error {
	if err := CheckBackup(b.Format, b.Version); err != nil {
		return err
	}
	deviceTypes, macs := map[string]bool{"": true}, map[string]bool{}
	for i := range b.DeviceTypes {
		c := &b.DeviceTypes[i]
		if err := cmp.Or(plainLabel(c.Name), validLook(c.Icon, c.Colour)); err != nil {
			return InvalidError(fmt.Sprintf("device type %q: %s", c.Name, err))
		}
		deviceTypes[c.Name] = true
	}
	owners, err := checkLabels(Owner, b.Owners)
	if err != nil {
		return err
	}
	rooms, err := checkLabels(Room, b.Rooms)
	if err != nil {
		return err
	}
	for i := range b.Devices {
		d := &b.Devices[i]
		if err := d.check(deviceTypes, owners, rooms, macs); err != nil {
			return InvalidError(fmt.Sprintf("device %d, %q: %s", i+1, d.Name, err))
		}
	}
	return nil
}

// checkLabels returns the names that a device may have, which include none.
func checkLabels(kind LabelKind, labels []BackupLabel) (map[string]bool, error) {
	names := map[string]bool{"": true}
	for _, l := range labels {
		if err := cmp.Or(plainLabel(l.Name), validColour(l.Colour)); err != nil {
			return nil, InvalidError(fmt.Sprintf("%s %q: %s", kind, l.Name, err))
		}
		names[l.Name] = true
	}
	return names, nil
}

// plainLabel refuses a name that would be stored differently from how the devices refer to it.
func plainLabel(name string) error {
	stored, err := labelName(name)
	if err == nil && stored != name {
		err = InvalidError("the name has spaces around it")
	}
	return err
}

func (d *BackupDevice) check(deviceTypes, owners, rooms, macs map[string]bool) error {
	if err := cmp.Or(
		validText("name", d.Name, longestName),
		validText("vendor", d.VendorName, longestName),
		validHost(d.DNSName),
		validText("notes", d.Notes, longestNotes),
	); err != nil {
		return err
	}
	if err := d.Inventory.check(); err != nil {
		return err
	}
	if !deviceTypes[d.DeviceType] {
		return InvalidError(fmt.Sprintf("its device type %q isn't in the backup", d.DeviceType))
	}
	if !owners[d.Owner] {
		return InvalidError(fmt.Sprintf("its owner %q isn't in the backup", d.Owner))
	}
	if !rooms[d.Room] {
		return InvalidError(fmt.Sprintf("its room %q isn't in the backup", d.Room))
	}
	if len(d.MACs) == 0 {
		return InvalidError("it has no MAC address")
	}
	for i := range d.MACs {
		if err := d.MACs[i].check(macs); err != nil {
			return err
		}
	}
	return nil
}

// check also writes the MAC in the usual way, and adds it to those that were already in the backup.
func (m *BackupMAC) check(macs map[string]bool) error {
	mac, err := ParseMAC(m.MAC)
	if err = cmp.Or(err, validText("vendor", m.Vendor, longestName), validText("DNS name", m.DNSName, longestName)); err != nil {
		return err
	}
	if macs[mac] {
		return InvalidError("its MAC address " + strings.ToUpper(mac) + " is in the backup twice")
	}
	if (m.FirstSeen == nil) != (m.LastSeen == nil) || (m.FirstSeen != nil && m.LastSeen.Before(*m.FirstSeen)) {
		return InvalidError("the dates of " + strings.ToUpper(mac) + " don't fit together")
	}
	for _, a := range m.Addresses {
		if err := a.check(); err != nil {
			return err
		}
	}
	// A scan found them once, and the file could have been changed since
	m.Vendor, m.DNSName = untrusted.New(m.Vendor).Line(), untrusted.New(m.DNSName).Host()
	macs[mac], m.MAC = true, mac
	return nil
}

func (a BackupAddress) check() error {
	if ip, err := netip.ParseAddr(a.IP); err != nil || !ip.Is4() {
		return InvalidError(fmt.Sprintf("%q isn't an IPv4 address", a.IP))
	}
	if a.Target == "" || a.LastSeen.IsZero() {
		return InvalidError("the address " + a.IP + " has no network or date")
	}
	return validText("network", a.Target, longestName)
}

// Restore puts a backup into the database. The backup wins over the devices that have its MACs, which a first scan may have
// found already. Other devices, and device types from the settings, stay as they are. All of it is stored, or nothing.
func (s *Store) Restore(ctx context.Context, b Backup, now time.Time) (Restored, error) {
	var done Restored
	if err := b.check(); err != nil {
		return done, err
	}
	err := s.membership(ctx, func(tx pgx.Tx) error {
		labels, err := restoreLabels(ctx, tx, b)
		if err != nil {
			return err
		}
		used := map[int64]bool{} // devices that already stand for one in the backup
		for _, d := range b.Devices {
			id, found, err := restoreDevice(ctx, tx, d, labels, used, now)
			if err != nil {
				return fmt.Errorf("restore device %q: %w", d.Name, err)
			}
			used[id] = true
			if found {
				done.Updated++
			} else {
				done.Added++
			}
		}
		// Those whose every MAC now belongs to a device of the backup
		if _, err := tx.Exec(ctx, "DELETE FROM device d WHERE NOT EXISTS (SELECT FROM device_mac m WHERE m.device_id = d.id)"); err != nil {
			return fmt.Errorf("delete the devices that were taken over: %w", err)
		}
		return nil
	})
	if err != nil {
		return Restored{}, err
	}
	return done, nil
}

// labelIDs holds the ID of each name. An absent one is nil, which stands for none.
type labelIDs struct {
	deviceTypes, owners, rooms map[string]*int64
}

func restoreLabels(ctx context.Context, tx pgx.Tx, b Backup) (labelIDs, error) {
	ids := labelIDs{deviceTypes: map[string]*int64{}}
	for _, c := range b.DeviceTypes {
		var id int64
		if err := tx.QueryRow(ctx, `
			INSERT INTO device_type (name, icon, colour) VALUES ($1, $2, $3)
			ON CONFLICT (name) DO UPDATE SET icon = excluded.icon, colour = excluded.colour RETURNING id`,
			c.Name, c.Icon, c.Colour).Scan(&id); err != nil {
			return labelIDs{}, fmt.Errorf("restore device type %q: %w", c.Name, err)
		}
		ids.deviceTypes[c.Name] = &id
	}
	var err error
	if ids.owners, err = restoreNames(ctx, tx, Owner, b.Owners); err != nil {
		return labelIDs{}, err
	}
	ids.rooms, err = restoreNames(ctx, tx, Room, b.Rooms)
	return ids, err
}

func restoreNames(ctx context.Context, tx pgx.Tx, kind LabelKind, labels []BackupLabel) (map[string]*int64, error) {
	ids := map[string]*int64{}
	for _, l := range labels {
		var id int64
		if err := tx.QueryRow(ctx, "INSERT INTO "+kind.table()+` (name, colour) VALUES ($1, $2)
			ON CONFLICT (name) DO UPDATE SET colour = excluded.colour RETURNING id`, l.Name, l.Colour).Scan(&id); err != nil {
			return nil, fmt.Errorf("restore %s %q: %w", kind, l.Name, err)
		}
		ids[l.Name] = &id
	}
	return ids, nil
}

func restoreDevice(
	ctx context.Context, tx pgx.Tx, d BackupDevice, labels labelIDs, used map[int64]bool, now time.Time,
) (id int64, found bool, err error) {
	macs := make([]string, len(d.MACs))
	for i, m := range d.MACs {
		macs[i] = m.MAC
	}
	rows, err := tx.Query(ctx, "SELECT DISTINCT device_id FROM device_mac WHERE mac = ANY ($1::text[]::macaddr[]) ORDER BY device_id", macs)
	if err != nil {
		return 0, false, err
	}
	owners, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		return 0, false, err
	}
	// Chosen here, as sending the used ones with every device would take ever longer
	if i := slices.IndexFunc(owners, func(owner int64) bool { return !used[owner] }); i >= 0 {
		id, found = owners[i], true
	} else {
		err = tx.QueryRow(ctx, "INSERT INTO device (offline_alert) VALUES ('skipped') RETURNING id").Scan(&id)
	}
	if err != nil {
		return 0, false, err
	}
	if err = restoreDetails(ctx, tx, id, d, labels); err != nil {
		return 0, false, err
	}
	for _, m := range d.MACs {
		// What a scan found since is newer. A date in the future, from a wrong clock, would never be overtaken
		if _, err = tx.Exec(ctx, `
			INSERT INTO device_mac AS m (mac, device_id, vendor, dns_name, first_seen, last_seen)
			VALUES ($1::text::macaddr, $2, $3, $4, least($5::timestamptz, CASE WHEN $5 IS NOT NULL THEN $7::timestamptz END),
				least($6::timestamptz, CASE WHEN $6 IS NOT NULL THEN $7::timestamptz END))
			ON CONFLICT (mac) DO UPDATE SET device_id = excluded.device_id,
				vendor = coalesce(nullif(m.vendor, ''), excluded.vendor), dns_name = coalesce(nullif(m.dns_name, ''), excluded.dns_name),
				first_seen = least(m.first_seen, excluded.first_seen), last_seen = greatest(m.last_seen, excluded.last_seen)`,
			m.MAC, id, m.Vendor, m.DNSName, m.FirstSeen, m.LastSeen, now); err != nil {
			return 0, false, err
		}
		for _, a := range m.Addresses {
			if _, err = tx.Exec(ctx, `
				INSERT INTO mac_address AS a (mac, target, ip, last_seen) VALUES ($1::text::macaddr, $2, $3::text::inet, least($4, $5::timestamptz))
				ON CONFLICT (mac, target) DO UPDATE SET ip = excluded.ip, last_seen = excluded.last_seen WHERE a.last_seen < excluded.last_seen`,
				m.MAC, a.Target, a.IP, a.LastSeen, now); err != nil {
				return 0, false, err
			}
		}
	}
	return id, found, nil
}

// restoreDetails gives a device what a person entered about it.
func restoreDetails(ctx context.Context, tx pgx.Tx, id int64, d BackupDevice, labels labelIDs) error {
	if _, err := tx.Exec(ctx, `
		UPDATE device SET name = $2, device_type_id = $3, owner_id = $4, notes = $5, known = $6, muted = $7, room_id = $8, vendor_name = $9,
			dns_name = $10
		WHERE id = $1`,
		id, d.Name, labels.deviceTypes[d.DeviceType], labels.owners[d.Owner], d.Notes, d.Known, d.Muted,
		labels.rooms[d.Room], d.VendorName, d.DNSName); err != nil {
		return err
	}
	return restoreInventory(ctx, tx, id, d.Inventory)
}
