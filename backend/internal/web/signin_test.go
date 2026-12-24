package web

import (
	"crypto/sha256"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
)

const testIssuer = "https://auth.example"

var boss = config.Password{Enabled: true, Username: "boss", Password: "twelve chars"}

// TestEveryRouteIsProtected tries each route as nobody, a viewer and an administrator.
func TestEveryRouteIsProtected(t *testing.T) {
	s := newSite(t)
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer, AdminGroup: "admins"}, boss, "http://app.example", time.Hour, s.api.Store)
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
		"GET /{$}", "GET /devices/{id}", "GET /labels", "GET /settings", "GET /about", "GET /logo", "GET /favicon", "GET /assets/{name}",
		"GET /icons/{name}",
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
		path = strings.NewReplacer("{$}", "", "{id}", "999", "{name}", "x").Replace(path)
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
		if got := ask(method, path, "viewer"); (got == http.StatusForbidden) != (method != http.MethodGet) || got == http.StatusUnauthorized {
			t.Errorf("%s as a viewer gave %d", pattern, got)
		}
		if got := ask(method, path, "admin"); got == http.StatusForbidden || got == http.StatusUnauthorized {
			t.Errorf("%s as an administrator gave %d", pattern, got)
		}
	}
	// What isn't a route tells a stranger nothing, and a viewer can't use another method
	for path, method := range map[string]string{"/api/nonsense": "GET", "/api/devices/": "GET", "/api/devices": "PUT"} {
		if got := ask(method, path, ""); got != http.StatusUnauthorized {
			t.Errorf("%s %s gave %d", method, path, got)
		}
	}
}

func TestMe(t *testing.T) {
	s := newSite(t)
	if got := s.ask("GET", "/api/me", "", 200); strings.TrimSpace(got) != `{"signIn":false,"oidc":false,"provider":"","password":false,"user":null}` {
		t.Errorf("got %s", got)
	}
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer, ProviderName: "Authelia"}, config.Password{}, "http://app.example", time.Hour, s.api.Store)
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
	if got := ask("GET", "/api/me"); got != `{"signIn":true,"oidc":true,"provider":"Authelia","password":false,"user":{"name":"Zoë","role":"viewer"}}` {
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
	if got := ask("POST", "/auth/password", `{"username":"boss","password":"wrong"}`, ""); got.Code != http.StatusForbidden || got.Header().Get("Set-Cookie") != "" {
		t.Errorf("got %d %s", got.Code, got.Body)
	}
	if got := ask("GET", "/api/me", "", ""); strings.TrimSpace(got.Body.String()) != `{"signIn":true,"oidc":false,"provider":"","password":true,"user":null}` {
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
