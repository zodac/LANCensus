package monitor

import (
	"log/slog"
	"net/netip"
	"slices"
	"strings"
	"time"

	"github.com/zodac/LANCensus/internal/arp"
)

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
