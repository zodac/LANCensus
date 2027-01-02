package web

import (
	"crypto/sha256"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/inventory/homebox"
	"github.com/zodac/LANCensus/internal/store"
)

const (
	nasItem    = "aaaaaaaa-0000-0000-0000-000000000001"
	nasPhoto   = "bbbbbbbb-0000-0000-0000-000000000001"
	nasThumb   = "cccccccc-0000-0000-0000-000000000001"
	nasReceipt = "dddddddd-0000-0000-0000-000000000001"
	picture    = "\x89PNG\r\n\x1a\n"
	receipt    = "%PDF-1.7 paid"
)

type fakeHomebox struct {
	reads  atomic.Int32 // of the item
	name   atomic.Value
	down   atomic.Bool
	status atomic.Int32           // when it is down
	failed atomic.Int32           // requests while it was down
	during atomic.Pointer[func()] // runs once, while the item is read
}

func (f *fakeHomebox) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch path := strings.TrimPrefix(r.URL.Path, "/api/v1/entities"); {
	case r.Method != http.MethodGet:
		panic("Homebox was sent a " + r.Method)
	case f.down.Load():
		f.failed.Add(1)
		w.Header().Set("Location", "https://status.example")
		w.WriteHeader(int(f.status.Load()))
	case path == "":
		_, _ = io.WriteString(w, `{"items":[{"id":"`+nasItem+`","name":"NAS"}]}`)
	case path == "/fields":
		_, _ = io.WriteString(w, `["Ports"]`)
	case path == "/"+nasItem:
		f.reads.Add(1)
		if during := f.during.Swap(nil); during != nil {
			(*during)()
		}
		_, _ = io.WriteString(w, `{"name":"`+f.name.Load().(string)+`","manufacturer":"Acme","serialNumber":"S1","attachments":[
			{"id":"`+nasPhoto+`","type":"photo","title":"a.png","mimeType":"image/png","thumbnail":{"id":"`+nasThumb+`"}},
			{"id":"`+nasReceipt+`","type":"receipt","title":"shop.pdf"}]}`)
	case strings.HasSuffix(path, nasReceipt):
		_, _ = io.WriteString(w, receipt)
	default: // any other attachment
		_, _ = io.WriteString(w, picture)
	}
}

func newHomeboxSite(t *testing.T) (*site, *fakeHomebox) {
	t.Helper()
	s, fake := newSite(t), &fakeHomebox{}
	fake.name.Store("NAS")
	fake.status.Store(http.StatusBadGateway)
	server := httptest.NewServer(fake)
	t.Cleanup(server.Close)
	s.api.Inventory = inventory.New(homebox.New(server.URL, "key"))
	s.ask("POST", "/api/devices", `{"mac":"02:00:00:00:00:0a","name":"NAS"}`, 201)
	return s, fake
}

func (s *site) item() shownItem {
	s.t.Helper()
	found := decode[itemAnswer](s.t, s.ask("GET", "/api/devices/1/inventory", "", 200)).Item
	if found == nil {
		s.t.Fatal("the device has no item")
	}
	return *found
}

func (s *site) linked() bool {
	s.t.Helper()
	return decode[[]store.Device](s.t, s.ask("GET", "/api/devices", "", 200))[0].Inventory == homebox.ID
}

func (s *site) age(days int) {
	s.t.Helper()
	if _, err := s.pool.Exec(s.t.Context(), "UPDATE inventory_item SET fetched_at = now() - make_interval(days => $1)", days); err != nil {
		s.t.Fatal(err)
	}
}

func TestInventoryItem(t *testing.T) {
	s, fake := newHomeboxSite(t)
	if got := strings.TrimSpace(s.ask("GET", "/api/devices/1/inventory", "", 200)); got != `{"item":null}` {
		t.Errorf("without a link got %s", got)
	}
	if got := s.ask("GET", "/api/inventory/items?q=nas", "", 200); !strings.Contains(got, nasItem) {
		t.Errorf("the search gave %s", got)
	}
	for body, want := range map[string]int{`{}`: 400, `{"item":"../x"}`: 400} {
		s.ask("PUT", "/api/devices/1/inventory", body, want)
	}
	s.ask("PUT", "/api/devices/9/inventory", `{"item":"`+nasItem+`"}`, 404)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	if !s.linked() {
		t.Error("the list of devices doesn't say that it is linked")
	}
	for _, path := range []string{"/api/devices", "/api/devices/1"} {
		got := s.ask("GET", path, "", 200)
		if !strings.Contains(got, `"inventoryItem":{"name":"NAS","link":"http`) || !strings.Contains(got, "/item/"+nasItem+`"}`) {
			t.Errorf("%s gave %s", path, got)
		}
	}
	got := s.item()
	if got.Name != "NAS" || len(got.Values) != 1 || got.Values[0].Value != "Acme" || len(got.Photos) != 1 || len(got.Documents) != 1 ||
		!strings.HasSuffix(got.Link, "/item/"+nasItem) ||
		!strings.HasSuffix(got.Documents[0].Link, "/api/v1/entities/"+nasItem+"/attachments/"+nasReceipt) || got.Problem != "" {
		t.Errorf("got %+v", got)
	}
	photos := "/api/devices/1/inventory/photos/"
	for path, want := range map[string]int{
		nasPhoto: 200, nasPhoto + "/thumbnail": 200, nasReceipt: 404, nasReceipt + "/thumbnail": 404, nasThumb: 404, "x/thumbnail": 404,
	} {
		if got := s.ask("GET", photos+path, "", want); want == 200 && got != picture {
			t.Errorf("%s gave %q", path, got)
		}
	}
	s.ask("DELETE", "/api/devices/1/inventory", "", 204)
	if s.linked() {
		t.Error("the list of devices says that it is still linked")
	}
	s.ask("DELETE", "/api/devices/1/inventory", "", 404)
	s.ask("GET", photos+nasPhoto, "", 404)
	s.ask("POST", "/api/devices/1/inventory/refresh", "", 404)
	if fake.reads.Load() != 2 { // the two links
		t.Errorf("the item was read %d times", fake.reads.Load())
	}
}

func TestInventoryCopyIsKeptForAWeek(t *testing.T) {
	s, fake := newHomeboxSite(t)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	fake.name.Store("Changed")
	s.age(6)
	if got := s.item(); got.Name != "NAS" {
		t.Errorf("after 6 days got %+v", got)
	}
	s.age(8)
	fake.down.Store(true)
	if got := s.item(); got.Name != "NAS" || got.Problem == "" {
		t.Errorf("after 8 days without Homebox got %+v", got)
	}
	s.ask("GET", "/api/devices/1/inventory/photos/"+nasPhoto+"/thumbnail", "", 200)
	s.ask("POST", "/api/devices/1/inventory/refresh", "", 424)
	fake.down.Store(false)
	if got := s.item(); got.Name != "Changed" || got.Problem != "" {
		t.Errorf("after 8 days got %+v", got)
	}
	fake.name.Store("Again")
	if got := s.ask("POST", "/api/devices/1/inventory/refresh", "", 200); !strings.Contains(got, "Again") {
		t.Errorf("a refresh gave %s", got)
	}
}

func TestInventoryFields(t *testing.T) {
	s, fake := newHomeboxSite(t)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	for _, body := range []string{`{}`, `{"fields":["name"]}`, `{"fields":["custom:"]}`, `{"fields":["notes","notes"]}`} {
		s.ask("PATCH", "/api/inventory/fields", body, 400)
	}
	s.ask("PATCH", "/api/inventory/fields", `{"fields":["serialNumber","custom:Gone"]}`, 204)
	settings := s.ask("GET", "/api/inventory/fields", "", 200)
	for _, want := range []string{
		`{"key":"custom:Ports","name":"Ports"}`, `{"key":"custom:Gone","name":"Gone"}`, `"fields":["serialNumber","custom:Gone"]`,
	} {
		if !strings.Contains(settings, want) {
			t.Errorf("no %s in %s", want, settings)
		}
	}
	fake.down.Store(true)
	if got := s.item(); len(got.Values) != 0 || got.Problem == "" { // what isn't chosen any more is gone at once
		t.Errorf("got %+v", got)
	}
	if got := s.ask("GET", "/api/inventory/fields", "", 200); strings.Contains(got, `"problem":""`) || !strings.Contains(got, "custom:Gone") {
		t.Errorf("without Homebox got %s", got)
	}
	fake.down.Store(false)
	if got := s.item(); len(got.Values) != 1 || got.Values[0].Value != "S1" {
		t.Errorf("got %+v", got)
	}
	s.ask("PATCH", "/api/inventory/fields", `{"fields":[]}`, 204)
}

// TestFieldsChosenDuringARead is about an item that was asked for with the old fields, and is saved after others were chosen.
func TestFieldsChosenDuringARead(t *testing.T) {
	const path = "/api/devices/1/inventory"
	for name, read := range map[string]func(s *site){
		"link":    func(s *site) { s.ask("PUT", path, `{"item":"`+nasItem+`"}`, 200) },
		"refresh": func(s *site) { s.ask("POST", path+"/refresh", "", 200) },
		"old copy": func(s *site) {
			s.age(8)
			s.item()
		},
	} {
		t.Run(name, func(t *testing.T) {
			s, fake := newHomeboxSite(t)
			s.ask("PUT", path, `{"item":"`+nasItem+`"}`, 200)
			choose := func() {
				if err := s.api.Store.SetInventoryFields(t.Context(), homebox.ID, []string{"serialNumber"}); err != nil {
					t.Error(err)
				}
			}
			fake.during.Store(&choose)
			read(s)
			var kept string
			if err := s.pool.QueryRow(t.Context(), "SELECT content->>'values' FROM inventory_item").Scan(&kept); err != nil {
				t.Fatal(err)
			}
			if kept != "[]" {
				t.Errorf("kept the values of the old fields: %s", kept)
			}
			if got := s.item(); len(got.Values) != 1 || got.Values[0].Value != "S1" {
				t.Errorf("got %+v, want only the serial number", got.Values)
			}
		})
	}
}

func TestInventoryIsOff(t *testing.T) {
	s := newSite(t)
	item := "/api/devices/1/inventory"
	photo := item + "/photos/" + nasPhoto
	for _, path := range []string{"/api/inventory/fields", "/api/inventory/items", item, photo, photo + "/thumbnail"} {
		s.ask("GET", path, "", 409)
	}
}

func TestInventoryLinkIsInABackup(t *testing.T) {
	s, _ := newHomeboxSite(t)
	without := s.ask("GET", "/api/backup", "", 200)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	backup := s.ask("GET", "/api/backup", "", 200)
	if !strings.Contains(backup, nasItem) || strings.Contains(backup, "Acme") {
		t.Errorf("got %s", backup)
	}
	s.ask("POST", "/api/restore", without, 200)
	if got := s.ask("GET", "/api/devices/1/inventory", "", 200); !strings.Contains(got, "null") {
		t.Errorf("the restored device still has %s", got)
	}
	s.ask("POST", "/api/restore", backup, 200)
	// The item is only read again when the device's page opens
	if got := s.ask("GET", "/api/devices", "", 200); !strings.Contains(got, `"inventoryItem":{"name":"","link":"http`) {
		t.Errorf("the restored list has %s", got)
	}
	if got := s.item(); got.Name != "NAS" {
		t.Errorf("got %+v", got)
	}
	s.ask("POST", "/api/restore", strings.ReplaceAll(backup, nasItem, "../x"), 400)
}

func TestViewersSeeNoDocuments(t *testing.T) {
	s, _ := newHomeboxSite(t)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	s.api.Auth = auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer}, config.Password{}, "http://app.example", time.Hour, s.api.Store)
	handler := Handler(s.api.Store, s.api, fstest.MapFS{})
	for role, want := range map[auth.Role]bool{auth.Viewer: false, auth.Admin: true} {
		id := sha256.Sum256([]byte(role))
		session := auth.Session{Issuer: testIssuer, Role: role, ExpiresAt: time.Now().Add(time.Hour)}
		if err := s.api.Store.SaveSession(t.Context(), id[:], session, time.Now()); err != nil {
			t.Fatal(err)
		}
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/api/devices/1/inventory", http.NoBody)
		request.AddCookie(&http.Cookie{Name: "lancensus-session", Value: string(role)})
		handler.ServeHTTP(recorder, request)
		if got := recorder.Body.String(); strings.Contains(got, "shop.pdf") != want || !strings.Contains(got, "Acme") {
			t.Errorf("as %s got %s", role, got)
		}
	}
}

func TestInventoryFailuresAreExplained(t *testing.T) {
	s, fake := newHomeboxSite(t)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	s.age(8)
	fake.down.Store(true)
	for status, want := range map[int32]string{
		302: "Homebox is unavailable", 401: "Homebox is unavailable", 404: "Homebox is unavailable",
		500: "Homebox response cannot be parsed", 503: "Homebox response cannot be parsed",
	} {
		fake.status.Store(status)
		if got := s.item(); got.Problem != want || got.Name != "NAS" {
			t.Errorf("%d gave %+v", status, got)
		}
		if got := s.ask("POST", "/api/devices/1/inventory/refresh", "", 424); !strings.Contains(got, want) {
			t.Errorf("%d: a refresh gave %s", status, got)
		}
		if got := s.ask("GET", "/api/inventory/items?q=nas", "", 424); !strings.Contains(got, want) {
			t.Errorf("%d: a search gave %s", status, got)
		}
	}
}

func TestPhotosAskOnceWhileHomeboxIsDown(t *testing.T) {
	s, fake := newHomeboxSite(t)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	photo := "/api/devices/1/inventory/photos/" + nasPhoto
	for status, want := range map[int32]int32{302: 1, 503: 1, 404: 3, 500: 3} { // the last two are only about the photo
		fake.status.Store(status)
		fake.failed.Store(0)
		fake.down.Store(true)
		for range 3 {
			s.ask("GET", photo, "", 424)
		}
		if got := fake.failed.Load(); got != want {
			t.Errorf("with %d Homebox was asked %d times, want %d", status, got, want)
		}
		fake.down.Store(false)
		s.ask("POST", "/api/devices/1/inventory/refresh", "", 200) // always asks, and ends the pause
		s.ask("GET", photo, "", 200)
	}
}

// otherTool has the same items as the server that is asked, and is another tool.
type otherTool struct{ inventory.Tool }

func (otherTool) ID() string   { return "other" }
func (otherTool) Name() string { return "Other" }

func TestAnotherToolStartsWithoutLinks(t *testing.T) {
	s, _ := newHomeboxSite(t)
	s.ask("PUT", "/api/devices/1/inventory", `{"item":"`+nasItem+`"}`, 200)
	s.ask("PATCH", "/api/inventory/fields", `{"fields":["serialNumber"]}`, 204)
	first := s.api.Inventory
	s.api.Inventory = inventory.New(otherTool{homebox.New("http://127.0.0.1:1", "key")})
	if got := s.ask("GET", "/api/devices", "", 200); !strings.Contains(got, `"inventoryItem":null`) {
		t.Errorf("the list has the item of the first tool: %s", got)
	}
	if got := s.ask("GET", "/api/status", "", 200); !strings.Contains(got, `"inventory":{"id":"other","name":"Other"}`) {
		t.Errorf("got the status %s", got)
	}
	if got := s.ask("GET", "/api/devices/1/inventory", "", 200); !strings.Contains(got, "null") {
		t.Errorf("the link of another tool gave %s", got)
	}
	s.ask("GET", "/api/devices/1/inventory/photos/"+nasPhoto+"/thumbnail", "", 404)
	s.ask("DELETE", "/api/devices/1/inventory", "", 404)
	fields := s.ask("GET", "/api/inventory/fields", "", 200)
	if !strings.Contains(fields, `"fields":["description",`) ||
		!strings.Contains(fields, "Other is unavailable, so some custom fields may be out of date") {
		t.Errorf("got the fields %s", fields)
	}
	s.api.Inventory = first // and nothing is lost
	if got := s.item(); len(got.Values) != 1 || got.Values[0].Value != "S1" {
		t.Errorf("got %+v", got)
	}
}
