package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/database"
	"github.com/zodac/LANCensus/internal/monitor"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/portscan"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/testdb"
	"github.com/zodac/LANCensus/internal/untrusted"
)

var testRules = store.Rules{Missed: 3, Grace: time.Hour}

type fakeScans struct {
	requests int
	interval schedule.Schedule
}

func (f *fakeScans) Rescan() bool                           { f.requests++; return true }
func (f *fakeScans) Interval() schedule.Schedule            { return f.interval }
func (f *fakeScans) SetInterval(interval schedule.Schedule) { f.interval = interval }
func (*fakeScans) Rules() store.Rules {
	return testRules
}

func (*fakeScans) State() monitor.State {
	return monitor.State{Targets: []monitor.TargetState{{Target: "eth0:127.0.0.0/24", Interface: "eth0"}, {Target: "eth1", Interface: "eth1"}}}
}

type fakeNotifier struct {
	failure error
	tested  config.Notifications
	deleted []notify.Item
}

func (f *fakeNotifier) Test(_ context.Context, settings config.Notifications) error {
	f.tested = settings
	return f.failure
}
func (f *fakeNotifier) Deleted(item notify.Item) { f.deleted = append(f.deleted, item) }

type site struct {
	t        *testing.T
	server   *httptest.Server
	api      *API
	pool     *pgxpool.Pool
	woken    []string
	notifier *fakeNotifier
}

func newSite(t *testing.T) *site {
	t.Helper()
	pool := testdb.Empty(t)
	if err := database.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, pool: pool, notifier: &fakeNotifier{}}
	s.api = &API{
		Version: "1.2.3", Newer: func() string { return "1.3.0" }, AppURL: testAppURL, Store: store.New(pool),
		Scans: &fakeScans{interval: schedule.Every(5 * time.Minute)}, Ports: portscan.New(t.Context()),
		Notifier: s.notifier,
		Vendor:   func(net.HardwareAddr) untrusted.Text { return untrusted.New("Maker") },
		Wake: func(name string, mac net.HardwareAddr) error {
			s.woken = append(s.woken, name+" "+mac.String())
			return nil
		},
	}
	if _, err := s.api.Store.SeedScanInterval(t.Context(), schedule.Every(5*time.Minute)); err != nil {
		t.Fatal(err)
	}
	settings := config.Notifications{Tag: "lan", Events: []config.Event{config.EventNew}, OfflineHours: 24}
	if _, err := s.api.Store.SeedNotifications(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	s.server = httptest.NewServer(Handler(s.api.Store, s.api, fstest.MapFS{}))
	t.Cleanup(s.server.Close)
	return s
}

// ask sends a request, checks the status and returns the answer.
func (s *site) ask(method, path, body string, want int) string {
	s.t.Helper()
	request, err := http.NewRequestWithContext(s.t.Context(), method, s.server.URL+path, strings.NewReader(body))
	if err != nil {
		s.t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := s.server.Client().Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(response.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	if response.StatusCode != want {
		s.t.Errorf("%s %s %s: got %d %s, want %d", method, path, body, response.StatusCode, content, want)
	}
	checkDescribed(s.t, method, path, body, response, content)
	if want >= 400 && want != http.StatusMethodNotAllowed {
		var problem struct {
			Error string `json:"error"`
		}
		if json.Unmarshal(content, &problem) != nil || problem.Error == "" {
			s.t.Errorf("%s %s: no error in %s", method, path, content)
		}
	}
	return string(content)
}

func decode[T any](t *testing.T, content string) T {
	t.Helper()
	var value T
	if err := json.Unmarshal([]byte(content), &value); err != nil {
		t.Fatalf("%v in %s", err, content)
	}
	return value
}

func (s *site) seen(mac string) {
	s.t.Helper()
	if _, err := s.api.Store.Record(s.t.Context(), "eth0:127.0.0.0/24", time.Now(),
		[]store.Sighting{{MAC: mac, IP: netip.MustParseAddr("127.0.0.1")}}, testRules); err != nil {
		s.t.Fatal(err)
	}
}

func TestDevicesAPI(t *testing.T) {
	s := newSite(t)
	if got := s.ask("GET", "/api/devices", "", 200); strings.TrimSpace(got) != "[]" {
		t.Errorf("no devices gave %s", got)
	}
	added := decode[store.Device](t, s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0A","name":"TV / lounge"}`, 201))
	if added.Name != "TV / lounge" || added.MACs[0].Vendor != "Maker" {
		t.Errorf("got %+v", added)
	}
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a","name":"Other"}`, 200)
	path := fmt.Sprintf("/api/devices/%d", added.ID)

	deviceType := decode[store.DeviceType](t, s.ask("POST", "/api/device-types", `{"name":"TV"}`, 201))
	s.ask("PATCH", path, fmt.Sprintf(`{"deviceTypeId":%d,"notes":"<b>","vendorName":"Acme","dnsName":"tv.lan"}`, deviceType.ID), 200)
	s.ask("PATCH", path, `{"dnsName":"http://tv.lan/"}`, 400)
	edited := decode[store.Device](t, s.ask("PATCH", path, `{"known":false}`, 200)) // leaves the rest alone
	if edited.DeviceTypeID == nil || edited.Notes != "<b>" || edited.VendorName != "Acme" || edited.DNSName != "tv.lan" ||
		edited.MACs[0].Vendor != "Maker" || edited.Known || edited.Name != "TV / lounge" {
		t.Errorf("got %+v", edited)
	}
	room := decode[store.Label](t, s.ask("POST", "/api/rooms", `{"name":"Lounge"}`, 201))
	s.ask("PATCH", fmt.Sprintf("/api/rooms/%d", room.ID), `{"name":"Kitchen","colour":"#1e90ff"}`, 200)
	rooms := decode[[]store.Label](t, s.ask("GET", "/api/rooms", "", 200))
	if len(rooms) != 1 || rooms[0].Name != "Kitchen" || rooms[0].Colour != "#1e90ff" {
		t.Errorf("got %+v", rooms)
	}
	edited = decode[store.Device](t, s.ask("PATCH", path, fmt.Sprintf(`{"roomId":%d}`, room.ID), 200))
	if edited.RoomID == nil || *edited.RoomID != room.ID {
		t.Errorf("got %+v", edited)
	}
	if edited = decode[store.Device](t, s.ask("PATCH", path, `{"roomId":null}`, 200)); edited.RoomID != nil {
		t.Errorf("got %+v", edited)
	}
	if edited = decode[store.Device](t, s.ask("PATCH", path, `{"deviceTypeId":null}`, 200)); edited.DeviceTypeID != nil {
		t.Errorf("got %+v", edited)
	}

	other := decode[store.Device](t, s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0b"}`, 201))
	merged := decode[store.Device](t, s.ask("POST", path+"/merge", fmt.Sprintf(`{"ids":[%d]}`, other.ID), 200))
	if len(merged.MACs) != 2 {
		t.Errorf("got %+v", merged)
	}
	if split := decode[store.Device](t, s.ask("POST", path+"/split", `{"mac":"02:00:00:00:00:0b"}`, 201)); split.ID == added.ID {
		t.Errorf("got %+v", split)
	}
	s.ask("POST", path+"/split", `{"mac":"02:00:00:00:00:0a"}`, 409)
	s.ask("DELETE", path, "", 204)
	s.ask("GET", path, "", 404)
}

func TestUptimeAPI(t *testing.T) {
	s := newSite(t)
	s.seen("02:00:00:00:00:0a")
	got := decode[store.Device](t, s.ask("PATCH", "/api/devices/1", `{"muted":true}`, 200))
	if !got.Muted || got.Uptime == nil || len(got.Uptime.Percentages) != 4 ||
		len(got.Uptime.Timeline) != 1 || *got.Uptime.Percentages[2].Percent != 100 {
		t.Errorf("got %+v", got)
	}
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0b"}`, 201)
	text := s.ask("GET", "/api/devices/2", "", 200)
	if !strings.Contains(text, `{"days":30,"percent":null}`) || !strings.Contains(text, `"timeline":[]`) {
		t.Errorf("a device that was never seen: %s", text)
	}
	if list := s.ask("GET", "/api/devices", "", 200); strings.Contains(list, "uptime") {
		t.Errorf("the list has the uptime: %s", list)
	}
}

func TestBackupAPI(t *testing.T) {
	s := newSite(t)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a","name":"TV <lounge>"}`, 201)
	backup := s.ask("GET", "/api/backup", "", 200)
	s.ask("PATCH", "/api/devices/1", `{"name":"Changed"}`, 200)
	if got := s.ask("POST", "/api/restore", backup, 200); strings.TrimSpace(got) != `{"added":0,"updated":1}` {
		t.Errorf("got %s", got)
	}
	if got := decode[store.Device](t, s.ask("GET", "/api/devices/1", "", 200)); got.Name != "TV <lounge>" {
		t.Errorf("got %+v", got)
	}
	for _, body := range []string{``, `[]`, `{}`, `{"format":"lancensus-backup","version":7,"extra":1}`} {
		s.ask("POST", "/api/restore", body, 400)
	}
	if got := s.ask("POST", "/api/restore", `{"format":"lancensus-backup","version":99,"extra":1}`, 400); !strings.Contains(got, "newer version") {
		t.Errorf("got %s", got)
	}
}

func TestOneRestoreAtATime(t *testing.T) {
	s := newSite(t)
	backup := s.ask("GET", "/api/backup", "", 200)
	s.api.restoring.Lock()
	if got := s.ask("POST", "/api/restore", backup, 409); !strings.Contains(got, "another restore is already running") {
		t.Errorf("got %s", got)
	}
	s.api.restoring.Unlock()
	s.ask("POST", "/api/restore", `{"format":"other"}`, 400) // one that fails doesn't stop the next
	s.ask("POST", "/api/restore", backup, 200)
}

func TestBadRequests(t *testing.T) {
	s := newSite(t)
	for _, test := range []struct {
		method, path, body string
		want               int
	}{
		{"POST", "/api/devices", ``, 400},
		{"POST", "/api/devices", `{"mac":"x"}`, 400},
		{"POST", "/api/devices", `{"mac":"02:00:00:00:00:0a","title":"x"}`, 400},
		{"POST", "/api/devices", `{"mac":"02:00:00:00:00:0a"} {}`, 400},
		{"POST", "/api/devices", `{"name":"` + strings.Repeat("x", 70_000) + `"}`, 413},
		{"PATCH", "/api/devices/1", `{}`, 404},
		{"PATCH", "/api/devices/x", `{}`, 404},
		{"POST", "/api/devices/1/merge", `{"ids":[]}`, 400},
		{"POST", "/api/devices/1/wake", ``, 404},
		{"POST", "/api/port-scan", `{"deviceId":1,"from":1,"to":2}`, 404},
		{"POST", "/api/port-scan", `{"deviceId":1,"from":3,"to":2}`, 400},
		{"POST", "/api/port-scan", `{"deviceId":1,"from":1,"to":70000}`, 400},
		{"POST", "/api/device-types", `{"name":""}`, 400},
		{"POST", "/api/device-types", `{"name":"x","colour":"url(x)"}`, 400},
		{"DELETE", "/api/owners/1", ``, 404},
		{"POST", "/api/rooms", `{"name":"x","icon":"tv"}`, 400},
		{"POST", "/api/rooms", `{"name":"x","colour":"#12345"}`, 400},
		{"PATCH", "/api/rooms/1", `{"name":"x"}`, 404},
		{"GET", "/api/scan", ``, 405}, // nothing that changes state is a GET
	} {
		s.ask(test.method, test.path, test.body, test.want)
	}
}

func TestOtherSitesAreRefused(t *testing.T) {
	s := newSite(t)
	for header, value := range map[string]string{"Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/api/scan", http.NoBody)
		request.Header.Set(header, value)
		Handler(s.api.Store, s.api, fstest.MapFS{}).ServeHTTP(recorder, request)
		if recorder.Code != http.StatusForbidden {
			t.Errorf("%s: %s gave %d", header, value, recorder.Code)
		}
	}
	if got := s.api.Scans.(*fakeScans).requests; got != 0 {
		t.Errorf("%d scans were started", got)
	}
}

func TestStatusAndNotifications(t *testing.T) {
	s := newSite(t)
	got := s.ask("GET", "/api/status", "", 200)
	if !strings.Contains(got, `"scanning":false`) ||
		!strings.Contains(got, `"version":"1.2.3","newerVersion":"1.3.0","scanInterval":"5m",`+
			`"notifications":false,"portScanning":false,"inventory":null`) {
		t.Errorf("got %s", got)
	}
	s.ask("PATCH", "/api/notifications", `{"url":"http://apprise.example/notify/secret"}`, 200)
	if got = s.ask("GET", "/api/status", "", 200); !strings.Contains(got, `"notifications":true`) || strings.Contains(got, "secret") {
		t.Errorf("with an address got %s", got)
	}
	s.ask("POST", "/api/scan", "", 202)
	s.ask("POST", "/api/notifications/test", `{}`, 204)
	s.notifier.failure = errors.New("no")
	s.ask("POST", "/api/notifications/test", `{}`, 424)
	s.notifier.failure = notify.ErrOff
	s.ask("POST", "/api/notifications/test", `{}`, 409)
}

func TestScanInterval(t *testing.T) {
	s := newSite(t)
	for _, body := range []string{`{}`, `{"interval":"0s"}`, `{"interval":"25h"}`, `{"interval":"sometimes"}`, `{"interval":5}`, `{"wait":"5m"}`} {
		s.ask("PATCH", "/api/scanning", body, 400)
	}
	for text, want := range map[string]string{"120s": "2m", `@hourly\n`: "@hourly"} {
		if got := strings.TrimSpace(s.ask("PATCH", "/api/scanning", `{"interval":"`+text+`"}`, 200)); got != `{"interval":"`+want+`"}` {
			t.Errorf("%q gave %s", text, got)
		}
		if got := s.ask("GET", "/api/status", "", 200); !strings.Contains(got, `"scanInterval":"`+want+`"`) {
			t.Errorf("after %q the status is %s", text, got)
		}
		if saved, err := s.api.Store.ScanInterval(t.Context()); err != nil || saved.String() != want {
			t.Errorf("after %q the database has %s, error %v", text, saved, err)
		}
	}
}

func TestUnsavedNotificationSettingsAreTested(t *testing.T) {
	s := newSite(t)
	s.ask("PATCH", "/api/notifications", `{"url":"http://saved/notify/a"}`, 200)
	for body, want := range map[string]string{
		`{}`: "http://saved/notify/a lan", `{"tag":""}`: "http://saved/notify/a ",
		`{"url":" http://typed/notify/b ","tag":"new"}`: "http://typed/notify/b new",
	} {
		s.ask("POST", "/api/notifications/test", body, 204)
		if got := s.notifier.tested.URL + " " + s.notifier.tested.Tag; got != want {
			t.Errorf("%s tested %q, want %q", body, got, want)
		}
	}
	s.ask("POST", "/api/notifications/test", `{"url":"typed:8000"}`, 400)
	if saved, err := s.api.Store.Notifications(t.Context()); err != nil || saved.URL != "http://saved/notify/a" || saved.Tag != "lan" {
		t.Errorf("a test changed the settings: %+v, error %v", saved, err)
	}
}

func TestNotificationSettings(t *testing.T) {
	s := newSite(t)
	if got := strings.TrimSpace(s.ask("GET", "/api/notifications", "", 200)); got != `{"url":"","tag":"lan","events":["new"],"offlineHours":24}` {
		t.Errorf("got %s", got)
	}
	want := `{"url":"http://user:hunter2@apprise:8000/notify/key","tag":"lan","events":["deleted","offline"],"offlineHours":48}`
	got := s.ask("PATCH", "/api/notifications",
		`{"url":"http://user:hunter2@apprise:8000/notify/key","events":["offline","deleted","offline"],"offlineHours":48}`, 200)
	if got = strings.TrimSpace(got); got != want {
		t.Errorf("got %s", got)
	}
	for _, body := range []string{
		`{"url":"apprise:8000"}`, `{"events":["sneeze"]}`, `{"offlineHours":0}`, `{"offlineHours":9000}`, `{"address":""}`,
	} {
		s.ask("PATCH", "/api/notifications", body, 400)
	}
	if got = strings.TrimSpace(s.ask("PATCH", "/api/notifications", `{}`, 200)); got != want {
		t.Errorf("got %s", got)
	}
	got = strings.TrimSpace(s.ask("PATCH", "/api/notifications", `{"url":"","tag":"","events":[]}`, 200))
	if got != `{"url":"","tag":"","events":[],"offlineHours":48}` {
		t.Errorf("got %s", got)
	}
	if backup := s.ask("GET", "/api/backup", "", 200); strings.Contains(backup, "offlineHours") {
		t.Errorf("a backup has the notification settings: %s", backup)
	}
}

func TestDeletingADeviceNotifies(t *testing.T) {
	s := newSite(t)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a","name":"TV"}`, 201)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0b","name":"Quiet"}`, 201)
	s.ask("PATCH", "/api/devices/2", `{"muted":true}`, 200)
	s.ask("DELETE", "/api/devices/1", "", 204)
	s.ask("DELETE", "/api/devices/2", "", 204)
	s.ask("DELETE", "/api/devices/3", "", 404)
	if got := s.notifier.deleted; len(got) != 1 || got[0].Name != "TV" || got[0].Details[1].Value != "02:00:00:00:00:0A" {
		t.Errorf("got %+v", got)
	}
}

func TestWake(t *testing.T) {
	s := newSite(t)
	never := decode[store.Device](t, s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a"}`, 201))
	s.ask("POST", fmt.Sprintf("/api/devices/%d/wake", never.ID), "", 204)
	s.seen("02:00:00:00:00:0a")
	s.ask("POST", fmt.Sprintf("/api/devices/%d/wake", never.ID), "", 204)
	if want := []string{"eth0 02:00:00:00:00:0a", "eth1 02:00:00:00:00:0a", "eth0 02:00:00:00:00:0a"}; !slices.Equal(s.woken, want) {
		t.Errorf("woke %v, want %v", s.woken, want)
	}
}

func TestPortScanOnlyOfScannedNetworks(t *testing.T) {
	s := newSite(t)
	s.ask("POST", "/api/restore", `{"format":"lancensus-backup","version":7,"devices":[{"macs":[{"mac":"02:00:00:00:00:0a",
		"addresses":[{"target":"eth0:127.0.0.0/24","ip":"127.0.1.1","lastSeen":"2026-01-01T00:00:00Z"}]}]}]}`, 200)
	devices := decode[[]store.Device](t, s.ask("GET", "/api/devices", "", 200))
	if len(devices) != 1 || devices[0].IP != "127.0.1.1" {
		t.Fatalf("got %+v", devices)
	}
	got := s.ask("POST", "/api/port-scan", fmt.Sprintf(`{"deviceId":%d,"from":1,"to":2}`, devices[0].ID), 409)
	if !strings.Contains(got, "being scanned") {
		t.Errorf("got %s", got)
	}
}

func TestPortScan(t *testing.T) {
	s := newSite(t)
	d := decode[store.Device](t, s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a"}`, 201))
	s.ask("POST", "/api/port-scan", fmt.Sprintf(`{"deviceId":%d}`, d.ID), 409) // no address yet
	s.seen("02:00:00:00:00:0a")
	port := netip.MustParseAddrPort(s.server.Listener.Addr().String()).Port()
	scan := func() scannedDevice {
		t.Helper()
		s.ask("POST", "/api/port-scan", fmt.Sprintf(`{"deviceId":%d,"from":%d,"to":%d}`, d.ID, port, port), 202)
		ended := decode[portReport](t, s.ask("GET", "/api/port-scan?wait=45", "", 200))
		if ended.Running || ended.Stopped || ended.ID != d.ID || ended.Now != nil || len(ended.Devices) != 1 {
			t.Fatalf("got %+v", ended)
		}
		return ended.Devices[0]
	}
	scanned := func() *store.PortScan {
		return decode[store.Device](t, s.ask("GET", fmt.Sprintf("/api/devices/%d", d.ID), "", 200)).PortScan
	}
	if got := scanned(); got != nil {
		t.Errorf("got %+v before any scan", got)
	}
	if got := scan(); !got.Saved || !slices.Equal(got.Open, []uint16{port}) {
		t.Errorf("got %+v", got)
	}
	first := scanned()
	if first == nil || first.From != port || first.To != port || !slices.Equal(first.Open, []uint16{port}) {
		t.Fatalf("got %+v", first)
	}

	// Its address can be another device's by now
	for range testRules.Missed {
		if _, err := s.api.Store.Record(t.Context(), "eth0:127.0.0.0/24", time.Now(), nil, testRules); err != nil {
			t.Fatal(err)
		}
	}
	if got := scan(); got.Saved || got.Problem != "" {
		t.Errorf("got %+v for a device that is offline", got)
	}
	if again := scanned(); again == nil || !again.At.Equal(first.At) {
		t.Errorf("got %+v, want %+v", again, first)
	}
}
