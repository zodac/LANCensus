package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
	"time"
)

type fakeDatabase struct{ err error }

func (f fakeDatabase) Ping(context.Context) error { return f.err }

func TestHealth(t *testing.T) {
	for _, test := range []struct {
		method, path string
		err          error
		want         int
	}{
		{http.MethodGet, "/healthz", nil, http.StatusOK},
		{http.MethodGet, "/healthz", errors.New("password=hunter2"), http.StatusServiceUnavailable},
		{http.MethodPost, "/healthz", nil, http.StatusMethodNotAllowed},
		{http.MethodGet, "/", nil, http.StatusNotFound},
	} {
		recorder := httptest.NewRecorder()
		Handler(fakeDatabase{test.err}, &API{}, fstest.MapFS{}).ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), test.method, test.path, http.NoBody))
		if recorder.Code != test.want {
			t.Errorf("%s %s with error %v: got %d, want %d", test.method, test.path, test.err, recorder.Code, test.want)
		}
		if test.path == "/healthz" && test.method == http.MethodGet && recorder.Body.Len() != 0 {
			t.Errorf("the answer gives details: %q", recorder.Body)
		}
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
	go func() { done <- Serve(ctx, address, Handler(fakeDatabase{}, &API{}, fstest.MapFS{})) }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
		if err = CheckHealth(t.Context(), address); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
	}
	stop()
	if err = <-done; err != nil {
		t.Errorf("didn't stop cleanly: %v", err)
	}
}

func TestCheckHealthFailsWithTheDatabase(t *testing.T) {
	server := httptest.NewServer(Handler(fakeDatabase{errors.New("down")}, &API{}, fstest.MapFS{}))
	defer server.Close()
	if err := CheckHealth(t.Context(), server.Listener.Addr().String()); err == nil {
		t.Error("healthy with the database down")
	}
}
