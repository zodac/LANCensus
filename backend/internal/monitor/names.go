package monitor

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/mdns"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	dnsTimeout  = 3 * time.Second
	mdnsTimeout = 2 * time.Second
	nameEvery   = 24 * time.Hour
)

// nameless returns the online MACs without a DNS name, at the first scan and then once a day, as they may have a name by then. It leaves out
// those that moved, which are looked up anyway.
func (m *Monitor) nameless(ctx context.Context, moved []store.Sighting) []store.Sighting {
	now := time.Now()
	if now.Sub(m.named) < nameEvery {
		return nil
	}
	var nameless []store.Sighting
	err := m.limited(ctx, func(ctx context.Context) (err error) {
		nameless, err = m.store.Nameless(ctx)
		return err
	})
	m.failures.report("Couldn't find the devices without a DNS name", err)
	if err != nil {
		return nil
	}
	m.named = now
	return slices.DeleteFunc(nameless, func(one store.Sighting) bool {
		return slices.ContainsFunc(moved, func(s store.Sighting) bool { return s.MAC == one.MAC })
	})
}

// lookUp asks for the name of each sighting's address, and stores those it finds. It passes each MAC and its name, or nothing, to done as soon
// as that is known, from several goroutines, and returns the names by MAC.
func (m *Monitor) lookUp(ctx context.Context, sightings []store.Sighting, done func(mac, name string)) map[string]string {
	names := make([]string, len(sightings))
	var group sync.WaitGroup
	for i, one := range sightings {
		m.lookups <- struct{}{}
		group.Go(func() {
			defer func() { <-m.lookups }()
			names[i] = m.options.Lookup(ctx, one.IP).Host()
			done(one.MAC, names[i])
			if names[i] == "" {
				return
			}
			if err := m.limited(ctx, func(ctx context.Context) error { return m.store.SetDNSName(ctx, one.MAC, names[i]) }); err != nil {
				slog.Error("Couldn't store a device's DNS name", "error", err)
			}
		})
	}
	group.Wait()
	found := map[string]string{}
	for i, one := range sightings {
		if names[i] != "" {
			found[one.MAC] = names[i]
		}
	}
	slog.Debug("Asked for names", "addresses", len(sightings), "found", len(found))
	return found
}

// followUp looks up the names of what moved and of the nameless, and logs each new device as soon as its own lookup ends. Then it calls
// finished, and sends one message about the new devices. It runs beside the scan loop, as names and Apprise can be slow.
func (m *Monitor) followUp(ctx context.Context, recorded store.Recorded, nameless []store.Sighting, from map[string]string, finished func()) {
	names := m.lookUp(ctx, slices.Concat(recorded.Moved, nameless), func(mac, name string) {
		if i := slices.IndexFunc(recorded.New, func(s store.Sighting) bool { return s.MAC == mac }); i >= 0 {
			one := recorded.New[i]
			slog.Info("Found a new device", "ip", one.IP, "mac", strings.ToUpper(mac), "vendor", one.Vendor,
				"randomisedMac", store.IsRandomised(mac), "name", name, "interface", from[mac])
		}
	})
	finished()
	if len(recorded.New) == 0 || ctx.Err() != nil {
		return
	}

	items := []notify.Item{}
	for _, one := range recorded.New {
		details := []notify.Detail{
			{Label: "IP", Value: one.IP.String()},
			macDetail(one.MAC, one.Device),
			{Label: "Vendor", Value: cmp.Or(one.Vendor, "unknown")},
			{Label: "Interface", Value: from[one.MAC]},
		}
		if store.IsRandomised(one.MAC) {
			details = append(details, notify.Detail{Label: "MAC type", Value: "Randomised"})
		}
		items = append(items, notify.Item{Name: called(names[one.MAC], one.MAC), Details: details})
	}
	message := notify.Message{Kind: notify.Info, Title: "New device: " + items[0].Name, Items: items, Path: devicePath(recorded.New[0].Device)}
	if len(items) > 1 {
		message.Title, message.Path = fmt.Sprintf("%d new devices", len(items)), ""
	}
	m.options.Notifier.Notify(ctx, config.EventNew, message)
}

// DNSOrMDNSName asks DNS for the name of an address, and if that has none, the device itself by mDNS.
func DNSOrMDNSName(ctx context.Context, ip netip.Addr) untrusted.Text {
	if name := DNSName(ctx, ip); name.Host() != "" {
		return name
	}
	ctx, cancel := context.WithTimeout(ctx, mdnsTimeout)
	defer cancel()
	name, err := mdns.Lookup(ctx, ip)
	if err != nil {
		slog.Debug("Couldn't ask a device for its name", "ip", ip, "error", err)
	}
	return name
}

// DNSName asks DNS for the name of an address.
func DNSName(ctx context.Context, ip netip.Addr) untrusted.Text {
	ctx, cancel := context.WithTimeout(ctx, dnsTimeout)
	defer cancel()
	names, err := net.DefaultResolver.LookupAddr(ctx, ip.String())
	if failure, ok := errors.AsType[*net.DNSError](err); err != nil && (!ok || !failure.IsNotFound) { // most addresses just have no name
		slog.Debug("DNS didn't answer", "ip", ip, "error", err)
	}
	if err != nil || len(names) == 0 {
		return untrusted.Text{}
	}
	return untrusted.New(strings.TrimSuffix(names[0], "."))
}
