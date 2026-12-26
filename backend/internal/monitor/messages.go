package monitor

import (
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"

	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/store"
)

const timeFormat = "2 January 2006 at 15:04"

type eventMessage struct {
	event   config.Event
	message notify.Message
}

// called returns a device's name, or its MAC if it has none.
func called(name, mac string) string {
	if name == "" {
		return strings.ToUpper(mac)
	}
	return name
}

func devicePath(id int64) string { return "/devices/" + strconv.FormatInt(id, 10) }

// macDetail names a device's MAC, which links to the device's page.
func macDetail(mac string, device int64) notify.Detail {
	return notify.Detail{Label: "MAC", Value: strings.ToUpper(mac), Path: devicePath(device)}
}

// alertMessages tells which devices are offline in one message, and which returned in another.
func alertMessages(alerts []store.Alert, hours int) []eventMessage {
	offline := notify.Message{Kind: notify.Warning, Text: fmt.Sprintf("Not seen for at least %d hours.", hours)}
	if hours == 1 {
		offline.Text = "Not seen for at least an hour."
	}
	returned := notify.Message{Kind: notify.Success}
	for _, one := range alerts {
		to, state := &offline, "is offline"
		details := []notify.Detail{{Label: "IP", Value: one.IP}, macDetail(one.MAC, one.Device)}
		if one.Online {
			to, state = &returned, "is back online"
		} else {
			details = append(details, notify.Detail{Label: "Last seen", Value: one.LastSeen.Local().Format(timeFormat)})
		}
		slog.Info("A device "+state, "name", one.Name, "ip", one.IP, "mac", strings.ToUpper(one.MAC), "lastSeen", one.LastSeen)
		to.Items = append(to.Items, notify.Item{Name: called(one.Name, one.MAC), Details: details})
		to.Title, to.Path = called(one.Name, one.MAC)+" "+state, devicePath(one.Device)
	}
	messages := []eventMessage{}
	if count := len(offline.Items); count > 0 {
		if count > 1 {
			offline.Title, offline.Path = fmt.Sprintf("%d devices are offline", count), ""
		}
		messages = append(messages, eventMessage{config.EventOffline, offline})
	}
	if count := len(returned.Items); count > 0 {
		if count > 1 {
			returned.Title, returned.Path = fmt.Sprintf("%d devices are back online", count), ""
		}
		messages = append(messages, eventMessage{config.EventReturned, returned})
	}
	return messages
}

// readdressedMessages tells which MACs that were in the list already have another address.
func readdressedMessages(changes []store.Readdressed) []eventMessage {
	message := notify.Message{Kind: notify.Info}
	for _, one := range changes {
		name := called(one.Name, one.MAC)
		slog.Info("A device has another IP address", "name", one.Name, "mac", strings.ToUpper(one.MAC), "ip", one.IP, "before", one.Before)
		if one.Muted {
			continue
		}
		message.Title, message.Path = name+" has a new IP address", devicePath(one.Device)
		message.Items = append(message.Items, notify.Item{Name: name, Details: []notify.Detail{
			{Label: "New IP", Value: one.IP.String()}, {Label: "Old IP", Value: one.Before}, macDetail(one.MAC, one.Device),
		}})
	}
	switch len(message.Items) {
	case 0:
		return nil
	case 1:
	default:
		message.Title, message.Path = fmt.Sprintf("%d devices have a new IP address", len(message.Items)), ""
	}
	return []eventMessage{{config.EventAddress, message}}
}

// workingItem describes a target that works again, from its state while it failed.
func workingItem(s TargetState) notify.Item {
	item := notify.Item{Name: s.Target, Details: []notify.Detail{{Label: "Problem was", Value: s.Error}}}
	if s.FailingSince != nil {
		item.Details = append(item.Details, notify.Detail{Label: "Since", Value: s.FailingSince.Local().Format(timeFormat)})
	}
	return item
}

// findTarget returns a target's state, or nil if it wasn't scanned.
func findTarget(states []TargetState, target string) *TargetState {
	if i := slices.IndexFunc(states, func(s TargetState) bool { return s.Target == target }); i >= 0 {
		return &states[i]
	}
	return nil
}

// scanningMessages compares two rounds of scans, and tells which targets began to fail or work again.
func scanningMessages(before, now []TargetState) []eventMessage {
	failed := notify.Message{Kind: notify.Failure, Title: "Scanning fails", Text: "Devices there can't be watched until it works.", Path: "/settings"}
	works := notify.Message{Kind: notify.Success, Title: "Scanning works again", Path: "/settings"}
	allWork := true
	for _, s := range now {
		old := findTarget(before, s.Target)
		failedBefore := old != nil && old.Error != ""
		if s.Error != "" {
			allWork = false
		}
		switch {
		case s.Error != "" && !failedBefore:
			failed.Items = append(failed.Items, notify.Item{Name: s.Target, Details: []notify.Detail{{Label: "Problem", Value: s.Error}}})
		case s.Error == "" && failedBefore:
			works.Items = append(works.Items, workingItem(*old))
		}
	}
	// An interface without an address fails under its own name, and works under the name of its subnet
	for _, s := range before {
		if allWork && s.Error != "" && findTarget(now, s.Target) == nil {
			works.Items = append(works.Items, workingItem(s))
		}
	}
	messages := []eventMessage{}
	if len(failed.Items) > 0 {
		messages = append(messages, eventMessage{config.EventScanning, failed})
	}
	if len(works.Items) > 0 {
		messages = append(messages, eventMessage{config.EventScanning, works})
	}
	return messages
}
