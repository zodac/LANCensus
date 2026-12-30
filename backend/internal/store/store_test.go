package store

import (
	"cmp"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/database"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/testdb"
)

const (
	macA = "02:00:00:00:00:0a"
	macB = "02:00:00:00:00:0b"
	macC = "02:00:00:00:00:0c"

	lan   = "eth0:192.168.1.0/24"
	other = "eth0:192.168.5.0/24"
)

var (
	start = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	rules = Rules{Missed: 3, Grace: 8 * time.Minute, Interval: 5 * time.Minute}
)

type fixture struct {
	*Store

	t    *testing.T
	pool *pgxpool.Pool
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	pool := testdb.Empty(t)
	if err := database.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	return fixture{New(pool), t, pool}
}

// to is a change of a device's type, owner or room.
func to(id *int64) Optional[*int64] { return Optional[*int64]{Set: true, Value: id} }

func at(minutes int) time.Time { return start.Add(time.Duration(minutes) * time.Minute) }

func see(mac, ip string) Sighting {
	return Sighting{MAC: mac, IP: netip.MustParseAddr(ip), Vendor: "Maker"}
}

func (f fixture) scan(minute int, target string, seen ...Sighting) Recorded {
	f.t.Helper()
	recorded, err := f.Record(f.t.Context(), target, at(minute), seen, rules)
	if err != nil {
		f.t.Fatal(err)
	}
	return recorded
}

// deviceOf returns the device that has a MAC.
func (f fixture) deviceOf(minute int, mac string) Device {
	f.t.Helper()
	devices, err := f.Devices(f.t.Context(), at(minute), rules)
	if err != nil {
		f.t.Fatal(err)
	}
	i := slices.IndexFunc(devices, func(d Device) bool {
		return slices.ContainsFunc(d.MACs, func(m MAC) bool { return m.MAC == mac })
	})
	if i < 0 {
		f.t.Fatalf("no device has %s", mac)
	}
	return devices[i]
}

func (f fixture) want(minute int, mac string, want Status) {
	f.t.Helper()
	if got := f.deviceOf(minute, mac).Status; got != want {
		f.t.Errorf("minute %d: %s is %s, want %s", minute, mac, got, want)
	}
}

type period struct{ from, until int } // minutes; -1 is still open

func (f fixture) periods(sql string, args ...any) []period {
	f.t.Helper()
	rows, err := f.pool.Query(f.t.Context(), sql, args...)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	periods := []period{}
	for rows.Next() {
		var from time.Time
		var until *time.Time
		if err = rows.Scan(&from, &until); err != nil {
			f.t.Fatal(err)
		}
		p := period{int(from.Sub(start).Minutes()), -1}
		if until != nil {
			p.until = int(until.Sub(start).Minutes())
		}
		periods = append(periods, p)
	}
	return periods
}

func (f fixture) wantPresence(mac string, want ...period) {
	f.t.Helper()
	if got := f.periods("SELECT online_from, online_until FROM presence WHERE mac = $1::text::macaddr ORDER BY 1", mac); !slices.Equal(got, want) {
		f.t.Errorf("presence of %s: %v, want %v", mac, got, want)
	}
}

func (f fixture) wantCoverage(target string, want ...period) {
	f.t.Helper()
	if got := f.periods("SELECT covered_from, covered_until FROM coverage WHERE target = $1 ORDER BY 1", target); !slices.Equal(got, want) {
		f.t.Errorf("coverage of %s: %v, want %v", target, got, want)
	}
}

func TestNewDevice(t *testing.T) {
	f := newFixture(t)
	first := f.scan(0, lan, see(macA, "192.168.1.10"))
	if len(first.New) != 1 || len(first.Moved) != 1 {
		t.Errorf("first scan: %+v", first)
	}
	if again := f.scan(2, lan, see(macA, "192.168.1.10")); len(again.New) != 0 || len(again.Moved) != 0 {
		t.Errorf("second scan: %+v", again)
	}
	if moved := f.scan(4, lan, see(macA, "192.168.1.9")); len(moved.New) != 0 || len(moved.Moved) != 1 {
		t.Errorf("after moving: %+v", moved)
	}
	d := f.deviceOf(4, macA)
	if d.Known || d.Name != "" || d.IP != "192.168.1.9" || d.MACs[0].Vendor != "Maker" || !d.FirstSeen.Equal(at(0)) || !d.LastSeen.Equal(at(4)) ||
		!d.OnlineSince.Equal(at(0)) {
		t.Errorf("got %+v", d)
	}
}

func TestOfflineAfterMissedScans(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"))
	f.scan(2, lan, see(macA, "192.168.1.10"))
	f.scan(4, lan)
	f.scan(6, lan)
	f.want(6, macA, Online)
	f.wantPresence(macA, period{0, -1})
	f.scan(8, lan)
	f.want(8, macA, Offline)
	f.wantPresence(macA, period{0, 2}) // when it was last seen, not when that was noticed
	f.scan(10, lan, see(macA, "192.168.1.10"))
	f.want(10, macA, Online)
	f.wantPresence(macA, period{0, 2}, period{10, -1})
	f.wantCoverage(lan, period{0, 10})
}

func TestAReplyResetsTheCount(t *testing.T) {
	f := newFixture(t)
	for minute := 0; minute <= 24; minute += 2 {
		if minute%6 == 0 { // answers every third scan
			f.scan(minute, lan, see(macA, "192.168.1.10"))
		} else {
			f.scan(minute, lan)
		}
	}
	f.wantPresence(macA, period{0, -1})
}

// A failed scan must not mark every device offline.
func TestFailedScans(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"))
	f.scan(2, lan, see(macA, "192.168.1.10"))
	settle := func(minute int) {
		t.Helper()
		if err := f.Settle(t.Context(), at(minute), rules); err != nil {
			t.Fatal(err)
		}
	}
	settle(6)
	f.want(6, macA, Online)
	settle(12) // past the grace period
	f.want(12, macA, Unknown)
	f.wantPresence(macA, period{0, 2})
	f.scan(20, lan, see(macA, "192.168.1.10"))
	f.want(20, macA, Online)
	f.wantPresence(macA, period{0, 2}, period{20, -1})
	f.wantCoverage(lan, period{0, 2}, period{20, 20})
}

func TestShortRestartChangesNothing(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"))
	f.scan(7, lan, see(macA, "192.168.1.10"))
	f.wantPresence(macA, period{0, -1})
	f.wantCoverage(lan, period{0, 7})
}

func TestLongRestart(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"), see(macB, "192.168.1.11"))
	f.want(60, macA, Unknown) // started again, but not scanned yet
	f.scan(60, lan, see(macA, "192.168.1.10"))
	f.want(60, macA, Online)
	f.want(60, macB, Offline)
	f.wantPresence(macA, period{0, 0}, period{60, -1})
	f.wantPresence(macB, period{0, 0})
}

func TestOneMACOnSeveralTargets(t *testing.T) {
	f := newFixture(t)
	router := func(minute int) {
		f.scan(minute, other, see(macA, "192.168.5.1"))
		f.scan(minute, lan, see(macA, "192.168.1.1"))
	}
	router(0)
	router(2)
	d := f.deviceOf(2, macA)
	if len(d.MACs) != 1 || len(d.MACs[0].Addresses) != 2 || d.IP != "192.168.1.1" {
		t.Errorf("got %+v", d)
	}
	// Silent on one, but still there on the other
	for minute := 4; minute <= 12; minute += 2 {
		f.scan(minute, lan)
		f.scan(minute, other, see(macA, "192.168.5.1"))
	}
	f.want(12, macA, Online)
	f.wantPresence(macA, period{0, -1})
	if got := f.deviceOf(12, macA).IP; got != "192.168.5.1" {
		t.Errorf("shows %s, which no longer answers", got)
	}
	// One target removed from the settings must not keep it online for ever
	for minute := 14; minute <= 30; minute += 2 {
		f.scan(minute, lan)
	}
	f.want(30, macA, Offline)
	f.wantPresence(macA, period{0, 12})
}

func TestDNSName(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"), see(macB, "192.168.1.11"))
	name := "Mine"
	if err := f.UpdateDevice(t.Context(), f.deviceOf(0, macB).ID, Changes{Name: &name}); err != nil {
		t.Fatal(err)
	}
	for _, mac := range []string{macA, macB} {
		if err := f.SetDNSName(t.Context(), mac, "phone.lan"); err != nil {
			t.Fatal(err)
		}
	}
	a, b := f.deviceOf(0, macA), f.deviceOf(0, macB)
	if a.Name != "" || a.MACs[0].DNSName != "phone.lan" || b.Name != "Mine" || b.MACs[0].DNSName != "phone.lan" {
		t.Errorf("names %q and %q", a.Name, b.Name)
	}
	for _, bad := range []string{"<b>.lan", "a b", "a\nb", strings.Repeat("a", 201)} {
		if err := f.SetDNSName(t.Context(), macA, bad); err == nil {
			t.Errorf("stored %q", bad)
		}
	}
	// A notification is about the DNS name if nobody gave the device another one
	r := f.scan(2, lan, see(macA, "192.168.1.20"), see(macB, "192.168.1.21"))
	names := []string{}
	for _, one := range r.Readdressed {
		names = append(names, one.Name)
	}
	slices.Sort(names)
	if want := []string{"Mine", "phone.lan"}; !slices.Equal(names, want) {
		t.Errorf("told about %q, want %q", names, want)
	}
	// Or about the one that a person typed, which no scan changes until it is cleared
	for i, typed := range []string{"typed.lan", ""} {
		minute := 4 + 2*i
		if err := f.UpdateDevice(t.Context(), f.deviceOf(minute, macA).ID, Changes{DNSName: &typed}); err != nil {
			t.Fatal(err)
		}
		if err := f.SetDNSName(t.Context(), macA, "phone.lan"); err != nil {
			t.Fatal(err)
		}
		if d := f.deviceOf(minute, macA); d.DNSName != typed || d.MACs[0].DNSName != "phone.lan" {
			t.Errorf("got %+v", d)
		}
		r = f.scan(minute, lan, see(macA, fmt.Sprintf("192.168.1.%d", 30+minute)))
		if want := cmp.Or(typed, "phone.lan"); len(r.Readdressed) != 1 || r.Readdressed[0].Name != want {
			t.Errorf("told about %+v, want %q", r.Readdressed, want)
		}
	}
	for _, bad := range []string{"http://a", "a b", "a..b", ".a", "a/b"} {
		if err := f.UpdateDevice(t.Context(), f.deviceOf(6, macA).ID, Changes{DNSName: &bad}); err == nil {
			t.Errorf("%q was accepted as a DNS name", bad)
		}
	}
}

// What DNS says later doesn't rename a device that a person has confirmed.
func TestKnownDevicesKeepTheirDNSName(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"), see(macB, "192.168.1.11"), see(macC, "192.168.1.12"))
	set := func(mac, name, want string) {
		t.Helper()
		if err := f.SetDNSName(t.Context(), mac, name); err != nil {
			t.Fatal(err)
		}
		if got := f.deviceOf(0, mac).MACs[0].DNSName; got != want {
			t.Errorf("%s is called %q, want %q", mac, got, want)
		}
	}
	set(macA, "old.lan", "old.lan")
	set(macB, "old.lan", "old.lan")
	f.known(macA, macC)
	set(macA, "new.lan", "old.lan")
	set(macB, "new.lan", "new.lan") // still new
	set(macC, "new.lan", "new.lan") // known, but had no name yet
}

func TestNameless(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"), see(macB, "192.168.1.11"))
	want := func(when string, ips ...string) {
		t.Helper()
		nameless, err := f.Nameless(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		got := []string{}
		for _, one := range nameless {
			got = append(got, one.IP.String())
		}
		if !slices.Equal(got, ips) {
			t.Errorf("%s: got %q, want %q", when, got, ips)
		}
	}
	want("both online", "192.168.1.10", "192.168.1.11")
	if err := f.SetDNSName(t.Context(), macA, "phone.lan"); err != nil {
		t.Fatal(err)
	}
	want("one with a name", "192.168.1.11")
	for minute := 2; minute <= 20; minute += 2 {
		f.scan(minute, lan)
	}
	want("both offline")
}

func TestAddByHand(t *testing.T) {
	f := newFixture(t)
	id, created, err := f.AddDevice(t.Context(), "02-00-00-00-00-0A", "a/b", "Maker")
	if err != nil || !created {
		t.Fatalf("created %t, error %v", created, err)
	}
	// Another letter case must not make a second device, nor a slash cut the name short
	again, created, err := f.AddDevice(t.Context(), macA, "Other", "")
	if err != nil || created || again != id {
		t.Errorf("id %d, created %t, error %v", again, created, err)
	}
	if d := f.deviceOf(0, macA); d.Name != "a/b" || !d.Known || d.Status != Offline || d.IP != "" || d.LastSeen != nil {
		t.Errorf("got %+v", d)
	}
	if r := f.scan(0, lan, see(macA, "192.168.1.10")); len(r.New) != 0 || len(r.Moved) != 1 {
		t.Errorf("a device added by hand was new to the scan: %+v", r)
	}
	f.want(0, macA, Online)
	for _, bad := range []string{"", "nonsense", "ff:ff:ff:ff:ff:ff", "00:00:00:00:00:00", "02:00:00:00:00:00:00:01"} {
		if _, _, err = f.AddDevice(t.Context(), bad, "", ""); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, _, err = f.AddDevice(t.Context(), macB, "a\x00b", ""); err == nil {
		t.Error("a name with a zero byte was accepted")
	}
}

func TestMergeAndSplit(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"), see(macB, "192.168.1.11"), see(macC, "192.168.1.12"))
	name := "Laptop"
	laptop := f.deviceOf(0, macA).ID
	if err := f.UpdateDevice(t.Context(), laptop, Changes{Name: &name}); err != nil {
		t.Fatal(err)
	}
	b, c := f.deviceOf(0, macB).ID, f.deviceOf(0, macC).ID
	for _, bad := range [][]int64{{}, {laptop}, {b, 999}} {
		if err := f.Merge(t.Context(), laptop, bad); err == nil {
			t.Errorf("merging %v was accepted", bad)
		}
	}
	if err := f.Merge(t.Context(), laptop, []int64{b, c, b}); err != nil {
		t.Fatal(err)
	}
	if r := f.scan(2, lan, see(macB, "192.168.1.11")); len(r.New) != 0 {
		t.Errorf("a merged MAC became a device again: %+v", r)
	}
	f.scan(4, lan, see(macB, "192.168.1.11"))
	f.scan(6, lan, see(macB, "192.168.1.11"))
	d := f.deviceOf(6, macA)
	if d.ID != laptop || d.Name != "Laptop" || len(d.MACs) != 3 || d.Status != Online || d.IP != "192.168.1.11" {
		t.Errorf("got %+v", d)
	}
	f.wantPresence(macA, period{0, 0})

	split, err := f.Split(t.Context(), laptop, macA)
	if err != nil {
		t.Fatal(err)
	}
	if d = f.deviceOf(6, macA); d.ID != split || d.Status != Offline || len(d.MACs) != 1 {
		t.Errorf("got %+v", d)
	}
	f.wantPresence(macA, period{0, 0})
	var conflict ConflictError
	if _, err = f.Split(t.Context(), split, macA); !errors.As(err, &conflict) {
		t.Errorf("splitting off the only MAC gave %v", err)
	}
	if _, err = f.Split(t.Context(), split, macB); !errors.Is(err, ErrNotFound) {
		t.Errorf("splitting off another device's MAC gave %v", err)
	}
}

func TestDeletedDeviceReturnsAsNew(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"))
	known := true
	id := f.deviceOf(0, macA).ID
	if err := f.UpdateDevice(t.Context(), id, Changes{Known: &known}); err != nil {
		t.Fatal(err)
	}
	if err := f.DeleteDevice(t.Context(), id); err != nil {
		t.Fatal(err)
	}
	if err := f.DeleteDevice(t.Context(), id); !errors.Is(err, ErrNotFound) {
		t.Errorf("deleting it twice gave %v", err)
	}
	if r := f.scan(2, lan, see(macA, "192.168.1.10")); len(r.New) != 1 || f.deviceOf(2, macA).Known {
		t.Errorf("got %+v", r)
	}
	f.wantPresence(macA, period{2, -1})
}

func TestLabels(t *testing.T) {
	f := newFixture(t)
	seed := func(want bool, deviceTypes []config.DeviceType, owners, rooms []string) {
		t.Helper()
		if seeded, err := f.Seed(t.Context(), deviceTypes, owners, rooms); err != nil || seeded != want {
			t.Fatalf("got %t, error %v", seeded, err)
		}
	}
	seed(true, []config.DeviceType{{Name: "Phone", Icon: "phone"}, {Name: "TV", Icon: "tv"}}, []string{"Ann"}, []string{"Attic", "Kitchen"})

	deviceTypes, err := f.DeviceTypes(t.Context())
	if err != nil || len(deviceTypes) != 2 {
		t.Fatalf("got %+v, error %v", deviceTypes, err)
	}
	owners, err := f.Labels(t.Context(), Owner)
	if err != nil || len(owners) != 1 {
		t.Fatalf("got %+v, error %v", owners, err)
	}
	rooms, err := f.Labels(t.Context(), Room)
	if err != nil || len(rooms) != 2 {
		t.Fatalf("got %+v, error %v", rooms, err)
	}
	phone, tv := deviceTypes[0], deviceTypes[1]

	// They are edited and deleted like any other, and the next start leaves that alone
	red := "red"
	if _, err = f.UpdateDeviceType(t.Context(), phone.ID, nil, nil, &red); err != nil {
		t.Error(err)
	}
	if _, err = f.DeleteLabel(t.Context(), Room, rooms[0].ID); err != nil {
		t.Error(err)
	}
	seed(false, []config.DeviceType{{Name: "Phone", Icon: "tv"}, {Name: "Lamp", Icon: "lamp"}}, []string{"Ben"}, []string{"Attic", "Kitchen"})
	if deviceTypes, err = f.DeviceTypes(t.Context()); err != nil || len(deviceTypes) != 2 ||
		deviceTypes[0].Colour != red || deviceTypes[0].Icon != "phone" {
		t.Errorf("got %+v, error %v", deviceTypes, err)
	}
	if rooms, err = f.Labels(t.Context(), Room); err != nil || len(rooms) != 1 || rooms[0].Name != "Kitchen" {
		t.Errorf("got %+v, error %v", rooms, err)
	}
	name := "Phones"
	if _, err = f.UpdateLabel(t.Context(), Owner, 999, &name, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("editing one that doesn't exist gave %v", err)
	}
	var conflict ConflictError
	if _, err = f.AddDeviceType(t.Context(), " Phone ", "", ""); !errors.As(err, &conflict) {
		t.Errorf("a second Phone gave %v", err)
	}
	if got, err := f.UpdateDeviceType(t.Context(), tv.ID, &name, nil, nil); err != nil || got.Name != "Phones" || got.Icon != "tv" {
		t.Errorf("got %+v, error %v", got, err)
	}
	hall, custom, bad := "Hall", "#1e90ff", "#1E90FF; x"
	if got, err := f.UpdateLabel(t.Context(), Room, rooms[0].ID, &hall, nil); err != nil || got.Name != hall || got.Colour != rooms[0].Colour {
		t.Errorf("got %+v, error %v", got, err)
	}
	if got, err := f.UpdateLabel(t.Context(), Room, rooms[0].ID, nil, &custom); err != nil || got.Name != hall || got.Colour != custom {
		t.Errorf("got %+v, error %v", got, err)
	}
	var invalidColour InvalidError
	if _, err := f.UpdateLabel(t.Context(), Room, rooms[0].ID, nil, &bad); !errors.As(err, &invalidColour) {
		t.Errorf("a wrong colour gave %v", err)
	}
	if got, err := f.AddLabel(t.Context(), Room, "Cellar", ""); err != nil || got.Colour != colours[1] {
		t.Errorf("got %+v, error %v", got, err)
	}
	if _, err := f.AddLabel(t.Context(), Owner, " ", ""); err == nil {
		t.Error("an owner without a name was accepted")
	}

	f.scan(0, lan, see(macA, "192.168.1.10"))
	id := f.deviceOf(0, macA).ID
	if err := f.UpdateDevice(t.Context(), id, Changes{DeviceTypeID: to(&tv.ID), OwnerID: to(&owners[0].ID), RoomID: to(&rooms[0].ID)}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.DeleteLabel(t.Context(), DeviceTypeKind, tv.ID); err != nil {
		t.Fatal(err)
	}
	if d := f.deviceOf(0, macA); d.DeviceTypeID != nil || d.OwnerID == nil || d.RoomID == nil {
		t.Errorf("got %+v", d)
	}
	if _, err := f.DeleteLabel(t.Context(), Room, rooms[0].ID); err != nil {
		t.Fatal(err)
	}
	if d := f.deviceOf(0, macA); d.OwnerID == nil || d.RoomID != nil {
		t.Errorf("got %+v", d)
	}
	var invalid InvalidError
	if err := f.UpdateDevice(t.Context(), id, Changes{OwnerID: to(new(int64(999)))}); !errors.As(err, &invalid) {
		t.Errorf("an owner that doesn't exist gave %v", err)
	}
}

func TestNotificationSettingsAreSeededOnce(t *testing.T) {
	f := newFixture(t)
	first := config.Notifications{URL: "http://apprise/notify/a", Tag: "home", Events: []config.Event{config.EventNew}, OfflineHours: 5}
	for i, n := range []config.Notifications{first, {OfflineHours: 1, Events: []config.Event{}}} {
		if seeded, err := f.SeedNotifications(t.Context(), n); err != nil || seeded != (i == 0) {
			t.Errorf("seeded %t, error %v", seeded, err)
		}
		if got, err := f.Notifications(t.Context()); err != nil || got.URL != first.URL ||
			got.Tag != "home" || !slices.Equal(got.Events, first.Events) || got.OfflineHours != 5 {
			t.Errorf("got %+v, error %v", got, err)
		}
	}
}

// The environment must not override what was saved in the app.
func TestScanIntervalIsSeededOnce(t *testing.T) {
	f := newFixture(t)
	check := func(want string) {
		t.Helper()
		if got, err := f.ScanInterval(t.Context()); err != nil || got.String() != want {
			t.Errorf("got %s, error %v, want %s", got, err, want)
		}
	}
	seed := func(wait time.Duration, want bool) {
		t.Helper()
		if seeded, err := f.SeedScanInterval(t.Context(), schedule.Every(wait)); err != nil || seeded != want {
			t.Errorf("seeded %t, error %v", seeded, err)
		}
	}
	seed(time.Minute, true)
	check("1m")
	hourly, err := schedule.Parse("@hourly")
	if err != nil {
		t.Fatal(err)
	}
	if err = f.SetScanInterval(t.Context(), hourly); err != nil {
		t.Fatal(err)
	}
	seed(2*time.Minute, false)
	check("@hourly")
}

// A device list whose last query failed ended in a panic.
func TestFailedQueriesAreErrors(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"))
	// Only the query for the hours reads this column
	if _, err := f.pool.Exec(t.Context(), "ALTER TABLE device_mac RENAME COLUMN tracked_from TO gone"); err != nil {
		t.Fatal(err)
	}
	if devices, err := f.Devices(t.Context(), start, rules); err == nil {
		t.Errorf("got %+v without an error", devices)
	}
}

func TestRandomisedMACs(t *testing.T) {
	for mac, want := range map[string]bool{
		"da:4f:13:3d:e2:77": true, "02:00:00:00:00:01": true, "A6:00:00:00:00:01": true, "0e:00:00:00:00:01": true,
		"a4:83:e7:91:5c:08": false, "00:11:32:44:a1:7e": false, "2c:f0:5d:7e:44:10": false, "": false,
	} {
		if got := IsRandomised(mac); got != want {
			t.Errorf("%q: got %t", mac, got)
		}
	}
}
