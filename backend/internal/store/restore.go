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

	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/untrusted"
)

// Restored counts what a restore did.
type Restored struct {
	Added   int `json:"added"`
	Updated int `json:"updated"`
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

func (b *BackupItem) check() error {
	if b != nil && (!inventory.ValidID(b.Tool) || !inventory.ValidID(b.Item)) {
		return InvalidError(fmt.Sprintf("its inventory item %q in %q isn't an ID", b.Item, b.Tool))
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
