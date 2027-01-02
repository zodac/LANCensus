package web

import (
	"context"
	"net"
	"net/http"
	"strconv"
	"sync"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/monitor"
	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/portscan"
	"github.com/zodac/LANCensus/internal/schedule"
	"github.com/zodac/LANCensus/internal/store"
	"github.com/zodac/LANCensus/internal/untrusted"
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
	Version   string
	Newer     func() string // the version of a newer release, or nothing
	AppURL    string        // APP_URL
	Brand     Brand
	Icons     Icons
	Store     *store.Store
	Scans     Scans
	Ports     *portscan.Scanner
	Vendor    func(mac net.HardwareAddr) untrusted.Text
	Wake      func(interfaceName string, mac net.HardwareAddr) error
	Auth      *auth.Auth // nil: there is no sign-in, and everybody is an administrator
	Notifier  Notifier
	Inventory *inventory.Inventory // nil: there is none
	MCP       bool                 // let AI agents read the devices, if there is a sign-in

	inventoryOutage outage
	portJobs        portJobs
	restoring       sync.Mutex // held by the only restore that may run
}

// statusOtherFailed is for when something that LANCensus depends on failed, such as the inventory. It isn't a 5xx, as a reverse proxy can replace
// those with its own page or a redirect to one. The browser then loses the reason, and may take LANCensus itself for unreachable.
const statusOtherFailed = http.StatusFailedDependency

// problem is an error with its own status, whose text is for the user.
type problem struct {
	status int
	text   string
}

func (p problem) Error() string { return p.text }

// endpoint returns the status and content of an answer. Nil content sends none.
type endpoint func(r *http.Request) (int, any, error)

func (e endpoint) answer(w http.ResponseWriter, r *http.Request) {
	status, content, err := e(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	writeJSON(w, r, status, content)
}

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

		"GET /api/device-types": func(r *http.Request) (int, any, error) {
			deviceTypes, err := a.Store.DeviceTypes(r.Context())
			return http.StatusOK, deviceTypes, err
		},
		"POST /api/device-types":        a.addDeviceType,
		"PATCH /api/device-types/{id}":  withID(a.editDeviceType),
		"DELETE /api/device-types/{id}": withID(a.deleteLabel(store.DeviceTypeKind)),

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

		"GET /api/port-scan":    a.getPortScan,
		"POST /api/port-scan":   a.newPortScan,
		"DELETE /api/port-scan": a.stopPortScan,

		"GET /api/notifications":       a.getNotifications,
		"PATCH /api/notifications":     a.editNotifications,
		"POST /api/notifications/test": a.testNotification,

		"GET /api/inventory/fields":                a.withInventory(a.getInventory),
		"PATCH /api/inventory/fields":              a.withInventory(a.editInventory),
		"GET /api/inventory/items":                 a.withInventory(a.searchInventory),
		"GET /api/devices/{id}/inventory":          a.withInventory(withID(a.getItem)),
		"PUT /api/devices/{id}/inventory":          a.withInventory(withID(a.linkItem)),
		"DELETE /api/devices/{id}/inventory":       a.withInventory(withID(a.unlinkItem)),
		"POST /api/devices/{id}/inventory/refresh": a.withInventory(withID(a.refreshItem)),

		"GET /api/openapi.json": a.describe,
	} {
		mux.HandleFunc(pattern, e.answer)
	}
	mux.HandleFunc("GET /api/devices/{id}/inventory/photos/{photo}", a.photo)
	mux.HandleFunc("GET /api/devices/{id}/inventory/photos/{photo}/thumbnail", a.thumbnail)
	mux.HandleFunc("GET /api/backup", a.backup)
	mux.HandleFunc("POST /api/devices/{id}/port-scan", a.scanPorts)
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
