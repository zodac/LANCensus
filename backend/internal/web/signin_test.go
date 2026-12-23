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

// TestEveryRouteIsProtected tries each route as nobody, a viewer and an administrator.
func TestEveryRouteIsProtected(t *testing.T) {
	s := newSite(t)
	s.api.Auth = auth.New(config.OIDC{IssuerURL: testIssuer, AdminGroup: "admins"}, "http://app.example", s.api.Store)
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
		"GET /healthz", "GET /auth/login", "GET /auth/callback", "POST /auth/logout", "GET /api/me",
		"GET /{$}", "GET /devices/{id}", "GET /labels", "GET /about", "GET /logo.svg", "GET /assets/{name}",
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
	if got := s.ask("GET", "/api/me", "", 200); strings.TrimSpace(got) != `{"signIn":false,"provider":"","user":null}` {
		t.Errorf("got %s", got)
	}
	s.api.Auth = auth.New(config.OIDC{IssuerURL: testIssuer, ProviderName: "Authelia"}, "http://app.example", s.api.Store)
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
	if got := ask("GET", "/api/me"); got != `{"signIn":true,"provider":"Authelia","user":{"name":"Zoë","role":"viewer"}}` {
		t.Errorf("got %s", got)
	}
	if got := ask("POST", "/auth/logout"); got != `{"to":"/"}` {
		t.Errorf("got %s", got)
	}
	if got := ask("GET", "/api/me"); got != `{"signIn":true,"provider":"Authelia","user":null}` {
		t.Errorf("got %s", got)
	}
}
