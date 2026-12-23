package notify

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSend(t *testing.T) {
	var got map[string]string
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = nil
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil || r.Method != http.MethodPost || r.URL.Path != "/notify/key" {
			t.Errorf("%s %s, error %v", r.Method, r.URL.Path, err)
		}
		w.WriteHeader(status)
	}))
	defer server.Close()

	if err := New(server.URL+"/notify/key", "").Send(t.Context(), "Title", "a/b <i>"); err != nil {
		t.Fatal(err)
	}
	if _, tagged := got["tag"]; got["title"] != "Title" || got["body"] != "a/b <i>" || tagged {
		t.Errorf("sent %v", got)
	}
	if err := New(server.URL+"/notify/key", "home").Send(t.Context(), "", "x"); err != nil || got["tag"] != "home" {
		t.Errorf("sent %v, error %v", got, err)
	}
	for _, status = range []int{204, 404, 424, 500} {
		if err := New(server.URL+"/notify/key", "").Send(t.Context(), "", "x"); err == nil {
			t.Errorf("status %d counted as accepted", status)
		}
	}
}

func TestErrorsHideTheAddress(t *testing.T) {
	err := New("http://user:hunter2@127.0.0.1:1/notify/secretkey", "").Send(t.Context(), "", "x")
	if err == nil || strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "secretkey") {
		t.Errorf("got %v", err)
	}
}

func TestRetries(t *testing.T) {
	for _, failures := range []int{0, 2, 99} {
		attempts := 0
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			attempts++
			if attempts <= failures {
				w.WriteHeader(http.StatusInternalServerError)
			}
		}))
		a := New(server.URL, "")
		a.waits = []time.Duration{0, 0, 0}
		a.SendWithRetries(t.Context(), "", "x")
		server.Close()
		if want := min(failures, len(a.waits)) + 1; attempts != want {
			t.Errorf("%d failures: %d attempts, want %d", failures, attempts, want)
		}
	}
}
