// Package inventorytest has the test that every inventory tool must pass, as they all have to keep the same promises: they only read, they ask nobody
// but their own server, and nothing that it answers can break them.
package inventorytest

import (
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/zodac/LANCensus/internal/inventory"
)

const key = "the-secret-key"

// Example is a tool with answers that its real server gave, cut down and without anything personal.
type Example struct {
	New     func(address, key string) *inventory.Inventory
	Answers map[string]string // by the path that is asked for. Anything else is a 404
	Item    string            // the ID of an item in them, with a name, a field and a photo
	Search  string            // a text that finds something
}

// Serve starts a server with the answers, which fails the test if it is asked for anything but to read.
func (e Example) Serve(t *testing.T) *inventory.Inventory {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("the server was sent a %s of %s", r.Method, r.URL)
		}
		if !strings.Contains(r.Header.Get("Authorization"), key) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		answer, ok := e.Answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
		}
		_, _ = io.WriteString(w, answer)
	}))
	t.Cleanup(server.Close)
	return e.New(server.URL, key)
}

// Check tests a tool with its example.
func Check(t *testing.T, e Example) {
	t.Helper()
	t.Run("reads", func(t *testing.T) { e.reads(t) })
	t.Run("asks nobody else", func(t *testing.T) { e.asksNobodyElse(t) })
	t.Run("survives nonsense", func(t *testing.T) { e.survivesNonsense(t) })
}

func (e Example) reads(t *testing.T) {
	t.Helper()
	shown := e.Serve(t)
	if len(shown.UsualFields()) == 0 {
		t.Error("no field is usual, so a new link would show none")
	}
	item, err := shown.Item(t.Context(), e.Item, keysOf(t, shown))
	if err != nil || item.Name == "" || len(item.Values) == 0 || len(item.Photos) == 0 {
		t.Fatalf("got the item %+v, error %v", item, err)
	}
	photo := item.Photos[0].ID
	if err = open(t, shown, e.Item, photo); err != nil {
		t.Errorf("the photo gave %v", err)
	}
	found, err := shown.Search(t.Context(), e.Search)
	if err != nil || !slices.ContainsFunc(found, func(f inventory.Found) bool { return f.ID == e.Item }) {
		t.Errorf("the search found %+v, error %v", found, err)
	}
	if _, err = shown.CustomFields(t.Context()); err != nil {
		t.Errorf("the custom fields gave %v", err)
	}
	const address = "https://inventory.example"
	for _, link := range []string{e.New(address, key).Link(e.Item), e.New(address, key).DocumentLink(e.Item, photo)} {
		if !strings.HasPrefix(link, address+"/") || strings.Contains(link, key) {
			t.Errorf("%s doesn't lead to the tool, or has its key", link)
		}
	}
}

// keysOf returns the keys of all fields of a tool.
func keysOf(t *testing.T, shown *inventory.Inventory) []string {
	t.Helper()
	fields := shown.Fields(nil)
	keys := make([]string, 0, len(fields))
	for _, field := range fields {
		if field.Key == "" || field.Name == "" || slices.Contains(keys, field.Key) || inventory.CustomName(field.Key) != "" {
			t.Errorf("the field %+v needs a name, and a key of its own", field)
		}
		keys = append(keys, field.Key)
	}
	return keys
}

// each calls everything that asks the server.
func (e Example) each(t *testing.T, shown *inventory.Inventory) []error {
	t.Helper()
	_, itemErr := shown.Item(t.Context(), e.Item, keysOf(t, shown))
	_, searchErr := shown.Search(t.Context(), e.Search)
	_, _ = shown.CustomFields(t.Context()) // a tool without them doesn't ask
	return []error{itemErr, searchErr, open(t, shown, e.Item, e.Item)}
}

func open(t *testing.T, shown *inventory.Inventory, item, photo string) error {
	t.Helper()
	_, content, err := shown.Picture(t.Context(), item, photo)
	if err != nil {
		return err
	}
	return content.Close()
}

// asksNobodyElse has a server that names another one in every way that there is.
func (e Example) asksNobodyElse(t *testing.T) {
	t.Helper()
	elsewhere := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("another site was asked for %s", r.URL)
	}))
	defer elsewhere.Close()
	for _, status := range []int{200, 201, 300, 301, 302, 303, 305, 307, 308, 401, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", elsewhere.URL)
			w.Header().Set("Content-Location", elsewhere.URL)
			w.Header().Set("Refresh", "0; url="+elsewhere.URL)
			w.Header().Set("Link", "<"+elsewhere.URL+">; rel=preload")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `<meta http-equiv="refresh" content="0; url=`+elsewhere.URL+`">`)
		}))
		for _, err := range e.each(t, e.New(server.URL, key)) {
			if err == nil {
				t.Errorf("a web page with the status %d was taken for an answer", status)
			} else if strings.Contains(err.Error(), key) {
				t.Errorf("an error has the key: %v", err)
			}
		}
		server.Close()
	}
}

func (e Example) survivesNonsense(t *testing.T) {
	t.Helper()
	answers := []string{
		``, `null`, `{}`, `[]`, `"x"`, `1`, `[null]`, `[{}]`, `{"id":{},"name":[],"items":7}`, strings.Repeat("[", 20_000),
	}
	for i, answer := range answers {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, answer)
		}))
		for _, err := range e.each(t, e.New(server.URL, key)) {
			if err != nil && strings.Contains(err.Error(), key) {
				t.Errorf("answer %s: an error has the key: %v", strconv.Itoa(i), err)
			}
		}
		server.Close()
	}
}
