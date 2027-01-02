package config

import (
	"net/url"
	"regexp"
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

// AppriseForm is what is wrong with an address that ValidAppriseAddress refuses. It never repeats the address, which can hold a password.
const AppriseForm = "must look like https://apprise.example.com:8000/notify/key"

// apprisePath is that of Apprise's own notify address, below any path that a reverse proxy gives it. A character that would have to be encoded isn't
// in any key, and could hide another path.
var apprisePath = regexp.MustCompile(`^(/[\w.~-]+)*/notify/[\w-]{1,128}/?$`)

// ValidAppriseAddress tells whether a text can be the address of an Apprise server. Whoever may change it could otherwise make this machine send
// requests to its other services, some of which only it can reach.
func ValidAppriseAddress(text string) bool {
	parsed, err := url.Parse(text)
	if err != nil || !ValidAddress(text) || parsed.Hostname() == "" || strings.ContainsAny(text, "?#") {
		return false
	}
	path := parsed.EscapedPath()
	// A server can take these for the directory itself, and the one above it
	above := slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool { return part == "." || part == ".." })
	return apprisePath.MatchString(path) && !above
}

func (r *reader) appriseAddress() string {
	address := r.secret("APPRISE_URL")
	if address != "" && !ValidAppriseAddress(address) {
		r.problemf("APPRISE_URL", AppriseForm)
		return ""
	}
	return address
}

func (r *reader) notifications() Notifications {
	return Notifications{
		URL:          r.appriseAddress(),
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
