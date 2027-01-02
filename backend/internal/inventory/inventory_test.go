package inventory_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/inventory/inventorytest"
	"github.com/zodac/LANCensus/internal/untrusted"
)

const png = "\x89PNG\r\n\x1a\n and the rest"

// shelf is an invented tool that is as different from Homebox as it can be: its IDs are numbers, it has another Authorization header, no custom
// fields, and other names for everything.
type shelf struct{ client *inventory.Client }

func newShelf(address, key string) *inventory.Inventory {
	return inventory.New(shelf{inventory.NewClient(address, "Token "+key)})
}

func (shelf) ID() string   { return "shelf" }
func (shelf) Name() string { return "Shelf" }
func (shelf) Fields() []inventory.Field {
	return []inventory.Field{{Key: "sku", Name: "SKU", Usual: true}, {Key: "colour", Name: "Colour"}}
}
func (shelf) CustomFields(context.Context) ([]untrusted.Text, error) { return nil, nil }

func (s shelf) Search(ctx context.Context, text string, most int) ([]inventory.Match, error) {
	var rows []struct {
		PK    inventory.ID   `json:"pk"`
		Label untrusted.Text `json:"label"`
	}
	err := s.client.Read(ctx, "/things/", url.Values{"search": {text}, "limit": {strconv.Itoa(most)}}, &rows)
	matches := []inventory.Match{}
	for _, row := range rows {
		matches = append(matches, inventory.Match{ID: row.PK, Name: row.Label})
	}
	return matches, err
}

func (s shelf) Read(ctx context.Context, item string, _ []string) (inventory.Entry, error) {
	var thing struct {
		Label  untrusted.Text `json:"label"`
		SKU    untrusted.Text `json:"sku"`
		Colour untrusted.Text `json:"colour"`
		Files  []struct {
			PK    inventory.ID   `json:"pk"`
			Label untrusted.Text `json:"label"`
			Image bool           `json:"image"`
			Small inventory.ID   `json:"small"`
		} `json:"files"`
	}
	if err := s.client.Read(ctx, "/things/"+item+"/", nil, &thing); err != nil {
		return inventory.Entry{}, err
	}
	entry := inventory.Entry{Name: thing.Label, Details: []inventory.Detail{{Key: "sku", Value: thing.SKU}, {Key: "colour", Value: thing.Colour}}}
	for _, file := range thing.Files {
		entry.Attachments = append(entry.Attachments, inventory.Attachment{ID: file.PK, Title: file.Label, Photo: file.Image, Thumbnail: file.Small})
	}
	return entry, nil
}

func (s shelf) Open(ctx context.Context, _, attachment string) (io.ReadCloser, error) {
	return s.client.Open(ctx, "/files/"+attachment, nil)
}
func (s shelf) ItemLink(item string) string { return s.client.Address("/web/#/thing/" + item) }
func (s shelf) DocumentLink(_, attachment string) string {
	return s.client.Address("/files/" + attachment)
}

var example = inventorytest.Example{
	New: newShelf, Item: "42", Search: "drill",
	Answers: map[string]string{
		"/things/": `[{"pk":42,"label":"Drill"}]`,
		"/things/42/": `{"pk":42,"label":"Drill","sku":"D-1","files":[
			{"pk":7,"label":"front","image":true,"small":8},
			{"pk":9,"label":"page","image":true}]}`,
		"/files/7": png, "/files/8": png, "/files/9": "<html><script>alert(1)</script>",
	},
}

func TestAnotherTool(t *testing.T) {
	inventorytest.Check(t, example)
	got, err := example.Serve(t).Item(t.Context(), "42", []string{"colour", "sku"})
	if err != nil || len(got.Values) != 1 || got.Values[0] != (inventory.Value{Key: "sku", Name: "SKU", Value: "D-1"}) {
		t.Errorf("got %+v, error %v", got.Values, err)
	}
	if len(got.Photos) != 1 || !got.Photos[0].Thumbnail || !got.Photos[0].Original || string(got.Thumbnails["7"]) != png {
		t.Errorf("got the photos %+v", got.Photos)
	}
	if len(got.Documents) != 1 || got.Documents[0].ID != "9" { // it isn't a picture
		t.Errorf("got the documents %+v", got.Documents)
	}
}

func TestPicture(t *testing.T) {
	shown := example.Serve(t)
	kind, content, err := shown.Picture(t.Context(), "42", "7")
	if err != nil {
		t.Fatal(err)
	}
	all, err := io.ReadAll(content)
	if err != nil || kind != "image/png" || string(all) != png || content.Close() != nil {
		t.Errorf("got %q %q, error %v", kind, all, err)
	}
	for id, want := range map[string]error{"9": inventory.ErrUnexpected, "10": inventory.ErrNotFound, "../things/42/": inventory.ErrNotFound} {
		if _, _, err = shown.Picture(t.Context(), "42", id); !errors.Is(err, want) {
			t.Errorf("%s gave %v, want %v", id, err, want)
		}
	}
}

func TestIDs(t *testing.T) {
	for raw, want := range map[string]inventory.ID{
		`12`: "12", `"a-B_1"`: "a-B_1", `null`: "", `"../x"`: "", `"a?b"`: "", `""`: "", `-1`: "", `1.5`: "", `{"a":1}`: "", `true`: "",
	} {
		id := inventory.ID("before")
		if raw == "null" {
			id = "" // encoding/json may leave it alone
		}
		if err := id.UnmarshalJSON([]byte(raw)); err != nil || id != want {
			t.Errorf("%s gave %q, error %v", raw, id, err)
		}
	}
}

func TestFailedAnswers(t *testing.T) {
	for status, want := range map[int]error{
		200: inventory.ErrUnexpected /* as it isn't JSON */, 302: inventory.ErrUnavailable, 401: inventory.ErrUnavailable, 404: inventory.ErrNotFound,
		429: inventory.ErrUnavailable, 500: inventory.ErrUnexpected, 502: inventory.ErrUnexpected,
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Location", "https://status.example/down?token=secret")
			w.WriteHeader(status)
			_, _ = io.WriteString(w, "<p>\nDown")
		}))
		_, err := newShelf(server.URL, "secret-key").Search(t.Context(), "")
		server.Close()
		if !errors.Is(err, want) || strings.Contains(err.Error(), "secret") {
			t.Errorf("%d gave %v, want %v", status, err, want)
		}
		if down := status == 302 || status == 401 || status == 429 || status == 502; inventory.Down(err) != down {
			t.Errorf("%d means that the server is down: %t", status, !down)
		}
		if status != 200 && !strings.Contains(err.Error(), "GET /things/ gave "+strconv.Itoa(status)) {
			t.Errorf("%d has no details: %v", status, err)
		}
		if status == 302 && !strings.Contains(err.Error(), "a redirect to https://status.example/down") {
			t.Errorf("the redirect isn't named: %v", err)
		}
	}
	if _, err := newShelf("http://127.0.0.1:1", "k").Search(t.Context(), ""); !errors.Is(err, inventory.ErrUnavailable) {
		t.Errorf("no server gave %v", err)
	}
}

// album is a tool with an item that has many photos, and a document between them.
type album struct{ shelf }

func (album) Read(context.Context, string, []string) (inventory.Entry, error) {
	var entry inventory.Entry
	for i := range 60 {
		entry.Attachments = append(entry.Attachments, inventory.Attachment{
			ID: inventory.ID(strconv.Itoa(i)), Photo: i != 8, Primary: i == 20, MimeType: untrusted.New("image/png"),
			Thumbnail: inventory.ID("small-" + strconv.Itoa(i)),
		})
	}
	return entry, nil
}

func TestPhotosAreReadTogether(t *testing.T) {
	const atOnce = 6
	var (
		lock      sync.Mutex
		now, most int
	)
	together := make(chan struct{}) // closed once so many are being read
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		lock.Lock()
		now++
		if now > most {
			if most = now; most == atOnce {
				close(together)
			}
		}
		lock.Unlock()
		defer func() {
			lock.Lock()
			now--
			lock.Unlock()
		}()
		select {
		case <-together:
		case <-time.After(5 * time.Second):
		}
		_, _ = io.WriteString(w, png+r.URL.Path)
	}))
	t.Cleanup(server.Close)
	got, err := inventory.New(album{shelf{inventory.NewClient(server.URL, "k")}}).Item(t.Context(), "1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if most != atOnce {
		t.Errorf("%d were read at once", most)
	}
	if len(got.Photos) != 50 || len(got.Thumbnails) != 50 || len(got.Documents) != 1 || got.Documents[0].ID != "8" {
		t.Fatalf("got %d photos, %d thumbnails and the documents %+v", len(got.Photos), len(got.Thumbnails), got.Documents)
	}
	for i, want := range []string{"20", "0", "1", "2", "3", "4", "5", "6", "7", "9"} { // the primary one, and then in the tool's order
		if id := got.Photos[i].ID; id != want || string(got.Thumbnails[id]) != png+"/files/small-"+id {
			t.Errorf("photo %d is %s, want %s, with the thumbnail %q", i, id, want, got.Thumbnails[id])
		}
	}
}

// hostile is a tool whose server somebody took over.
type hostile struct{ shelf }

func (hostile) CustomFields(context.Context) ([]untrusted.Text, error) {
	names := make([]untrusted.Text, 600)
	for i := range names {
		names[i] = untrusted.New(strconv.Itoa(i))
	}
	return names, nil
}

func (hostile) Read(context.Context, string, []string) (inventory.Entry, error) {
	entry := inventory.Entry{Name: untrusted.New("a\u202e\x00\nb"), Attachments: []inventory.Attachment{
		{ID: "../../users/self?x=", Kind: untrusted.New("manual\x1b[31m"), Title: untrusted.New(strings.Repeat("z", 5000))},
		{ID: "1", Photo: true, MimeType: untrusted.New("image/png"), Thumbnail: "../../x"},
	}}
	for range 150 {
		entry.Details = append(entry.Details, inventory.Detail{Name: untrusted.New("X"), Value: untrusted.New(strings.Repeat("y", 20_000))})
	}
	return entry, nil
}

func TestHostileAnswers(t *testing.T) {
	shown := inventory.New(hostile{})
	got, err := shown.Item(t.Context(), "1", []string{"custom:X"})
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "a b" || len(got.Values) != 100 || len([]rune(got.Values[0].Value)) != 10_000 || len(got.Thumbnails) != 0 {
		t.Errorf("got the name %q and %d values", got.Name, len(got.Values))
	}
	if d := got.Documents[0]; d.ID != "" || strings.ContainsRune(d.Type, 0x1b) || len(d.Title) > 1000 {
		t.Errorf("got the document %+v", d)
	}
	if found, err := shown.CustomFields(t.Context()); err != nil || len(found) != 500 {
		t.Errorf("got %d custom fields, error %v", len(found), err)
	}
}

func TestFile(t *testing.T) {
	for content, want := range map[string]struct {
		kind string
		err  error
	}{
		png:                            {"image/png", nil},
		"%PDF-1.7":                     {inventory.TypePDF, nil},
		"Keep dry":                     {inventory.TypeText, nil},
		"<html><script>":               {"", inventory.ErrOtherType},
		"PK\x03\x04":                   {"", inventory.ErrOtherType},
		strings.Repeat("a", 5<<20):     {inventory.TypeText, nil},
		strings.Repeat("a", (5<<20)+1): {"", inventory.ErrTooLarge},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, content) }))
		kind, got, err := inventory.New(shelf{inventory.NewClient(server.URL, "k")}).File(t.Context(), "1", "2")
		server.Close()
		if kind != want.kind || !errors.Is(err, want.err) || err == nil && string(got) != content {
			t.Errorf("%.20q gave %q, error %v", content, kind, err)
		}
	}
}
