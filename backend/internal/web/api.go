package web

import (
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/monitor"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/portscan"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
)

const (
	largestBody   = 64 << 10
	largestBackup = 32 << 20
	testTimeout   = 35 * time.Second
	shortAnswer   = 1 << 10 // too little to be worth compressing
)

// Scans is the part of the monitor that the API needs.
type Scans interface {
	Rescan() bool
	State() monitor.State
	Rules() store.Rules
	Interval() schedule.Schedule
	SetInterval(interval schedule.Schedule)
}

// Notifier is the part of the notifications that the API needs.
type Notifier interface {
	Test(ctx context.Context, settings config.Notifications) error
	Deleted(item notify.Item)
}

// API answers the requests under /api.
type API struct {
	Version  string
	Newer    func() string // the version of a newer release, or nothing
	AppURL   string        // APP_URL
	Brand    Brand
	Icons    Icons
	Store    *store.Store
	Scans    Scans
	Ports    *portscan.Scanner
	Vendor   func(mac net.HardwareAddr) string
	Wake     func(interfaceName string, mac net.HardwareAddr) error
	Auth     *auth.Auth // nil: there is no sign-in, and everybody is an administrator
	Notifier Notifier
}

// problem is an error with its own status, whose text is for the user.
type problem struct {
	status int
	text   string
}

func (p problem) Error() string { return p.text }

// endpoint returns the status and content of an answer. Nil content sends none.
type endpoint func(r *http.Request) (int, any, error)

func (a *API) register(mux *routes) {
	for pattern, e := range map[string]endpoint{
		"GET /api/devices":             a.listDevices,
		"POST /api/devices":            a.addDevice,
		"GET /api/devices/{id}":        withID(a.getDevice),
		"PATCH /api/devices/{id}":      withID(a.editDevice),
		"DELETE /api/devices/{id}":     withID(a.deleteDevice),
		"POST /api/devices/{id}/merge": withID(a.mergeDevices),
		"POST /api/devices/{id}/split": withID(a.splitDevice),
		"POST /api/devices/{id}/wake":  withID(a.wakeDevice),

		"GET /api/categories": func(r *http.Request) (int, any, error) {
			categories, err := a.Store.Categories(r.Context())
			return http.StatusOK, categories, err
		},
		"POST /api/categories":        a.addCategory,
		"PATCH /api/categories/{id}":  withID(a.editCategory),
		"DELETE /api/categories/{id}": withID(a.deleteLabel("category")),

		"GET /api/owners":         a.listLabels(store.Owner),
		"POST /api/owners":        a.addLabel(store.Owner),
		"PATCH /api/owners/{id}":  withID(a.editLabel(store.Owner)),
		"DELETE /api/owners/{id}": withID(a.deleteLabel(store.Owner)),

		"GET /api/rooms":         a.listLabels(store.Room),
		"POST /api/rooms":        a.addLabel(store.Room),
		"PATCH /api/rooms/{id}":  withID(a.editLabel(store.Room)),
		"DELETE /api/rooms/{id}": withID(a.deleteLabel(store.Room)),

		"POST /api/restore": a.restore,

		"GET /api/status": a.status,
		"POST /api/scan":  a.scanNow,

		"PATCH /api/scanning": a.editScanning,

		"GET /api/notifications":       a.getNotifications,
		"PATCH /api/notifications":     a.editNotifications,
		"POST /api/notifications/test": a.testNotification,

		"GET /api/openapi.json": a.describe,
	} {
		mux.HandleFunc(pattern, func(w http.ResponseWriter, r *http.Request) {
			status, content, err := e(r)
			if err != nil {
				writeError(w, r, err)
				return
			}
			writeJSON(w, r, status, content)
		})
	}
	mux.HandleFunc("GET /api/backup", a.backup)
	mux.HandleFunc("POST /api/devices/{id}/port-scan", a.scanPorts)
}

// writeJSON compresses all but short answers, as the list of devices is long and repeats itself.
func writeJSON(w http.ResponseWriter, r *http.Request, status int, content any) {
	w.Header().Set("Cache-Control", "no-store")
	if content == nil {
		w.WriteHeader(status)
		return
	}
	var body bytes.Buffer
	if err := json.NewEncoder(&body).Encode(content); err != nil {
		slog.Error("An answer couldn't be written", "path", r.URL.Path, "error", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Vary", "Accept-Encoding")
	var err error
	if body.Len() < shortAnswer || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
		w.WriteHeader(status)
		_, err = body.WriteTo(w)
	} else {
		w.Header().Set("Content-Encoding", "gzip")
		w.WriteHeader(status)
		packed, _ := gzip.NewWriterLevel(w, gzip.BestSpeed) // an error only for a level that doesn't exist
		_, err = body.WriteTo(packed)
		err = errors.Join(err, packed.Close())
	}
	if err != nil {
		slog.Debug("An answer wasn't fully sent", "error", err)
	}
}

// writeError tells the user what they can act on, and logs the rest.
func writeError(w http.ResponseWriter, r *http.Request, err error) {
	status, text := http.StatusInternalServerError, "something went wrong: see the app's log"
	if p, ok := errors.AsType[problem](err); ok {
		status, text = p.status, p.text
	} else if invalid, ok := errors.AsType[store.InvalidError](err); ok {
		status, text = http.StatusBadRequest, invalid.Error()
	} else if conflict, ok := errors.AsType[store.ConflictError](err); ok {
		status, text = http.StatusConflict, conflict.Error()
	} else if errors.Is(err, store.ErrNotFound) {
		status, text = http.StatusNotFound, "not found"
	} else if r.Context().Err() == nil {
		slog.Error("A request failed", "method", r.Method, "path", r.URL.Path, "error", err)
	}
	if status == http.StatusForbidden { // not higher, as anybody can cause these
		slog.Debug("A request was refused", "method", r.Method, "path", r.URL.Path, "host", r.Host, "from", r.RemoteAddr, "reason", text)
	}
	writeJSON(w, r, status, map[string]string{"error": text})
}

// readJSON reads a request's body strictly: a misspelt field is an error, not silently nothing.
func readJSON(r *http.Request, into any) error {
	content, err := readBody(r, largestBody)
	if err != nil {
		return err
	}
	return parseJSON(content, into)
}

func readBody(r *http.Request, largest int64) ([]byte, error) {
	if kind, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || kind != "application/json" {
		return nil, problem{http.StatusUnsupportedMediaType, "send the request as application/json"}
	}
	content, err := io.ReadAll(http.MaxBytesReader(nil, r.Body, largest))
	if _, tooLarge := errors.AsType[*http.MaxBytesError](err); tooLarge {
		return nil, problem{http.StatusRequestEntityTooLarge, "the request is too large"}
	}
	if errors.Is(err, os.ErrDeadlineExceeded) {
		return nil, problem{http.StatusRequestTimeout, "the request took too long to arrive"}
	}
	if err != nil {
		return nil, problem{http.StatusBadRequest, "the request can't be read: " + err.Error()}
	}
	return content, nil
}

func parseJSON(content []byte, into any) error {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(into); err != nil {
		return problem{http.StatusBadRequest, "the request can't be read: " + err.Error()}
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return problem{http.StatusBadRequest, "the request holds more than one value"}
	}
	return nil
}

func pathID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return 0, store.ErrNotFound
	}
	return id, nil
}

func withID(e func(r *http.Request, id int64) (int, any, error)) endpoint {
	return func(r *http.Request) (int, any, error) {
		id, err := pathID(r)
		if err != nil {
			return 0, nil, err
		}
		return e(r, id)
	}
}

func (a *API) device(r *http.Request, id int64) (store.Device, error) {
	return a.Store.Device(r.Context(), id, time.Now(), a.Scans.Rules())
}

// macsOf lists the MACs of devices for the log.
func macsOf(devices ...store.Device) string {
	macs := []string{}
	for _, d := range devices {
		for _, m := range d.MACs {
			macs = append(macs, strings.ToUpper(m.MAC))
		}
	}
	return strings.Join(macs, ", ")
}

func (a *API) deleteDevice(r *http.Request, id int64) (int, any, error) {
	device, err := a.device(r, id) // for the log and the notification
	if err != nil {
		return 0, nil, err
	}
	if err = a.Store.DeleteDevice(r.Context(), id); err != nil {
		return 0, nil, err
	}
	logAction(r, "Deleted a device", "id", id, "name", device.Name, "macs", macsOf(device))
	if !device.Muted {
		macs := macsOf(device)
		a.Notifier.Deleted(notify.Item{Name: cmp.Or(device.Name, macs), Details: []notify.Detail{
			{Label: "IP", Value: device.IP}, {Label: "MAC", Value: macs}, {Label: "Deleted by", Value: actor(r)},
		}})
	}
	return http.StatusNoContent, nil, nil
}

func (a *API) listDevices(r *http.Request) (int, any, error) {
	devices, err := a.Store.Devices(r.Context(), time.Now(), a.Scans.Rules())
	return http.StatusOK, devices, err
}

func (a *API) getDevice(r *http.Request, id int64) (int, any, error) {
	device, err := a.device(r, id)
	if err != nil {
		return 0, nil, err
	}
	return a.withUptime(r, device)
}

func (a *API) withUptime(r *http.Request, device store.Device) (int, any, error) {
	uptime, err := a.Store.Uptime(r.Context(), device.ID, time.Now(), a.Scans.Rules())
	device.Uptime = &uptime
	return http.StatusOK, device, err
}

func (a *API) addDevice(r *http.Request) (int, any, error) {
	var body struct {
		MAC  string `json:"mac"`
		Name string `json:"name"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	vendor := ""
	if mac, err := net.ParseMAC(body.MAC); err == nil {
		vendor = a.Vendor(mac)
	}
	id, created, err := a.Store.AddDevice(r.Context(), body.MAC, body.Name, vendor)
	if err != nil {
		return 0, nil, err
	}
	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	device, err := a.device(r, id)
	if err == nil && created {
		logAction(r, "Added a device", "id", id, "name", device.Name, "macs", macsOf(device))
	}
	return status, device, err
}

func (a *API) editDevice(r *http.Request, id int64) (int, any, error) {
	var body struct {
		Name       *string                `json:"name"`
		Notes      *string                `json:"notes"`
		Known      *bool                  `json:"known"`
		Muted      *bool                  `json:"muted"`
		CategoryID store.Optional[*int64] `json:"categoryId"`
		OwnerID    store.Optional[*int64] `json:"ownerId"`
		RoomID     store.Optional[*int64] `json:"roomId"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	if err := a.Store.UpdateDevice(r.Context(), id, store.Changes{
		Name: body.Name, Notes: body.Notes, Known: body.Known, Muted: body.Muted,
		CategoryID: body.CategoryID, OwnerID: body.OwnerID, RoomID: body.RoomID,
	}); err != nil {
		return 0, nil, err
	}
	device, err := a.device(r, id)
	if err != nil {
		return 0, nil, err
	}
	logAction(r, "Edited a device", "id", id, "name", device.Name, "macs", macsOf(device))
	return a.withUptime(r, device)
}

func (a *API) mergeDevices(r *http.Request, id int64) (int, any, error) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	others, err := a.Store.Devices(r.Context(), time.Now(), a.Scans.Rules()) // for the log, as they are gone afterwards
	if err != nil {
		return 0, nil, err
	}
	others = slices.DeleteFunc(others, func(d store.Device) bool { return !slices.Contains(body.IDs, d.ID) })
	if err = a.Store.Merge(r.Context(), id, body.IDs); err != nil {
		return 0, nil, err
	}
	device, err := a.device(r, id)
	if err != nil {
		return 0, nil, err
	}
	names := make([]string, len(others))
	for i, d := range others {
		names[i] = d.Name
	}
	logAction(r, "Merged devices", "id", id, "name", device.Name, "merged", strings.Join(names, ", "), "mergedMACs", macsOf(others...))
	return a.withUptime(r, device)
}

func (a *API) splitDevice(r *http.Request, id int64) (int, any, error) {
	var body struct {
		MAC string `json:"mac"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	created, err := a.Store.Split(r.Context(), id, body.MAC)
	if err != nil {
		return 0, nil, err
	}
	device, err := a.device(r, created)
	if err == nil {
		logAction(r, "Split a device", "id", id, "newID", created, "name", device.Name, "macs", macsOf(device))
	}
	return http.StatusCreated, device, err
}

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
	if err = a.Ports.Scan(r.Context(), ip, first, last, func(port uint16) { send(map[string]uint16{"port": port}) }); err == nil {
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

func (a *API) addCategory(r *http.Request) (int, any, error) {
	var body struct {
		Name   string `json:"name"`
		Icon   string `json:"icon"`
		Colour string `json:"colour"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	category, err := a.Store.AddCategory(r.Context(), body.Name, body.Icon, body.Colour)
	if err == nil {
		logAction(r, "Added a label", "kind", "category", "id", category.ID, "name", category.Name)
	}
	return http.StatusCreated, category, err
}

func (a *API) editCategory(r *http.Request, id int64) (int, any, error) {
	var body struct {
		Name   *string `json:"name"`
		Icon   *string `json:"icon"`
		Colour *string `json:"colour"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	category, err := a.Store.UpdateCategory(r.Context(), id, body.Name, body.Icon, body.Colour)
	if err == nil {
		logAction(r, "Edited a label", "kind", "category", "id", id, "name", category.Name)
	}
	return http.StatusOK, category, err
}

func (a *API) listLabels(kind store.LabelKind) endpoint {
	return func(r *http.Request) (int, any, error) {
		labels, err := a.Store.Labels(r.Context(), kind)
		return http.StatusOK, labels, err
	}
}

func (a *API) addLabel(kind store.LabelKind) endpoint {
	return func(r *http.Request) (int, any, error) {
		var body struct {
			Name   string `json:"name"`
			Colour string `json:"colour"`
		}
		if err := readJSON(r, &body); err != nil {
			return 0, nil, err
		}
		label, err := a.Store.AddLabel(r.Context(), kind, body.Name, body.Colour)
		if err == nil {
			logAction(r, "Added a label", "kind", kind, "id", label.ID, "name", label.Name)
		}
		return http.StatusCreated, label, err
	}
}

func (a *API) editLabel(kind store.LabelKind) func(*http.Request, int64) (int, any, error) {
	return func(r *http.Request, id int64) (int, any, error) {
		var body struct {
			Name   *string `json:"name"`
			Colour *string `json:"colour"`
		}
		if err := readJSON(r, &body); err != nil {
			return 0, nil, err
		}
		label, err := a.Store.UpdateLabel(r.Context(), kind, id, body.Name, body.Colour)
		if err == nil {
			logAction(r, "Edited a label", "kind", kind, "id", id, "name", label.Name)
		}
		return http.StatusOK, label, err
	}
}

func (a *API) deleteLabel(kind store.LabelKind) func(*http.Request, int64) (int, any, error) {
	return func(r *http.Request, id int64) (int, any, error) {
		name, err := a.Store.DeleteLabel(r.Context(), kind, id)
		if err == nil {
			logAction(r, "Deleted a label", "kind", kind, "id", id, "name", name)
		}
		return http.StatusNoContent, nil, err
	}
}

// backup answers with a file to keep. It is indented, so that people can read it too.
func (a *API) backup(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	backup, err := a.Store.Backup(r.Context(), now)
	if err != nil {
		writeError(w, r, err)
		return
	}
	logAction(r, "Sending a backup")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", now.Format(`attachment; filename="lancensus-2006-01-02.json"`))
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err = encoder.Encode(backup); err != nil {
		slog.Debug("A backup wasn't fully sent", "error", err)
	}
}

func (a *API) restore(r *http.Request) (int, any, error) {
	content, err := readBody(r, largestBackup)
	if err != nil {
		return 0, nil, err
	}
	// First only what kind of file it is, as a newer backup can have fields that would be refused with a less helpful error
	var kind struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if json.Unmarshal(content, &kind) != nil {
		kind.Format = ""
	}
	if err = store.CheckBackup(kind.Format, kind.Version); err != nil {
		return 0, nil, err
	}
	var backup store.Backup
	if err = parseJSON(content, &backup); err != nil {
		return 0, nil, err
	}
	done, err := a.Store.Restore(r.Context(), backup, time.Now())
	if err == nil {
		logAction(r, "Restored a backup", "from", backup.CreatedAt, "added", done.Added, "updated", done.Updated)
	}
	return http.StatusOK, done, err
}

func (a *API) status(r *http.Request) (int, any, error) {
	newer := ""
	if a.Auth == nil || isAdmin(r) {
		newer = a.Newer()
	}
	return http.StatusOK, struct {
		Version      string `json:"version"`
		NewerVersion string `json:"newerVersion"` // only for administrators
		ScanInterval string `json:"scanInterval"`
		monitor.State
	}{a.Version, newer, a.Scans.Interval().String(), a.Scans.State()}, nil
}

func (a *API) scanNow(*http.Request) (int, any, error) {
	return http.StatusAccepted, map[string]bool{"started": a.Scans.Rescan()}, nil
}

// editScanning changes when to scan, from now on.
func (a *API) editScanning(r *http.Request) (int, any, error) {
	var body struct {
		Interval string `json:"interval"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	interval, err := schedule.Parse(strings.TrimSpace(body.Interval))
	if err != nil {
		return 0, nil, problem{http.StatusBadRequest, "the scan interval " + err.Error()}
	}
	if err = a.Store.SetScanInterval(r.Context(), interval); err != nil {
		return 0, nil, err
	}
	a.Scans.SetInterval(interval)
	logAction(r, "Changed the scan interval", "interval", interval.String())
	return http.StatusOK, map[string]string{"interval": interval.String()}, nil
}

// notifications are the settings as an administrator sees them. The address can hold a password, so nobody else may, and it is never logged.
type notifications struct {
	URL          string         `json:"url"` // empty: notifications are off
	Tag          string         `json:"tag"`
	Events       []config.Event `json:"events"`
	OfflineHours int            `json:"offlineHours"`
}

func shown(n config.Notifications) notifications {
	return notifications(n)
}

func (a *API) getNotifications(r *http.Request) (int, any, error) {
	settings, err := a.Store.Notifications(r.Context())
	return http.StatusOK, shown(settings), err
}

func (a *API) editNotifications(r *http.Request) (int, any, error) {
	var body struct {
		URL          *string         `json:"url"`
		Tag          *string         `json:"tag"`
		Events       *[]config.Event `json:"events"`
		OfflineHours *int            `json:"offlineHours"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	settings, err := a.Store.UpdateNotifications(r.Context(), store.NotificationChanges(body))
	if err != nil {
		return 0, nil, err
	}
	logAction(r, "Changed the notification settings", "on", settings.URL != "", "addressChanged", body.URL != nil,
		"tag", settings.Tag, "events", settings.Events, "offlineHours", settings.OfflineHours)
	return http.StatusOK, shown(settings), nil
}

// testNotification sends a test with the address and tag of the request, which needn't be saved. What it leaves out is as saved.
func (a *API) testNotification(r *http.Request) (int, any, error) {
	var body struct {
		URL *string `json:"url"`
		Tag *string `json:"tag"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	settings, err := a.Store.Notifications(r.Context())
	if err != nil {
		return 0, nil, err
	}
	if body.URL != nil {
		settings.URL = strings.TrimSpace(*body.URL)
	}
	if body.Tag != nil {
		settings.Tag = strings.TrimSpace(*body.Tag)
	}
	if err = store.CheckNotifications(settings); err != nil {
		return 0, nil, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), testTimeout)
	defer cancel()
	if err := a.Notifier.Test(ctx, settings); errors.Is(err, notify.ErrOff) {
		return 0, nil, problem{http.StatusConflict, err.Error()}
	} else if err != nil {
		logFailure(r, "A test notification wasn't sent", "tag", settings.Tag, "error", err)
		return 0, nil, problem{http.StatusBadGateway, err.Error()}
	}
	logAction(r, "Sent a test notification", "tag", settings.Tag)
	return http.StatusNoContent, nil, nil
}
