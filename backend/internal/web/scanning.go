package web

import (
	"net/http"
	"strings"

	"github.com/zodac/LANCensus/internal/monitor"
	"github.com/zodac/LANCensus/internal/schedule"
)

func (a *API) status(r *http.Request) (int, any, error) {
	newer := ""
	if a.Auth == nil || isAdmin(r) {
		newer = a.Newer()
	}
	settings, err := a.Store.Notifications(r.Context())
	if err != nil {
		return 0, nil, err
	}
	return http.StatusOK, struct {
		monitor.State

		Version       string `json:"version"`
		NewerVersion  string `json:"newerVersion"` // only for administrators
		ScanInterval  string `json:"scanInterval"`
		Notifications bool   `json:"notifications"` // never the address, which can hold a password
		PortScanning  bool   `json:"portScanning"`

		Inventory *inventoryTool `json:"inventory"` // nil: devices can't be linked to items
	}{a.Scans.State(), a.Version, newer, a.Scans.Interval().String(), settings.URL != "", a.portJobs.running(), a.inventoryTool()}, nil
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
