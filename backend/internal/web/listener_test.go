package web

import (
	"bufio"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func serveLimited(t *testing.T, most int, stalled time.Duration, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.Listener = limitConnections(server.Listener, most, stalled)
	server.Start()
	t.Cleanup(server.Close)
	return server.Listener.Addr().String()
}

func dial(t *testing.T, address, request string) net.Conn {
	t.Helper()
	connection, err := (&net.Dialer{}).DialContext(t.Context(), "tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = connection.Close() })
	if _, err = io.WriteString(connection, request); err != nil {
		t.Fatal(err)
	}
	return connection
}

func TestConnectionsAreLimited(t *testing.T) {
	const request = "GET / HTTP/1.1\r\nHost: x\r\n\r\n"
	address := serveLimited(t, 2, time.Minute, func(http.ResponseWriter, *http.Request) {})
	answered := func(connection net.Conn, wait time.Duration) error {
		_ = connection.SetReadDeadline(time.Now().Add(wait))
		response, err := http.ReadResponse(bufio.NewReader(connection), nil)
		if err != nil {
			return err
		}
		return response.Body.Close()
	}
	first, second := dial(t, address, request), dial(t, address, request)
	if err := errors.Join(answered(first, 5*time.Second), answered(second, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	third := dial(t, address, request)
	if err := answered(third, 200*time.Millisecond); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Errorf("a third connection didn't wait: %v", err)
	}
	_ = first.Close()
	if err := answered(third, 5*time.Second); err != nil {
		t.Errorf("a third connection wasn't answered after another closed: %v", err)
	}
}

func TestClosingAFullListener(t *testing.T) {
	inner, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	listener := limitConnections(inner, 0, time.Minute)
	done := make(chan error, 1)
	go func() {
		_, refused := listener.Accept()
		done <- refused
	}()
	if err = errors.Join(listener.Close(), listener.Close()); err != nil {
		t.Error(err)
	}
	select {
	case err = <-done:
		if !errors.Is(err, net.ErrClosed) {
			t.Errorf("got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("it still waits for a connection")
	}
}

func TestStalledConnectionsEnd(t *testing.T) {
	const stalled = 200 * time.Millisecond
	content := strings.Repeat("x", 32<<20) // more than the system holds for a connection
	failed := make(chan error, 1)
	address := serveLimited(t, 2, stalled, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slowly" { // each part in time, but not all of them together
			for range 4 {
				time.Sleep(stalled / 2)
				_, _ = io.WriteString(w, "part")
				_ = http.NewResponseController(w).Flush()
			}
			return
		}
		_, err := io.WriteString(w, content)
		failed <- err
	})
	dial(t, address, "GET / HTTP/1.1\r\nHost: x\r\n\r\n") // and never reads
	select {
	case err := <-failed:
		if !errors.Is(err, os.ErrDeadlineExceeded) {
			t.Errorf("got %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("a connection that reads nothing stays")
	}

	connection := dial(t, address, "GET /slowly HTTP/1.1\r\nHost: x\r\nConnection: close\r\n\r\n")
	_ = connection.SetReadDeadline(time.Now().Add(5 * time.Second))
	response, err := http.ReadResponse(bufio.NewReader(connection), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	if got, err := io.ReadAll(response.Body); err != nil || string(got) != strings.Repeat("part", 4) {
		t.Errorf("a slow answer was cut off: %q, error %v", got, err)
	}
}
