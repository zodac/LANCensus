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

// portJobs holds the last port scan in the background. It goes on without whoever asked for it, as all ports of all devices can take hours.
type portJobs struct {
	lock sync.Mutex
	busy bool // also with a scan from the app, which isn't a job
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
	Stopped bool            `json:"stopped"` // before it was through
	From    uint16          `json:"from"`
	To      uint16          `json:"to"`
	Total   int             `json:"totalDevices"`
	Scanned int             `json:"scannedDevices"`
	Now     *portProgress   `json:"now,omitempty"`
	Devices []scannedDevice `json:"devices,omitempty"`
}

type portProgress struct {
	Device  string `json:"device"`
	Checked int    `json:"checkedPorts"`
	Of      int    `json:"ofPorts"`
}

type scannedDevice struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	IP      string   `json:"ip"`
	Open    []uint16 `json:"openPorts"`
	Saved   bool     `json:"saved"`
	Problem string   `json:"problem,omitempty"` // why it wasn't scanned
}

// portsWanted is a request for a port scan in the background.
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
		logAction(r, "Stopping the port scan in the background")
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
		return nil, problem{http.StatusNotFound, "no port scan was started in the background since LANCensus started"}
	}
	return p.last, nil
}

// take lets a port scan begin, unless another is running, in the background or from the app. Each needs release at its end.
func (p *portJobs) take(job *portJob) error {
	p.lock.Lock()
	defer p.lock.Unlock()
	if p.busy {
		return problem{http.StatusConflict, "another port scan is running: wait for its end, or stop it where it was started"}
	}
	p.busy = true
	if job != nil {
		p.last = job
	}
	return nil
}

func (p *portJobs) release() {
	p.lock.Lock()
	defer p.lock.Unlock()
	p.busy = false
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
	devices, err := a.devicesToScan(r, in)
	if err != nil {
		return portReport{}, err
	}
	// It outlives the request, and the Scanner ends it when the app stops
	ctx, cancel := context.WithCancel(context.WithoutCancel(r.Context()))
	job := &portJob{cancel: cancel, done: make(chan struct{}), report: portReport{Running: true, From: from, To: to, Total: len(devices)}}
	if err = a.portJobs.take(job); err != nil {
		cancel()
		return portReport{}, err
	}
	go a.runPortScan(r.WithContext(ctx), job, devices, from, to)
	return job.now(), nil
}

// devicesToScan returns the IDs of the one device that was chosen, or of all that are online.
func (a *API) devicesToScan(r *http.Request, in portsWanted) ([]int64, error) {
	if in.AllDevices == (in.DeviceID != 0) {
		return nil, problem{http.StatusBadRequest, "choose either a deviceId or allDevices"}
	}
	if !in.AllDevices {
		_, err := a.portTarget(r, in.DeviceID) // so that what is wrong with it is an answer, and not a result
		return []int64{in.DeviceID}, err
	}
	devices, err := a.Store.Devices(r.Context(), time.Now(), a.Scans.Rules())
	if err != nil {
		return nil, err
	}
	ids := []int64{}
	for _, device := range devices {
		if device.Status == store.Online {
			ids = append(ids, device.ID)
		}
	}
	if len(ids) == 0 {
		return nil, problem{http.StatusConflict, "no device is online"}
	}
	return ids, nil
}

// runPortScan scans one device after another, and keeps what it finds in the job.
func (a *API) runPortScan(r *http.Request, job *portJob, devices []int64, from, to uint16) {
	defer close(job.done)
	defer job.cancel()
	for _, id := range devices {
		result, err := a.scanForJob(r, job, id, from, to)
		if err != nil { // it was stopped
			break
		}
		job.update(func(report *portReport) {
			report.Scanned++
			report.Devices = append(report.Devices, result)
		})
	}
	a.portJobs.release() // first, so that whoever sees the end can start another
	job.update(func(report *portReport) {
		report.Running, report.Now, report.Stopped = false, nil, report.Scanned < report.Total
	})
}

// scanForJob scans a device. What is wrong with only that device is in its result, and an error ends the whole job.
func (a *API) scanForJob(r *http.Request, job *portJob, id int64, from, to uint16) (scannedDevice, error) {
	result := scannedDevice{ID: id, Open: []uint16{}}
	target, err := a.portTarget(r, id) // again, as its address can be another one by now
	if r.Context().Err() != nil {
		return result, r.Context().Err()
	}
	result.Name, result.IP = cmp.Or(target.device.Name, dnsNameOf(target.device), target.device.IP), target.device.IP
	var known problem
	switch {
	case errors.Is(err, store.ErrNotFound):
		result.Problem = "it was deleted"
		return result, nil
	case errors.As(err, &known):
		result.Problem = known.text
		return result, nil
	case err != nil:
		slog.Error("A device's ports couldn't be scanned", "id", id, "error", err)
		result.Problem = "LANCensus failed, and its log has the reason"
		return result, nil
	}
	target.from, target.to = from, to
	progress := func(ports int) {
		job.update(func(report *portReport) { report.Now = &portProgress{result.Name, ports, int(to) - int(from) + 1} })
	}
	progress(0)
	logPortScan(r, target)
	if result.Open, result.Saved, err = a.scanAndSave(r.Context(), target, func(uint16) {}, progress); errors.Is(err, errNotSaved) {
		result.Problem = "the result couldn't be saved"
		err = nil
	}
	slices.Sort(result.Open)
	return result, err
}
