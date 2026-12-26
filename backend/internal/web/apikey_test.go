package web

import (
	"crypto/sha256"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
)

func TestAPIKeyNeedsASignIn(t *testing.T) {
	s := newSite(t)
	handler := Handler(s.api.Store, s.api, fstest.MapFS{})
	for _, method := range []string{http.MethodGet, http.MethodPost} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), method, "http://127.0.0.1/api/api-key", http.NoBody)
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s gave %d", method, recorder.Code)
		}
	}
}

func TestAPIKey(t *testing.T) {
	s := newSite(t)
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer}, config.Password{}, "https://app.example", time.Hour, s.api.Store)
	for cookie, role := range map[string]auth.Role{"admin": auth.Admin, "viewer": auth.Viewer} {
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
	ask := func(method, path, cookie, authorization string, want int) string {
		t.Helper()
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), method, path, http.NoBody)
		if cookie != "" {
			request.AddCookie(&http.Cookie{Name: "__Host-lancensus-session", Value: cookie})
		}
		if authorization != "" {
			request.Header.Set("Authorization", authorization)
		}
		handler.ServeHTTP(recorder, request)
		if recorder.Code != want {
			t.Errorf("%s %s with cookie %q and %q gave %d, want %d: %s", method, path, cookie, authorization, recorder.Code, want, recorder.Body)
		}
		return recorder.Body.String()
	}

	// Before there is one, nothing must match it
	if got := decode[apiKey](t, ask("GET", "/api/api-key", "admin", "", 200)); got.Key != "" {
		t.Errorf("there is a key already: %+v", got)
	}
	for _, sent := range []string{"Bearer", "Bearer ", "Bearer x", "Bearer null"} {
		ask("GET", "/api/backup", "", sent, 401)
	}

	first := decode[apiKey](t, ask("POST", "/api/api-key", "admin", "", 200)).Key
	if len(first) < 26 {
		t.Fatalf("the key is too short: %d", len(first))
	}
	if got := decode[apiKey](t, ask("GET", "/api/api-key", "admin", "", 200)); got.Key != first {
		t.Error("it isn't the key that was made")
	}
	ask("GET", "/api/backup", "", "Bearer "+first, 200)
	ask("GET", "/api/devices", "", "bearer "+first, 200)
	ask("POST", "/api/scan", "", "Bearer "+first, 202)
	if !strings.Contains(logged.String(), `msg="Sending a backup" by="API key"`) {
		t.Errorf("the log doesn't say that a script did it: %s", logged.String())
	}
	for _, sent := range []string{"", first, "Basic " + first, "Bearer " + first + "x", "Bearer " + strings.ToLower(first)} {
		ask("GET", "/api/backup", "", sent, 401)
	}
	// A reverse proxy may use the header itself
	ask("GET", "/api/backup", "admin", "Bearer of-the-proxy", 200)
	ask("GET", "/api/backup", "viewer", "Bearer of-the-proxy", 403)

	// Neither the key nor a viewer can read or replace it
	for _, method := range []string{"GET", "HEAD", "POST"} {
		ask(method, "/api/api-key", "", "Bearer "+first, 403)
		ask(method, "/api/api-key", "viewer", "", 403)
		ask(method, "/api/api-key", "", "", 401)
	}

	second := decode[apiKey](t, ask("POST", "/api/api-key", "admin", "", 200)).Key
	if second == first {
		t.Error("the key is still the same")
	}
	ask("GET", "/api/backup", "", "Bearer "+first, 401)
	ask("GET", "/api/backup", "", "Bearer "+second, 200)
	if strings.Contains(logged.String(), first) || strings.Contains(logged.String(), second) {
		t.Error("the log has the key")
	}
}
