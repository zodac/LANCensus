package config

import (
	"net/url"
	"slices"
	"strings"
)

// Event is something that a notification can be about.
type Event string

// The events.
const (
	EventNew      Event = "new"        // a device that was never seen before
	EventDeleted  Event = "deleted"    // somebody deleted a device
	EventOffline  Event = "offline"    // a known device has been offline for some hours
	EventReturned Event = "returned"   // a device is back, after a notification that it was offline
	EventScanning Event = "scanning"   // a network can't be scanned, or can be again
	EventAddress  Event = "ip-changed" // a MAC that is in the list already has another address
)

// Events are all of them, in the order of the Settings page.
var Events = []Event{EventNew, EventDeleted, EventOffline, EventReturned, EventScanning, EventAddress}

const (
	noEvents      = "none"
	defaultEvents = "new,deleted,offline,returned,scanning"

	// LongestOffline is the most hours that a device can be offline before the notification: a year.
	LongestOffline = 8760
)

// Notifications are where notifications go and what they are about. The settings hold those of a new instance.
type Notifications struct {
	URL          string // Apprise's notify address, which can hold a password. Empty: off
	Tag          string
	Events       []Event
	OfflineHours int
}

// Wants tells whether to send notifications about an event.
func (n Notifications) Wants(event Event) bool {
	return n.URL != "" && slices.Contains(n.Events, event)
}

// ValidAddress tells whether a text is a full web address.
func ValidAddress(text string) bool {
	parsed, err := url.Parse(text)
	return err == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https")
}

func (r *reader) notifications() Notifications {
	return Notifications{
		URL:          r.address("APPRISE_URL", r.secret("APPRISE_URL")),
		Tag:          r.text("APPRISE_TAG", ""),
		Events:       r.events("NOTIFY_EVENTS"),
		OfflineHours: r.number("NOTIFY_OFFLINE_HOURS", 24, LongestOffline),
	}
}

// events reads a list of events. An empty setting is the default, so there is a word for none.
func (r *reader) events(name string) []Event {
	events := []Event{}
	items := r.unique(name, r.list(name, defaultEvents))
	if len(items) == 1 && strings.EqualFold(items[0], noEvents) {
		return events
	}
	for _, item := range items {
		event := Event(strings.ToLower(item))
		if !slices.Contains(Events, event) {
			all := make([]string, len(Events))
			for i, e := range Events {
				all[i] = string(e)
			}
			r.problemf(name, "holds %q, and must be %s, or some of %s", item, noEvents, strings.Join(all, ", "))
			continue
		}
		events = append(events, event)
	}
	return events
}
