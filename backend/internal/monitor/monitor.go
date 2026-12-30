// Package monitor scans the network again and again, stores what it finds and announces new devices.
package monitor

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/arp"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	pruneEvery = 24 * time.Hour

	// storeTimeout is for each thing that a scan asks of the database. One that hangs without closing the connection would otherwise
	// stop the scans for as long as it does.
	storeTimeout = 30 * time.Second

	// longestCredit is the most that one answer counts as online for, as with slow schedules it says little about the time until the next.
	longestCredit = time.Hour

	// alertPause is how long to wait after Apprise couldn't be reached about an offline device. Each scan would otherwise try and log it again.
	alertPause = time.Hour
)

// Why a scan runs, for the log.
const (
	firstScan     = "startup"
	scheduledScan = "scheduled"
	manualScan    = "manual"
)

// levelOf keeps the scans that nobody asked for out of the usual log, which they would fill.
func levelOf(kind string) slog.Level {
	if kind == scheduledScan {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

// Network is what the monitor needs from the network. The real one is arp.Scanner.
type Network interface {
	DefaultInterface() (string, error)
	Subnets(interfaceName string) ([]netip.Prefix, error)
	Scan(ctx context.Context, target arp.Target) ([]arp.Reply, error)
}

// Notifier sends a message if the settings want its event, and logs failures itself. It returns false if the message certainly reached nobody.
type Notifier interface {
	Notify(ctx context.Context, event config.Event, m notify.Message) bool
}

// Options are the monitor's settings and helpers.
type Options struct {
	Interfaces  []string // empty: the default route's
	Scans       []config.Scan
	Interval    schedule.Schedule // at first: SetInterval changes it
	Missed      int
	Retention   time.Duration // of presence and coverage. 0: for ever
	NamesAtOnce int           // how many addresses are looked up at the same time, at least 1

	Vendor   func(mac net.HardwareAddr) untrusted.Text
	Lookup   func(ctx context.Context, ip netip.Addr) untrusted.Text // a name from DNS or mDNS, or nothing. It limits its own time
	Notifier Notifier
}

// State is how scanning is going.
type State struct {
	Scanning bool          `json:"scanning"`
	LastScan *time.Time    `json:"lastScan"` // when it ended
	Targets  []TargetState `json:"targets"`
}

// Covers tells whether an address is in a subnet that is scanned.
func (s State) Covers(ip netip.Addr) bool {
	return slices.ContainsFunc(s.Targets, func(t TargetState) bool { return parseTarget(t).Subnet.Contains(ip) })
}

// Monitor runs the only scan loop.
type Monitor struct {
	store   *store.Store
	network Network
	options Options
	wake    chan struct{}
	changed chan struct{}  // the interval is another one
	group   sync.WaitGroup // work that a scan leaves behind: DNS and notifications
	pruned  time.Time      // only the scan loop uses it
	lookups chan struct{}  // holds one item for each address that is being looked up
	named   time.Time      // when the missing names were last looked up. Only the scan loop uses it

	failures failures      // of the database
	patience time.Duration // with the database

	lock     sync.Mutex // for the rest
	interval schedule.Schedule
	earlier  *schedule.Schedule // the interval at the end of the last round, if it has changed since
	scanning bool
	lastScan *time.Time
	states   []TargetState
	duration time.Duration // about how long one round of scans takes
	quiet    time.Time     // until when no device is told about as offline or returned
}

// New returns a Monitor. Run starts it.
func New(s *store.Store, network Network, options Options) *Monitor {
	return &Monitor{
		store: s, network: network, options: options, patience: storeTimeout, interval: options.Interval,
		wake: make(chan struct{}, 1), changed: make(chan struct{}, 1), states: []TargetState{},
		lookups: make(chan struct{}, options.NamesAtOnce),
	}
}

// Run scans until the context ends.
func (m *Monitor) Run(ctx context.Context) {
	defer m.group.Wait()
	kind := firstScan
	for ctx.Err() == nil {
		m.scanAll(ctx, kind)
		kind = m.wait(ctx)
	}
}

// Interval returns when it scans.
func (m *Monitor) Interval() schedule.Schedule {
	m.lock.Lock()
	defer m.lock.Unlock()
	return m.interval
}

// SetInterval changes when it scans, from now on.
func (m *Monitor) SetInterval(interval schedule.Schedule) {
	m.lock.Lock()
	defer m.lock.Unlock()
	if m.earlier == nil {
		before := m.interval
		m.earlier = &before
	}
	m.interval = interval
	select {
	case m.changed <- struct{}{}:
	default: // it still has to notice an earlier change
	}
}

// Rescan starts a scan now, unless one is running. It tells whether it did.
func (m *Monitor) Rescan() bool {
	m.lock.Lock()
	defer m.lock.Unlock()
	if m.scanning {
		return false
	}
	select {
	case m.wake <- struct{}{}:
	default: // already asked for
	}
	return true
}

// State returns how scanning is going.
func (m *Monitor) State() State {
	m.lock.Lock()
	defer m.lock.Unlock()
	return State{Scanning: m.scanning, LastScan: m.lastScan, Targets: slices.Clone(m.states)}
}

// Rules returns when a silent device counts as offline, and for how long an answer counts as online. The grace period allows for as many
// scans as may be missed. Until the first round after a change of the interval, it allows for the earlier one too, as a shorter one would
// take the wait so far for a gap.
func (m *Monitor) Rules() store.Rules {
	m.lock.Lock()
	defer m.lock.Unlock()
	now := time.Now()
	grace := m.interval.Grace(now, m.options.Missed, m.duration)
	if m.earlier != nil {
		grace = max(grace, m.earlier.Grace(now, m.options.Missed, m.duration))
	}
	return store.Rules{Missed: m.options.Missed, Grace: grace, Interval: min(m.interval.Interval(now)+m.duration, longestCredit)}
}

// wait returns when it is time for the next scan, with why. A new interval counts from when it was set.
func (m *Monitor) wait(ctx context.Context) string {
	for {
		next := m.Interval().Next(time.Now())
		slog.Debug("Waiting for the next scan", "at", next)
		select {
		case <-ctx.Done():
			return ""
		case <-m.wake:
			return manualScan
		case <-m.changed:
		case <-time.After(time.Until(next)):
			return scheduledScan
		}
	}
}

// begin marks and logs the start of a round, and returns why it runs.
func (m *Monitor) begin(ctx context.Context, kind string) string {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.scanning = true
	select {
	case <-m.wake: // asked for just before the timer ran out: this scan answers it
		kind = manualScan
	default:
	}
	slog.Log(ctx, levelOf(kind), "Starting a scan", "type", kind)
	return kind
}

func (m *Monitor) scanAll(ctx context.Context, kind string) {
	began := time.Now()
	kind = m.begin(ctx, kind)
	before := m.State().Targets
	targets, states := m.resolve(before)
	m.logTargets(states)
	m.lock.Lock()
	m.duration = longest(targets)
	m.lock.Unlock()

	results, answered := m.scanTargets(ctx, targets, states)
	if ctx.Err() != nil {
		return
	}
	failed := m.recordFailures(ctx, states)
	recorded, from := combine(results, targets)
	alerts, offlineHours := m.alerts(ctx)
	m.prune(ctx)

	now := time.Now()
	m.lock.Lock()
	m.scanning, m.lastScan, m.states, m.earlier = false, &now, states, nil
	m.lock.Unlock()
	messages := slices.Concat(alertMessages(alerts, offlineHours), readdressedMessages(recorded.Readdressed), scanningMessages(before, states))
	finished := func() {
		slog.Log(ctx, levelOf(kind), "Finished a scan", "type", kind, "devices", answered, "new", len(recorded.New), "failedTargets", failed,
			"took", time.Since(began).Round(time.Millisecond))
	}
	var nameless []store.Sighting
	if answered > 0 {
		nameless = m.nameless(ctx, recorded.Moved)
	}
	if len(recorded.Moved)+len(nameless) > 0 {
		m.group.Go(func() { m.followUp(ctx, recorded, nameless, from, finished) })
	} else {
		finished()
	}
	m.send(ctx, messages, alerts)
}

// recordFailures stores which targets failed, and returns how many.
func (m *Monitor) recordFailures(ctx context.Context, states []TargetState) int {
	failed := []string{}
	for _, s := range states {
		switch {
		case s.Error == "":
		case s.Target == defaultRoute:
			failed = append(failed, store.EveryTarget)
		default:
			failed = append(failed, s.Target)
		}
	}
	var err error
	if len(failed) > 0 {
		err = m.limited(ctx, func(ctx context.Context) error { return m.store.Fail(ctx, failed, time.Now(), m.Rules()) })
	}
	m.failures.report("Couldn't update the devices of a failed scan", err)
	return len(failed)
}

// limited asks something of the database, and gives up after a while.
func (m *Monitor) limited(ctx context.Context, ask func(ctx context.Context) error) error {
	ctx, cancel := context.WithTimeout(ctx, m.patience)
	defer cancel()
	return ask(ctx)
}

// combine joins what the scan of each target changed, and tells which interface each new MAC was seen on.
func combine(results []store.Recorded, targets []arp.Target) (store.Recorded, map[string]string) {
	all, from := store.Recorded{}, map[string]string{}
	for i, result := range results {
		all.New, all.Moved = append(all.New, result.New...), append(all.Moved, result.Moved...)
		all.Readdressed = append(all.Readdressed, result.Readdressed...)
		for _, one := range result.New {
			from[one.MAC] = targets[i].Interface
		}
	}
	return all, from
}

// send passes messages on beside the scan loop, as Apprise can be slow.
func (m *Monitor) send(ctx context.Context, messages []eventMessage, alerts []store.Alert) {
	for _, one := range messages {
		m.group.Go(func() {
			if !m.options.Notifier.Notify(ctx, one.event, one.message) && one.event == config.EventOffline {
				m.unsent(ctx, alerts)
			}
		})
	}
}

// unsent lets a later scan tell again about the devices that are offline, as nobody heard of them. Also when the app is stopping, so that the
// next start does.
func (m *Monitor) unsent(ctx context.Context, alerts []store.Alert) {
	ids := []int64{}
	for _, one := range alerts {
		if !one.Online {
			ids = append(ids, one.Device)
		}
	}
	m.lock.Lock()
	m.quiet = time.Now().Add(alertPause)
	m.lock.Unlock()
	err := m.limited(context.WithoutCancel(ctx), func(ctx context.Context) error { return m.store.Unsent(ctx, ids) })
	if err != nil {
		slog.Error("Couldn't remember that a notification wasn't sent", "error", err)
	}
}

// alerts returns the devices to tell about as they are offline or returned, and after how many hours offline that is.
func (m *Monitor) alerts(ctx context.Context) ([]store.Alert, int) {
	m.lock.Lock()
	quiet := time.Now().Before(m.quiet)
	m.lock.Unlock()
	if quiet {
		return nil, 0
	}
	var (
		alerts   []store.Alert
		settings config.Notifications
	)
	err := m.limited(ctx, func(ctx context.Context) (err error) {
		if settings, err = m.store.Notifications(ctx); err != nil {
			return err
		}
		alerts, err = m.store.Alerts(ctx, time.Now(), store.OfflineRules{
			Rules: m.Rules(), After: time.Duration(settings.OfflineHours) * time.Hour, Tell: settings.Wants(config.EventOffline),
		})
		return err
	})
	m.failures.report("Couldn't check which devices are offline or returned", err)
	return alerts, settings.OfflineHours
}

// scanTargets scans the targets whose state has no error yet, updates their states, and returns what each scan changed, and how many
// MACs answered, each counted once. Interfaces are scanned at the same time. The targets of one interface take turns, so that it never sends
// faster than for one scan.
func (m *Monitor) scanTargets(ctx context.Context, targets []arp.Target, states []TargetState) ([]store.Recorded, int) {
	results, seen := make([]store.Recorded, len(targets)), make([][]store.Sighting, len(targets))
	var group sync.WaitGroup
	for _, indexes := range byInterface(targets) {
		group.Go(func() {
			for _, i := range indexes {
				if states[i].Error != "" {
					continue
				}
				found, result, err := m.scan(ctx, targets[i])
				if ctx.Err() != nil {
					return
				}
				states[i].report(len(found), err)
				results[i], seen[i] = result, found
			}
		})
	}
	group.Wait()
	macs := map[string]bool{}
	for _, one := range slices.Concat(seen...) {
		macs[one.MAC] = true
	}
	return results, len(macs)
}

// prune deletes old uptime data once a day, and tries again after the next scan if that fails.
func (m *Monitor) prune(ctx context.Context) {
	now := time.Now()
	if m.options.Retention == 0 || now.Sub(m.pruned) < pruneEvery {
		return
	}
	err := m.limited(ctx, func(ctx context.Context) error { return m.store.Prune(ctx, now.Add(-m.options.Retention)) })
	m.failures.report("Couldn't delete old uptime data", err)
	if err != nil {
		return
	}
	m.pruned = now
	slog.Debug("Deleted old uptime data", "before", now.Add(-m.options.Retention))
}

// scan scans one target and stores the result.
func (m *Monitor) scan(ctx context.Context, target arp.Target) ([]store.Sighting, store.Recorded, error) {
	began := time.Now()
	replies, err := m.network.Scan(ctx, target)
	took := time.Since(began).Round(time.Millisecond)
	if err != nil {
		return nil, store.Recorded{}, err
	}
	seen := m.sightings(replies)
	var recorded store.Recorded
	err = m.limited(ctx, func(ctx context.Context) (err error) {
		recorded, err = m.store.Record(ctx, target.String(), time.Now(), seen, m.Rules())
		return err
	})
	m.failures.reportFor(target.String(), "Couldn't store a scan", err)
	if err != nil {
		return nil, store.Recorded{}, errors.New("the scan worked, but its result couldn't be stored")
	}
	slog.Debug("Scanned", "target", target.String(), "found", len(seen), "took", took)
	return seen, recorded, nil
}

// sightings keeps the lowest address of each MAC, so that a device with several doesn't flip between them.
func (m *Monitor) sightings(replies []arp.Reply) []store.Sighting {
	index, seen := map[string]int{}, []store.Sighting{}
	for _, r := range replies {
		mac := r.MAC.String()
		if i, ok := index[mac]; ok {
			if r.IP.Less(seen[i].IP) {
				seen[i].IP = r.IP
			}
			continue
		}
		index[mac] = len(seen)
		seen = append(seen, store.Sighting{MAC: mac, IP: r.IP, Vendor: m.options.Vendor(r.MAC).Line()})
	}
	return seen
}
