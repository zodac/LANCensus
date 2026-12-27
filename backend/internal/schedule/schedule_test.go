package schedule

import (
	"testing"
	"time"
	_ "time/tzdata"
)

func parse(t *testing.T, text string) Schedule {
	t.Helper()
	s, err := Parse(text)
	if err != nil {
		t.Fatalf("%q: %v", text, err)
	}
	return s
}

func at(t *testing.T, text string) time.Time {
	t.Helper()
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := time.ParseInLocation("2006-01-02 15:04", text, london)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func TestString(t *testing.T) {
	for text, want := range map[string]string{
		"30s": "30s", "90s": "90s", "120s": "2m", "5m": "5m", "60m": "1h", "1d": "24h", "@hourly": "@hourly", "*/15 * * * *": "*/15 * * * *",
	} {
		if got := parse(t, text).String(); got != want {
			t.Errorf("%q: got %q, want %q", text, got, want)
		}
	}
}

func TestNext(t *testing.T) {
	for _, test := range []struct{ schedule, now, want string }{
		{"2m", "2026-01-05 10:07", "2026-01-05 10:09"},
		{"24h", "2026-01-05 10:07", "2026-01-06 10:07"},
		{"@hourly", "2026-01-05 10:07", "2026-01-05 11:00"},
		{"@hourly", "2026-01-05 11:00", "2026-01-05 12:00"},
		{"*/15 * * * *", "2026-01-05 10:07", "2026-01-05 10:15"},
		{"0 9-17 * * MON-FRI", "2026-01-09 17:30", "2026-01-12 09:00"}, // over a weekend
		{"0 3 * * *", "2026-07-05 10:00", "2026-07-06 03:00"},          // local time, in summer too
	} {
		if got, want := parse(t, test.schedule).Next(at(t, test.now)), at(t, test.want); !got.Equal(want) {
			t.Errorf("%s after %s: got %s, want %s", test.schedule, test.now, got, want)
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, text := range []string{
		"", "0s", "25h", "2d", "120", "-1m", "1.5h", "hourly", "@every 5m", "* * * *", "* * * * * *", "60 * * * *", "0 0 30 2 *",
		"TZ=", "TZ=UTC 0 * * * *", "CRON_TZ=UTC 0 * * * *",
	} {
		if _, err := Parse(text); err == nil {
			t.Errorf("%q was accepted", text)
		}
	}
}

func TestInterval(t *testing.T) {
	for _, test := range []struct {
		schedule, now string
		want          time.Duration
	}{
		{"2m", "2026-01-05 10:00", 2 * time.Minute},
		{"*/15 * * * *", "2026-01-05 10:07", 15 * time.Minute},
		{"@daily", "2026-01-05 10:00", 24 * time.Hour},
		{"0 9-17 * * *", "2026-01-05 17:30", time.Hour}, // not the night
		{"0 9-17 * * *", "2026-01-05 16:30", time.Hour}, // the night is the first gap
	} {
		if got := parse(t, test.schedule).Interval(at(t, test.now)); got != test.want {
			t.Errorf("%s at %s: got %s, want %s", test.schedule, test.now, got, test.want)
		}
	}
}

func TestGrace(t *testing.T) {
	const round = 4 * time.Second
	for _, test := range []struct {
		schedule, now string
		missed        int
		want          time.Duration
	}{
		{"2m", "2026-01-05 10:00", 3, 3*124*time.Second + 62*time.Second + slack},
		{"@hourly", "2026-01-05 10:00", 3, 3*time.Hour + 4*round + slack},
		{"@hourly", "2026-01-05 10:59", 3, 3*time.Hour + 59*time.Minute + 4*round + slack},
		// The night isn't a gap: 09:00 today, and then 17:00, 16:00 and 15:00 yesterday
		{"0 9-17 * * *", "2026-01-06 09:00", 3, 18*time.Hour + 4*round + slack},
		{"@yearly", "2026-01-05 10:00", 1000, lastLookBack + 1001*round + slack},
	} {
		if got := parse(t, test.schedule).Grace(at(t, test.now), test.missed, round); got != test.want {
			t.Errorf("%s at %s: got %s, want %s", test.schedule, test.now, got, test.want)
		}
	}
}
