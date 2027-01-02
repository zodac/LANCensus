package web

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/store"
)

const testIssuer = "https://auth.example"

var boss = config.Password{Enabled: true, Username: "boss", Password: "twelve chars"}

// TestEveryRouteIsProtected tries each route as nobody, a viewer and an administrator.
func TestEveryRouteIsProtected(t *testing.T) {
	s := newSite(t)
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer, AdminGroup: "admins"}, boss, "http://app.example", time.Hour, s.api.Store)
	s.api.MCP = true
	handler, mux := newHandler(s.api.Store, s.api, fstest.MapFS{"index.html": {}})
	now := time.Now()
	for cookie, session := range map[string]auth.Session{
		"viewer":  {Issuer: testIssuer, Role: auth.Viewer, ExpiresAt: now.Add(time.Hour)},
		"admin":   {Issuer: testIssuer, Role: auth.Admin, ExpiresAt: now.Add(time.Hour)},
		"another": {Issuer: "https://old.example", Role: auth.Admin, ExpiresAt: now.Add(time.Hour)},
		"ended":   {Issuer: testIssuer, Role: auth.Admin, ExpiresAt: now.Add(time.Millisecond)},
	} {
		id := sha256.Sum256([]byte(cookie))
		if err := s.api.Store.SaveSession(t.Context(), id[:], session, now); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(5 * time.Millisecond)
	ask := func(method, path, cookie string) int {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
		request.AddCookie(&http.Cookie{Name: "lancensus-session", Value: cookie})
		handler.ServeHTTP(recorder, request)
		return recorder.Code
	}

	needNothing := []string{
		"GET /healthz", "GET /auth/login", "GET /auth/callback", "POST /auth/logout", "POST /auth/password", "GET /api/me",
		"GET /{$}", "GET /devices/{id}", "GET /labels", "GET /settings", "GET /api-docs", "GET /logo", "GET /favicon",
		"GET /favicon.ico", "GET /apple-touch-icon.png", "GET /manifest.webmanifest", "GET /assets/{name}", "GET /icons/{name}",
	}
	if len(mux.patterns) < 30 || len(needNothing) != len(open) {
		t.Fatalf("%d routes, of which %d are open", len(mux.patterns), len(open))
	}
	for _, pattern := range needNothing {
		if !open[pattern] {
			t.Errorf("%s isn't open", pattern)
		}
	}
	for _, pattern := range mux.patterns {
		method, path, _ := strings.Cut(pattern, " ")
		path = strings.NewReplacer("{$}", "", "{id}", "999", "{name}", "x", "{photo}", "x", "{access}", "read-only").Replace(path)
		if open[pattern] {
			if got := ask(method, path, ""); got == http.StatusUnauthorized || got == http.StatusForbidden {
				t.Errorf("%s gave %d", pattern, got)
			}
			continue
		}
		for _, cookie := range []string{"", "guess", "another", "ended"} {
			if got := ask(method, path, cookie); got != http.StatusUnauthorized {
				t.Errorf("%s with cookie %q gave %d", pattern, cookie, got)
			}
		}
		refused := (method != http.MethodGet && pattern != "POST /mcp") || slices.Contains([]string{
			"GET /api/notifications", "GET /api/backup", "GET /api/api-keys", "GET /api/openapi.json", "GET /swagger-ui",
			"GET /api/inventory/fields", "GET /api/inventory/items",
		}, pattern)
		if got := ask(method, path, "viewer"); (got == http.StatusForbidden) != refused || got == http.StatusUnauthorized {
			t.Errorf("%s as a viewer gave %d", pattern, got)
		}
		if got := ask(method, path, "admin"); got == http.StatusForbidden || got == http.StatusUnauthorized {
			t.Errorf("%s as an administrator gave %d", pattern, got)
		}
	}
	if got := ask("HEAD", "/api/notifications", "viewer"); got != http.StatusForbidden {
		t.Errorf("HEAD /api/notifications as a viewer gave %d", got)
	}
	// What isn't a route tells a stranger nothing, and a viewer can't use another method
	for path, method := range map[string]string{"/api/nonsense": "GET", "/api/devices/": "GET", "/api/devices": "PUT"} {
		if got := ask(method, path, ""); got != http.StatusUnauthorized {
			t.Errorf("%s %s gave %d", method, path, got)
		}
	}
}

func TestOnlyAdministratorsHearOfANewerVersion(t *testing.T) {
	s := newSite(t)
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer}, config.Password{}, "http://app.example", time.Hour, s.api.Store)
	handler := Handler(s.api.Store, s.api, fstest.MapFS{})
	for role, want := range map[auth.Role]string{auth.Viewer: `"newerVersion":""`, auth.Admin: `"newerVersion":"1.3.0"`} {
		id := sha256.Sum256([]byte(role))
		session := auth.Session{Issuer: testIssuer, Role: role, ExpiresAt: time.Now().Add(time.Hour)}
		if err := s.api.Store.SaveSession(t.Context(), id[:], session, time.Now()); err != nil {
			t.Fatal(err)
		}
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/status", http.NoBody)
		request.AddCookie(&http.Cookie{Name: "lancensus-session", Value: string(role)})
		handler.ServeHTTP(recorder, request)
		if got := recorder.Body.String(); !strings.Contains(got, want) {
			t.Errorf("as %s got %s", role, got)
		}
	}
}

func TestMe(t *testing.T) {
	s := newSite(t)
	if got := s.ask("GET", "/api/me", "", 200); strings.TrimSpace(got) != `{"signIn":false,"oidc":false,"provider":"","password":false,"user":null}` {
		t.Errorf("got %s", got)
	}
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer, ProviderName: "Authelia"}, config.Password{},
		"http://app.example", time.Hour, s.api.Store)
	id := sha256.Sum256([]byte("x"))
	if err := s.api.Store.SaveSession(t.Context(), id[:],
		auth.Session{Issuer: testIssuer, Name: "Zoë", Role: auth.Viewer, ExpiresAt: time.Now().Add(time.Hour)}, time.Now()); err != nil {
		t.Fatal(err)
	}
	handler := Handler(s.api.Store, s.api, fstest.MapFS{})
	ask := func(method, path string) string {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
		request.AddCookie(&http.Cookie{Name: "lancensus-session", Value: "x"})
		handler.ServeHTTP(recorder, request)
		return strings.TrimSpace(recorder.Body.String())
	}
	want := `{"signIn":true,"oidc":true,"provider":"Authelia","password":false,"user":{"name":"Zoë","role":"viewer"}}`
	if got := ask("GET", "/api/me"); got != want {
		t.Errorf("got %s", got)
	}
	if got := ask("POST", "/auth/logout"); got != `{"to":"/?sign-in=out"}` {
		t.Errorf("got %s", got)
	}
	if got := ask("GET", "/api/me"); got != `{"signIn":true,"oidc":true,"provider":"Authelia","password":false,"user":null}` {
		t.Errorf("got %s", got)
	}
}

func TestPasswordAPI(t *testing.T) {
	s := newSite(t)
	s.api.Auth = auth.New(config.OIDC{}, boss, "", time.Hour, s.api.Store)
	handler := Handler(s.api.Store, s.api, fstest.MapFS{})
	ask := func(method, path, body, cookie string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.Header.Set("Cookie", cookie)
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	if got := ask("POST", "/auth/password", `{"username":"boss","password":"wrong"}`, ""); got.Code != http.StatusForbidden ||
		got.Header().Get("Set-Cookie") != "" {
		t.Errorf("got %d %s", got.Code, got.Body)
	}
	want := `{"signIn":true,"oidc":false,"provider":"","password":true,"user":null}`
	if got := ask("GET", "/api/me", "", ""); strings.TrimSpace(got.Body.String()) != want {
		t.Errorf("got %s", got.Body)
	}
	if got := ask("GET", "/auth/login", "", ""); got.Code == http.StatusSeeOther || got.Code == http.StatusInternalServerError {
		t.Errorf("without a provider, /auth/login gave %d", got.Code)
	}
	got := ask("POST", "/auth/password", `{"username":"boss","password":"twelve chars"}`, "")
	cookie, _, _ := strings.Cut(got.Header().Get("Set-Cookie"), ";")
	if got.Code != http.StatusNoContent || cookie == "" {
		t.Fatalf("got %d %s", got.Code, got.Body)
	}
	if got = ask("POST", "/api/scan", "", cookie); got.Code != http.StatusAccepted {
		t.Errorf("got %d %s", got.Code, got.Body)
	}
	// Turning it off ends its sessions too
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer}, config.Password{}, "https://app.example", time.Hour, s.api.Store)
	handler = Handler(s.api.Store, s.api, fstest.MapFS{})
	if got = ask("POST", "/api/scan", "", cookie); got.Code != http.StatusUnauthorized {
		t.Errorf("got %d %s", got.Code, got.Body)
	}
	if got = ask("POST", "/auth/password", `{"username":"boss","password":"twelve chars"}`, ""); got.Code == http.StatusNoContent {
		t.Error("it still works when it is off")
	}
}

// A change is logged even if the device can't be read afterwards.
func TestChangesAreLoggedBeforeAFailure(t *testing.T) {
	s := newSite(t)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a"}`, http.StatusCreated)
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0b"}`, http.StatusCreated)
	var logged strings.Builder
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)
	// Reading a device needs this column, and changing one doesn't
	if _, err := s.pool.Exec(t.Context(), "ALTER TABLE device_mac RENAME COLUMN tracked_from TO gone"); err != nil {
		t.Fatal(err)
	}
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0c"}`, http.StatusInternalServerError)
	s.ask("PATCH", "/api/devices/1", `{"name":"TV"}`, http.StatusInternalServerError)
	for _, want := range []string{`msg="Added a device" id=3`, `msg="Edited a device" id=1`} {
		if !strings.Contains(logged.String(), want) {
			t.Errorf("%s isn't in the log: %s", want, logged.String())
		}
	}
}

func TestActionsAreLogged(t *testing.T) {
	s := newSite(t)
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer}, config.Password{}, "http://app.example", time.Hour, s.api.Store)
	s.api.Wake = func(name string, _ net.HardwareAddr) error {
		if name == "eth1" {
			return errors.New("cable out")
		}
		return nil
	}
	for cookie, role := range map[string]auth.Role{"a": auth.Admin, "v": auth.Viewer} {
		id := sha256.Sum256([]byte(cookie))
		if err := s.api.Store.SaveSession(t.Context(), id[:],
			auth.Session{Issuer: testIssuer, Name: "Zoe", Role: role, ExpiresAt: time.Now().Add(time.Hour)}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	var logged strings.Builder
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	defer slog.SetDefault(before)
	handler := Handler(s.api.Store, s.api, fstest.MapFS{})
	// do sends a request, checks that the log has each text, and returns the answer
	do := func(cookie, method, path, body string, want ...string) string {
		t.Helper()
		logged.Reset()
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		request.AddCookie(&http.Cookie{Name: "lancensus-session", Value: cookie})
		handler.ServeHTTP(recorder, request)
		for _, text := range want {
			if !strings.Contains(logged.String(), text) {
				t.Errorf("%s %s: %s isn't in the log: %s", method, path, text, logged.String())
			}
		}
		return recorder.Body.String()
	}
	add := func(mac, name string) string {
		t.Helper()
		added := decode[store.Device](t, do("a", "POST", "/api/devices", fmt.Sprintf(`{"mac":%q,"name":%q}`, mac, name),
			"level=INFO", `"Added a device"`, "name="+name, "macs="+strings.ToUpper(mac), "by=Zoe"))
		return fmt.Sprintf("/api/devices/%d", added.ID)
	}
	tv, phone := add("02:00:00:00:00:0c", "TV"), add("02:00:00:00:00:0b", "Phone")
	do("a", "PATCH", tv, `{"name":"Telly"}`, "level=INFO", `"Edited a device"`, "name=Telly", "by=Zoe")
	do("a", "POST", tv+"/merge", `{"ids":[`+strings.TrimPrefix(phone, "/api/devices/")+`]}`,
		`"Merged devices"`, "name=Telly", "merged=Phone", "mergedMACs=02:00:00:00:00:0B", "by=Zoe")
	do("a", "POST", tv+"/split", `{"mac":"02:00:00:00:00:0b"}`, `"Split a device"`, "macs=02:00:00:00:00:0B", "by=Zoe")
	do("a", "POST", tv+"/wake", "", "level=WARN", `error="cable out"`, `"Sent a Wake-on-LAN packet"`, "by=Zoe")
	s.seen("02:00:00:00:00:0c")
	do("a", "POST", "/api/port-scan", `{"deviceId":`+strings.TrimPrefix(tv, "/api/devices/")+`,"to":1}`,
		`"Starting a port scan"`, "name=Telly", "ip=127.0.0.1", "by=Zoe")
	do("a", "GET", "/api/port-scan?wait=45", "")
	do("a", "POST", "/api/port-scan", `{"allDevices":true,"to":1}`, `"Starting a port scan of all devices"`, "devices=1", "by=Zoe")
	do("a", "GET", "/api/port-scan?wait=45", "")
	do("a", "DELETE", tv, "", "level=INFO", `"Deleted a device"`, "name=Telly", "macs=02:00:00:00:00:0C", "by=Zoe")
	do("a", "GET", "/api/backup", "", `"Sending a backup"`, "by=Zoe")

	for path, kind := range map[string]string{"/api/device-types": `"device type"`, "/api/owners": "owner", "/api/rooms": "room"} {
		label := decode[store.Label](t, do("a", "POST", path, `{"name":"Old"}`, "level=INFO", `"Added a label"`, "kind="+kind, "name=Old", "by=Zoe"))
		one := fmt.Sprintf("%s/%d", path, label.ID)
		do("a", "PATCH", one, `{"name":"New"}`, "level=INFO", `"Edited a label"`, "kind="+kind, "name=New", "by=Zoe")
		do("a", "DELETE", one, "", "level=INFO", `"Deleted a label"`, "kind="+kind, "name=New", "by=Zoe")
	}
	const test = `{"url":"http://user:hunter2@apprise/notify/key","tag":"home"}`
	do("a", "POST", "/api/notifications/test", test, "level=INFO", `"Sent a test notification"`, "tag=home", "by=Zoe")
	s.notifier.failure = errors.New("apprise answered 403 Forbidden")
	failed := do("a", "POST", "/api/notifications/test", test, "level=ERROR", `"A test notification wasn't sent"`, "tag=home",
		`error="apprise answered 403 Forbidden"`, "by=Zoe")
	if want := `{"error":"the test notification was unsuccessful, see the logs for more details"}`; strings.TrimSpace(failed) != want {
		t.Errorf("got %s, want %s", failed, want)
	}
	if strings.Contains(logged.String(), "hunter2") || strings.Contains(logged.String(), "notify/key") {
		t.Errorf("the log has the notification address: %s", logged.String())
	}
	do("v", "POST", "/api/scan", "", "level=DEBUG", `"A request was refused"`)
	do("a", "POST", "/auth/logout", "", "level=INFO", `"Signed out"`, "name=Zoe")
}
