package web

import (
	"cmp"
	"net"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/zodac/LANCensus/internal/notify"
	"github.com/zodac/LANCensus/internal/store"
)

func (a *API) device(r *http.Request, id int64) (store.Device, error) {
	device, err := a.Store.Device(r.Context(), id, time.Now(), a.Scans.Rules())
	a.linkToItem(&device)
	return device, err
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

// dnsNameOf returns the DNS name that a person gave a device, or otherwise the first of its MACs, or "".
func dnsNameOf(device store.Device) string {
	if device.DNSName != "" {
		return device.DNSName
	}
	for _, one := range device.MACs {
		if one.DNSName != "" {
			return one.DNSName
		}
	}
	return ""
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
		a.Notifier.Deleted(notify.Item{Name: cmp.Or(device.Name, dnsNameOf(device), macs), Details: []notify.Detail{
			{Label: "IP", Value: device.IP}, {Label: "MAC", Value: macs}, {Label: "Deleted by", Value: actor(r)},
		}})
	}
	return http.StatusNoContent, nil, nil
}

func (a *API) listDevices(r *http.Request) (int, any, error) {
	devices, err := a.Store.Devices(r.Context(), time.Now(), a.Scans.Rules())
	for i := range devices {
		a.linkToItem(&devices[i])
	}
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
		vendor = a.Vendor(mac).Line()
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
	if created { // also if it can't be read again, as here and below, since it was changed
		logAction(r, "Added a device", "id", id, "name", device.Name, "macs", macsOf(device))
	}
	return status, device, err
}

func (a *API) editDevice(r *http.Request, id int64) (int, any, error) {
	var body struct {
		Name         *string                `json:"name"`
		VendorName   *string                `json:"vendorName"`
		DNSName      *string                `json:"dnsName"`
		Notes        *string                `json:"notes"`
		Known        *bool                  `json:"known"`
		Muted        *bool                  `json:"muted"`
		DeviceTypeID store.Optional[*int64] `json:"deviceTypeId"`
		OwnerID      store.Optional[*int64] `json:"ownerId"`
		RoomID       store.Optional[*int64] `json:"roomId"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	if err := a.Store.UpdateDevice(r.Context(), id, store.Changes{
		Name: body.Name, VendorName: body.VendorName, DNSName: body.DNSName, Notes: body.Notes, Known: body.Known, Muted: body.Muted,
		DeviceTypeID: body.DeviceTypeID, OwnerID: body.OwnerID, RoomID: body.RoomID,
	}); err != nil {
		return 0, nil, err
	}
	device, err := a.device(r, id)
	logAction(r, "Edited a device", "id", id, "name", device.Name, "macs", macsOf(device))
	if err != nil {
		return 0, nil, err
	}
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
	names := make([]string, len(others))
	for i, d := range others {
		names[i] = d.Name
	}
	logAction(r, "Merged devices", "id", id, "name", device.Name, "merged", strings.Join(names, ", "), "mergedMACs", macsOf(others...))
	if err != nil {
		return 0, nil, err
	}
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
	logAction(r, "Split a device", "id", id, "newID", created, "name", device.Name, "macs", macsOf(device))
	return http.StatusCreated, device, err
}
