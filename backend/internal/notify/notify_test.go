package notify

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/config"
)

// fakeApprise remembers what it was sent.
type fakeApprise struct {
	*httptest.Server

	lock     sync.Mutex
	status   int
	failures int // answers this many requests with an error first
	got      []map[string]string
}

func newApprise(t *testing.T) *fakeApprise {
	t.Helper()
	f := &fakeApprise{status: http.StatusOK}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message map[string]string
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil || r.Method != http.MethodPost || r.URL.Path != "/notify/key" {
			t.Errorf("%s %s, error %v", r.Method, r.URL.Path, err)
		}
		f.lock.Lock()
		defer f.lock.Unlock()
		f.got = append(f.got, message)
		if len(f.got) <= f.failures {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(f.status)
	}))
	t.Cleanup(f.Close)
	return f
}

func newNotifier(ctx context.Context, settings config.Notifications) *Notifier {
	n := New(ctx, func(context.Context) (config.Notifications, error) { return settings, nil }, "https://lan.example.com")
	n.waits, n.collect = []time.Duration{0, 0, 0}, 50*time.Millisecond
	return n
}

func TestTest(t *testing.T) {
	apprise := newApprise(t)
	settings := config.Notifications{URL: apprise.URL + "/notify/key"} // without any event
	if err := newNotifier(t.Context(), config.Notifications{}).Test(t.Context(), settings); err != nil {
		t.Fatal(err)
	}
	if _, tagged := apprise.got[0]["tag"]; tagged || apprise.got[0]["type"] != "info" || apprise.got[0]["format"] != "markdown" {
		t.Errorf("sent %v", apprise.got[0])
	}
	settings.Tag = "home"
	if err := newNotifier(t.Context(), config.Notifications{}).Test(t.Context(), settings); err != nil || apprise.got[1]["tag"] != "home" {
		t.Errorf("sent %v, error %v", apprise.got, err)
	}
	// Without services under the key, Apprise API 1 answers 204 and 2 answers 404
	for status, want := range map[int]string{204: "saved under the key", 404: "saved under its key", 424: "the tag matches", 500: "500"} {
		apprise.status = status
		if err := newNotifier(t.Context(), config.Notifications{}).Test(t.Context(), settings); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("status %d: got %v, want %q", status, err, want)
		}
	}
	if err := newNotifier(t.Context(), settings).Test(t.Context(), config.Notifications{}); !errors.Is(err, ErrOff) {
		t.Errorf("got %v", err)
	}
}

func TestRedirectsArentFollowed(t *testing.T) {
	visited := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/notify/key" {
			visited = true
			return
		}
		http.Redirect(w, r, "/elsewhere", http.StatusTemporaryRedirect)
	}))
	defer server.Close()
	err := newNotifier(t.Context(), config.Notifications{}).Test(t.Context(), config.Notifications{URL: server.URL + "/notify/key"})
	if err == nil || !strings.Contains(err.Error(), "307") || visited {
		t.Errorf("got %v, visited the other address: %t", err, visited)
	}
}

func TestErrorsHideTheAddress(t *testing.T) {
	settings := config.Notifications{URL: "http://user:hunter2@127.0.0.1:1/notify/secretkey"}
	err := newNotifier(t.Context(), config.Notifications{}).Test(t.Context(), settings)
	if err == nil || strings.Contains(err.Error(), "hunter2") || strings.Contains(err.Error(), "secretkey") {
		t.Errorf("got %v", err)
	}
}

func TestRetries(t *testing.T) {
	for _, failures := range []int{0, 2, 99} {
		apprise := newApprise(t)
		apprise.failures = failures
		n := newNotifier(t.Context(), config.Notifications{URL: apprise.URL + "/notify/key", Events: []config.Event{config.EventNew}})
		n.Notify(t.Context(), config.EventDeleted, Message{Title: "x"}) // not wanted
		sent := n.Notify(t.Context(), config.EventNew, Message{Title: "x"})
		if want := min(failures, len(n.waits)) + 1; len(apprise.got) != want || sent != (failures <= len(n.waits)) {
			t.Errorf("%d failures: %d attempts, want %d, and sent is %t", failures, len(apprise.got), want, sent)
		}
	}
}

// One broken service must not make the others repeat a message.
func TestNoRetriesOnceApprisePassedItOn(t *testing.T) {
	apprise := newApprise(t)
	apprise.status = http.StatusFailedDependency
	n := newNotifier(t.Context(), config.Notifications{URL: apprise.URL + "/notify/key", Events: []config.Event{config.EventNew}})
	if !n.Notify(t.Context(), config.EventNew, Message{Title: "x"}) || len(apprise.got) != 1 {
		t.Errorf("%d attempts, want 1", len(apprise.got))
	}
}

func TestTimeouts(t *testing.T) {
	asked, done := make(chan struct{}, 10), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		asked <- struct{}{}
		<-done
	}))
	defer server.Close()
	defer close(done)
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	err := send(ctx, config.Notifications{URL: server.URL + "/notify/key"}, Message{Title: "x"}, "")
	if !errors.Is(err, errMaybeSent) || len(asked) != 1 {
		t.Errorf("got %v after %d requests", err, len(asked))
	}
	ctx, cancel = context.WithTimeout(t.Context(), 0)
	defer cancel()
	if err = send(ctx, config.Notifications{URL: server.URL + "/notify/key"}, Message{Title: "x"}, ""); err == nil || errors.Is(err, errMaybeSent) {
		t.Errorf("nothing was sent, but got %v", err)
	}
}

func TestDeletedTogether(t *testing.T) {
	apprise := newApprise(t)
	n := newNotifier(t.Context(), config.Notifications{URL: apprise.URL + "/notify/key", Events: []config.Event{config.EventDeleted}})
	n.Deleted(Item{Name: "TV"})
	n.Deleted(Item{Name: "NAS"})
	n.Wait()
	n.Deleted(Item{Name: "Lamp"})
	n.Wait()
	if len(apprise.got) != 2 || apprise.got[0]["title"] != "2 devices were deleted" || apprise.got[1]["title"] != "Lamp was deleted" {
		t.Errorf("sent %v", apprise.got)
	}
}

func TestBody(t *testing.T) {
	m := Message{Title: "x", Text: "Hello.", Path: "/devices/1", Items: []Item{
		{Name: "a\n# [b](http://evil) @everyone", Details: []Detail{
			{Label: "IP", Value: "192.0.2.1"}, {Label: "DNS"}, {Label: "Vendor", Value: "<b> `x`"}, {Label: "MAC", Value: "0A", Path: "/devices/1"},
		}},
		{Name: "0B", Details: []Detail{{Label: "MAC", Value: "0B", Path: "/devices/2"}}},
		{Name: strings.Repeat("é", 100)},
	}}
	want := "Hello.\n\n[Open LANCensus](https://lan/devices/1)\n\n" +
		"- a # (b)(http://evil) @\u200beveryone: [0A](https://lan/devices/1)\n- [0B](https://lan/devices/2)\n\n" +
		"### a # (b)(http://evil) @\u200beveryone\n- IP: 192.0.2.1\n- Vendor: ‹b› 'x'\n- MAC: 0A\n\n### 0B\n- MAC: 0B\n\n### " +
		strings.Repeat("é", 59) + "…"
	if got := m.body("https://lan"); got != want {
		t.Errorf("got %s", got)
	}
	if got := m.body(""); strings.Contains(got, "](") {
		t.Errorf("without an address, got links in %s", got)
	}
	if got := (Message{Title: "x"}).body(""); got != "x" {
		t.Errorf("got %q", got)
	}
	m = Message{}
	for i := range 35 {
		m.Items = append(m.Items, Item{Name: fmt.Sprint(i)})
	}
	if got := m.body(""); !strings.HasPrefix(got, "These are the first 10.\n\n### 0") || strings.Count(got, "###") != 10 {
		t.Errorf("got %s", got)
	}
}
