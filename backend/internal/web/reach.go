package web

import (
	"encoding/json"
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
		return 0, nil, problem{http.StatusBadGateway, "the packet couldn't be sent: " + failure}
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

// scanPorts answers with a line of JSON for each open port as it is found, then one that says it finished. Closing the request
// stops it.
func (a *API) scanPorts(w http.ResponseWriter, r *http.Request) {
	ip, first, last, err := a.portsToScan(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // or nginx holds the lines back
	controller, encoder := http.NewResponseController(w), json.NewEncoder(w)
	send := func(line any) {
		if err := errors.Join(encoder.Encode(line), controller.Flush()); err != nil {
			slog.Debug("A port scan's answer wasn't sent", "error", err)
		}
	}
	w.WriteHeader(http.StatusOK)
	_ = controller.Flush()
	if err := a.Ports.Scan(r.Context(), ip, first, last, func(port uint16) { send(map[string]uint16{"port": port}) }); err == nil {
		send(map[string]bool{"done": true})
	}
}

// portsToScan checks a request for a port scan, and logs one that may go on.
func (a *API) portsToScan(r *http.Request) (ip netip.Addr, first, last uint16, err error) {
	id, err := pathID(r)
	if err != nil {
		return ip, 0, 0, err
	}
	var body struct {
		From uint16 `json:"from"`
		To   uint16 `json:"to"`
	}
	if err = readJSON(r, &body); err != nil {
		return ip, 0, 0, err
	}
	if body.From == 0 || body.To < body.From {
		return ip, 0, 0, problem{http.StatusBadRequest, "choose ports from 1 to 65535, the lower one first"}
	}
	device, err := a.device(r, id)
	if err != nil {
		return ip, 0, 0, err
	}
	if device.IP == "" {
		return ip, 0, 0, problem{http.StatusConflict, "this device has never been seen, so its address isn't known"}
	}
	if ip, err = netip.ParseAddr(device.IP); err != nil {
		return ip, 0, 0, err
	}
	// A restored backup can give a device any address, also one of a machine that isn't on the network
	if !a.Scans.State().Covers(ip) {
		return ip, 0, 0, problem{http.StatusConflict, "this device's address isn't in a network that is being scanned"}
	}
	logAction(r, "Starting a port scan", "id", id, "name", device.Name, "ip", ip, "from", body.From, "to", body.To)
	return ip, body.From, body.To, nil
}
