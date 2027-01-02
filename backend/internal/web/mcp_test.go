package web

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/inventory"
)

// proxied sends requests as a reverse proxy on this machine does, for somebody with a key.
type proxied struct{ key string }

func (p proxied) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Host = "lancensus.example.com"
	r.Header.Set("Authorization", "Bearer "+p.key)
	return http.DefaultTransport.RoundTrip(r)
}

// serveMCP turns on a sign-in and the MCP server, and returns the server with a key for each access.
func (s *site) serveMCP() (*httptest.Server, map[auth.Access]string) {
	s.t.Helper()
	s.api.MCP, s.api.Auth = true, auth.New(config.OIDC{}, boss, "", time.Hour, s.api.Store)
	server := httptest.NewServer(Handler(s.api.Store, s.api, fstest.MapFS{}))
	s.t.Cleanup(server.Close)
	keys := map[auth.Access]string{auth.ReadOnly: auth.NewAPIKey(), auth.ReadWrite: auth.NewAPIKey()}
	for access, key := range keys {
		if err := s.api.Store.SetAPIKey(s.t.Context(), access, key); err != nil {
			s.t.Fatal(err)
		}
	}
	return server, keys
}

func connectMCP(t *testing.T, server *httptest.Server, key string) *mcp.ClientSession {
	t.Helper()
	client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := client.Connect(t.Context(), &mcp.StreamableClientTransport{
		Endpoint: server.URL + mcpPath, HTTPClient: &http.Client{Transport: proxied{key}}, DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = session.Close() })
	return session
}

// call uses a tool, and returns its text and whether that is an error.
func call(t *testing.T, session *mcp.ClientSession, tool string, arguments map[string]any) (string, bool) {
	t.Helper()
	result, err := session.CallTool(context.WithoutCancel(t.Context()), &mcp.CallToolParams{Name: tool, Arguments: arguments})
	if err != nil {
		t.Fatalf("%s: %v", tool, err)
	}
	text, ok := result.Content[0].(*mcp.TextContent)
	if !ok || len(result.Content) != 1 {
		t.Fatalf("%s gave %+v", tool, result.Content)
	}
	return text.Text, result.IsError
}

func TestMCPIsOffWithoutTheSettingOrASignIn(t *testing.T) {
	s := newSite(t)
	for name, api := range map[string]func(){
		"the setting": func() { s.api.MCP, s.api.Auth = false, auth.New(config.OIDC{}, boss, "", time.Hour, s.api.Store) },
		"a sign-in":   func() { s.api.MCP, s.api.Auth = true, nil },
	} {
		api()
		if _, mux := newHandler(s.api.Store, s.api, fstest.MapFS{}); slices.Contains(mux.patterns, "POST "+mcpPath) {
			t.Errorf("it is on without %s", name)
		}
	}
}

func TestMCPNeedsAKey(t *testing.T) {
	s := newSite(t)
	server, keys := s.serveMCP()
	for key, want := range map[string]int{"": 401, "guess": 401, keys[auth.ReadOnly]: 200, keys[auth.ReadWrite]: 200} {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+mcpPath,
			strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Accept", "application/json, text/event-stream")
		response, err := (&http.Client{Transport: proxied{key}}).Do(request)
		if err != nil {
			t.Fatal(err)
		}
		_ = response.Body.Close()
		if response.StatusCode != want {
			t.Errorf("got %d, want %d", response.StatusCode, want)
		}
	}
}

func TestMCPToolsOnlyReadExceptScans(t *testing.T) {
	s := newSite(t)
	server, keys := s.serveMCP()
	tools, err := connectMCP(t, server, keys[auth.ReadWrite]).ListTools(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	names := []string{}
	for _, tool := range tools.Tools {
		names = append(names, tool.Name)
		if tool.Annotations.ReadOnlyHint == slices.Contains([]string{"scan_network", "scan_ports", "stop_port_scan"}, tool.Name) {
			t.Errorf("%s doesn't say whether it only reads", tool.Name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{
		"find_devices", "get_device", "get_status", "list_labels", "open_file", "port_scan_status", "scan_network", "scan_ports", "stop_port_scan",
	}) {
		t.Errorf("got %v", names)
	}
}

func TestMCPScanNeedsTheAdministratorKey(t *testing.T) {
	s := newSite(t)
	server, keys := s.serveMCP()
	scans, ok := s.api.Scans.(*fakeScans)
	if !ok {
		t.Fatal("the scans aren't fake")
	}
	for _, test := range []struct {
		access auth.Access
		want   string
		scans  int
	}{{auth.ReadOnly, "Not started: ", 0}, {auth.ReadWrite, `{"started":true}`, 1}} {
		text, failed := call(t, connectMCP(t, server, keys[test.access]), "scan_network", nil)
		if failed || !strings.HasPrefix(text, test.want) || scans.requests != test.scans {
			t.Errorf("%s: got %q, error %t, after %d scans", test.access, text, failed, scans.requests)
		}
	}
}

func TestMCPLogsAnAgentOnceAndItsToolsOnlyForDebugging(t *testing.T) {
	s := newSite(t)
	server, keys := s.serveMCP()
	before := slog.Default()
	defer slog.SetDefault(before)
	for _, test := range []struct {
		level  slog.Level
		access auth.Access
		tools  int
	}{{slog.LevelInfo, auth.ReadOnly, 0}, {slog.LevelDebug, auth.ReadWrite, 2}} {
		var logged bytes.Buffer
		slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: test.level})))
		for range 2 { // the second connection comes too soon to be another agent's
			call(t, connectMCP(t, server, keys[test.access]), "get_status", nil)
		}
		connected := `level=INFO msg="An AI agent connected to the MCP server" agent=test version=1 by="` + test.access.Name() + ` API key"`
		used := `level=DEBUG msg="An AI agent used a tool"`
		if text := logged.String(); strings.Count(text, connected) != 1 || strings.Count(text, used) != test.tools {
			t.Errorf("%s: got %s", test.level, text)
		}
		if strings.Contains(logged.String(), keys[test.access]) {
			t.Error("the key was logged")
		}
	}
}

func TestMCPHandshakeOfOlderAgentsIsLogged(t *testing.T) {
	s := newSite(t)
	server, keys := s.serveMCP()
	var logged bytes.Buffer
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, server.URL+mcpPath, strings.NewReader(
		`{"jsonrpc":"2.0","id":1,"method":"initialize",`+ //nolint:misspell // the protocol's own spelling
			`"params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"old","version":"3"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	response, err := (&http.Client{Transport: proxied{keys[auth.ReadOnly]}}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	_ = response.Body.Close()
	if !strings.Contains(logged.String(), "agent=old version=3") {
		t.Errorf("got %d and %s", response.StatusCode, logged.String())
	}
}

type foundDevices struct {
	Found   int           `json:"found"`
	Devices []briefDevice `json:"devices"`
}

func TestMCPFindDevices(t *testing.T) {
	s := newSite(t)
	s.ask("POST", "/api/rooms", `{"name":"Kitchen"}`, 201)
	s.ask("POST", "/api/rooms", `{"name":"Office"}`, 201)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a","name":"TV"}`, 201)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0b","name":"Kettle & toaster"}`, 201)
	s.ask("PATCH", "/api/devices/2", `{"roomId":1,"vendorName":"Acme","known":true}`, 200)
	s.ask("PATCH", "/api/devices/1", `{"known":false}`, 200)
	s.seen("02:00:00:00:00:0a")
	// What the app itself never stores, as from a database that somebody changed
	if _, err := s.pool.Exec(t.Context(), `UPDATE device SET dns_name = E'tv\u202E.lan' WHERE id = 1`); err != nil {
		t.Fatal(err)
	}
	server, keys := s.serveMCP()
	session := connectMCP(t, server, keys[auth.ReadOnly])

	for _, test := range []struct {
		filter map[string]any
		want   []string
		found  int
	}{
		{map[string]any{}, []string{"Kettle & toaster", "TV"}, 2},
		{map[string]any{"limit": 1}, []string{"Kettle & toaster"}, 2},
		{map[string]any{"text": "ACME"}, []string{"Kettle & toaster"}, 1},
		{map[string]any{"text": "00:0A"}, []string{"TV"}, 1},
		{map[string]any{"text": "127.0.0"}, []string{"TV"}, 1},
		{map[string]any{"status": "online"}, []string{"TV"}, 1},
		{map[string]any{"room": "kitchen"}, []string{"Kettle & toaster"}, 1},
		{map[string]any{"room": "Office"}, []string{}, 0},
		{map[string]any{"known": false}, []string{"TV"}, 1},
		{map[string]any{"known": true, "status": "online"}, []string{}, 0},
	} {
		text, failed := call(t, session, "find_devices", test.filter)
		if failed {
			t.Errorf("%v gave %s", test.filter, text)
			continue
		}
		got, names := decode[foundDevices](t, text), []string{}
		for _, device := range got.Devices {
			names = append(names, device.Name)
		}
		if got.Found != test.found || !slices.Equal(names, test.want) {
			t.Errorf("%v gave %s", test.filter, text)
		}
		if strings.Contains(text, "\u202e") || strings.Contains(strings.ToLower(text), `\u202e`) || strings.Contains(text, `\u0026`) {
			t.Errorf("the text isn't readable: %s", text)
		}
	}
	for want, filter := range map[string]map[string]any{
		`there is no room "Attic"`: {"room": "Attic"}, "status must be": {"status": "asleep"}, "limit must be": {"limit": 1001},
	} {
		if text, failed := call(t, session, "find_devices", filter); !failed || !strings.Contains(text, want) {
			t.Errorf("%v gave %s", filter, text)
		}
	}
	if text, _ := call(t, session, "list_labels", nil); text != `{"deviceTypes":[],"owners":[],"rooms":["Kitchen","Office"]}` {
		t.Errorf("got %s", text)
	}
}

func TestMCPGetDevice(t *testing.T) {
	s, _ := newHomeboxSite(t)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	s.ask("PATCH", "/api/devices/1", `{"notes":"In the attic"}`, 200)
	server, keys := s.serveMCP()
	for access := range keys {
		session := connectMCP(t, server, keys[access])
		text, failed := call(t, session, "get_device", map[string]any{"id": 1})
		for _, want := range []string{
			`"name":"NAS"`, `"notes":"In the attic"`, `"mac":"02:00:00:00:00:0a"`, `"uptime":[{"days":1,`, `"value":"Acme"`,
			`"photos":[{"id":"` + nasPhoto + `","title":"a.png"}]`, `"documents":[{"id":"` + nasReceipt + `","title":"shop.pdf"`,
		} {
			if failed || !strings.Contains(text, want) {
				t.Errorf("%s isn't in %s", want, text)
			}
		}
		if text, failed = call(t, session, "get_device", map[string]any{"id": 9}); !failed || text != "there is no device with id 9" {
			t.Errorf("got %s", text)
		}
		text, failed = call(t, session, "get_status", nil)
		if failed || !strings.Contains(text, `"version":"1.2.3"`) || strings.Contains(text, "1.3.0") != (access == auth.ReadWrite) {
			t.Errorf("with the %s key got %s", access, text)
		}
	}
}

func TestMCPGetDeviceByName(t *testing.T) {
	s := newSite(t)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a","name":"TV"}`, 201)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0b","name":"Old TV"}`, 201)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0c","name":"Old PS5"}`, 201)
	server, keys := s.serveMCP()
	session := connectMCP(t, server, keys[auth.ReadOnly])
	for name, want := range map[string]string{
		"tv": `{"id":1,`, "ps5": `{"id":3,`, "02:00:00:00:00:0B": `{"id":2,`, "Kettle": `no device has "Kettle"`, "": "give the name or the id",
		"old": `2 devices match "old", so give an id: "Old TV" has id 2, "Old PS5" has id 3`,
	} {
		text, failed := call(t, session, "get_device", map[string]any{"name": name})
		if !strings.HasPrefix(text, want) || failed == strings.HasPrefix(want, "{") {
			t.Errorf("%q gave %s", name, text)
		}
	}
}

// openFile returns the last part of what the tool answers, which is the file, an error, or why this key can't open it.
func openFile(t *testing.T, session *mcp.ClientSession, device int, file string) any {
	t.Helper()
	result, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "open_file", Arguments: map[string]any{"id": device, "file": file}})
	if err != nil {
		t.Fatal(err)
	}
	if text, ok := result.Content[0].(*mcp.TextContent); !ok ||
		result.IsError != (len(result.Content) == 1 && !strings.HasPrefix(text.Text, "Not opened: ")) {
		t.Fatalf("got %+v", text)
	}
	return result.Content[len(result.Content)-1]
}

func TestMCPOpenFile(t *testing.T) {
	s, fake := newHomeboxSite(t)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0b","name":"Other"}`, 201)
	server, keys := s.serveMCP()
	reader, writer := connectMCP(t, server, keys[auth.ReadOnly]), connectMCP(t, server, keys[auth.ReadWrite])

	for _, session := range []*mcp.ClientSession{reader, writer} {
		if photo, ok := openFile(t, session, 1, nasPhoto).(*mcp.ImageContent); !ok || string(photo.Data) != picture || photo.MIMEType != "image/png" {
			t.Errorf("the photo is %+v", photo)
		}
	}
	if pdf, ok := openFile(t, writer, 1, nasReceipt).(*mcp.EmbeddedResource); !ok || string(pdf.Resource.Blob) != receipt ||
		pdf.Resource.MIMEType != inventory.TypePDF {
		t.Errorf("the receipt is %+v", pdf)
	}
	refused := func(session *mcp.ClientSession, device int, file, want string) {
		t.Helper()
		if text, ok := openFile(t, session, device, file).(*mcp.TextContent); !ok || !strings.Contains(text.Text, want) {
			t.Errorf("got %+v, want %s", text, want)
		}
	}
	refused(reader, 1, nasReceipt, "Not opened: this agent is connected with the viewer API key of LANCensus")
	refused(writer, 2, nasReceipt, "no photo or document") // another device's
	refused(writer, 1, nasThumb, "no photo or document")   // Homebox has it, but it isn't listed
	refused(writer, 1, "", "no photo or document")
	fake.down.Store(true)
	refused(writer, 1, nasReceipt, "Homebox didn't hand over the file. The user can open it at http")
	if small, ok := openFile(t, writer, 1, nasPhoto).(*mcp.ImageContent); !ok || string(small.Data) != picture {
		t.Errorf("without Homebox, the photo is %+v", small)
	}
}

func TestMCPHidesInternalErrors(t *testing.T) {
	s := newSite(t)
	server, keys := s.serveMCP()
	session := connectMCP(t, server, keys[auth.ReadOnly])
	if _, err := s.pool.Exec(t.Context(), "ALTER TABLE room RENAME TO gone"); err != nil {
		t.Fatal(err)
	}
	if text, failed := call(t, session, "find_devices", nil); !failed || text != "something went wrong: see the app's log" {
		t.Errorf("got %s", text)
	}
}
