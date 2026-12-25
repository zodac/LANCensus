// Package monitor scans the network again and again, stores what it finds and announces new devices.
package monitor

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/arp"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
)

const (
	dnsTimeout = 3 * time.Second
	dnsAtOnce  = 8
	pruneEvery = 24 * time.Hour
	nameEvery  = 24 * time.Hour
)

// Why a scan runs, for the log.
const (
	firstScan     = "startup"
	scheduledScan = "scheduled"
	manualScan    = "manual"
)

// Network is what the monitor needs from the network. The real one is arp.Scanner.
type Network interface {
	DefaultInterface() (string, error)
	Subnets(interfaceName string) ([]netip.Prefix, error)
	Scan(ctx context.Context, target arp.Target) ([]arp.Reply, error)
}

// Notifier sends a message if the settings want its event, and deals with failures itself.
type Notifier interface {
	Notify(ctx context.Context, event config.Event, m notify.Message)
}

// Options are the monitor's settings and helpers.
type Options struct {
	Interfaces []string // empty: the default route's
	Scans      []config.Scan
	Interval   schedule.Schedule // at first: SetInterval changes it
	Missed     int
	Retention  time.Duration // of presence and coverage. 0: for ever

	Vendor   func(mac net.HardwareAddr) string
	Lookup   func(ctx context.Context, ip netip.Addr) string // a name from DNS, or nothing
	Notifier Notifier
}

// TargetState is how scanning a target is going.
type TargetState struct {
	Target       string     `json:"target"`
	Interface    string     `json:"interface"`
	Error        string     `json:"error"` // empty if the last scan worked
	FailingSince *time.Time `json:"failingSince"`
	LastSuccess  *time.Time `json:"lastSuccess"`
	Found        int        `json:"found"` // devices that answered the last successful scan

	logged     string // the error that the log has, or empty
	configured bool   // from SCANS, and not from the interface's own address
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
	named   time.Time      // when the missing names were last looked up. Only the scan loop uses it

	lock     sync.Mutex // for the rest
	interval schedule.Schedule
	earlier  *schedule.Schedule // the interval at the end of the last round, if it has changed since
	scanning bool
	lastScan *time.Time
	states   []TargetState
	duration time.Duration // about how long one round of scans takes
}

// New returns a Monitor. Run starts it.
func New(s *store.Store, network Network, options Options) *Monitor {
	return &Monitor{store: s, network: network, options: options, interval: options.Interval, wake: make(chan struct{}, 1), changed: make(chan struct{}, 1), states: []TargetState{}}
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

// wait returns when it is time for the next scan, with why. A new interval counts from when it was set.
func (m *Monitor) wait(ctx context.Context) string {
	for {
		select {
		case <-ctx.Done():
			return ""
		case <-m.wake:
			return manualScan
		case <-m.changed:
		case <-time.After(time.Until(m.Interval().Next(time.Now()))):
			return scheduledScan
		}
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

// Rules returns when a silent device counts as offline. The grace period allows for as many scans as may be missed. Until the first
// round after a change of the interval, the earlier one counts too, as a shorter one would take the wait so far for a gap.
func (m *Monitor) Rules() store.Rules {
	m.lock.Lock()
	defer m.lock.Unlock()
	now := time.Now()
	grace := m.interval.Grace(now, m.options.Missed, m.duration)
	if m.earlier != nil {
		grace = max(grace, m.earlier.Grace(now, m.options.Missed, m.duration))
	}
	return store.Rules{Missed: m.options.Missed, Grace: grace}
}

// begin marks and logs the start of a round, and returns why it runs.
func (m *Monitor) begin(kind string) string {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.scanning = true
	select {
	case <-m.wake: // asked for just before the timer ran out: this scan answers it
		kind = manualScan
	default:
	}
	slog.Info("Starting a scan", "type", kind)
	return kind
}

func (m *Monitor) scanAll(ctx context.Context, kind string) {
	began := time.Now()
	kind = m.begin(kind)
	before := m.State().Targets
	targets, states := m.resolve()
	m.logTargets(states)
	m.lock.Lock()
	m.duration = longest(targets)
	m.lock.Unlock()

	results, answered := m.scanTargets(ctx, targets, states)
	if ctx.Err() != nil {
		return
	}
	recorded := store.Recorded{}
	from := map[string]string{} // the interface that each new MAC was seen on
	for i, result := range results {
		recorded.New, recorded.Moved = append(recorded.New, result.New...), append(recorded.Moved, result.Moved...)
		recorded.Readdressed = append(recorded.Readdressed, result.Readdressed...)
		for _, one := range result.New {
			from[one.MAC] = targets[i].Interface
		}
	}
	if slices.ContainsFunc(states, func(s TargetState) bool { return s.Error != "" }) {
		if err := m.store.Settle(ctx, time.Now(), m.Rules()); err != nil {
			slog.Error("Couldn't update the devices of a failed scan", "error", err)
		}
	}
	alerts, offlineHours := m.alerts(ctx)
	m.prune(ctx)

	now := time.Now()
	m.lock.Lock()
	m.scanning, m.lastScan, m.states, m.earlier = false, &now, states, nil
	m.lock.Unlock()
	failed := 0
	for _, s := range states {
		if s.Error != "" {
			failed++
		}
	}
	slog.Info("Finished a scan", "type", kind, "devices", answered, "new", len(recorded.New), "failedTargets", failed,
		"took", now.Sub(began).Round(time.Millisecond))
	if len(recorded.Moved) > 0 {
		m.group.Go(func() { m.followUp(ctx, recorded, from) })
	}
	if answered > 0 {
		m.retryNames(ctx, recorded.Moved)
	}
	messages := alertMessages(alerts, offlineHours)
	messages = append(messages, readdressedMessages(recorded.Readdressed)...)
	messages = append(messages, scanningMessages(before, states)...)
	for _, one := range messages {
		m.group.Go(func() { m.options.Notifier.Notify(ctx, one.event, one.message) })
	}
}

// alerts returns the devices to tell about as they are offline or returned, and after how many hours offline that is.
func (m *Monitor) alerts(ctx context.Context) ([]store.Alert, int) {
	settings, err := m.store.Notifications(ctx)
	if err != nil {
		slog.Error("Couldn't check which devices are offline or returned", "error", err)
		return nil, 0
	}
	alerts, err := m.store.Alerts(ctx, time.Now(), store.OfflineRules{
		Rules: m.Rules(), After: time.Duration(settings.OfflineHours) * time.Hour, Tell: settings.Wants(config.EventOffline),
	})
	if err != nil {
		slog.Error("Couldn't check which devices are offline or returned", "error", err)
	}
	return alerts, settings.OfflineHours
}

// logTargets logs what is scanned at first, and when it changes.
func (m *Monitor) logTargets(states []TargetState) {
	names := func(states []TargetState) string {
		all := make([]string, len(states))
		for i, s := range states {
			all[i] = s.Target
		}
		return strings.Join(all, ", ")
	}
	if now := names(states); now != names(m.State().Targets) {
		slog.Info("The scan targets are", "targets", now)
	}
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

// byInterface returns the indexes of each interface's targets.
func byInterface(targets []arp.Target) map[string][]int {
	indexes := map[string][]int{}
	for i, t := range targets {
		indexes[t.Interface] = append(indexes[t.Interface], i)
	}
	return indexes
}

// longest is about how long a round of scans takes: as long as its slowest interface.
func longest(targets []arp.Target) time.Duration {
	var most time.Duration
	for _, indexes := range byInterface(targets) {
		var total time.Duration
		for _, i := range indexes {
			total += targets[i].Duration()
		}
		most = max(most, total)
	}
	return most
}

// prune deletes old uptime data once a day, and tries again after the next scan if that fails.
func (m *Monitor) prune(ctx context.Context) {
	now := time.Now()
	if m.options.Retention == 0 || now.Sub(m.pruned) < pruneEvery {
		return
	}
	if err := m.store.Prune(ctx, now.Add(-m.options.Retention)); err != nil {
		slog.Error("Couldn't delete old uptime data", "error", err)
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
	recorded, err := m.store.Record(ctx, target.String(), time.Now(), seen, m.Rules())
	if err != nil {
		slog.Error("Couldn't store a scan", "target", target.String(), "error", err)
		return nil, store.Recorded{}, fmt.Errorf("the scan worked, but its result couldn't be stored")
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
		seen = append(seen, store.Sighting{MAC: mac, IP: r.IP, Vendor: m.options.Vendor(r.MAC)})
	}
	return seen
}

// resolve lists the targets of this round with their earlier states. Interfaces can come, go and change their address at any
// time, so it is done again for each round. A target that can't be scanned has its error set already.
func (m *Monitor) resolve() ([]arp.Target, []TargetState) {
	var (
		targets []arp.Target
		states  []TargetState
	)
	before := m.State().Targets
	add := func(t arp.Target, configured bool, err error) {
		name := t.String()
		if slices.ContainsFunc(states, func(s TargetState) bool { return s.Target == name }) {
			return
		}
		state := TargetState{Target: name, Interface: t.Interface, configured: configured}
		if i := slices.IndexFunc(before, func(s TargetState) bool { return s.Target == name }); i >= 0 {
			state = before[i]
			state.Error = ""
		}
		if err != nil {
			state.report(0, err)
		}
		targets, states = append(targets, t), append(states, state)
	}

	interfaces := m.options.Interfaces
	if len(interfaces) == 0 {
		name, err := m.network.DefaultInterface()
		if err != nil {
			// Keep reporting on what was scanned before
			previous := false
			for _, s := range before {
				if !s.configured {
					add(parseTarget(s), false, err)
					previous = true
				}
			}
			if !previous {
				add(arp.Target{Interface: "default route"}, false, err)
			}
		} else {
			interfaces = []string{name}
		}
	}
	for _, name := range interfaces {
		subnets, err := m.network.Subnets(name)
		for _, subnet := range subnets {
			add(arp.Target{Interface: name, Subnet: subnet}, false, nil)
		}
		if err == nil {
			continue
		}
		previous := false
		for _, s := range before {
			if !s.configured && s.Interface == name {
				add(parseTarget(s), false, err)
				previous = true
			}
		}
		if !previous {
			add(arp.Target{Interface: name}, false, err)
		}
	}
	for _, s := range m.options.Scans {
		add(arp.Target{Interface: s.Interface, Subnet: s.Subnet}, true, nil)
	}
	return targets, states
}

func parseTarget(s TargetState) arp.Target {
	t := arp.Target{Interface: s.Interface}
	if _, subnet, ok := strings.Cut(s.Target, ":"); ok {
		t.Subnet, _ = netip.ParsePrefix(subnet)
	}
	return t
}

// report updates a state after a scan, and logs only when it fails, fails for another reason, or works again.
func (s *TargetState) report(found int, err error) {
	now := time.Now()
	if err == nil {
		if s.FailingSince != nil {
			slog.Info("Scanning works again", "target", s.Target)
		}
		s.Error, s.logged, s.FailingSince, s.LastSuccess, s.Found = "", "", nil, &now, found
		return
	}
	if s.FailingSince == nil {
		s.FailingSince = &now
	}
	s.Error = err.Error()
	if s.logged != s.Error {
		slog.Error("A scan failed", "target", s.Target, "error", err)
		s.logged = s.Error
	}
}

// retryNames looks up the online MACs without a DNS name again, at the first scan and then once a day, as DNS may have learnt their names.
// It leaves out those that moved, which followUp looks up. The lookups run beside the scan loop.
func (m *Monitor) retryNames(ctx context.Context, moved []store.Sighting) {
	now := time.Now()
	if now.Sub(m.named) < nameEvery {
		return
	}
	nameless, err := m.store.Nameless(ctx)
	if err != nil {
		slog.Error("Couldn't find the devices without a DNS name", "error", err)
		return
	}
	m.named = now
	nameless = slices.DeleteFunc(nameless, func(one store.Sighting) bool {
		return slices.ContainsFunc(moved, func(s store.Sighting) bool { return s.MAC == one.MAC })
	})
	if len(nameless) > 0 {
		m.group.Go(func() { m.lookUp(ctx, nameless) })
	}
}

// lookUp asks DNS for the name of each sighting's address, stores those it finds, and returns them all in the same order.
func (m *Monitor) lookUp(ctx context.Context, sightings []store.Sighting) []string {
	names := make([]string, len(sightings))
	limit := make(chan struct{}, dnsAtOnce)
	var group sync.WaitGroup
	for i, one := range sightings {
		limit <- struct{}{}
		group.Go(func() {
			defer func() { <-limit }()
			lookupCtx, cancel := context.WithTimeout(ctx, dnsTimeout)
			defer cancel()
			names[i] = m.options.Lookup(lookupCtx, one.IP)
			if names[i] == "" {
				return
			}
			if err := m.store.SetDNSName(ctx, one.MAC, names[i]); err != nil {
				slog.Error("Couldn't store a name from DNS", "error", err)
			}
		})
	}
	group.Wait()
	return names
}

// followUp looks up names, then announces the new devices. It runs beside the scan loop, as DNS and Apprise can be slow.
func (m *Monitor) followUp(ctx context.Context, recorded store.Recorded, from map[string]string) {
	names := m.lookUp(ctx, recorded.Moved)
	if len(recorded.New) == 0 || ctx.Err() != nil {
		return
	}

	items := []notify.Item{}
	for _, one := range recorded.New {
		name := ""
		if i := slices.IndexFunc(recorded.Moved, func(s store.Sighting) bool { return s.MAC == one.MAC }); i >= 0 {
			name = names[i]
		}
		slog.Info("Found a new device", "ip", one.IP, "mac", strings.ToUpper(one.MAC), "vendor", one.Vendor, "name", name, "interface", from[one.MAC])
		items = append(items, notify.Item{Name: called(name, one.MAC), Details: []notify.Detail{
			{Label: "IP", Value: one.IP.String()}, {Label: "MAC", Value: strings.ToUpper(one.MAC)},
			{Label: "Vendor", Value: cmp.Or(one.Vendor, "unknown")}, {Label: "Interface", Value: from[one.MAC]},
		}})
	}
	message := notify.Message{Kind: notify.Info, Title: "New device: " + items[0].Name, Items: items, Path: devicePath(recorded.New[0].Device)}
	if len(items) > 1 {
		message.Title, message.Path = fmt.Sprintf("%d new devices", len(items)), ""
	}
	m.options.Notifier.Notify(ctx, config.EventNew, message)
}

// LookupName asks DNS for the name of an address.
func LookupName(ctx context.Context, ip netip.Addr) string {
	names, err := net.DefaultResolver.LookupAddr(ctx, ip.String())
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}
