package monitor

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/arp"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/database"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/testdb"
)

var lan = netip.MustParsePrefix("192.168.1.0/24")

// fakeNetwork has one interface, eth0.
type fakeNetwork struct {
	lock        sync.Mutex
	routeError  error
	subnetError error
	scanError   error
	replies     []arp.Reply

	scans, running, most atomic.Int32
	hold                 time.Duration
}

func (f *fakeNetwork) set(change func()) {
	f.lock.Lock()
	defer f.lock.Unlock()
	change()
}

func (f *fakeNetwork) DefaultInterface() (string, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	return "eth0", f.routeError
}

func (f *fakeNetwork) Subnets(string) ([]netip.Prefix, error) {
	f.lock.Lock()
	defer f.lock.Unlock()
	if f.subnetError != nil {
		return nil, f.subnetError
	}
	return []netip.Prefix{lan}, nil
}

func (f *fakeNetwork) Scan(_ context.Context, target arp.Target) ([]arp.Reply, error) {
	f.most.Store(max(f.most.Load(), f.running.Add(1)))
	defer f.running.Add(-1)
	time.Sleep(f.hold)
	f.scans.Add(1)
	f.lock.Lock()
	defer f.lock.Unlock()
	replies := []arp.Reply{}
	for _, r := range f.replies {
		if target.Subnet.Contains(r.IP) {
			replies = append(replies, r)
		}
	}
	return replies, f.scanError
}

type sentMessage struct{ title, body string }

type fakeNotifier chan sentMessage

func (f fakeNotifier) SendWithRetries(_ context.Context, title, body string) {
	f <- sentMessage{title, body}
}

func answers(mac byte, ips ...string) []arp.Reply {
	replies := []arp.Reply{}
	for _, ip := range ips {
		replies = append(replies, arp.Reply{MAC: net.HardwareAddr{2, 0, 0, 0, 0, mac}, IP: netip.MustParseAddr(ip)})
	}
	return replies
}

func newMonitor(t *testing.T, network Network, change func(*Options)) (*Monitor, *store.Store) {
	t.Helper()
	pool := testdb.Empty(t)
	if err := database.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	options := Options{
		Interval: schedule.Every(time.Hour), Missed: 3,
		Vendor: func(net.HardwareAddr) string { return "Maker" },
		Lookup: func(context.Context, netip.Addr) string { return "" },
	}
	if change != nil {
		change(&options)
	}
	return New(s, network, options), s
}

func waitFor(t *testing.T, what string, condition func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !condition(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting until %s", what)
		}
	}
}

// The old app started a second loop for each rescan.
func TestNeverTwoScansAtOnce(t *testing.T) {
	network := &fakeNetwork{hold: 20 * time.Millisecond}
	m, _ := newMonitor(t, network, nil)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()

	waitFor(t, "a scan runs", func() bool { return m.State().Scanning })
	if m.Rescan() {
		t.Error("a rescan started during a scan")
	}
	waitFor(t, "it ends", func() bool { return !m.State().Scanning })
	before := network.scans.Load()
	var group sync.WaitGroup
	for range 20 {
		group.Go(func() { m.Rescan() })
	}
	group.Wait()
	waitFor(t, "the rescan ends", func() bool { return network.scans.Load() > before && !m.State().Scanning })
	time.Sleep(100 * time.Millisecond)
	if got := network.scans.Load() - before; got > 2 {
		t.Errorf("20 requests together caused %d scans", got)
	}
	if network.most.Load() != 1 {
		t.Errorf("%d scans ran at once", network.most.Load())
	}
	stop()
	<-done
}

// lockedLog collects log lines from several goroutines.
type lockedLog struct {
	lock sync.Mutex
	text strings.Builder
}

func (l *lockedLog) Write(line []byte) (int, error) {
	l.lock.Lock()
	defer l.lock.Unlock()
	return l.text.Write(line)
}

func (l *lockedLog) count(text string) int {
	l.lock.Lock()
	defer l.lock.Unlock()
	return strings.Count(l.text.String(), text)
}

func (l *lockedLog) has(text string) bool { return l.count(text) > 0 }

func TestScansAreLogged(t *testing.T) {
	before := slog.Default()
	defer slog.SetDefault(before)
	for kind, interval := range map[string]time.Duration{manualScan: time.Hour, scheduledScan: time.Second} {
		t.Run(kind, func(t *testing.T) {
			logged := &lockedLog{}
			slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
			m, _ := newMonitor(t, &fakeNetwork{}, func(o *Options) { o.Interval = schedule.Every(interval) })
			ctx, stop := context.WithCancel(t.Context())
			done := make(chan struct{})
			go func() { m.Run(ctx); close(done) }()
			defer func() { stop(); <-done }()

			waitFor(t, "the first scan ends", func() bool { return m.State().LastScan != nil })
			if !logged.has("type="+firstScan) || logged.has("type="+kind) {
				t.Error("the first scan isn't logged as that")
			}
			if kind == manualScan {
				m.Rescan()
			}
			waitFor(t, "the next scan is logged", func() bool { return logged.has("type=" + kind) })
		})
	}
}

// Two interfaces are scanned at once, and the two targets of one take turns.
func TestInterfacesAtTheSameTime(t *testing.T) {
	network := &fakeNetwork{hold: 200 * time.Millisecond, replies: append(answers(1, "192.168.1.2", "192.168.5.2"), answers(2, "192.168.6.2")...)}
	m, s := newMonitor(t, network, func(o *Options) {
		o.Interfaces = []string{"eth0"}
		o.Scans = []config.Scan{
			{Interface: "eth0", Subnet: netip.MustParsePrefix("192.168.5.0/24")},
			{Interface: "eth1", Subnet: netip.MustParsePrefix("192.168.6.0/24")},
		}
	})
	m.scanAll(t.Context(), scheduledScan)
	if scans, most := network.scans.Load(), network.most.Load(); scans != 3 || most != 2 {
		t.Errorf("%d scans, %d at once", scans, most)
	}
	for _, target := range m.State().Targets {
		if target.Error != "" || target.Found != 1 {
			t.Errorf("got %+v", target)
		}
	}
	devices, err := s.Devices(t.Context(), time.Now(), m.Rules())
	if err != nil || len(devices) != 2 {
		t.Errorf("got %+v, error %v", devices, err)
	}
	if want := 2 * (arp.Target{Subnet: lan}).Duration(); m.duration != want {
		t.Errorf("a round takes %s, want %s", m.duration, want)
	}
}

func TestLowestAddressWins(t *testing.T) {
	network := &fakeNetwork{replies: answers(1, "192.168.1.20", "192.168.1.3", "192.168.1.100")}
	m, s := newMonitor(t, network, nil)
	m.scanAll(t.Context(), scheduledScan)
	devices, err := s.Devices(t.Context(), time.Now(), m.Rules())
	if err != nil || len(devices) != 1 || devices[0].IP != "192.168.1.3" {
		t.Errorf("got %+v, error %v", devices, err)
	}
}

func TestFailuresAreReported(t *testing.T) {
	network := &fakeNetwork{replies: answers(1, "192.168.1.2")}
	m, s := newMonitor(t, network, nil)
	check := func(what, wantError string) {
		t.Helper()
		m.scanAll(t.Context(), scheduledScan)
		targets := m.State().Targets
		if len(targets) != 1 || targets[0].Target != "eth0:192.168.1.0/24" || targets[0].Error != wantError || (targets[0].FailingSince != nil) != (wantError != "") {
			t.Errorf("%s: got %+v", what, targets)
		}
		devices, err := s.Devices(t.Context(), time.Now(), m.Rules())
		if err != nil || len(devices) != 1 || devices[0].Status != store.Online {
			t.Errorf("%s: got %+v, error %v", what, devices, err)
		}
	}
	logged := &lockedLog{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	defer slog.SetDefault(before)
	check("working", "")
	network.set(func() { network.scanError = errors.New("broken") })
	for range 5 { // more than the scans that may be missed
		check("scan failed", "broken")
	}
	since := *m.State().Targets[0].FailingSince
	network.set(func() { network.scanError, network.subnetError = nil, errors.New("unplugged") })
	check("no address", "unplugged")
	network.set(func() { network.routeError = errors.New("no route") })
	check("no route", "no route")
	if got := *m.State().Targets[0].FailingSince; !got.Equal(since) {
		t.Errorf("failing since %v, want %v", got, since)
	}
	network.set(func() { network.routeError, network.subnetError = nil, nil })
	check("working again", "")
	for text, want := range map[string]int{"error=broken": 1, "error=unplugged": 1, `error="no route"`: 1, "works again": 1, "targets=eth0:192.168.1.0/24": 1} {
		if got := logged.count(text); got != want {
			t.Errorf("%s is in the log %d times, want %d", text, got, want)
		}
	}
}

func TestFailureFromTheStart(t *testing.T) {
	m, _ := newMonitor(t, &fakeNetwork{subnetError: errors.New("unplugged")}, func(o *Options) {
		o.Interfaces = []string{"eth0"}
		o.Scans = []config.Scan{{Interface: "eth0", Subnet: netip.MustParsePrefix("192.168.5.0/24")}}
	})
	for range 2 {
		m.scanAll(t.Context(), scheduledScan)
		targets := m.State().Targets
		if len(targets) != 2 || targets[0].Target != "eth0" || targets[0].Error != "unplugged" || targets[1].Error != "" {
			t.Errorf("got %+v", targets)
		}
	}
}

func TestOneMessageForOneScan(t *testing.T) {
	notifier := make(fakeNotifier, 10)
	network := &fakeNetwork{replies: append(answers(1, "192.168.1.2"), answers(2, "192.168.1.3")...)}
	m, s := newMonitor(t, network, func(o *Options) {
		o.Notifier, o.AppURL = notifier, "https://lan.example.com"
		o.Lookup = func(_ context.Context, ip netip.Addr) string {
			if ip.String() == "192.168.1.2" {
				return "phone.lan"
			}
			return ""
		}
	})
	m.scanAll(t.Context(), scheduledScan)
	m.scanAll(t.Context(), scheduledScan)
	m.group.Wait()
	if len(notifier) != 1 {
		t.Fatalf("%d messages, want 1", len(notifier))
	}
	sent := <-notifier
	want := "phone.lan: 192.168.1.2, 02:00:00:00:00:01, Maker, on eth0\n192.168.1.3, 02:00:00:00:00:02, Maker, on eth0\n\nhttps://lan.example.com"
	if sent.title != "2 new devices on the network" || sent.body != want {
		t.Errorf("sent %q\n%s", sent.title, sent.body)
	}
	devices, err := s.Devices(t.Context(), time.Now(), m.Rules())
	if err != nil || devices[0].Name != "phone.lan" {
		t.Errorf("got %+v, error %v", devices, err)
	}
}

func TestAlertsAreSent(t *testing.T) {
	notifier := make(fakeNotifier, 10)
	replies := append(answers(1, "192.168.1.2"), answers(2, "192.168.1.3")...)
	network := &fakeNetwork{replies: replies}
	m, s := newMonitor(t, network, func(o *Options) { o.Notifier, o.Retention = notifier, 24*time.Hour })
	round := func(wantTitle, wantBody string) {
		t.Helper()
		m.scanAll(t.Context(), scheduledScan)
		m.group.Wait()
		title, body := "", ""
		if len(notifier) > 0 {
			sent := <-notifier
			title, body = sent.title, sent.body
		}
		if title != wantTitle || !strings.HasPrefix(body, wantBody) {
			t.Errorf("sent %q\n%s", title, body)
		}
	}
	round("2 new devices on the network", "")
	name, on := "NAS", true
	for id, changes := range map[int64]store.Changes{1: {Name: &name, Alerts: &on}, 2: {Alerts: &on}} {
		if err := s.UpdateDevice(t.Context(), id, changes); err != nil {
			t.Fatal(err)
		}
	}
	network.set(func() { network.replies = replies[1:] })
	round("", "")
	round("", "")
	round("NAS is offline", "NAS (192.168.1.2) is offline, last seen on ")
	round("", "")
	network.set(func() { network.replies = replies })
	round("NAS is back online", "NAS (192.168.1.2) is back online")
	network.set(func() { network.replies = nil })
	round("", "")
	round("", "")
	round("2 devices went offline or returned", "NAS (192.168.1.2) is offline")
}

func TestSlowNotificationsDontDelayScans(t *testing.T) {
	network := &fakeNetwork{replies: answers(1, "192.168.1.2")}
	m, _ := newMonitor(t, network, func(o *Options) { o.Notifier = make(fakeNotifier) }) // nobody receives
	finished := make(chan struct{})
	go func() {
		m.scanAll(t.Context(), scheduledScan)
		m.scanAll(t.Context(), scheduledScan)
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(10 * time.Second):
		t.Error("the scan waited for the notification")
	}
	go func() { <-m.options.Notifier.(fakeNotifier) }()
	m.group.Wait()
}

func TestLongMessage(t *testing.T) {
	lines := make([]string, longestMessage+5)
	title, body := message(lines, "")
	if title != "55 new devices on the network" || !strings.HasSuffix(body, "and 5 more") || strings.Count(body, "\n") != longestMessage {
		t.Errorf("got %q\n%q", title, body)
	}
}

func TestDescribe(t *testing.T) {
	got := describe(store.Sighting{MAC: "9c:05:d6:10:20:0a", IP: netip.MustParseAddr("192.168.1.2")}, "", "eth0")
	if want := "192.168.1.2, 9C:05:D6:10:20:0A, unknown vendor, on eth0"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
