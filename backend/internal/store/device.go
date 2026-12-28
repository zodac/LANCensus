package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

// Status tells whether a device is on the network.
type Status string

// The statuses. Unknown means that its network isn't being scanned.
const (
	Online  Status = "online"
	Offline Status = "offline"
	Unknown Status = "unknown"

	// Partial is only for an hour: online for a part of it, and offline for another.
	Partial Status = "partial"

	// Failed is only for an hour: nothing is known of it, as its scans failed.
	Failed Status = "failed"
)

// Device is a device with everything known about it.
type Device struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	DeviceTypeID *int64     `json:"deviceTypeId"`
	OwnerID      *int64     `json:"ownerId"`
	RoomID       *int64     `json:"roomId"`
	VendorName   string     `json:"vendorName"` // to show instead of the vendors of its MACs, or empty
	DNSName      string     `json:"dnsName"`    // to show instead of the DNS names of its MACs, or empty
	Notes        string     `json:"notes"`
	Known        bool       `json:"known"`
	Muted        bool       `json:"muted"`     // send no notifications about it
	Inventory    string     `json:"inventory"` // the ID of the tool with an item that it is linked to, or empty
	CreatedAt    time.Time  `json:"createdAt"`
	Status       Status     `json:"status"`
	IP           string     `json:"ip"` // the lowest of those most recently seen, or empty
	FirstSeen    *time.Time `json:"firstSeen"`
	LastSeen     *time.Time `json:"lastSeen"`
	OnlineSince  *time.Time `json:"onlineSince"`
	MACs         []MAC      `json:"macs"`
	PortScan     *PortScan  `json:"portScan"`         // nil: its ports were never scanned
	Hours        []Status   `json:"hours"`            // the last 24 whole ones, the oldest first. Partial: both online and offline in that hour
	HoursUntil   time.Time  `json:"hoursUntil"`       // when the last of them ended
	Uptime       *Uptime    `json:"uptime,omitempty"` // only when one device is asked for

	InventoryItem *LinkedItem `json:"inventoryItem"` // nil: it has none. Of whichever tool Inventory names
}

// LinkedItem is what the list of devices has of an inventory item, without asking the tool for it.
type LinkedItem struct {
	ID   string `json:"-"`
	Name string `json:"name"` // as it was when the item was last read. Empty: it never was, as after a restore
	Link string `json:"link"` // only in an answer, as the tool can move
}

// MAC is one of a device's network cards.
type MAC struct {
	MAC         string     `json:"mac"`
	Randomised  bool       `json:"randomised"` // the device made it up
	Vendor      string     `json:"vendor"`
	DNSName     string     `json:"dnsName"`
	Status      Status     `json:"status"`
	FirstSeen   *time.Time `json:"firstSeen"`
	LastSeen    *time.Time `json:"lastSeen"`
	OnlineSince *time.Time `json:"onlineSince"`
	Addresses   []Address  `json:"addresses"`
}

// Address is a MAC's IP address on one target.
type Address struct {
	Target   string    `json:"target"`
	IP       string    `json:"ip"`
	LastSeen time.Time `json:"lastSeen"`

	covered bool // the target is being scanned
	missed  int
}

// Devices returns every device, by ID.
func (s *Store) Devices(ctx context.Context, now time.Time, rules Rules) ([]Device, error) {
	return s.devices(ctx, now, rules, nil)
}

// Device returns one device.
func (s *Store) Device(ctx context.Context, id int64, now time.Time, rules Rules) (Device, error) {
	devices, err := s.devices(ctx, now, rules, &id)
	if err != nil {
		return Device{}, err
	}
	if len(devices) == 0 {
		return Device{}, ErrNotFound
	}
	return devices[0], nil
}

func (s *Store) devices(ctx context.Context, now time.Time, rules Rules, id *int64) ([]Device, error) {
	var devices []Device
	limit := now.Add(-rules.Grace)
	// One snapshot, so that a scan or an edit between the queries can't be half seen
	options := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	err := pgx.BeginTxFunc(ctx, s.pool, options, func(tx pgx.Tx) error {
		var err error
		if devices, err = readDevices(ctx, tx, id); err != nil {
			return err
		}
		macs, err := readMACs(ctx, tx, id, limit)
		if err != nil {
			return err
		}
		hours, err := readHours(ctx, tx, id, now, rules)
		if err != nil {
			return err
		}
		for i := range devices {
			d := &devices[i]
			d.MACs, d.Hours, d.HoursUntil = macs[d.ID], hours.of(d.ID), wholeHour(now)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("read the devices: %w", err)
	}
	for i := range devices {
		devices[i].summarise()
	}
	return devices, nil
}

// readDevices returns the devices without their MACs. Nil reads all of them, here and in the functions below.
func readDevices(ctx context.Context, tx pgx.Tx, id *int64) ([]Device, error) {
	rows, err := tx.Query(ctx, `
		SELECT id, name, device_type_id, owner_id, room_id, vendor_name, dns_name, notes, known, muted, created_at,
			ports_scanned_at, coalesce(ports_from, 0), coalesce(ports_to, 0), open_ports,
			coalesce(i.tool, ''), coalesce(i.item, ''), coalesce(i.content->>'name', '')
		FROM device LEFT JOIN inventory_item i ON i.device_id = device.id
		WHERE $1::bigint IS NULL OR id = $1 ORDER BY id`, id)
	if err != nil {
		return nil, err
	}
	devices := []Device{}
	var (
		d         Device
		scan      PortScan
		scannedAt *time.Time
		item      LinkedItem
	)
	into := []any{
		&d.ID, &d.Name, &d.DeviceTypeID, &d.OwnerID, &d.RoomID, &d.VendorName, &d.DNSName, &d.Notes, &d.Known, &d.Muted, &d.CreatedAt,
		&scannedAt, &scan.From, &scan.To, &scan.Open, &d.Inventory, &item.ID, &item.Name,
	}
	_, err = pgx.ForEachRow(rows, into, func() error {
		one := d
		if scannedAt != nil {
			one.PortScan = &PortScan{At: *scannedAt, From: scan.From, To: scan.To, Open: scan.Open}
		}
		if one.Inventory != "" {
			one.InventoryItem = &LinkedItem{ID: item.ID, Name: item.Name}
		}
		devices = append(devices, one)
		return nil
	})
	return devices, err
}

// readMACs returns the MACs of each device, by its ID.
func readMACs(ctx context.Context, tx pgx.Tx, id *int64, limit time.Time) (map[int64][]MAC, error) {
	addresses, err := readAddresses(ctx, tx, id, limit)
	if err != nil {
		return nil, err
	}
	rows, err := tx.Query(ctx, `
		SELECT m.device_id, m.mac::text, m.vendor, m.dns_name, m.first_seen, m.last_seen, p.online_from
		FROM device_mac m LEFT JOIN presence p ON p.mac = m.mac AND p.online_until IS NULL
		WHERE $1::bigint IS NULL OR m.device_id = $1 ORDER BY m.mac`, id)
	if err != nil {
		return nil, err
	}
	macs := map[int64][]MAC{}
	var (
		m        MAC
		deviceID int64
	)
	_, err = pgx.ForEachRow(rows, []any{&deviceID, &m.MAC, &m.Vendor, &m.DNSName, &m.FirstSeen, &m.LastSeen, &m.OnlineSince}, func() error {
		one := m
		one.Randomised = IsRandomised(m.MAC)
		one.Addresses = addresses[m.MAC]
		if one.Addresses == nil {
			one.Addresses = []Address{}
		}
		one.Status = macStatus(one.OnlineSince != nil, one.Addresses)
		if one.Status != Online {
			one.OnlineSince = nil
		}
		macs[deviceID] = append(macs[deviceID], one)
		return nil
	})
	return macs, err
}

func readAddresses(ctx context.Context, tx pgx.Tx, id *int64, limit time.Time) (map[string][]Address, error) {
	rows, err := tx.Query(ctx, `
		SELECT a.mac::text, a.target, host(a.ip), a.last_seen, a.missed,
			EXISTS (SELECT FROM coverage c WHERE c.target = a.target AND c.covered_until >= $2)
		FROM mac_address a JOIN device_mac m ON m.mac = a.mac
		WHERE $1::bigint IS NULL OR m.device_id = $1 ORDER BY a.target`, id, limit)
	if err != nil {
		return nil, err
	}
	addresses := map[string][]Address{}
	var (
		mac string
		a   Address
	)
	_, err = pgx.ForEachRow(rows, []any{&mac, &a.Target, &a.IP, &a.LastSeen, &a.missed, &a.covered}, func() error {
		addresses[mac] = append(addresses[mac], a)
		return nil
	})
	return addresses, err
}

// macStatus needs a target that is being scanned to call a MAC online or offline. One that was never seen is offline.
func macStatus(present bool, addresses []Address) Status {
	covered := slices.ContainsFunc(addresses, func(a Address) bool { return a.covered })
	switch {
	case !covered && len(addresses) > 0:
		return Unknown
	case present:
		return Online
	default:
		return Offline
	}
}

// summarise fills in what a device takes from its MACs.
func (d *Device) summarise() {
	var all []Address
	for _, m := range d.MACs {
		all = append(all, m.Addresses...)
		d.FirstSeen = earlier(d.FirstSeen, m.FirstSeen)
		d.OnlineSince = earlier(d.OnlineSince, m.OnlineSince)
		if d.LastSeen == nil || (m.LastSeen != nil && m.LastSeen.After(*d.LastSeen)) {
			d.LastSeen = m.LastSeen
		}
	}
	d.Status = macStatus(d.OnlineSince != nil, all)
	d.IP = shownIP(all)
}

// shownIP is the lowest address that answered the latest scan. If none did, it is the lowest of those seen last.
func shownIP(all []Address) string {
	var current, latest []Address
	for _, a := range all {
		if a.covered && a.missed == 0 {
			current = append(current, a)
		}
		if len(latest) > 0 && a.LastSeen.After(latest[0].LastSeen) {
			latest = nil
		}
		if len(latest) == 0 || a.LastSeen.Equal(latest[0].LastSeen) {
			latest = append(latest, a)
		}
	}
	if len(current) == 0 {
		current = latest
	}
	if len(current) == 0 {
		return ""
	}
	return slices.MinFunc(current, func(a, b Address) int { return compareIPs(a.IP, b.IP) }).IP
}

func earlier(a, b *time.Time) *time.Time {
	if a == nil || (b != nil && b.Before(*a)) {
		return b
	}
	return a
}

func compareIPs(a, b string) int {
	x, errX := netip.ParseAddr(a)
	y, errY := netip.ParseAddr(b)
	if errX != nil || errY != nil {
		return cmp.Compare(a, b)
	}
	return x.Compare(y)
}

// AddDevice adds a device by hand. If the MAC exists, it returns its device's ID and changes nothing.
func (s *Store) AddDevice(ctx context.Context, mac, name, vendor string) (id int64, created bool, err error) {
	if mac, err = ParseMAC(mac); err != nil {
		return 0, false, err
	}
	if err = validText("name", name, longestName); err != nil {
		return 0, false, err
	}
	err = s.membership(ctx, func(tx pgx.Tx) error {
		existing := tx.QueryRow(ctx, "SELECT device_id FROM device_mac WHERE mac = $1::text::macaddr", mac).Scan(&id)
		if !errors.Is(existing, pgx.ErrNoRows) {
			return existing
		}
		created = true
		// Known, as somebody just typed it in
		return tx.QueryRow(ctx, `
			WITH d AS (INSERT INTO device (name, known) VALUES ($2, true) RETURNING id)
			INSERT INTO device_mac (mac, device_id, vendor) SELECT $1::text::macaddr, id, $3 FROM d RETURNING device_id`, mac, name, vendor).Scan(&id)
	})
	if err != nil {
		return 0, false, fmt.Errorf("add a device: %w", err)
	}
	return id, created, nil
}

// Optional is a value that may be absent, which isn't the same as null.
type Optional[T any] struct {
	Set   bool
	Value T
}

// UnmarshalJSON is only called for a field that is there, null included.
func (o *Optional[T]) UnmarshalJSON(content []byte) error {
	o.Set = true
	return json.Unmarshal(content, &o.Value)
}

// Changes holds the new values of a device's details. One that is nil or not set is left alone.
type Changes struct {
	Name         *string
	VendorName   *string // empty: show the vendors of its MACs
	DNSName      *string // empty: show the DNS names of its MACs
	Notes        *string
	Known        *bool
	Muted        *bool
	DeviceTypeID Optional[*int64] // set to nil: no device type
	OwnerID      Optional[*int64]
	RoomID       Optional[*int64]
}

// UpdateDevice edits a device.
func (s *Store) UpdateDevice(ctx context.Context, id int64, c Changes) error {
	if c.Name != nil {
		if err := validText("name", *c.Name, longestName); err != nil {
			return err
		}
	}
	if c.VendorName != nil {
		if err := validText("vendor", *c.VendorName, longestName); err != nil {
			return err
		}
	}
	if c.DNSName != nil {
		if err := validHost(*c.DNSName); err != nil {
			return err
		}
	}
	if c.Notes != nil {
		if err := validText("notes", *c.Notes, longestNotes); err != nil {
			return err
		}
	}
	result, err := s.pool.Exec(ctx, `
		UPDATE device SET name = coalesce(@name, name), notes = coalesce(@notes, notes), known = coalesce(@known, known),
			device_type_id = CASE WHEN @set_device_type THEN @device_type ELSE device_type_id END,
			owner_id = CASE WHEN @set_owner THEN @owner ELSE owner_id END,
			room_id = CASE WHEN @set_room THEN @room ELSE room_id END,
			muted = coalesce(@muted, muted), vendor_name = coalesce(@vendor_name, vendor_name),
			dns_name = coalesce(@dns_name, dns_name)
		WHERE id = @id`, pgx.StrictNamedArgs{
		"id": id, "name": c.Name, "notes": c.Notes, "known": c.Known, "muted": c.Muted, "vendor_name": c.VendorName, "dns_name": c.DNSName,
		"set_device_type": c.DeviceTypeID.Set, "device_type": c.DeviceTypeID.Value,
		"set_owner": c.OwnerID.Set, "owner": c.OwnerID.Value,
		"set_room": c.RoomID.Set, "room": c.RoomID.Value,
	})
	if isCode(err, foreignKeyViolation) {
		return InvalidError("that device type, owner or room doesn't exist")
	}
	return changed(result.RowsAffected(), err, "edit a device")
}

func changed(rows int64, err error, what string) error {
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	if rows == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteDevice deletes a device and everything about it.
func (s *Store) DeleteDevice(ctx context.Context, id int64) error {
	return s.membership(ctx, func(tx pgx.Tx) error {
		result, err := tx.Exec(ctx, "DELETE FROM device WHERE id = $1", id)
		return changed(result.RowsAffected(), err, "delete a device")
	})
}

// Merge gives a device the MACs of others, and deletes the others.
func (s *Store) Merge(ctx context.Context, id int64, others []int64) error {
	others = slices.Compact(slices.Sorted(slices.Values(others)))
	if len(others) == 0 || slices.Contains(others, id) {
		return InvalidError("name one or more other devices to merge into this one")
	}
	return s.membership(ctx, func(tx pgx.Tx) error {
		var found int
		if err := tx.QueryRow(ctx, "SELECT count(*) FROM device WHERE id = $1 OR id = ANY ($2)", id, others).Scan(&found); err != nil {
			return fmt.Errorf("find the devices: %w", err)
		}
		if found != len(others)+1 {
			return ErrNotFound
		}
		if _, err := tx.Exec(ctx, "UPDATE device_mac SET device_id = $1 WHERE device_id = ANY ($2)", id, others); err != nil {
			return fmt.Errorf("move the MACs: %w", err)
		}
		if _, err := tx.Exec(ctx, "DELETE FROM device WHERE id = ANY ($1)", others); err != nil {
			return fmt.Errorf("delete the merged devices: %w", err)
		}
		return nil
	})
}

// Split moves one of a device's MACs to a new device, and returns that one's ID.
func (s *Store) Split(ctx context.Context, id int64, mac string) (int64, error) {
	mac, invalid := ParseMAC(mac)
	if invalid != nil {
		return 0, invalid
	}
	var created int64
	err := s.membership(ctx, func(tx pgx.Tx) error {
		var total, matching int
		if err := tx.QueryRow(ctx, `
			SELECT count(*), count(*) FILTER (WHERE mac = $2::text::macaddr) FROM device_mac WHERE device_id = $1`,
			id, mac).Scan(&total, &matching); err != nil {
			return fmt.Errorf("find the MAC: %w", err)
		}
		if matching == 0 {
			return ErrNotFound
		}
		if total == 1 {
			return ConflictError("a device's only MAC address can't be split off")
		}
		if err := tx.QueryRow(ctx, `
			INSERT INTO device (known, muted, offline_alert)
			SELECT d.known, d.muted, 'skipped' -- if it is offline, that isn't news
			FROM device d JOIN device_mac m ON m.device_id = d.id WHERE m.mac = $1::text::macaddr
			RETURNING id`, mac).Scan(&created); err != nil {
			return fmt.Errorf("create a device: %w", err)
		}
		if _, err := tx.Exec(ctx, "UPDATE device_mac SET device_id = $1 WHERE mac = $2::text::macaddr", created, mac); err != nil {
			return fmt.Errorf("move the MAC: %w", err)
		}
		return nil
	})
	return created, err
}
