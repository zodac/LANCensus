package web

import (
	"fmt"
	"net"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/store"
)

// listen opens a port on this machine, which is where the devices of these tests are.
func listen(t *testing.T) uint16 {
	t.Helper()
	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = listener.Close() })
	address, ok := listener.Addr().(*net.TCPAddr)
	if !ok {
		t.Fatalf("got %v", listener.Addr())
	}
	return address.AddrPort().Port()
}

func TestMCPPortScan(t *testing.T) {
	s := newSite(t)
	for _, device := range []string{`{"mac":"02:00:00:00:00:0a","name":"TV"}`, `{"mac":"02:00:00:00:00:0c","name":"Away"}`} {
		s.ask("POST", "/api/devices", device, 201)
	}
	server, keys := s.serveMCP()
	admin, viewer := connectMCP(t, server, keys[auth.ReadWrite]), connectMCP(t, server, keys[auth.ReadOnly])
	refused := func(tool string, arguments map[string]any, want string) {
		t.Helper()
		if text, failed := call(t, admin, tool, arguments); !failed || !strings.Contains(text, want) {
			t.Errorf("%s %v: got %q, error %t", tool, arguments, text, failed)
		}
	}
	refused("port_scan_status", nil, "no port scan was started")
	refused("scan_ports", map[string]any{"allDevices": true}, "no device is online")
	s.seen("02:00:00:00:00:0a")
	refused("scan_ports", map[string]any{"name": "TV", "from": 5, "to": 4}, "the lower one first")
	refused("scan_ports", map[string]any{"name": "TV", "allDevices": true}, "choose either")
	refused("scan_ports", map[string]any{}, "choose either")
	refused("scan_ports", map[string]any{"id": 99}, "not found")
	refused("scan_ports", map[string]any{"name": "Away"}, "never been seen")
	for _, tool := range []string{"scan_ports", "stop_port_scan"} {
		if text, failed := call(t, viewer, tool, nil); failed || !strings.Contains(text, "needs its administrator key") {
			t.Errorf("%s: got %q, error %t", tool, text, failed)
		}
	}

	port := listen(t)
	for name, arguments := range map[string]map[string]any{"one": {"name": "TV"}, "all": {"allDevices": true}} {
		arguments["from"], arguments["to"] = port, port
		if text, failed := call(t, admin, "scan_ports", arguments); failed || !strings.Contains(text, `"totalDevices":1`) {
			t.Fatalf("%s: got %s", name, text)
		}
		text, failed := call(t, viewer, "port_scan_status", map[string]any{"waitForEnd": true})
		got := decode[portReport](t, text)
		if failed || got.Running || got.Stopped || len(got.Devices) != 1 {
			t.Fatalf("%s: got %s", name, text)
		}
		if tv := got.Devices[0]; tv.Name != "TV" || !tv.Saved || !slices.Equal(tv.Open, []uint16{port}) {
			t.Errorf("%s: got %s", name, text)
		}
	}
	if text, failed := call(t, viewer, "get_device", map[string]any{"id": 1}); failed || !strings.Contains(text, fmt.Sprintf("[%d]", port)) {
		t.Errorf("port %d wasn't saved: %s", port, text)
	}
	if text, failed := call(t, viewer, "port_scan_status", nil); failed || !strings.Contains(text, `"name":"TV"`) {
		t.Errorf("a viewer got %q", text)
	}
}

func TestPortScanInTheBackground(t *testing.T) {
	s := newSite(t)
	s.ask("GET", "/api/port-scan", "", 404)
	s.ask("DELETE", "/api/port-scan", "", 404)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a","name":"TV"}`, 201)
	s.seen("02:00:00:00:00:0a")
	for body, want := range map[string]int{
		`{}`: 400, `{"deviceId":1,"allDevices":true}`: 400, `{"deviceId":9}`: 404, `{"deviceId":1,"from":5,"to":4}`: 400,
	} {
		s.ask("POST", "/api/port-scan", body, want)
	}
	s.ask("GET", "/api/port-scan?wait=46", "", 400)
	s.ask("GET", "/api/port-scan?wait=x", "", 400)

	status := func(want string) {
		t.Helper()
		if got := s.ask("GET", "/api/status", "", 200); !strings.Contains(got, want) {
			t.Errorf("%s isn't in %s", want, got)
		}
	}
	status(`"portScanning":false`)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0c","name":"Away"}`, 201)
	started := decode[portReport](t, s.ask("POST", "/api/port-scan", `{"deviceId":1}`, 202))
	if !started.Running || started.ID != 1 || started.From != 1 || started.To != 65535 || started.Total != 1 || started.Devices != nil {
		t.Fatalf("started, it is %+v", started)
	}
	if started.Now == nil || started.Now.ID != 1 || started.Now.Device != "TV" {
		t.Errorf("started, it is at %+v", started.Now)
	}
	status(`"portScanning":true`)
	if got := s.ask("POST", "/api/port-scan", `{"allDevices":true}`, 409); !strings.Contains(got, "of TV:") {
		t.Errorf("got %s", got)
	}
	stopped := decode[portReport](t, s.ask("DELETE", "/api/port-scan", "", 200))
	if stopped.Running || !stopped.Stopped || stopped.Scanned != 0 || stopped.Now == nil {
		t.Errorf("stopped, it is %+v", stopped)
	}
	if saved := decode[store.Device](t, s.ask("GET", "/api/devices/1", "", 200)).PortScan; saved != nil {
		t.Errorf("a stopped scan saved %+v", saved)
	}

	status(`"portScanning":false`)

	port := listen(t)
	s.ask("POST", "/api/port-scan", fmt.Sprintf(`{"allDevices":true,"from":%d,"to":%d}`, port, port), 202)
	ended := decode[portReport](t, s.ask("GET", "/api/port-scan?wait=45", "", 200))
	if ended.Running || ended.ID != 0 || ended.Skipped != 1 {
		t.Errorf("ended, it is %+v", ended)
	}
	if len(ended.Devices) != 1 || !ended.Devices[0].Saved || !slices.Equal(ended.Devices[0].Open, []uint16{port}) {
		t.Errorf("ended, it is %+v", ended)
	}
}

// An agent that asks how far a scan is must not wait for its end, and sees what was found so far.
func TestMCPPortScanProgress(t *testing.T) {
	s := newSite(t)
	server, keys := s.serveMCP()
	s.api.portJobs.last = &portJob{cancel: func() {}, done: make(chan struct{}), report: portReport{
		Running: true, From: 1, To: 65535, Total: 2, Scanned: 1,
		Now: &portProgress{2, "NAS", 7, 65535, []uint16{443, 22}}, Devices: []scannedDevice{{ID: 1, Name: "TV", Open: []uint16{80}, Saved: true}},
	}}
	began := time.Now()
	text, failed := call(t, connectMCP(t, server, keys[auth.ReadOnly]), "port_scan_status", nil)
	if took := time.Since(began); took > longestWait/2 {
		t.Errorf("the answer took %s", took)
	}
	got := decode[portReport](t, text)
	if failed || !got.Running || got.Now == nil || got.Now.Device != "NAS" || !slices.Equal(got.Now.Open, []uint16{22, 443}) {
		t.Errorf("got %s", text)
	}
	if len(got.Devices) != 1 || !slices.Equal(got.Devices[0].Open, []uint16{80}) {
		t.Errorf("got %s", text)
	}
}
