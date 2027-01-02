package web

import (
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"

	"github.com/zodac/LANCensus/internal/store"
)

// wakeDevice wakes every MAC of a device, each on the interface that last saw it. One that was never seen is tried on all.
func (a *API) wakeDevice(r *http.Request, id int64) (int, any, error) {
	device, err := a.device(r, id)
	if err != nil {
		return 0, nil, err
	}
	sent, failure := false, "no interface is being scanned"
	for _, one := range device.MACs {
		mac, err := net.ParseMAC(one.MAC)
		if err != nil {
			return 0, nil, err
		}
		for _, name := range a.interfacesOf(one) {
			if err = a.Wake(name, mac); err != nil {
				failure = err.Error()
				slog.Warn("A Wake-on-LAN packet couldn't be sent", "interface", name, "mac", strings.ToUpper(one.MAC), "error", err)
			} else {
				sent = true
			}
		}
	}
	if !sent {
		return 0, nil, problem{statusOtherFailed, "the packet couldn't be sent: " + failure}
	}
	logAction(r, "Sent a Wake-on-LAN packet", "id", id, "name", device.Name, "macs", macsOf(device))
	return http.StatusNoContent, nil, nil
}

func (a *API) interfacesOf(m store.MAC) []string {
	var last *store.Address
	for i := range m.Addresses {
		if last == nil || m.Addresses[i].LastSeen.After(last.LastSeen) {
			last = &m.Addresses[i]
		}
	}
	names := []string{}
	seen := map[string]bool{}
	for _, t := range a.Scans.State().Targets {
		if last != nil && t.Target == last.Target {
			return []string{t.Interface}
		}
		if !seen[t.Interface] {
			seen[t.Interface] = true
			names = append(names, t.Interface)
		}
	}
	return names
}

var (
	errPortRange = problem{http.StatusBadRequest, "choose ports from 1 to 65535, the lower one first"}
	errNotSaved  = errors.New("the result of a port scan couldn't be saved")
)

// scanTarget is a device whose ports may be scanned, and where it is.
type scanTarget struct {
	device store.Device
	ip     netip.Addr
}

// portTarget returns a device whose ports may be scanned, and where. If they may not, it still returns the device.
func (a *API) portTarget(r *http.Request, id int64) (scanTarget, error) {
	device, err := a.device(r, id)
	if err != nil {
		return scanTarget{}, err
	}
	if device.IP == "" {
		return scanTarget{device: device}, problem{http.StatusConflict, "this device has never been seen, so its address isn't known"}
	}
	ip, err := netip.ParseAddr(device.IP)
	if err != nil {
		return scanTarget{device: device}, err
	}
	// A restored backup can give a device any address, also one of a machine that isn't on the network
	if !a.Scans.State().Covers(ip) {
		return scanTarget{device: device}, problem{http.StatusConflict, "this device's address isn't in a network that is being scanned"}
	}
	return scanTarget{device: device, ip: ip}, nil
}
