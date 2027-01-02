package web

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
)

// testAppURL has the Host that httptest gives a request.
const testAppURL = "http://example.com"

type fakeDatabase struct{ err error }

func (f fakeDatabase) Ping(context.Context) error { return f.err }

func TestHealth(t *testing.T) {
	for _, test := range []struct {
		method, path string
		err          error
		want         int
		body         string
	}{
		{http.MethodGet, "/healthz", nil, http.StatusOK, `{"status":"OK"}`},
		{http.MethodGet, "/healthz", errors.New("password=hunter2"), http.StatusServiceUnavailable, ""},
		{http.MethodPost, "/healthz", nil, http.StatusMethodNotAllowed, ""},
		{http.MethodGet, "/", nil, http.StatusNotFound, ""},
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), test.method, test.path, http.NoBody)
		Handler(fakeDatabase{test.err}, &API{AppURL: testAppURL}, fstest.MapFS{}).ServeHTTP(recorder, request)
		if recorder.Code != test.want {
			t.Errorf("%s %s with error %v: got %d, want %d", test.method, test.path, test.err, recorder.Code, test.want)
		}
		if test.path == "/healthz" && test.method == http.MethodGet && strings.TrimSpace(recorder.Body.String()) != test.body {
			t.Errorf("with error %v: got %q, want %q", test.err, recorder.Body, test.body)
		}
	}
}

func TestDatabaseOutageIsLoggedOnce(t *testing.T) {
	var logged strings.Builder
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)
	database := &fakeDatabase{}
	check := checkDatabase(database)
	ask := func(ctx context.Context) {
		check(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "/healthz", http.NoBody))
	}
	gone, leave := context.WithCancel(t.Context())
	leave()
	ask(t.Context())
	database.err = errors.New("down")
	ask(gone) // tells nothing
	if logged.Len() != 0 {
		t.Errorf("logged before the outage: %s", logged.String())
	}
	for range 3 {
		ask(t.Context())
	}
	database.err = nil
	for range 3 {
		ask(t.Context())
	}
	if text := logged.String(); strings.Count(text, "msg=") != 2 || !strings.Contains(text, "The health check failed") ||
		!strings.Contains(text, "The health check works again") {
		t.Errorf("got %s", text)
	}
}

// A request that never ends is cut off, as it would otherwise hold on to the database.
func TestShutdownCutsOffSlowRequests(t *testing.T) {
	began, ended := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(began)
		<-r.Context().Done()
		close(ended)
	}))
	defer server.Close()
	go func() {
		request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL, http.NoBody)
		if err != nil {
			return
		}
		if response, err := server.Client().Do(request); err == nil {
			_ = response.Body.Close()
		}
	}()
	<-began
	if err := shutDown(t.Context(), server.Config, 50*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("got %v", err)
	}
	select {
	case <-ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the request goes on")
	}
}

func TestServeAndCheckHealth(t *testing.T) {
	// A free port, on every address, as the default setting is
	probe, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp4", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	address := probe.Addr().String()
	if err = probe.Close(); err != nil {
		t.Fatal(err)
	}
	if err = CheckHealth(t.Context(), address); err == nil {
		t.Error("healthy with no server running")
	}

	ctx, stop := context.WithCancel(t.Context())
	done := make(chan error, 1)
	ready := make(chan struct{})
	go func() {
		done <- Serve(ctx, address, Handler(fakeDatabase{}, &API{AppURL: testAppURL}, fstest.MapFS{}), time.Now(), func() { close(ready) })
	}()
	select {
	case <-ready:
	case err = <-done:
		t.Fatalf("it ended before it was ready: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("it is never ready")
	}
	if err = CheckHealth(t.Context(), address); err != nil {
		t.Errorf("it can't be reached when it is ready: %v", err)
	}
	stop()
	if err = <-done; err != nil {
		t.Errorf("didn't stop cleanly: %v", err)
	}
}

func TestUptimeText(t *testing.T) {
	for _, test := range []struct {
		uptime time.Duration
		want   string
	}{
		{900 * time.Millisecond, "0s"},
		{61 * time.Second, "1m 1s"},
		{time.Hour, "1h 0m 0s"},
		{75*time.Hour + 4*time.Minute + time.Second, "3d 3h 4m 1s"},
	} {
		if got := uptimeText(test.uptime); got != test.want {
			t.Errorf("%s is %q, want %q", test.uptime, got, test.want)
		}
	}
}

func TestCheckHealthFailsWithTheDatabase(t *testing.T) {
	server := httptest.NewServer(Handler(fakeDatabase{errors.New("down")}, &API{AppURL: testAppURL}, fstest.MapFS{}))
	defer server.Close()
	if err := CheckHealth(t.Context(), server.Listener.Addr().String()); err == nil {
		t.Error("healthy with the database down")
	}
}

func TestSlowBody(t *testing.T) {
	const timeout = 100 * time.Millisecond
	routes := http.NewServeMux()
	routes.HandleFunc("/reads", func(w http.ResponseWriter, r *http.Request) {
		if _, err := readBody(r, largestBody); err != nil {
			writeError(w, r, err)
		}
	})
	routes.HandleFunc("/ignores", func(http.ResponseWriter, *http.Request) {})
	// The limit is for the body, and not for the answer to it
	routes.HandleFunc("/answers-slowly", func(w http.ResponseWriter, r *http.Request) {
		_, err := readBody(r, largestBody)
		time.Sleep(3 * timeout)
		if err = errors.Join(err, r.Context().Err()); err != nil {
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	server := httptest.NewServer(limitBody(timeout, routes))
	defer server.Close()
	for _, test := range []struct {
		path, body string
		want       int
	}{
		{"/reads", "{", http.StatusRequestTimeout},
		{"/reads", "{}", http.StatusOK},
		{"/ignores", "{", http.StatusOK},
		{"/answers-slowly", "{}", http.StatusOK},
	} {
		connection, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		_ = connection.SetDeadline(time.Now().Add(5 * time.Second))
		_, err = fmt.Fprintf(connection, "POST %s HTTP/1.1\r\nHost: x\r\nContent-Type: application/json\r\nContent-Length: 2\r\n\r\n%s",
			test.path, test.body)
		if err != nil {
			t.Fatal(err)
		}
		response, err := http.ReadResponse(bufio.NewReader(connection), nil)
		if err != nil {
			t.Errorf("%s with %q: %v", test.path, test.body, err)
		} else {
			if response.StatusCode != test.want {
				t.Errorf("%s with %q: got %d, want %d", test.path, test.body, response.StatusCode, test.want)
			}
			_ = response.Body.Close()
		}
		_ = connection.Close()
	}
}

func TestForeignHost(t *testing.T) {
	password := auth.New(config.OIDC{}, boss, "", time.Hour, nil)
	for _, test := range []struct {
		host, appURL string
		auth         *auth.Auth
		path         string
		want         int
	}{
		{"192.168.1.5:8282", "", nil, "/labels", http.StatusOK},
		{"[fd00::5]:8282", "", nil, "/labels", http.StatusOK},
		{"localhost", "", nil, "/labels", http.StatusOK},
		{"NAS:8282", "", nil, "/labels", http.StatusOK},
		{"nas.lan.:8282", "", nil, "/labels", http.StatusOK},
		{"lan.example.com", "https://LAN.example.com", nil, "/labels", http.StatusOK},
		{"evil.example:8282", "", nil, "/labels", http.StatusForbidden},
		{"evil.example", "https://lan.example.com", nil, "/api/me", http.StatusForbidden},
		{"192.168.1.5.evil.example", "", nil, "/labels", http.StatusForbidden},
		{"evil.example:x", "", nil, "/labels", http.StatusForbidden},
		{"", "", nil, "/labels", http.StatusForbidden},
		{"evil.example", "", nil, "/healthz", http.StatusOK},
		{"lan.example.com", "", password, "/labels", http.StatusOK}, // a sign-in protects it
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, http.NoBody)
		request.Host = test.host
		Handler(fakeDatabase{}, &API{AppURL: test.appURL, Auth: test.auth}, fstest.MapFS{"index.html": {}}).ServeHTTP(recorder, request)
		if recorder.Code != test.want {
			t.Errorf("%s at %q with APP_URL %q: got %d, want %d", test.path, test.host, test.appURL, recorder.Code, test.want)
		}
	}
}

func TestEveryAnswerHasTheSecurityHeaders(t *testing.T) {
	handler := Handler(fakeDatabase{}, &API{AppURL: testAppURL}, fstest.MapFS{"index.html": {}})
	for name, change := range map[string]func(*http.Request){
		"a page":            func(*http.Request) {},
		"another site's":    func(r *http.Request) { r.Method = http.MethodPost; r.Header.Set("Origin", "https://evil.example") },
		"an unknown host's": func(r *http.Request) { r.Host = "evil.example" },
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		change(request)
		handler.ServeHTTP(recorder, request)
		for header, want := range map[string]string{
			"Content-Security-Policy": contentPolicy, "Cross-Origin-Resource-Policy": "same-origin", "Referrer-Policy": "same-origin",
			"X-Content-Type-Options": "nosniff",
		} {
			if got := recorder.Header().Get(header); got != want {
				t.Errorf("%s: %s is %q", name, header, got)
			}
		}
	}
}

func TestAnswersAreReadable(t *testing.T) {
	answer := httptest.NewRecorder()
	writeJSON(answer, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody), http.StatusOK, map[string]any{
		"name": "Zo\u00c3\u00ab \u202e\"\\<b>", "list": []string{"a\x00b\\", "plain", "a\nb"}, "number": 1.5,
	})
	want := `{"list":["ab\\","plain","a\nb"],"name":"Zoë \"\\\u003cb\u003e","number":1.5}`
	if got := strings.TrimSpace(answer.Body.String()); got != want {
		t.Errorf("got %s, not %s", got, want)
	}
}
