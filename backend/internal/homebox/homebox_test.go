package homebox

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const (
	itemA   = "aaaaaaaa-0000-0000-0000-000000000001"
	photoA  = "bbbbbbbb-0000-0000-0000-000000000001"
	thumbA  = "cccccccc-0000-0000-0000-000000000001"
	photoB  = "bbbbbbbb-0000-0000-0000-000000000002"
	webpage = "bbbbbbbb-0000-0000-0000-000000000003"
	linked  = "bbbbbbbb-0000-0000-0000-000000000004"
	oldOne  = "bbbbbbbb-0000-0000-0000-000000000005"
	png     = "\x89PNG\r\n\x1a\n and the rest"
)

// answer is what Homebox v0.27.1 sends, cut down.
const answer = `{"id":"` + itemA + `","name":"NAS","description":"","quantity":1,"insured":false,"notes":"One\ntwo\u202e","assetId":"000-042",
	"serialNumber":"S1","manufacturer":"Acme","purchasePrice":12.5,"purchaseDate":"2025-03-04","warrantyExpires":"","lifetimeWarranty":true,
	"location":{"name":"Rack"},"parent":{"name":"Rack"},"tags":[{"name":"net"},{"name":"home"}],
	"fields":[{"type":"text","name":"MAC","textValue":"aa:bb"},{"type":"number","name":"Ports","numberValue":8},
		{"type":"boolean","name":"PoE","booleanValue":false},{"type":"time","name":"Since"}],
	"attachments":[
		{"id":"` + photoA + `","type":"photo","title":"a.png","mimeType":"image/png","thumbnail":{"id":"` + thumbA + `"}},
		{"id":"` + photoB + `","type":"photo","title":"b.heic","mimeType":"image/heic"},
		{"id":"` + webpage + `","type":"photo","title":"c.png","mimeType":"image/png","thumbnail":{"id":"` + webpage + `"}},
		{"id":"` + oldOne + `","type":"photo","title":"old.jpg","mimeType":"application/octet-stream","primary":true},
		{"id":"../../users/self","type":"photo","title":"d.png","mimeType":"image/png"},
		{"id":"` + linked + `","type":"receipt","title":"shop.pdf","mimeType":"application/pdf"}]}`

// fake is a Homebox that fails the test if it is asked for anything but to read.
func fake(t *testing.T) *Client {
	t.Helper()
	files := map[string]string{thumbA: png, photoA: png, oldOne: png, webpage: "<html><script>alert(1)</script>"}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("Homebox was sent a %s", r.Method)
		}
		if r.Header.Get("Authorization") != "Bearer key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		path := strings.TrimPrefix(r.URL.Path, "/api/v1/entities")
		id := path[strings.LastIndex(path, "/")+1:]
		switch {
		case path == "/api/v1/groups":
			_, _ = io.WriteString(w, `{"name":"Home","currency":"nzd"}`)
		case path == "/fields":
			_, _ = io.WriteString(w, `["Ports","MAC"]`)
		case path == "" && r.URL.Query().Get("q") == "a&b":
			_, _ = io.WriteString(w, `{"items":[{"id":"`+itemA+`","name":"NAS","parent":{"name":"Rack"}},{"id":"x","name":"Bad"}]}`)
		case path == "/"+itemA:
			_, _ = io.WriteString(w, answer)
		case id == linked:
			http.Redirect(w, r, "http://127.0.0.1:1/", http.StatusFound)
		case files[id] != "":
			w.Header().Set("Content-Type", "image/png") // also for the web page
			_, _ = io.WriteString(w, files[id])
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	t.Cleanup(server.Close)
	return New(server.URL, "key")
}

func TestItem(t *testing.T) {
	c := fake(t)
	keys := []string{
		"custom:Ports", "notes", "description", "location", "tags", "assetId", "purchasePrice", "insured", "lifetimeWarranty",
		"custom:PoE", "custom:Since",
	}
	got, err := c.Item(t.Context(), itemA, keys)
	if err != nil {
		t.Fatal(err)
	}
	want := []Value{
		{Key: "custom:Ports", Name: "Ports", Value: "8"},
		{Key: "notes", Name: "Notes", Value: "One\ntwo"},
		{Key: "location", Name: "Location", Value: "Rack"},
		{Key: "tags", Name: "Tags", Value: "net, home"},
		{Key: "assetId", Name: "Asset ID", Value: "000-042"},
		{Key: "purchasePrice", Name: "Purchase price", Value: "12.5", Currency: "NZD"},
		{Key: "lifetimeWarranty", Name: "Lifetime warranty", Value: "Yes"},
		{Key: "custom:PoE", Name: "PoE", Value: "No"},
	}
	if got.Name != "NAS" || !slices.Equal(got.Values, want) {
		t.Errorf("got %+v, want %+v", got.Values, want)
	}
	// The second has no thumbnail and no browser shows it, so it is a document. The last one's ID isn't one
	photos := []Photo{ // the primary one first
		{ID: oldOne, Title: "old.jpg", Original: true, Primary: true},
		{ID: photoA, Title: "a.png", Thumbnail: true, Original: true},
		{ID: webpage, Title: "c.png", Original: true},
	}
	if !slices.Equal(got.Photos, photos) {
		t.Errorf("got %+v, want %+v", got.Photos, photos)
	}
	if len(got.Thumbnails) != 1 || string(got.Thumbnails[photoA]) != png {
		t.Errorf("got the thumbnails %q", got.Thumbnails)
	}
	documents := []Document{{ID: photoB, Title: "b.heic", Type: "photo"}, {ID: linked, Title: "shop.pdf", Type: "receipt"}}
	if !slices.Equal(got.Documents, documents) {
		t.Errorf("got %+v, want %+v", got.Documents, documents)
	}
}

func TestPicture(t *testing.T) {
	c := fake(t)
	kind, content, err := c.Picture(t.Context(), itemA, photoA)
	if err != nil {
		t.Fatal(err)
	}
	all, err := io.ReadAll(content)
	if err != nil || kind != "image/png" || string(all) != png {
		t.Errorf("got %q %q, error %v", kind, all, err)
	}
	if err = content.Close(); err != nil {
		t.Error(err)
	}
	for id, want := range map[string]error{
		webpage: ErrUnexpected, linked: ErrUnavailable /* a redirect isn't followed */, photoB: ErrNotFound, "../../users/self": ErrNotFound,
	} {
		if _, _, err = c.Picture(t.Context(), itemA, id); !errors.Is(err, want) {
			t.Errorf("%s gave %v, want %v", id, err, want)
		}
	}
}

func TestSearchAndFields(t *testing.T) {
	c := fake(t)
	found, err := c.Search(t.Context(), "a&b")
	if err != nil || !slices.Equal(found, []Found{{itemA, "NAS", "Rack"}}) {
		t.Errorf("got %+v, error %v", found, err)
	}
	names, err := c.CustomFields(t.Context())
	if err != nil || !slices.Equal(names, []string{"MAC", "Ports"}) {
		t.Errorf("got %q, error %v", names, err)
	}
	for key, want := range map[string]bool{"notes": true, "custom:MAC": true, "custom:": false, "name": false, "": false} {
		if ValidKey(key) != want {
			t.Errorf("%q is valid: %t", key, !want)
		}
	}
}

func TestFailures(t *testing.T) {
	c := fake(t)
	for address, want := range map[string]error{c.address: ErrUnavailable, "http://127.0.0.1:1": ErrUnavailable} {
		_, err := New(address, "secret-key").Search(t.Context(), "")
		if !errors.Is(err, want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("got %v, want %v", err, want)
		}
	}
	if _, err := c.Item(t.Context(), photoB, nil); !errors.Is(err, ErrNotFound) {
		t.Errorf("an item that is gone gave %v", err)
	}
}

func TestFailedAnswers(t *testing.T) {
	for status, want := range map[int]error{
		200: ErrUnexpected /* as it isn't JSON */, 302: ErrUnavailable, 401: ErrUnavailable, 404: ErrNotFound, 429: ErrUnavailable,
		500: ErrUnexpected, 502: ErrUnexpected,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "https://status.example/down?token=secret")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, "<p>\nDown")
		}))
		_, err := New(server.URL, "secret-key").Search(t.Context(), "")
		server.Close()
		if !errors.Is(err, want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%d gave %v, want %v", status, err, want)
		}
		if down := status == 302 || status == 401 || status == 429 || status == 502; Down(err) != down {
			t.Errorf("%d means that Homebox is down: %t", status, !down)
		}
		if status != 200 && !strings.Contains(err.Error(), "GET /api/v1/entities gave "+strconv.Itoa(status)) {
			t.Errorf("%d has no details: %v", status, err)
		}
		if status == 302 && !strings.Contains(err.Error(), "a redirect to https://status.example/down") {
			t.Errorf("the redirect isn't named: %v", err)
		}
	}
}

// A Homebox that somebody took over can send anything.
func TestHostileAnswers(t *testing.T) {
	field := `{"type":"text","name":"X","textValue":"` + strings.Repeat("y", 20_000) + `"}`
	many := strings.TrimSuffix(strings.Repeat(field+",", 150), ",")
	names := make([]string, 500)
	for i := range names {
		names[i] = `"` + strconv.Itoa(i) + `"`
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/fields") {
			_, _ = io.WriteString(w, "["+strings.Join(names, ",")+"]")
			return
		}
		_, _ = io.WriteString(w, `{"name":"a\u202e\u0000\nb","fields":[`+many+`],"attachments":[
			{"id":"../../users/self?x=","type":"manual\u001b[31m","title":"`+strings.Repeat("z", 5000)+`"},
			{"id":"`+photoB+`","type":"photo","mimeType":"image/png","thumbnail":{"id":"../../x"}}]}`)
	}))
	defer server.Close()
	c := New(server.URL, "key")
	got, err := c.Item(t.Context(), itemA, []string{"custom:X"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "a b" || len(got.Values) != mostFields || len([]rune(got.Values[0].Value)) != longestText || len(got.Thumbnails) != 0 {
		t.Errorf("got the name %q and %d values", got.Name, len(got.Values))
	}
	d := got.Documents[0]
	if d.ID != "" || strings.ContainsRune(d.Type, 0x1b) || len(d.Title) > 1000 || c.DocumentLink(itemA, d.ID) != c.Link(itemA) {
		t.Errorf("got the document %+v", d)
	}
	if found, err := c.CustomFields(t.Context()); err != nil || len(found) != mostFields {
		t.Errorf("got %d custom fields, error %v", len(found), err)
	}
}

// Neither the key nor anything else may reach a site that Homebox names, however it does so.
func TestNothingIsSentElsewhere(t *testing.T) {
	elsewhere := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("another site was asked for %s, with the key %q", r.URL, r.Header.Get("Authorization"))
	}))
	defer elsewhere.Close()
	for _, status := range []int{200, 201, 300, 301, 302, 303, 305, 307, 308, 401, 503} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			for _, name := range []string{"Location", "Content-Location"} {
				w.Header().Set(name, elsewhere.URL)
			}
			w.Header().Set("Refresh", "0; url="+elsewhere.URL)
			w.Header().Set("Link", "<"+elsewhere.URL+">; rel=preload")
			w.Header().Set("Alt-Svc", `http/1.1="`+strings.TrimPrefix(elsewhere.URL, "http://")+`"`)
			w.WriteHeader(status)
			_, _ = io.WriteString(w, `<meta http-equiv="refresh" content="0; url=`+elsewhere.URL+`">`)
		}))
		c := New(server.URL, "key")
		_, itemErr := c.Item(t.Context(), itemA, []string{"notes"})
		_, searchErr := c.Search(t.Context(), "x")
		_, fieldsErr := c.CustomFields(t.Context())
		_, _, pictureErr := c.Picture(t.Context(), itemA, photoA)
		for _, err := range []error{itemErr, searchErr, fieldsErr, pictureErr} {
			if err == nil {
				t.Errorf("%d was taken for an answer", status)
			}
		}
		server.Close()
	}
}
