package web

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"time"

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

// portRequest is a request for a port scan that may go on.
type portRequest struct {
	device   store.Device
	ip       netip.Addr
	from, to uint16
}

// scanPorts answers with a line of JSON for each open port as it is found, and now and then one with how many ports were
// checked. The last one says that it finished, and whether the result was saved. Closing the request stops it, and then
// nothing is.
func (a *API) scanPorts(w http.ResponseWriter, r *http.Request) {
	wanted, err := a.portsToScan(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	if err = a.portJobs.take(nil); err != nil {
		writeError(w, r, err)
		return
	}
	logPortScan(r, wanted)
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no") // or nginx holds the lines back
	controller, encoder := http.NewResponseController(w), json.NewEncoder(w)
	send := func(line any) {
		if failure := errors.Join(encoder.Encode(line), controller.Flush()); failure != nil {
			slog.Debug("A port scan's answer wasn't sent", "error", failure)
		}
	}
	w.WriteHeader(http.StatusOK)
	_ = controller.Flush()
	_, saved, err := a.scanAndSave(r.Context(), wanted, func(port uint16) {
		send(map[string]uint16{"port": port})
	}, func(ports int) {
		send(map[string]int{"checked": ports})
	})
	a.portJobs.release() // before the last line, as the app then starts with the next device
	if err != nil {
		return
	}
	send(map[string]bool{"done": true, "saved": saved})
}

// scanAndSave scans the ports of a device. It returns those that are open, and whether they were saved. The error is errNotSaved if they should have
// been, and otherwise means that the scan was stopped.
func (a *API) scanAndSave(ctx context.Context, wanted portRequest, found func(port uint16), checked func(ports int)) ([]uint16, bool, error) {
	open := []uint16{}
	if err := a.Ports.Scan(ctx, wanted.ip, wanted.from, wanted.to, func(port uint16) {
		open = append(open, port)
		found(port)
	}, checked); err != nil {
		return open, false, err
	}
	// Nothing answers at the address of a device that is away, or another device does by now
	if wanted.device.Status != store.Online {
		return open, false, nil
	}
	scan := store.PortScan{At: time.Now(), From: wanted.from, To: wanted.to, Open: open}
	if err := a.Store.SavePortScan(ctx, wanted.device.ID, scan); err != nil {
		slog.Error("The result of a port scan couldn't be saved", "id", wanted.device.ID, "error", err)
		return open, false, errNotSaved
	}
	return open, true, nil
}

// portsToScan checks a request for a port scan.
func (a *API) portsToScan(r *http.Request) (portRequest, error) {
	id, err := pathID(r)
	if err != nil {
		return portRequest{}, err
	}
	var body struct {
		From uint16 `json:"from"`
		To   uint16 `json:"to"`
	}
	if err = readJSON(r, &body); err != nil {
		return portRequest{}, err
	}
	if body.From == 0 || body.To < body.From {
		return portRequest{}, errPortRange
	}
	wanted, err := a.portTarget(r, id)
	if err != nil {
		return portRequest{}, err
	}
	wanted.from, wanted.to = body.From, body.To
	return wanted, nil
}

func logPortScan(r *http.Request, scan portRequest) {
	logAction(r, "Starting a port scan", "id", scan.device.ID, "name", scan.device.Name, "ip", scan.ip, "from", scan.from, "to", scan.to)
}

// portTarget returns a device whose ports may be scanned, and where. If they may not, it still returns the device.
func (a *API) portTarget(r *http.Request, id int64) (portRequest, error) {
	device, err := a.device(r, id)
	if err != nil {
		return portRequest{}, err
	}
	if device.IP == "" {
		return portRequest{device: device}, problem{http.StatusConflict, "this device has never been seen, so its address isn't known"}
	}
	ip, err := netip.ParseAddr(device.IP)
	if err != nil {
		return portRequest{device: device}, err
	}
	// A restored backup can give a device any address, also one of a machine that isn't on the network
	if !a.Scans.State().Covers(ip) {
		return portRequest{device: device}, problem{http.StatusConflict, "this device's address isn't in a network that is being scanned"}
	}
	return portRequest{device: device, ip: ip}, nil
}
