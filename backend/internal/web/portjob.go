package web

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/store"
)

// longestWait is for one request. Reverse proxies, scripts and AI agents often give up after a minute.
const longestWait = 45 * time.Second

// portJobs holds the last port scan. It goes on without whoever asked for it, as all ports of all devices can take hours.
type portJobs struct {
	lock sync.Mutex
	last *portJob
}

type portJob struct {
	cancel context.CancelFunc
	done   chan struct{} // closed when it has ended

	lock   sync.Mutex
	report portReport
}

// portReport is how a port scan is, with what it has found so far.
type portReport struct {
	Running bool            `json:"running"`
	Stopped bool            `json:"stopped"`            // before it was through
	ID      int64           `json:"deviceId,omitempty"` // none: of all devices
	From    uint16          `json:"from"`
	To      uint16          `json:"to"`
	Total   int             `json:"totalDevices"`
	Scanned int             `json:"scannedDevices"`
	Skipped int             `json:"skippedDevices"` // that weren't online when it started
	Now     *portProgress   `json:"now,omitempty"`  // also where it was stopped
	Devices []scannedDevice `json:"devices,omitempty"`
}

type portProgress struct {
	ID      int64    `json:"id"`
	Device  string   `json:"device"`
	Checked int      `json:"checkedPorts"`
	Of      int      `json:"ofPorts"`
	Open    []uint16 `json:"openPorts"` // so far
}

type scannedDevice struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	IP      string   `json:"ip"`
	Open    []uint16 `json:"openPorts"`
	Saved   bool     `json:"saved"`
	Problem string   `json:"problem,omitempty"` // why it wasn't scanned
}

// portsWanted is a request for a port scan.
type portsWanted struct {
	DeviceID   int64  `json:"deviceId"`
	AllDevices bool   `json:"allDevices"`
	From       uint16 `json:"from"`
	To         uint16 `json:"to"`
}

// newPortScan starts a port scan that goes on without the request, and answers at once.
func (a *API) newPortScan(r *http.Request) (int, any, error) {
	var body portsWanted
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	report, err := a.startPortScan(r, body)
	return http.StatusAccepted, report, err
}

func (a *API) getPortScan(r *http.Request) (int, any, error) {
	wait, err := waitIn(r)
	if err != nil {
		return 0, nil, err
	}
	report, err := a.portScanReport(r, wait)
	return http.StatusOK, report, err
}

func (a *API) stopPortScan(r *http.Request) (int, any, error) {
	job, err := a.portJobs.latest()
	if err != nil {
		return 0, nil, err
	}
	if job.now().Running {
		logAction(r, "Stopping the port scan")
	}
	job.cancel()
	return http.StatusOK, job.wait(r.Context(), longestWait), nil
}

// waitIn returns how long a request wants to wait for the end of the scan.
func waitIn(r *http.Request) (time.Duration, error) {
	text := r.URL.Query().Get("wait")
	if text == "" {
		return 0, nil
	}
	seconds, err := strconv.Atoi(text)
	if wait := time.Duration(seconds) * time.Second; err == nil && seconds >= 0 && seconds <= int(longestWait/time.Second) {
		return wait, nil
	}
	return 0, problem{http.StatusBadRequest, fmt.Sprintf("wait must be from 0 to %d seconds", int(longestWait/time.Second))}
}

func (a *API) portScanReport(r *http.Request, wait time.Duration) (portReport, error) {
	job, err := a.portJobs.latest()
	if err != nil {
		return portReport{}, err
	}
	return job.wait(r.Context(), wait), nil
}

func (p *portJobs) latest() (*portJob, error) {
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.last == nil {
		return nil, problem{http.StatusNotFound, "no port scan was started since LANCensus started"}
	}
	return p.last, nil
}

// take makes this the port scan, unless another is running.
func (p *portJobs) take(job *portJob) error {
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.last != nil {
		if last := p.last.now(); last.Running {
			return problem{http.StatusConflict, "another port scan is running, of " + last.of() + ": wait for its end, or stop it first"}
		}
	}
	p.last = job
	return nil
}

func (p *portJobs) running() bool {
	job, err := p.latest()
	return err == nil && job.now().Running
}

// of tells what a scan that runs is a scan of.
func (r *portReport) of() string {
	if r.ID == 0 || r.Now == nil {
		return "all devices"
	}
	return r.Now.Device
}

// begin turns to the next device, if there is one.
func (r *portReport) begin(devices []store.Device) {
	r.Now = nil
	if r.Scanned < len(devices) {
		next := devices[r.Scanned]
		r.Now = &portProgress{ID: next.ID, Device: nameToShow(next), Of: int(r.To) - int(r.From) + 1}
	}
}

func nameToShow(device store.Device) string {
	return cmp.Or(device.Name, dnsNameOf(device), device.IP)
}

func (j *portJob) update(change func(report *portReport)) {
	j.lock.Lock()
	defer j.lock.Unlock()
	change(&j.report)
}

func (j *portJob) now() portReport {
	j.lock.Lock()
	defer j.lock.Unlock()
	report := j.report
	if report.Now != nil {
		report.Now = new(*report.Now)
		report.Now.Open = append([]uint16{}, report.Now.Open...)
		slices.Sort(report.Now.Open)
	}
	return report
}

// wait returns how the job is when it ends, or after a while, or when whoever asked has gone.
func (j *portJob) wait(ctx context.Context, longest time.Duration) portReport {
	timer := time.NewTimer(longest)
	defer timer.Stop()
	select {
	case <-j.done:
	case <-timer.C:
	case <-ctx.Done():
	}
	return j.now()
}

func (a *API) startPortScan(r *http.Request, in portsWanted) (portReport, error) {
	from, to := cmp.Or(in.From, 1), cmp.Or(in.To, 65535)
	if to < from {
		return portReport{}, errPortRange
	}
	devices, skipped, err := a.devicesToScan(r, in)
	if err != nil {
		return portReport{}, err
	}
	report := portReport{Running: true, ID: in.DeviceID, From: from, To: to, Total: len(devices), Skipped: skipped}
	report.begin(devices)
	// It outlives the request, and the Scanner ends it when the app stops
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	job := &portJob{cancel: cancel, done: make(chan struct{}), report: report}
	if err = a.portJobs.take(job); err != nil {
		cancel()
		return portReport{}, err
	}
	if in.AllDevices {
		logAction(r, "Starting a port scan of all devices", "devices", len(devices), "from", from, "to", to)
	} else {
		logAction(r, "Starting a port scan", "id", in.DeviceID, "name", devices[0].Name, "ip", devices[0].IP, "from", from, "to", to)
	}
	started := job.now() // before it can end
	go a.runPortScan(r.WithContext(ctx), job, devices)
	return started, nil
}

// devicesToScan returns the one device that was chosen, or all that are online, and how many aren't.
func (a *API) devicesToScan(r *http.Request, in portsWanted) ([]store.Device, int, error) {
	if in.AllDevices == (in.DeviceID != 0) {
		return nil, 0, problem{http.StatusBadRequest, "choose either a deviceId or allDevices"}
	}
	if !in.AllDevices {
		target, err := a.portTarget(r, in.DeviceID) // so that what is wrong with it is an answer, and not a result
		return []store.Device{target.device}, 0, err
	}
	devices, err := a.Store.Devices(r.Context(), time.Now(), a.Scans.Rules())
	if err != nil {
		return nil, 0, err
	}
	all := len(devices)
	devices = slices.DeleteFunc(devices, func(device store.Device) bool { return device.Status != store.Online })
	if len(devices) == 0 {
		return nil, 0, problem{http.StatusConflict, "no device is online"}
	}
	return devices, all - len(devices), nil
}

// runPortScan scans one device after another, and keeps what it finds in the job.
func (a *API) runPortScan(r *http.Request, job *portJob, devices []store.Device) {
	defer close(job.done)
	defer job.cancel()
	for _, device := range devices {
		result, err := a.scanForJob(r, job, device)
		if err != nil { // it was stopped
			break
		}
		job.update(func(report *portReport) {
			report.Scanned++
			report.Devices = append(report.Devices, result)
			report.begin(devices)
		})
	}
	job.update(func(report *portReport) { report.Running, report.Stopped = false, report.Scanned < report.Total })
}

// scanForJob scans a device. What is wrong with only that device is in its result, and an error ends the whole job.
func (a *API) scanForJob(r *http.Request, job *portJob, device store.Device) (scannedDevice, error) {
	result := scannedDevice{ID: device.ID, Name: nameToShow(device), IP: device.IP, Open: []uint16{}}
	target, err := a.portTarget(r, device.ID) // again, as its address can be another one by now
	if r.Context().Err() != nil {
		return result, r.Context().Err()
	}
	var known problem
	switch {
	case errors.Is(err, store.ErrNotFound):
		result.Problem = "it was deleted"
		return result, nil
	case errors.As(err, &known):
		result.Problem = known.text
		return result, nil
	case err != nil:
		slog.Error("A device's ports couldn't be scanned", "id", device.ID, "error", err)
		result.Problem = "LANCensus failed, and its log has the reason"
		return result, nil
	}
	result.IP = target.device.IP
	result.Open, result.Saved, err = a.scanAndSave(r.Context(), target, job)
	if errors.Is(err, errNotSaved) {
		result.Problem = "the result couldn't be saved"
		err = nil
	}
	return result, err
}

// scanAndSave scans the ports of a device. It returns those that are open, and whether they were saved. The error is errNotSaved if they should have
// been, and otherwise means that the scan was stopped.
func (a *API) scanAndSave(ctx context.Context, target scanTarget, job *portJob) ([]uint16, bool, error) {
	wanted := job.now()
	open := []uint16{}
	if err := a.Ports.Scan(ctx, target.ip, wanted.From, wanted.To, func(port uint16) {
		open = append(open, port)
		job.update(func(report *portReport) { report.Now.Open = append(report.Now.Open, port) })
	}, func(ports int) {
		job.update(func(report *portReport) { report.Now.Checked = ports })
	}); err != nil {
		return open, false, err
	}
	slices.Sort(open)
	// Nothing answers at the address of a device that is away, or another device does by now
	if target.device.Status != store.Online {
		return open, false, nil
	}
	scan := store.PortScan{At: time.Now(), From: wanted.From, To: wanted.To, Open: open}
	if err := a.Store.SavePortScan(ctx, target.device.ID, scan); err != nil {
		slog.Error("The result of a port scan couldn't be saved", "id", target.device.ID, "error", err)
		return open, false, errNotSaved
	}
	return open, true, nil
}
