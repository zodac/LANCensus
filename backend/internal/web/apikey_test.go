package web

import (
	"crypto/sha256"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/store"
)

func TestAPIKeyNeedsASignIn(t *testing.T) {
	s := newSite(t)
	handler := Handler(s.api.Store, s.api, fstest.MapFS{})
	for method, path := range map[string]string{"GET": "/api/api-keys", "POST": "/api/api-keys/read-only", "DELETE": "/api/api-keys/read-only"} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), method, "http://127.0.0.1"+path, http.NoBody)
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusNotFound {
			t.Errorf("%s gave %d", method, recorder.Code)
		}
	}
}

func TestAPIKeys(t *testing.T) {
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
		checkDescribed(t, method, path, "", recorder.Result(), recorder.Body.Bytes())
		return recorder.Body.String()
	}

	// Before there are any, nothing must match them
	if got := decode[apiKeys](t, ask("GET", "/api/api-keys", "admin", "", 200)); got != (apiKeys{}) {
		t.Errorf("there is a key already: %+v", got)
	}
	for _, sent := range []string{"Bearer", "Bearer ", "Bearer x", "Bearer null"} {
		ask("GET", "/api/backup", "", sent, 401)
	}

	write := decode[apiKey](t, ask("POST", "/api/api-keys/read-write", "admin", "", 200)).Key
	read := decode[apiKey](t, ask("POST", "/api/api-keys/read-only", "admin", "", 200)).Key
	if len(write) < 26 || len(read) < 26 || read == write {
		t.Fatalf("the keys are too short, or the same: %d and %d", len(write), len(read))
	}
	if got := decode[apiKeys](t, ask("GET", "/api/api-keys", "admin", "", 200)); got != (apiKeys{ReadOnly: read, ReadWrite: write}) {
		t.Error("they aren't the keys that were made")
	}
	ask("POST", "/api/api-keys/nonsense", "admin", "", 404)
	ask("DELETE", "/api/api-keys/nonsense", "admin", "", 404)

	// Both read, and get the same backup
	s.seen("aa:bb:cc:00:11:22")
	backups := map[string]store.Backup{}
	for name, key := range map[string]string{"read-only": read, "read-write": write} {
		ask("GET", "/api/devices", "", "bearer "+key, 200)
		ask("GET", "/api/openapi.json", "", "Bearer "+key, 200)
		backup := decode[store.Backup](t, ask("GET", "/api/backup", "", "Bearer "+key, 200))
		backup.CreatedAt = time.Time{}
		backups[name] = backup
		if !strings.Contains(logged.String(), `msg="Sending a backup" by="`+name+` API key"`) {
			t.Errorf("the log doesn't say that the %s key did it: %s", name, logged.String())
		}
	}
	if len(backups["read-only"].Devices) != 1 || !reflect.DeepEqual(backups["read-only"], backups["read-write"]) {
		t.Errorf("the backups differ: %+v", backups)
	}

	// Only one of them does more
	ask("POST", "/api/scan", "", "Bearer "+read, 403)
	ask("POST", "/api/restore", "", "Bearer "+read, 403)
	ask("DELETE", "/api/devices/1", "", "Bearer "+read, 403)
	ask("GET", "/api/notifications", "", "Bearer "+read, 403)
	ask("GET", "/api/notifications", "", "Bearer "+write, 200)
	ask("POST", "/api/scan", "", "Bearer "+write, 202)

	for _, sent := range []string{"", read, "Basic " + read, "Bearer " + read + "x", "Bearer " + strings.ToLower(read)} {
		ask("GET", "/api/backup", "", sent, 401)
	}
	// A reverse proxy may use the header itself
	ask("GET", "/api/backup", "admin", "Bearer of-the-proxy", 200)
	ask("GET", "/api/backup", "viewer", "Bearer of-the-proxy", 403)

	// Neither a key nor a viewer can read, replace or delete them
	for method, path := range map[string]string{
		"GET": "/api/api-keys", "HEAD": "/api/api-keys", "POST": "/api/api-keys/read-only", "DELETE": "/api/api-keys/read-only",
	} {
		ask(method, path, "", "Bearer "+read, 403)
		ask(method, path, "", "Bearer "+write, 403)
		ask(method, path, "viewer", "", 403)
		ask(method, path, "", "", 401)
	}

	// Replacing or deleting one leaves the other
	second := decode[apiKey](t, ask("POST", "/api/api-keys/read-only", "admin", "", 200)).Key
	ask("GET", "/api/backup", "", "Bearer "+read, 401)
	ask("GET", "/api/backup", "", "Bearer "+second, 200)
	ask("DELETE", "/api/api-keys/read-write", "admin", "", 204)
	ask("GET", "/api/backup", "", "Bearer "+write, 401)
	ask("GET", "/api/backup", "", "Bearer "+second, 200)
	if got := decode[apiKeys](t, ask("GET", "/api/api-keys", "admin", "", 200)); got != (apiKeys{ReadOnly: second}) {
		t.Error("deleting a key left it, or changed the other")
	}
	for _, key := range []string{read, write, second} {
		if strings.Contains(logged.String(), key) {
			t.Error("the log has a key")
		}
	}
}
