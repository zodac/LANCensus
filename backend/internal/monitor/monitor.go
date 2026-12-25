// Package monitor scans the network again and again, stores what it finds and announces new devices.
package monitor

import (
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
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
)

const (
	dnsTimeout     = 3 * time.Second
	dnsAtOnce      = 8
	longestMessage = 50 // devices named in one notification
	pruneEvery     = 24 * time.Hour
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

// Notifier sends a message, and deals with failures itself.
type Notifier interface {
	SendWithRetries(ctx context.Context, title, body string)
}

// Options are the monitor's settings and helpers.
type Options struct {
	Interfaces []string // empty: the default route's
	Scans      []config.Scan
	Interval   schedule.Schedule
	Missed     int
	Retention  time.Duration // of presence and coverage. 0: for ever
	AppURL     string

	Vendor   func(mac net.HardwareAddr) string
	Lookup   func(ctx context.Context, ip netip.Addr) string // a name from DNS, or nothing
	Notifier Notifier                                        // nil: no notifications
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
	group   sync.WaitGroup // work that a scan leaves behind: DNS and notifications
	pruned  time.Time      // only the scan loop uses it

	lock     sync.Mutex // for the rest
	scanning bool
	lastScan *time.Time
	states   []TargetState
	duration time.Duration // about how long one round of scans takes
}

// New returns a Monitor. Run starts it.
func New(s *store.Store, network Network, options Options) *Monitor {
	return &Monitor{store: s, network: network, options: options, wake: make(chan struct{}, 1), states: []TargetState{}}
}

// Run scans until the context ends.
func (m *Monitor) Run(ctx context.Context) {
	defer m.group.Wait()
	kind := firstScan
	for ctx.Err() == nil {
		m.scanAll(ctx, kind)
		select {
		case <-ctx.Done():
		case <-m.wake:
			kind = manualScan
		case <-time.After(time.Until(m.options.Interval.Next(time.Now()))):
			kind = scheduledScan
		}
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

// Rules returns when a silent device counts as offline. The grace period allows for as many scans as may be missed.
func (m *Monitor) Rules() store.Rules {
	m.lock.Lock()
	defer m.lock.Unlock()
	return store.Rules{Missed: m.options.Missed, Grace: m.options.Interval.Grace(time.Now(), m.options.Missed, m.duration)}
}

func (m *Monitor) begin(kind string) {
	m.lock.Lock()
	defer m.lock.Unlock()
	m.scanning = true
	select {
	case <-m.wake: // asked for just before the timer ran out: this scan answers it
		kind = manualScan
	default:
	}
	slog.Info("Starting a scan", "type", kind)
}

func (m *Monitor) scanAll(ctx context.Context, kind string) {
	m.begin(kind)
	targets, states := m.resolve()
	m.logTargets(states)
	m.lock.Lock()
	m.duration = longest(targets)
	m.lock.Unlock()

	results := m.scanTargets(ctx, targets, states)
	if ctx.Err() != nil {
		return
	}
	recorded := store.Recorded{}
	from := map[string]string{} // the interface that each new MAC was seen on
	for i, result := range results {
		recorded.New, recorded.Moved = append(recorded.New, result.New...), append(recorded.Moved, result.Moved...)
		for _, one := range result.New {
			from[one.MAC] = targets[i].Interface
		}
	}
	if slices.ContainsFunc(states, func(s TargetState) bool { return s.Error != "" }) {
		if err := m.store.Settle(ctx, time.Now(), m.Rules()); err != nil {
			slog.Error("Couldn't update the devices of a failed scan", "error", err)
		}
	}
	alerts, err := m.store.Alerts(ctx, time.Now(), m.Rules())
	if err != nil {
		slog.Error("Couldn't check which devices went offline or returned", "error", err)
	}
	m.prune(ctx)

	now := time.Now()
	m.lock.Lock()
	m.scanning, m.lastScan, m.states = false, &now, states
	m.lock.Unlock()
	if len(recorded.Moved) > 0 {
		m.group.Go(func() { m.followUp(ctx, recorded, from) })
	}
	if len(alerts) > 0 {
		m.group.Go(func() { m.sendAlerts(ctx, alerts) })
	}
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

// scanTargets scans the targets whose state has no error yet, updates their states, and returns what each scan changed. Interfaces are
// scanned at the same time. The targets of one interface take turns, so that it never sends faster than for one scan.
func (m *Monitor) scanTargets(ctx context.Context, targets []arp.Target, states []TargetState) []store.Recorded {
	results := make([]store.Recorded, len(targets))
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
				states[i].report(found, err)
				results[i] = result
			}
		})
	}
	group.Wait()
	return results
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

// sendAlerts tells which of the devices with alerts on went offline or returned, all in one message.
func (m *Monitor) sendAlerts(ctx context.Context, alerts []store.Alert) {
	lines := make([]string, len(alerts))
	var title string
	for i, one := range alerts {
		name, state := one.Name, "is offline"
		if name == "" {
			name = strings.ToUpper(one.MAC)
		}
		if one.Online {
			state = "is back online"
		}
		slog.Info("A device with alerts "+state, "name", one.Name, "ip", one.IP, "mac", strings.ToUpper(one.MAC), "lastSeen", one.LastSeen)
		title = name + " " + state
		lines[i] = fmt.Sprintf("%s (%s) %s", name, one.IP, state)
		if !one.Online {
			lines[i] += one.LastSeen.Local().Format(", last seen on 2 January at 15:04")
		}
	}
	if len(alerts) > 1 {
		title = fmt.Sprintf("%d devices went offline or returned", len(alerts))
	}
	if m.options.Notifier != nil {
		m.options.Notifier.SendWithRetries(ctx, title, messageBody(lines, m.options.AppURL))
	}
}

// scan scans one target and stores the result.
func (m *Monitor) scan(ctx context.Context, target arp.Target) (int, store.Recorded, error) {
	began := time.Now()
	replies, err := m.network.Scan(ctx, target)
	took := time.Since(began).Round(time.Millisecond)
	if err != nil {
		return 0, store.Recorded{}, err
	}
	seen := m.sightings(replies)
	recorded, err := m.store.Record(ctx, target.String(), time.Now(), seen, m.Rules())
	if err != nil {
		slog.Error("Couldn't store a scan", "target", target.String(), "error", err)
		return 0, store.Recorded{}, fmt.Errorf("the scan worked, but its result couldn't be stored")
	}
	slog.Debug("Scanned", "target", target.String(), "found", len(seen), "took", took)
	return len(seen), recorded, nil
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

// followUp looks up names, then announces the new devices. It runs beside the scan loop, as DNS and Apprise can be slow.
func (m *Monitor) followUp(ctx context.Context, recorded store.Recorded, from map[string]string) {
	names := make([]string, len(recorded.Moved))
	limit := make(chan struct{}, dnsAtOnce)
	var group sync.WaitGroup
	for i, one := range recorded.Moved {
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
	if len(recorded.New) == 0 || ctx.Err() != nil {
		return
	}

	lines := []string{}
	for _, one := range recorded.New {
		name := ""
		if i := slices.IndexFunc(recorded.Moved, func(s store.Sighting) bool { return s.MAC == one.MAC }); i >= 0 {
			name = names[i]
		}
		slog.Info("Found a new device", "ip", one.IP, "mac", strings.ToUpper(one.MAC), "vendor", one.Vendor, "name", name, "interface", from[one.MAC])
		lines = append(lines, describe(one, name, from[one.MAC]))
	}
	if m.options.Notifier != nil {
		title, body := message(lines, m.options.AppURL)
		m.options.Notifier.SendWithRetries(ctx, title, body)
	}
}

func describe(one store.Sighting, name, interfaceName string) string {
	vendor := one.Vendor
	if vendor == "" {
		vendor = "unknown vendor"
	}
	text := fmt.Sprintf("%s, %s, %s, on %s", one.IP, strings.ToUpper(one.MAC), vendor, interfaceName)
	if name != "" {
		text = name + ": " + text
	}
	return text
}

func message(lines []string, appURL string) (title, body string) {
	title = "New device on the network"
	if len(lines) > 1 {
		title = fmt.Sprintf("%d new devices on the network", len(lines))
	}
	return title, messageBody(lines, appURL)
}

func messageBody(lines []string, appURL string) string {
	if extra := len(lines) - longestMessage; extra > 0 {
		lines = append(slices.Clone(lines[:longestMessage]), fmt.Sprintf("and %d more", extra))
	}
	body := strings.Join(lines, "\n")
	if appURL != "" {
		body += "\n\n" + appURL
	}
	return body
}

// LookupName asks DNS for the name of an address.
func LookupName(ctx context.Context, ip netip.Addr) string {
	names, err := net.DefaultResolver.LookupAddr(ctx, ip.String())
	if err != nil || len(names) == 0 {
		return ""
	}
	return strings.TrimSuffix(names[0], ".")
}
