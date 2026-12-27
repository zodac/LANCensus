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
	namesAtOnce = 8
	nameEvery   = 24 * time.Hour
)

// retryNames looks up the online MACs without a DNS name again, at the first scan and then once a day, as they may have a name by then.
// It leaves out those that moved, which followUp looks up. The lookups run beside the scan loop.
func (m *Monitor) retryNames(ctx context.Context, moved []store.Sighting) {
	now := time.Now()
	if now.Sub(m.named) < nameEvery {
		return
	}
	var nameless []store.Sighting
	err := m.limited(ctx, func(ctx context.Context) (err error) {
		nameless, err = m.store.Nameless(ctx)
		return err
	})
	m.failures.report("Couldn't find the devices without a DNS name", err)
	if err != nil {
		return
	}
	m.named = now
	nameless = slices.DeleteFunc(nameless, func(one store.Sighting) bool {
		return slices.ContainsFunc(moved, func(s store.Sighting) bool { return s.MAC == one.MAC })
	})
	if len(nameless) > 0 {
		m.group.Go(func() { m.lookUp(ctx, nameless) })
	}
}

// lookUp asks for the name of each sighting's address, stores those it finds, and returns them all in the same order.
func (m *Monitor) lookUp(ctx context.Context, sightings []store.Sighting) []string {
	names := make([]string, len(sightings))
	limit := make(chan struct{}, namesAtOnce)
	var group sync.WaitGroup
	for i, one := range sightings {
		limit <- struct{}{}
		group.Go(func() {
			defer func() { <-limit }()
			names[i] = m.options.Lookup(ctx, one.IP).Host()
			if names[i] == "" {
				return
			}
			if err := m.limited(ctx, func(ctx context.Context) error { return m.store.SetDNSName(ctx, one.MAC, names[i]) }); err != nil {
				slog.Error("Couldn't store a device's DNS name", "error", err)
			}
		})
	}
	group.Wait()
	found := len(slices.DeleteFunc(slices.Clone(names), func(name string) bool { return name == "" }))
	slog.Debug("Asked for names", "addresses", len(sightings), "found", found)
	return names
}

// followUp looks up names, then announces the new devices. It runs beside the scan loop, as names and Apprise can be slow.
func (m *Monitor) followUp(ctx context.Context, recorded store.Recorded, from map[string]string) {
	names := m.lookUp(ctx, recorded.Moved)
	if len(recorded.New) == 0 || ctx.Err() != nil {
		return
	}

	items := []notify.Item{}
	for _, one := range recorded.New {
		name := ""
		if i := slices.IndexFunc(recorded.Moved, func(s store.Sighting) bool { return s.MAC == one.MAC }); i >= 0 {
			name = names[i]
		}
		slog.Info("Found a new device", "ip", one.IP, "mac", strings.ToUpper(one.MAC), "vendor", one.Vendor, "name", name, "interface", from[one.MAC])
		items = append(items, notify.Item{Name: called(name, one.MAC), Details: []notify.Detail{
			{Label: "IP", Value: one.IP.String()},
			macDetail(one.MAC, one.Device),
			{Label: "Vendor", Value: cmp.Or(one.Vendor, "unknown")},
			{Label: "Interface", Value: from[one.MAC]},
		}})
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
