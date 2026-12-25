package store

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/config"
)

func (f fixture) backup() Backup {
	f.t.Helper()
	b, err := f.Backup(f.t.Context(), start)
	if err != nil {
		f.t.Fatal(err)
	}
	return b
}

func (f fixture) restore(b Backup, now time.Time) Restored {
	f.t.Helper()
	done, err := f.Restore(f.t.Context(), b, now)
	if err != nil {
		f.t.Fatal(err)
	}
	return done
}

// full returns the backup of a system with a merged device that has every detail, and one that is new. It is a test within the
// test, as each has one database.
func full(t *testing.T) Backup {
	t.Helper()
	var (
		b       Backup
		skipped bool
	)
	if !t.Run("source", func(t *testing.T) {
		defer func() { skipped = t.Skipped() }()
		b = fill(newFixture(t))
	}) {
		t.FailNow()
	}
	if skipped { // Run counts that as a success
		t.Skip("there is no database")
	}
	return b
}

func fill(f fixture) Backup {
	t := f.t
	t.Helper()
	f.scan(0, lan, see(macA, "192.168.1.5"), see(macB, "192.168.1.6"), see(macC, "192.168.1.7"))
	category, err := f.AddCategory(t.Context(), "Büro / PC", "laptop", "teal")
	if err != nil {
		t.Fatal(err)
	}
	owner, err := f.AddLabel(t.Context(), Owner, "Zoë", "#1e90ff")
	if err != nil {
		t.Fatal(err)
	}
	room, err := f.AddLabel(t.Context(), Room, "Küche", "pink")
	if err != nil {
		t.Fatal(err)
	}
	laptop := f.deviceOf(0, macA)
	if err = f.Merge(t.Context(), laptop.ID, []int64{f.deviceOf(0, macB).ID}); err != nil {
		t.Fatal(err)
	}
	name, vendor, notes, on := `AC/DC "laptop"`, "Tom & Jerry", "one\ntwo", true
	if err = f.UpdateDevice(t.Context(), laptop.ID, Changes{
		Name: &name, VendorName: &vendor, Notes: &notes, Known: &on, Muted: &on, CategoryID: to(&category.ID), OwnerID: to(&owner.ID), RoomID: to(&room.ID),
	}); err != nil {
		t.Fatal(err)
	}
	return f.backup()
}

func TestBackupOnAFreshSystem(t *testing.T) {
	b := full(t)
	content, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	if *b.Devices[0].Room != "Küche" || *b.Devices[1].Room != "" {
		t.Errorf("rooms: got %s", content)
	}
	if len(b.Devices) != 2 || len(b.Devices[0].MACs) != 2 || b.Devices[0].Category != "Büro / PC" || b.Devices[1].Known || !*b.Devices[0].Muted || *b.Devices[1].Muted {
		t.Fatalf("got %s", content)
	}

	fresh := newFixture(t)
	var read Backup
	if err = json.Unmarshal(content, &read); err != nil {
		t.Fatal(err)
	}
	if done := fresh.restore(read, at(5)); done != (Restored{Added: 2}) {
		t.Errorf("got %+v", done)
	}
	// Nothing has been scanned here yet, but the old address is there to see
	if got := fresh.deviceOf(5, macC); got.IP != "192.168.1.7" || got.Status != Unknown {
		t.Errorf("got %+v", got)
	}
	// Once its network is scanned, a device that doesn't answer is offline, still with its address
	fresh.scan(6, lan, see(macA, "192.168.1.99"))
	if got := fresh.deviceOf(6, macC); got.IP != "192.168.1.7" || got.Status != Offline {
		t.Errorf("got %+v", got)
	}
	fresh.want(6, macA, Online)
}

func TestRestoredTwice(t *testing.T) {
	b := full(t)
	content, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	fresh := newFixture(t)
	read := b
	fresh.restore(read, at(5))
	again, err := json.Marshal(fresh.backup())
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(content) {
		t.Errorf("a backup of the restored system differs:\n%s\n%s", content, again)
	}
	// A second time changes nothing
	if done := fresh.restore(read, at(5)); done != (Restored{Updated: 2}) {
		t.Errorf("got %+v", done)
	}
	if again, err = json.Marshal(fresh.backup()); err != nil || string(again) != string(content) {
		t.Errorf("a second restore changed something: %s, error %v", again, err)
	}
}

func TestRestoreAfterAScan(t *testing.T) {
	b := full(t)
	f := newFixture(t)
	if _, err := f.Seed(t.Context(), []config.Category{{Name: "Büro / PC", Icon: "desktop"}}, nil, nil); err != nil {
		t.Fatal(err)
	}
	// The laptop's two MACs were found as two devices, and there is one that the backup doesn't know
	stranger := "02:00:00:00:00:0d"
	f.scan(10, lan, see(macA, "192.168.1.50"), see(macB, "192.168.1.51"), see(stranger, "192.168.1.52"))
	if done := f.restore(b, at(11)); done != (Restored{Added: 1, Updated: 1}) {
		t.Errorf("got %+v", done)
	}
	laptop := f.deviceOf(11, macA)
	if laptop.Name != `AC/DC "laptop"` || !laptop.Known || laptop.VendorName != "Tom & Jerry" || laptop.Notes != "one\ntwo" || len(laptop.MACs) != 2 || laptop.OwnerID == nil || laptop.RoomID == nil {
		t.Errorf("got %+v", laptop)
	}
	if laptop.Status != Online || laptop.IP != "192.168.1.50" || !laptop.FirstSeen.Equal(at(0)) || !laptop.LastSeen.Equal(at(10)) {
		t.Errorf("the scan's findings were lost: %+v", laptop)
	}
	if got := f.deviceOf(11, stranger); got.Known || len(got.MACs) != 1 {
		t.Errorf("got %+v", got)
	}
	devices, err := f.Devices(t.Context(), at(11), rules)
	if err != nil || len(devices) != 3 {
		t.Errorf("%d devices, error %v", len(devices), err)
	}
	categories, err := f.Categories(t.Context())
	if err != nil || len(categories) != 1 || categories[0].Icon != b.Categories[0].Icon || categories[0].Colour != b.Categories[0].Colour {
		t.Errorf("got %+v, error %v", categories, err)
	}
}

// Version 1 had no rooms, muted devices or vendor names, and versions 2 to 4 had alerts instead: restoring one leaves all of them alone.
func TestRestoreAnOldBackup(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.5"))
	b := f.backup()
	off, on := false, true
	b.Version, b.Rooms, b.Devices[0].Muted, b.Devices[0].Alerts, b.Devices[0].Room = 1, nil, nil, &off, nil
	b.Devices[0].VendorName = nil
	vendor := "Mine"
	room, err := f.AddLabel(t.Context(), Room, "Kitchen", "")
	if err != nil {
		t.Fatal(err)
	}
	if err = f.UpdateDevice(t.Context(), f.deviceOf(0, macA).ID, Changes{RoomID: to(&room.ID), VendorName: &vendor, Muted: &on}); err != nil {
		t.Fatal(err)
	}
	f.restore(b, at(1))
	if d := f.deviceOf(1, macA); !d.Muted || d.RoomID == nil || d.VendorName != vendor {
		t.Errorf("the mute, the room or the vendor was lost: %+v", d)
	}
}

// Before version 4 owners and rooms had no colour: one that exists keeps its own, and a new one gets the next.
func TestRestoreWithoutColours(t *testing.T) {
	b := full(t)
	b.Version, b.Owners[0].Colour, b.Rooms[0].Colour = 3, "", ""
	f := newFixture(t)
	if _, err := f.AddLabel(t.Context(), Owner, "Zoë", "#123456"); err != nil {
		t.Fatal(err)
	}
	f.restore(b, at(1))
	if got := f.backup(); got.Owners[0].Colour != "#123456" || got.Rooms[0].Colour != colours[0] {
		t.Errorf("got %+v and %+v", got.Owners, got.Rooms)
	}
}

// A device that was merged since the backup is taken apart again.
func TestRestoreUndoesAMerge(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.5"), see(macB, "192.168.1.6"))
	b := f.backup()
	if err := f.Merge(t.Context(), f.deviceOf(0, macA).ID, []int64{f.deviceOf(0, macB).ID}); err != nil {
		t.Fatal(err)
	}
	if done := f.restore(b, at(1)); done != (Restored{Added: 1, Updated: 1}) {
		t.Errorf("got %+v", done)
	}
	if f.deviceOf(1, macA).ID == f.deviceOf(1, macB).ID {
		t.Error("still one device")
	}
}

func TestRestoreRefusesABadBackup(t *testing.T) {
	good := full(t)
	content, err := json.Marshal(good)
	if err != nil {
		t.Fatal(err)
	}
	f := newFixture(t)
	for want, spoil := range map[string]func(b *Backup){
		"isn't a LANCensus backup": func(b *Backup) { b.Format = "" },
		"newer version":            func(b *Backup) { b.Version = backupVersion + 1 },
		"in the backup twice":      func(b *Backup) { b.Devices[1].MACs[0].MAC = strings.ToUpper(macA) },
		"isn't a device's MAC":     func(b *Backup) { b.Devices[1].MACs[0].MAC = "x" },
		"no MAC address":           func(b *Backup) { b.Devices[1].MACs = nil },
		`category "Gone"`:          func(b *Backup) { b.Devices[1].Category = "Gone" },
		`owner "Gone"`:             func(b *Backup) { b.Devices[1].Owner = "Gone" },
		`room "Gone"`:              func(b *Backup) { b.Devices[1].Room = new("Gone") },
		"the colour must be":       func(b *Backup) { b.Categories[0].Colour = "url(x)" },
		`owner "Zoë": the colour`:  func(b *Backup) { b.Owners[0].Colour = "" },
		"don't fit together":       func(b *Backup) { b.Devices[1].MACs[0].FirstSeen = nil },
		"isn't an IPv4":            func(b *Backup) { b.Devices[1].MACs[0].Addresses[0].IP = "::1" },
		"no network or date":       func(b *Backup) { b.Devices[1].MACs[0].Addresses[0].Target = "" },
		"spaces around":            func(b *Backup) { b.Owners[0].Name = " Zoë" },
		"longer than":              func(b *Backup) { b.Devices[1].Name = strings.Repeat("x", 201) },
	} {
		var b Backup
		if err := json.Unmarshal(content, &b); err != nil {
			t.Fatal(err)
		}
		spoil(&b)
		_, err := f.Restore(t.Context(), b, start)
		if _, invalid := errors.AsType[InvalidError](err); !invalid || !strings.Contains(err.Error(), want) {
			t.Errorf("want %q, got %v", want, err)
		}
	}
	if b := f.backup(); len(b.Devices)+len(b.Categories)+len(b.Owners)+len(b.Rooms) != 0 {
		t.Errorf("something was stored: %+v", b)
	}
}

func TestRestoreDoesNotTrustTheFuture(t *testing.T) {
	b := full(t)
	f := newFixture(t)
	f.restore(b, at(-60))
	if got := f.deviceOf(0, macA); !got.LastSeen.Equal(at(-60)) || !got.FirstSeen.Equal(at(-60)) {
		t.Errorf("got %v to %v", got.FirstSeen, got.LastSeen)
	}
}
