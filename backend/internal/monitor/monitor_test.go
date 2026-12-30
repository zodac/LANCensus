package monitor

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/zodac/LANCensus/internal/arp"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/database"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/testdb"
	"github.com/zodac/LANCensus/internal/untrusted"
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
	f.lock.Lock() // or two that start together could each miss the other
	f.most.Store(max(f.most.Load(), f.running.Add(1)))
	f.lock.Unlock()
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

func (f *fakeNetwork) set(change func()) {
	f.lock.Lock()
	defer f.lock.Unlock()
	change()
}

type fakeNotifier chan eventMessage

func (f fakeNotifier) Notify(_ context.Context, event config.Event, m notify.Message) bool {
	f <- eventMessage{event, m}
	return true
}

// deafNotifier reaches nobody, and counts what it was asked to send.
type deafNotifier struct{ offline, others atomic.Int32 }

func (d *deafNotifier) Notify(_ context.Context, event config.Event, _ notify.Message) bool {
	if event == config.EventOffline {
		d.offline.Add(1)
	} else {
		d.others.Add(1)
	}
	return false
}

// summary is a message as "event: title [item, item]".
func summary(m eventMessage) string {
	names := []string{}
	for _, item := range m.message.Items {
		names = append(names, item.Name)
	}
	return fmt.Sprintf("%s: %s [%s]", m.event, m.message.Title, strings.Join(names, ", "))
}

// round scans once, and checks what was sent, in the order of the text.
func round(t *testing.T, m *Monitor, notifier fakeNotifier, want ...string) []eventMessage {
	t.Helper()
	m.scanAll(t.Context(), scheduledScan)
	m.group.Wait()
	sent, got := []eventMessage{}, []string{}
	for len(notifier) > 0 {
		one := <-notifier
		sent, got = append(sent, one), append(got, summary(one))
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("sent %q, want %q", got, want)
	}
	return sent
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
	return newMonitorOn(t, testdb.Empty(t), network, change)
}

func newMonitorOn(t *testing.T, pool *pgxpool.Pool, network Network, change func(*Options)) (*Monitor, *store.Store) {
	t.Helper()
	if err := database.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	s := store.New(pool)
	options := Options{
		Interval: schedule.Every(time.Hour), Missed: 3, NamesAtOnce: 8,
		Vendor: func(net.HardwareAddr) untrusted.Text { return untrusted.New("Maker") },
		Lookup: func(context.Context, netip.Addr) untrusted.Text { return untrusted.Text{} }, Notifier: make(fakeNotifier, 100),
	}
	if _, err := s.SeedNotifications(t.Context(), config.Notifications{URL: "http://apprise", Events: config.Events, OfflineHours: 24}); err != nil {
		t.Fatal(err)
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

// A rescan must not start a second loop beside the first.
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
			slog.SetDefault(slog.New(slog.NewTextHandler(logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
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
			waitFor(t, "the next scan's end is logged", func() bool {
				return logged.has(`msg="Finished a scan" type=` + kind + " devices=0 new=0 failedTargets=0 took=")
			})
		})
	}
}

func TestAnAnswerCountsForAnHourAtMost(t *testing.T) {
	for _, test := range []struct{ interval, want time.Duration }{
		{5 * time.Minute, 5*time.Minute + 4*time.Second}, // with the time that a round takes
		{24 * time.Hour, time.Hour},
	} {
		m := New(nil, &fakeNetwork{}, Options{Interval: schedule.Every(test.interval), Missed: 3})
		m.duration = 4 * time.Second
		if got := m.Rules().Interval; got != test.want {
			t.Errorf("every %s: an answer counts for %s, want %s", test.interval, got, test.want)
		}
	}
}

func TestIntervalChangesWhileWaiting(t *testing.T) {
	network := &fakeNetwork{}
	m, _ := newMonitor(t, network, nil)
	ctx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { m.Run(ctx); close(done) }()
	defer func() { stop(); <-done }()

	waitFor(t, "the first scan ends", func() bool { return m.State().LastScan != nil })
	hourly := m.Rules().Grace
	m.SetInterval(schedule.Every(time.Minute))
	m.SetInterval(schedule.Every(2 * time.Second))
	if got := m.Interval(); got != schedule.Every(2*time.Second) {
		t.Errorf("the interval is %s", got)
	}
	// The wait so far was no gap, so it doesn't end anybody's presence
	if got := m.Rules().Grace; got != hourly {
		t.Errorf("before the next scan the grace period is %s, want %s", got, hourly)
	}
	waitFor(t, "the next scan ends", func() bool { return m.Rules().Grace < hourly })
	if network.scans.Load() < 2 {
		t.Error("the grace period changed before the next scan")
	}
}

// A device on two targets counts once, and a failed target is mentioned. A scheduled scan is only for the debug log.
func TestEndOfAScanIsLogged(t *testing.T) {
	logged := &lockedLog{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)
	network := &fakeNetwork{replies: append(answers(1, "192.168.1.2", "192.168.5.2"), answers(2, "192.168.1.3")...)}
	m, _ := newMonitor(t, network, func(o *Options) {
		o.Scans = []config.Scan{{Interface: "eth0", Subnet: netip.MustParsePrefix("192.168.5.0/24")}}
	})
	m.scanAll(t.Context(), manualScan)
	m.group.Wait()
	network.set(func() { network.scanError = errors.New("broken") })
	m.scanAll(t.Context(), scheduledScan)
	m.group.Wait()
	rest := logged.text.String()
	for _, want := range []string{ // in this order
		`level=INFO msg="Starting a scan" type=manual`, `msg="Found a new device"`, `msg="Found a new device"`,
		`level=INFO msg="Finished a scan" type=manual devices=2 new=2 failedTargets=0 took=`,
		`level=DEBUG msg="Starting a scan" type=scheduled`, `level=DEBUG msg="Finished a scan" type=scheduled devices=0 new=0 failedTargets=2 took=`,
	} {
		_, after, found := strings.Cut(rest, want)
		if !found {
			t.Fatalf("the log has no %q, or not in its place:\n%s", want, logged.text.String())
		}
		rest = after
	}
}

// A device is logged as soon as its own name is known, the scan ends after the last one, and only so many are asked at once.
func TestNewDevicesAreLoggedOneByOne(t *testing.T) {
	logged := &lockedLog{}
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logged, nil)))
	defer slog.SetDefault(before)
	replies := slices.Concat(answers(1, "192.168.1.2"), answers(2, "192.168.1.3"), answers(3, "192.168.1.4"), answers(4, "192.168.1.5"))
	slow := make(chan struct{})
	var running atomic.Int32
	var lock sync.Mutex
	most := int32(0)
	m, _ := newMonitor(t, &fakeNetwork{replies: replies}, func(o *Options) {
		o.NamesAtOnce = 2
		o.Lookup = func(_ context.Context, ip netip.Addr) untrusted.Text {
			now := running.Add(1)
			defer running.Add(-1)
			lock.Lock()
			most = max(most, now)
			lock.Unlock()
			if ip.String() == "192.168.1.2" {
				<-slow
			} else {
				time.Sleep(20 * time.Millisecond)
			}
			return untrusted.Text{}
		}
	})
	m.scanAll(t.Context(), manualScan)
	waitFor(t, "the quick devices are logged", func() bool { return logged.count("Found a new device") == 3 })
	if logged.has("ip=192.168.1.2 ") || logged.has("Finished a scan") {
		t.Error("the log didn't wait for the slow device")
	}
	close(slow)
	m.group.Wait()
	if !logged.has("ip=192.168.1.2 ") || !logged.has("Finished a scan") {
		t.Error("the slow device or the end of the scan isn't logged")
	}
	if most != 2 {
		t.Errorf("%d devices were asked at once, want 2", most)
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

// A database that hangs stopped the scans for as long as it did.
func TestAHangingDatabaseDoesntStopTheScans(t *testing.T) {
	network := &fakeNetwork{replies: answers(1, "192.168.1.2")}
	pool := testdb.Empty(t)
	m, _ := newMonitorOn(t, pool, network, nil)
	m.patience = 200 * time.Millisecond
	hang, err := pool.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err = hang.Exec(t.Context(), "LOCK TABLE device, notification, presence"); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() { m.scanAll(t.Context(), scheduledScan); close(done) }()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Error("the scan still waits for the database")
	}
	if err = hang.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	<-done
	if target := m.State().Targets[0]; target.Error == "" {
		t.Error("the target isn't shown as failed")
	}
	m.scanAll(t.Context(), scheduledScan)
	if target := m.State().Targets[0]; target.Error != "" || target.Found != 1 {
		t.Errorf("it didn't recover: %+v", target)
	}
	m.group.Wait()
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
		if len(targets) != 1 || targets[0].Target != "eth0:192.168.1.0/24" || targets[0].Error != wantError ||
			(targets[0].FailingSince != nil) != (wantError != "") {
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
	for text, want := range map[string]int{
		"error=broken": 1, "error=unplugged": 1, `error="no route"`: 1, "works again": 1, "targets=eth0:192.168.1.0/24": 1,
	} {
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

func TestFailuresAreStored(t *testing.T) {
	pool := testdb.Empty(t)
	network := &fakeNetwork{replies: answers(1, "192.168.1.2")}
	stored := func(m *Monitor, want ...string) {
		t.Helper()
		m.scanAll(t.Context(), scheduledScan)
		rows, err := pool.Query(t.Context(), "SELECT target FROM failure ORDER BY 1")
		if err != nil {
			t.Fatal(err)
		}
		if got, err := pgx.CollectRows(rows, pgx.RowTo[string]); err != nil || !slices.Equal(got, want) {
			t.Errorf("failures of %q, want %q, error %v", got, want, err)
		}
	}
	m, _ := newMonitorOn(t, pool, network, nil)
	stored(m)
	network.set(func() { network.scanError = errors.New("no carrier") })
	stored(m, "eth0:192.168.1.0/24")
	stored(m, "eth0:192.168.1.0/24")
	// After a start nothing is known of the interface, or not even which it is
	network.set(func() { network.scanError, network.routeError = nil, errors.New("no route") })
	m, _ = newMonitorOn(t, pool, network, nil)
	stored(m, store.EveryTarget, "eth0:192.168.1.0/24")
}

func TestOneMessageForOneScan(t *testing.T) {
	notifier := make(fakeNotifier, 10)
	network := &fakeNetwork{replies: append(answers(1, "192.168.1.2"), answers(2, "192.168.1.3")...)}
	m, s := newMonitor(t, network, func(o *Options) {
		o.Notifier = notifier
		o.Lookup = func(_ context.Context, ip netip.Addr) untrusted.Text {
			if ip.String() == "192.168.1.2" {
				return untrusted.New("phone.lan")
			}
			return untrusted.Text{}
		}
	})
	sent := round(t, m, notifier, "new: 2 new devices [phone.lan, 02:00:00:00:00:02]")
	want := []notify.Detail{
		{Label: "IP", Value: "192.168.1.2"},
		{Label: "MAC", Value: "02:00:00:00:00:01", Path: "/devices/1"},
		{Label: "Vendor", Value: "Maker"},
		{Label: "Interface", Value: "eth0"},
		{Label: "MAC type", Value: "Randomised"},
	}
	if got := sent[0].message; !slices.Equal(got.Items[0].Details, want) || got.Path != "" {
		t.Errorf("sent %+v", got)
	}
	network.set(func() { network.replies = append(network.replies, answers(3, "192.168.1.4")...) })
	if sent = round(t, m, notifier, "new: New device: 02:00:00:00:00:03 [02:00:00:00:00:03]"); sent[0].message.Path != "/devices/3" {
		t.Errorf("sent %+v", sent[0])
	}
	// One that its maker gave it
	made := answers(4, "192.168.1.5")
	made[0].MAC = net.HardwareAddr{0, 0, 0, 0, 0, 4}
	network.set(func() { network.replies = append(network.replies, made...) })
	sent = round(t, m, notifier, "new: New device: 00:00:00:00:00:04 [00:00:00:00:00:04]")
	if slices.ContainsFunc(sent[0].message.Items[0].Details, func(d notify.Detail) bool { return d.Label == "MAC type" }) {
		t.Errorf("sent %+v", sent[0])
	}
	devices, err := s.Devices(t.Context(), time.Now(), m.Rules())
	if err != nil || devices[0].Name != "" || devices[0].MACs[0].DNSName != "phone.lan" {
		t.Errorf("got %+v, error %v", devices, err)
	}
}

func TestMissingNamesAreRetriedOnceADay(t *testing.T) {
	network := &fakeNetwork{replies: append(answers(1, "192.168.1.2"), answers(2, "192.168.1.3")...)}
	var lock sync.Mutex
	asked, known := []string{}, map[string]string{"192.168.1.3": "tv.lan"}
	m, s := newMonitor(t, network, func(o *Options) {
		o.Lookup = func(_ context.Context, ip netip.Addr) untrusted.Text {
			lock.Lock()
			defer lock.Unlock()
			asked = append(asked, ip.String())
			return untrusted.New(known[ip.String()])
		}
	})
	scan := func(when string, want ...string) {
		t.Helper()
		asked = []string{}
		m.scanAll(t.Context(), scheduledScan)
		m.group.Wait()
		slices.Sort(asked)
		if !slices.Equal(asked, want) {
			t.Errorf("%s: looked up %q, want %q", when, asked, want)
		}
	}
	scan("new devices", "192.168.1.2", "192.168.1.3") // each only once
	known["192.168.1.2"] = "phone.lan"
	scan("the same day")
	m.named = m.named.Add(-nameEvery)
	scan("a day later", "192.168.1.2")
	m.named = m.named.Add(-nameEvery)
	scan("with every name found")

	devices, err := s.Devices(t.Context(), time.Now(), m.Rules())
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range devices {
		if want := known[d.IP]; d.Name != "" || d.MACs[0].DNSName != want {
			t.Errorf("%s is called %q, with DNS name %q, want %q", d.IP, d.Name, d.MACs[0].DNSName, want)
		}
	}
}

func TestBadNamesAreRefused(t *testing.T) {
	bad := map[string]string{
		"192.168.1.2": "<img src=x onerror=alert(1)>", "192.168.1.3": strings.Repeat("a", 5000), "192.168.1.4": "x'; DROP TABLE device; --",
		"192.168.1.5": "a\nb", "192.168.1.6": "\x00\xff<", "192.168.1.7": "$(reboot)", "192.168.1.8": "good.lan",
	}
	network := &fakeNetwork{}
	for i := range len(bad) {
		network.replies = append(network.replies, answers(byte(i+1), fmt.Sprintf("192.168.1.%d", i+2))...)
	}
	notifier := make(fakeNotifier, 100)
	m, s := newMonitor(t, network, func(o *Options) {
		o.Notifier = notifier
		o.Lookup = func(_ context.Context, ip netip.Addr) untrusted.Text { return untrusted.New(bad[ip.String()]) }
	})
	m.scanAll(t.Context(), scheduledScan)
	m.group.Wait()
	devices, err := s.Devices(t.Context(), time.Now(), m.Rules())
	if err != nil || len(devices) != len(bad) {
		t.Fatalf("got %d devices and %v", len(devices), err)
	}
	for _, d := range devices {
		want := ""
		if d.IP == "192.168.1.8" {
			want = "good.lan"
		}
		if d.MACs[0].DNSName != want {
			t.Errorf("%s has the DNS name %q, want %q", d.IP, d.MACs[0].DNSName, want)
		}
	}
	for _, item := range (<-notifier).message.Items {
		if item.Name != "good.lan" && !strings.HasPrefix(item.Name, "02:") {
			t.Errorf("told about %q", item.Name)
		}
	}
}

func TestAddressChangesAreSent(t *testing.T) {
	notifier := make(fakeNotifier, 10)
	network := &fakeNetwork{replies: append(answers(1, "192.168.1.2"), answers(2, "192.168.1.3")...)}
	m, s := newMonitor(t, network, func(o *Options) { o.Notifier = notifier })
	round(t, m, notifier, "new: 2 new devices [02:00:00:00:00:01, 02:00:00:00:00:02]")
	name, on := "NAS", true
	for id, changes := range map[int64]store.Changes{1: {Name: &name}, 2: {Muted: &on}} {
		if err := s.UpdateDevice(t.Context(), id, changes); err != nil {
			t.Fatal(err)
		}
	}
	network.set(func() { network.replies = append(answers(1, "192.168.1.20"), answers(2, "192.168.1.30")...) })
	sent := round(t, m, notifier, "ip-changed: NAS has a new IP address [NAS]") // and it isn't a new device
	if got := sent[0].message; got.Items[0].Details[0].Value != "192.168.1.20" ||
		got.Items[0].Details[1].Value != "192.168.1.2" || got.Items[0].Details[2].Path != "/devices/1" || got.Path != "/devices/1" {
		t.Errorf("sent %+v", got)
	}
	round(t, m, notifier)
}

func TestFailuresAreSentOnce(t *testing.T) {
	notifier := make(fakeNotifier, 10)
	network := &fakeNetwork{subnetError: errors.New("unplugged")}
	m, _ := newMonitor(t, network, func(o *Options) { o.Notifier = notifier })
	round(t, m, notifier, "scanning: Scanning fails [eth0]")
	round(t, m, notifier)
	network.set(func() { network.subnetError = nil })
	round(t, m, notifier, "scanning: Scanning works again [eth0]") // now under the name of its subnet
	round(t, m, notifier)
	network.set(func() { network.scanError = errors.New("broken") })
	round(t, m, notifier, "scanning: Scanning fails [eth0:192.168.1.0/24]")
	network.set(func() { network.scanError = errors.New("broken otherwise") })
	round(t, m, notifier)
	network.set(func() { network.scanError = nil })
	round(t, m, notifier, "scanning: Scanning works again [eth0:192.168.1.0/24]")
}

func TestAlertMessages(t *testing.T) {
	alerts := []store.Alert{
		{Device: 1, Name: "NAS", MAC: "02:00:00:00:00:0a"},
		{Device: 2, MAC: "02:00:00:00:00:0b", Online: true},
		{Device: 3, Name: "TV", Online: true},
	}
	got := []string{}
	for _, m := range alertMessages(alerts, 24) {
		got = append(got, summary(m)+m.message.Path)
	}
	want := []string{"offline: NAS is offline [NAS]/devices/1", "returned: 2 devices are back online [02:00:00:00:00:0B, TV]"}
	if !slices.Equal(got, want) {
		t.Errorf("got %q", got)
	}
}

// While Apprise can't be reached, an offline device is told about later, and its return isn't news.
func TestUnsentAlertsAreToldLater(t *testing.T) {
	network, notifier := &fakeNetwork{replies: answers(1, "192.168.1.2")}, &deafNotifier{}
	pool := testdb.Empty(t)
	m, s := newMonitorOn(t, pool, network, func(o *Options) { o.Notifier, o.Missed = notifier, 1 })
	scan := func(when string, offline int32) {
		t.Helper()
		m.scanAll(t.Context(), scheduledScan)
		m.group.Wait()
		if got := notifier.offline.Load(); got != offline {
			t.Errorf("%s: told %d times that it is offline, want %d", when, got, offline)
		}
	}
	scan("online", 0)
	devices, err := s.Devices(t.Context(), time.Now(), m.Rules())
	if err != nil {
		t.Fatal(err)
	}
	known := true
	if err = s.UpdateDevice(t.Context(), devices[0].ID, store.Changes{Known: &known}); err != nil {
		t.Fatal(err)
	}
	network.set(func() { network.replies = nil })
	if _, err = pool.Exec(t.Context(), `
		UPDATE device_mac SET first_seen = now() - interval '2 days', last_seen = now() - interval '2 days'`); err != nil {
		t.Fatal(err)
	}
	scan("offline", 1)
	scan("right after a failure", 1)
	m.quiet = time.Time{}
	scan("after the pause", 2)

	m.quiet = time.Time{}
	others := notifier.others.Load()
	network.set(func() { network.replies = answers(1, "192.168.1.2") })
	scan("back online", 2)
	if got := notifier.others.Load(); got != others {
		t.Error("it told that a device returned, though nobody knew that it was offline")
	}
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
