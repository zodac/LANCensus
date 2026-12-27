package store

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"
)

// wantUptime checks a percentage, where -1 is "no data", and the timeline as "online 0-10, offline 10-20" in minutes.
func (f fixture) wantUptime(minute int, mac string, days int, percent float64, timeline string) {
	f.t.Helper()
	u, err := f.Uptime(f.t.Context(), f.deviceOf(minute, mac).ID, at(minute), rules)
	if err != nil {
		f.t.Fatal(err)
	}
	i := slices.IndexFunc(u.Percentages, func(p Percentage) bool { return p.Days == days })
	got := -1.0
	if u.Percentages[i].Percent != nil {
		got = *u.Percentages[i].Percent
	}
	if math.Abs(got-percent) > 0.01 {
		f.t.Errorf("minute %d: %s was online for %.2f%% of %d days, want %.2f%%", minute, mac, got, days, percent)
	}
	periods := []string{}
	for _, p := range u.Timeline {
		periods = append(periods, fmt.Sprintf("%s %.0f-%.0f", p.Status, p.From.Sub(start).Minutes(), p.Until.Sub(start).Minutes()))
	}
	if got := strings.Join(periods, ", "); got != timeline {
		f.t.Errorf("minute %d: the timeline of %s is %q, want %q", minute, mac, got, timeline)
	}
}

func TestUptime(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan)
	for minute := 10; minute <= 20; minute += 2 { // not there before minute 10, which doesn't count against it
		f.scan(minute, lan, see(macA, "192.168.1.10"))
	}
	f.wantUptime(20, macA, 30, 100, "online 10-20")
	f.wantUptime(21, macA, 30, 100, "online 10-21") // between two scans
	for minute := 22; minute <= 30; minute += 2 {
		f.scan(minute, lan)
	}
	f.wantUptime(30, macA, 30, 75, "online 10-25, offline 25-30") // the last answer counts for an interval

	// No answer to "was it online?" while the scanner was away
	f.wantUptime(90, macA, 30, 75, "online 10-25, offline 25-30")
	f.scan(90, lan, see(macA, "192.168.1.10"))
	f.scan(95, lan, see(macA, "192.168.1.10"))
	f.scan(100, lan, see(macA, "192.168.1.10"))
	f.wantUptime(100, macA, 30, 250.0/3, "online 10-25, offline 25-30, online 90-100")
}

// A device that answered only one scan was online, and its page and the list agree on that.
func TestUptimeOfOneAnswer(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan)
	f.scan(5, lan, see(macA, "192.168.1.10"))
	for minute := 10; minute <= 65; minute += 5 {
		f.scan(minute, lan)
	}
	f.wantUptime(65, macA, 1, 100*5.0/60, "online 5-10, offline 10-65")
	f.wantHours(65, macA, "a")
	f.wantPresence(macA, period{5, 5}) // what is stored is only what was seen
}

// The last answer never counts for time that wasn't scanned.
func TestUptimeOfAnAnswerBeforeAGap(t *testing.T) {
	f := newFixture(t)
	f.scan(50, lan, see(macA, "192.168.1.10"))
	f.scan(58, lan, see(macA, "192.168.1.10"))
	f.scan(120, lan)
	f.wantUptime(125, macA, 1, 100*8.0/13, "online 50-58, offline 120-125")
	f.wantHours(180, macA, "nuf")
}

// Thirty days of hourly scans. The device is there for the first half of each day, and the scanner is away for the whole third day.
func TestUptimeSurvivesARestartAndAnOutage(t *testing.T) {
	f := newFixture(t)
	hourly := Rules{Missed: 3, Grace: 4 * time.Hour, Interval: time.Hour}
	const last = 30*24 - 1
	for hour := range last + 1 {
		if hour >= 48 && hour < 72 {
			continue
		}
		if hour%100 == 0 { // a restart: only the database stays
			f.Store = New(f.pool)
		}
		seen := []Sighting{}
		if hour%24 < 12 {
			seen = append(seen, see(macA, "192.168.1.10"))
		}
		if _, err := f.Record(t.Context(), lan, at(hour*60), seen, hourly); err != nil {
			t.Fatal(err)
		}
	}
	u, err := f.Uptime(t.Context(), f.deviceOf(0, macA).ID, at(last*60), hourly)
	if err != nil {
		t.Fatal(err)
	}
	// 29 days with 12 answers, each for an hour, and two stretches of scanning
	want := 100 * float64(29*12) / float64(47+(last-72))
	if got := u.Percentages[2]; got.Days != 30 || got.Percent == nil || math.Abs(*got.Percent-want) > 0.01 {
		t.Errorf("got %+v, want %.2f%%", u.Percentages, want)
	}
	f.wantCoverage(lan, period{0, 47 * 60}, period{72 * 60, last * 60})
}

func TestUptimeWindows(t *testing.T) {
	f := newFixture(t)
	const dayOf = 24 * 60
	// Online for days 0 to 5, of which the last answer counts for 5 minutes, and then offline. Written directly, as so many scans would take long
	f.scan(0, lan, see(macA, "192.168.1.10"))
	for _, sql := range []string{
		"UPDATE presence SET online_until = online_from + interval '5 days' - interval '5 minutes'",
		"UPDATE coverage SET covered_until = covered_from + interval '10 days'",
	} {
		if _, err := f.pool.Exec(t.Context(), sql); err != nil {
			t.Fatal(err)
		}
	}
	timeline := fmt.Sprintf("online 0-%d, offline %d-%d", 5*dayOf, 5*dayOf, 10*dayOf)
	f.wantUptime(10*dayOf, macA, 1, 0, timeline)
	f.wantUptime(10*dayOf, macA, 7, 200.0/7, timeline)
	f.wantUptime(10*dayOf, macA, 30, 50, timeline)
	f.wantUptime(93*dayOf, macA, 1, -1, fmt.Sprintf("online %d-%d, offline %d-%d", 3*dayOf, 5*dayOf, 5*dayOf, 10*dayOf))
}

func TestUptimeOfSeveralMACs(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"), see(macB, "192.168.1.11"))
	f.scan(5, lan, see(macA, "192.168.1.10"))
	f.scan(10, lan, see(macA, "192.168.1.10"))
	f.scan(15, lan)
	f.scan(20, lan, see(macB, "192.168.1.11"))
	f.scan(25, lan, see(macB, "192.168.1.11"))
	f.scan(30, lan)
	f.scan(35, lan)
	a, b := f.deviceOf(35, macA).ID, f.deviceOf(35, macB).ID
	if err := f.Merge(t.Context(), a, []int64{b}); err != nil {
		t.Fatal(err)
	}
	f.scan(40, lan)
	f.wantUptime(40, macA, 30, 100*25.0/40, "online 0-15, offline 15-20, online 20-30, offline 30-40")
}

func TestNoUptime(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan)
	if _, _, err := f.AddDevice(t.Context(), macA, "", ""); err != nil {
		t.Fatal(err)
	}
	f.scan(5, lan)
	f.wantUptime(5, macA, 30, -1, "") // never seen
}

// The coverage from before a restore says nothing about a device whose presence was deleted.
func TestUptimeAfterARestore(t *testing.T) {
	f := newFixture(t)
	f.scan(0, lan, see(macA, "192.168.1.10"))
	f.scan(5, lan, see(macA, "192.168.1.10"))
	b := f.backup()
	if err := f.DeleteDevice(t.Context(), f.deviceOf(5, macA).ID); err != nil {
		t.Fatal(err)
	}
	f.restore(b, at(6))
	f.wantUptime(6, macA, 30, -1, "")
	f.scan(10, lan, see(macA, "192.168.1.10"))
	f.scan(15, lan, see(macA, "192.168.1.10"))
	f.wantUptime(15, macA, 30, 100, "online 10-15")
}

// wantHours checks the last hours, as a letter for each: n for online, a for online for a part of it, f for offline and u for unknown.
func (f fixture) wantHours(minute int, mac, want string) {
	f.t.Helper()
	got := ""
	for _, status := range f.deviceOf(minute, mac).Hours {
		got += map[Status]string{Online: "n", Partial: "a", Offline: "f", Unknown: "u", Failed: "x"}[status]
	}
	if want = strings.Repeat("u", hoursShown-len(want)) + want; got != want {
		f.t.Errorf("minute %d: the hours of %s are %s, want %s", minute, mac, got, want)
	}
}

func TestHours(t *testing.T) {
	f := newFixture(t)
	for minute := 0; minute <= 300; minute += 5 {
		seen := []Sighting{see(macB, "192.168.1.11")}
		if minute <= 30 || minute == 190 { // the second time for only one scan
			seen = append(seen, see(macA, "192.168.1.10"))
		}
		f.scan(minute, lan, seen...)
	}
	f.wantHours(300, macA, "affaf")
	f.wantHours(300, macB, "nnnnn")
	// The current hour isn't over
	f.wantHours(299, macA, "affa")
	f.wantHours(359, macA, "affaf")
	if got := f.deviceOf(359, macA).HoursUntil; !got.Equal(at(300)) {
		t.Errorf("the hours end at %s, want %s", got, at(300))
	}
	// Nothing is known of the time since the scanner stopped. Its last scan was in the hour that begins then
	f.wantHours(300+120, macA, "affaffu")
	f.wantHours(300+120, macB, "nnnnnnu")
	f.wantHours(300+48*60, macB, "")

	// A device's hours are those of all its MACs
	if err := f.Merge(t.Context(), f.deviceOf(300, macA).ID, []int64{f.deviceOf(300, macB).ID}); err != nil {
		t.Fatal(err)
	}
	f.wantHours(300, macA, "nnnnn")

	if _, _, err := f.AddDevice(t.Context(), "00:00:00:00:00:77", "", ""); err != nil {
		t.Fatal(err)
	}
	f.wantHours(300, "00:00:00:00:00:77", "") // never seen
}

func (f fixture) fail(minute int, targets ...string) {
	f.t.Helper()
	if err := f.Fail(f.t.Context(), targets, at(minute), rules); err != nil {
		f.t.Fatal(err)
	}
}

// wantFailures checks the failures of the last 90 days, as "10-20, 30-30" in minutes.
func (f fixture) wantFailures(minute int, mac, want string) {
	f.t.Helper()
	u, err := f.Uptime(f.t.Context(), f.deviceOf(minute, mac).ID, at(minute), rules)
	if err != nil {
		f.t.Fatal(err)
	}
	got := []string{}
	for _, one := range u.Failures {
		got = append(got, fmt.Sprintf("%.0f-%.0f", one.From.Sub(start).Minutes(), one.Until.Sub(start).Minutes()))
	}
	if got := strings.Join(got, ", "); got != want {
		f.t.Errorf("minute %d: the failures of %s are %q, want %q", minute, mac, got, want)
	}
}

// Failed scans are told apart from none at all, which is what a stopped app leaves.
func TestFailuresAreNotGaps(t *testing.T) {
	f := newFixture(t)
	f.fail(0, lan) // before the device was ever seen
	f.scan(60, lan, see(macA, "192.168.1.10"))
	f.scan(60, other, see(macB, "192.168.5.2"))
	f.scan(65, lan, see(macA, "192.168.1.10"))
	f.fail(68, lan) // only once, which hides nothing
	f.scan(70, lan, see(macA, "192.168.1.10"))
	for minute := 125; minute <= 175; minute += 5 {
		f.fail(minute, lan)
	}
	f.wantFailures(177, macA, "68-68, 125-177") // it still fails
	f.fail(310, lan)                            // one scan after the app was stopped, as with each of a slow schedule
	f.wantFailures(420, macA, "68-68, 125-175, 310-310")
	f.wantHours(420, macA, "nxuuxu")
	f.wantUptime(420, macA, 30, 100, "online 60-70") // they count for nothing
	f.wantFailures(420, macB, "")
	f.wantHours(420, macB, "nuuuuu")

	// Without the subnets of an interface, or without any interface
	f.fail(430, "eth9")
	f.wantHours(480, macA, "nxuuxuu")
	f.fail(430, strings.Split(lan, ":")[0])
	f.wantHours(480, macA, "nxuuxux")
	f.fail(490, EveryTarget)
	f.wantHours(540, macA, "nxuuxuxx")

	if err := f.Prune(t.Context(), at(400)); err != nil {
		t.Fatal(err)
	}
	f.wantFailures(540, macA, "430-430, 490-490")
}

func TestPartsOfAnHour(t *testing.T) {
	period := func(from, until time.Duration) Period { return Period{From: start.Add(from), Until: start.Add(until)} }
	const m = time.Minute
	always := []Period{period(0, 60*m)}
	for name, test := range map[string]struct {
		scanned, online []Period
		want            Status
	}{
		"always online":         {always, always, Online},
		"a gap":                 {always, []Period{period(0, 20*m), period(40*m, 60*m)}, Partial},
		"one scan":              {always, []Period{period(30*m, 30*m)}, Partial},
		"a gap of seconds":      {always, []Period{period(30*time.Second, 60*m)}, Online},
		"two MACs take turns":   {always, []Period{period(30*m, 60*m), period(0, 35*m)}, Online},
		"one within another":    {always, []Period{period(0, 60*m), period(10*m, 20*m)}, Online},
		"a gap between scans":   {[]Period{period(0, 20*m), period(40*m, 60*m)}, []Period{period(0, 20*m), period(40*m, 60*m)}, Online},
		"never online":          {always, nil, Offline},
		"never scanned":         {nil, nil, Unknown},
		"only the hour before":  {[]Period{period(-60*m, -m)}, nil, Unknown},
		"the end of the period": {[]Period{period(-60*m, 90*m)}, []Period{period(-60*m, 50*m)}, Partial},
	} {
		hours := []Status{Unknown}
		fillHours(hours, slices.Clone(test.scanned), slices.Clone(test.online), nil, start)
		if hours[0] != test.want {
			t.Errorf("%s: got %s, want %s", name, hours[0], test.want)
		}
	}
}

func TestWholeHour(t *testing.T) {
	india := time.FixedZone("IST", 5*3600+1800)
	if got, want := wholeHour(time.Date(2026, 1, 2, 5, 3, 4, 5, india)), time.Date(2026, 1, 2, 5, 0, 0, 0, india); !got.Equal(want) {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestPrune(t *testing.T) {
	f := newFixture(t)
	for minute := 0; minute <= 60; minute += 5 {
		seen := []Sighting{see(macB, "192.168.1.11")}
		if minute <= 10 || minute >= 50 {
			seen = append(seen, see(macA, "192.168.1.10"))
		}
		f.scan(minute, lan, seen...)
	}
	f.scan(0, other)
	if err := f.Prune(t.Context(), at(20)); err != nil {
		t.Fatal(err)
	}
	f.wantPresence(macA, period{50, -1})
	f.wantPresence(macB, period{0, -1}) // still open
	f.wantCoverage(lan, period{20, 60})
	f.wantCoverage(other)
	f.wantUptime(60, macA, 30, 25, "offline 20-50, online 50-60")
	f.wantUptime(60, macB, 30, 100, "online 20-60")
	f.scan(65, lan) // goes on in the same period
	f.wantCoverage(lan, period{20, 65})
}

// A target that is no longer scanned neither hides that a device is offline nor makes it unknown.
func TestStatusWithAnUnscannedTarget(t *testing.T) {
	f := newFixture(t)
	f.scan(0, other, see(macB, "192.168.5.2"))
	f.scan(0, lan, see(macA, "192.168.1.10"))
	if err := f.Merge(t.Context(), f.deviceOf(0, macA).ID, []int64{f.deviceOf(0, macB).ID}); err != nil {
		t.Fatal(err)
	}
	f.known(macA)
	for minute := 2; minute <= 30; minute += 2 {
		f.scan(minute, lan)
	}
	f.want(30, macA, Offline)
	f.wantAlerts(30, 0, macA+" 192.168.1.10 false 0")
	f.want(30+int(2*day/time.Minute), macA, Unknown)
}

// Multiplied before it is divided, some lengths would give a little less, which the interface shows as not always online.
func TestAlwaysOnlineIsExactly100(t *testing.T) {
	for i := range 10_000 {
		length := time.Duration(i+1) * 1_234_567 * time.Microsecond
		if got := percentOnline([]Period{{Online, start, start.Add(length)}}, start); *got != 100 {
			t.Fatalf("%v online gave %v", length, *got)
		}
	}
}
