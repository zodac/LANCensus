package store

import (
	"fmt"
	"slices"
	"testing"
	"time"
)

func (f fixture) alerts(minute, afterMinutes int, tell bool, want ...string) {
	f.t.Helper()
	alerts, err := f.Alerts(f.t.Context(), at(minute), OfflineRules{Rules: rules, After: time.Duration(afterMinutes) * time.Minute, Tell: tell})
	if err != nil {
		f.t.Fatal(err)
	}
	got := []string{}
	for _, a := range alerts {
		got = append(got, fmt.Sprintf("%s %s %t %.0f", a.MAC, a.IP, a.Online, a.LastSeen.Sub(start).Minutes()))
	}
	if !slices.Equal(got, want) {
		f.t.Errorf("minute %d: alerts %q, want %q", minute, got, want)
	}
}

func (f fixture) wantAlerts(minute, afterMinutes int, want ...string) {
	f.t.Helper()
	f.alerts(minute, afterMinutes, true, want...)
}

func (f fixture) change(mac string, c Changes) {
	f.t.Helper()
	if err := f.UpdateDevice(f.t.Context(), f.deviceOf(0, mac).ID, c); err != nil {
		f.t.Fatal(err)
	}
}

func (f fixture) known(macs ...string) {
	f.t.Helper()
	on := true
	for _, mac := range macs {
		f.change(mac, Changes{Known: &on})
	}
}

func TestAlerts(t *testing.T) {
	f := newFixture(t)
	a, b, c := see(macA, "192.168.1.10"), see(macB, "192.168.1.11"), see(macC, "192.168.1.12")
	on, off := true, false
	f.scan(0, lan, a, b, c)
	f.known(macA, macB) // and not C
	f.change(macB, Changes{Muted: &on})
	f.wantAlerts(0, 10)
	for minute := 2; minute <= 8; minute += 2 {
		f.scan(minute, lan)
		f.wantAlerts(minute, 10) // offline from 6 on, but not for long
	}
	f.scan(10, lan)
	f.wantAlerts(10, 10, macA+" 192.168.1.10 false 0")
	f.scan(12, lan)
	f.wantAlerts(12, 10) // once

	// Old news stays old, and a device whose absence nobody heard of returns in silence
	f.change(macB, Changes{Muted: &off})
	f.known(macC)
	f.wantAlerts(12, 10)
	f.scan(14, lan, a, b, c)
	f.wantAlerts(14, 10, macA+" 192.168.1.10 true 14")
	f.wantAlerts(14, 10)
}

func TestMutedWhileOffline(t *testing.T) {
	f := newFixture(t)
	on := true
	f.scan(0, lan, see(macA, "192.168.1.10"))
	f.known(macA)
	for minute := 2; minute <= 6; minute += 2 {
		f.scan(minute, lan)
	}
	f.wantAlerts(6, 0, macA+" 192.168.1.10 false 0")
	f.change(macA, Changes{Muted: &on})
	f.scan(8, lan, see(macA, "192.168.1.10"))
	f.wantAlerts(8, 0)
}

// Devices that went offline while nobody wanted to know aren't told about when somebody does.
func TestAlertsSwitchedOnLater(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"))
	f.known(macA)
	for minute := 2; minute <= 6; minute += 2 {
		f.scan(minute, lan)
	}
	f.alerts(6, 0, false)
	f.wantAlerts(6, 0)
}

// After an outage, one scan without a reply is no more reason for an alert than at any other time.
func TestAlertsAfterAnOutage(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"), see(macB, "192.168.1.11"))
	f.known(macA, macB)
	if err := f.Settle(t.Context(), at(60), rules); err != nil {
		t.Fatal(err)
	}
	f.wantAlerts(60, 10) // unknown isn't offline
	for minute := 60; minute <= 62; minute += 2 {
		f.scan(minute, lan, see(macB, "192.168.1.11"))
		f.wantAlerts(minute, 10)
	}
	f.scan(64, lan, see(macB, "192.168.1.11"))
	f.wantAlerts(64, 10, macA+" 192.168.1.10 false 0")
}

// What a person just split off or restored isn't news.
func TestNoAlertsAfterSplitAndRestore(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"), see(macB, "192.168.1.11"))
	f.known(macA, macB)
	if err := f.Merge(t.Context(), f.deviceOf(0, macA).ID, []int64{f.deviceOf(0, macB).ID}); err != nil {
		t.Fatal(err)
	}
	for minute := 2; minute <= 8; minute += 2 {
		f.scan(minute, lan, see(macA, "192.168.1.10"))
	}
	f.wantAlerts(8, 0) // one of its MACs is online
	if _, err := f.Split(t.Context(), f.deviceOf(8, macA).ID, macB); err != nil {
		t.Fatal(err)
	}
	f.wantAlerts(8, 0)

	b := f.backup()
	if err := f.DeleteDevice(t.Context(), f.deviceOf(8, macB).ID); err != nil {
		t.Fatal(err)
	}
	f.restore(b, at(9))
	for minute := 10; minute <= 16; minute += 2 {
		f.scan(minute, lan, see(macA, "192.168.1.10"))
	}
	f.want(16, macB, Offline)
	f.wantAlerts(16, 0)
}
