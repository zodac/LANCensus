package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/database"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/testdb"
)

// The environment only fills a new instance.
func TestSeed(t *testing.T) {
	pool := testdb.Empty(t)
	if err := database.Migrate(t.Context(), pool); err != nil {
		t.Fatal(err)
	}
	devices := store.New(pool)
	first := config.Config{
		Owners: []string{"Zoe"}, ScanInterval: schedule.Every(time.Minute),
		Notifications: config.Notifications{URL: "http://first", Events: []config.Event{}, OfflineHours: 1},
	}
	second := first
	second.Owners, second.ScanInterval, second.Notifications.URL = []string{"Sam"}, schedule.Every(time.Hour), "http://second"
	for i, settings := range []config.Config{first, second} {
		seeded, interval, err := seed(t.Context(), devices, settings)
		if err != nil || seeded != (i == 0) || interval != first.ScanInterval {
			t.Errorf("start %d: seeded %t, interval %s, error %v", i+1, seeded, interval, err)
		}
	}
	owners, err := devices.Labels(t.Context(), store.Owner)
	if err != nil || len(owners) != 1 || owners[0].Name != "Zoe" {
		t.Errorf("got the owners %v, error %v", owners, err)
	}
	if used, err := devices.Notifications(t.Context()); err != nil || used.URL != "http://first" {
		t.Errorf("got the address %q, error %v", used.URL, err)
	}
}

func TestNotificationFields(t *testing.T) {
	events := []config.Event{config.EventNew}
	for _, test := range []struct {
		used config.Notifications
		want string
	}{
		{config.Notifications{Tag: "home", Events: events, OfflineHours: 24}, "[enabled false]"},
		{config.Notifications{URL: "https://a.example/notify/b", OfflineHours: 24}, "[enabled true url https://a.example/notify/b offlineHours 24]"},
		{
			config.Notifications{URL: "https://me:secret@a.example/notify/b", Tag: "home", Events: events, OfflineHours: 2},
			"[enabled true url https://me:xxxxx@a.example/notify/b tag home events [new] offlineHours 2]",
		},
	} {
		if got := fmt.Sprint(notificationFields(test.used)); got != test.want {
			t.Errorf("got %s, want %s", got, test.want)
		}
	}
}
