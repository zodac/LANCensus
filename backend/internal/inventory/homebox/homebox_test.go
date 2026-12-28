package homebox

import (
	"errors"
	"slices"
	"testing"

	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/inventory/inventorytest"
)

const (
	nas     = "aaaaaaaa-0000-0000-0000-000000000001"
	front   = "bbbbbbbb-0000-0000-0000-000000000001"
	small   = "cccccccc-0000-0000-0000-000000000001"
	heic    = "bbbbbbbb-0000-0000-0000-000000000002"
	site    = "bbbbbbbb-0000-0000-0000-000000000003"
	receipt = "bbbbbbbb-0000-0000-0000-000000000004"
	old     = "bbbbbbbb-0000-0000-0000-000000000005"
	png     = "\x89PNG\r\n\x1a\n and the rest"
)

// What Homebox v0.27.1 sends, cut down.
var example = inventorytest.Example{
	New:  func(address, key string) *inventory.Inventory { return inventory.New(New(address, key)) },
	Item: nas, Search: "a&b",
	Answers: map[string]string{
		"/api/v1/entities":        `{"items":[{"id":"` + nas + `","name":"NAS","parent":{"name":"Rack"}},{"id":"x/y","name":"Bad"}]}`,
		"/api/v1/entities/fields": `["Ports","MAC"]`,
		"/api/v1/groups":          `{"name":"Home","currency":"nzd"}`,
		"/api/v1/entities/" + nas: `{"id":"` + nas + `","name":"NAS","description":"","quantity":1,"insured":false,"notes":"One\ntwo\u202e",
			"assetId":"000-042","serialNumber":"S1","manufacturer":"Acme","purchasePrice":12.5,"purchaseDate":"2025-03-04","warrantyExpires":"",
			"lifetimeWarranty":true,"location":{"name":"Rack"},"parent":{"name":"Rack"},"tags":[{"name":"net"},{"name":"home"}],
			"fields":[{"type":"text","name":"MAC","textValue":"aa:bb"},{"type":"number","name":"Ports","numberValue":8},
				{"type":"boolean","name":"PoE","booleanValue":false},{"type":"time","name":"Since"}],
			"attachments":[
				{"id":"` + front + `","type":"photo","title":"a.png","mimeType":"image/png","thumbnail":{"id":"` + small + `"}},
				{"id":"` + heic + `","type":"photo","title":"b.heic","mimeType":"image/heic","thumbnail":null},
				{"id":"` + site + `","type":"photo","title":"c","mimeType":"link/url"},
				{"id":"` + old + `","type":"photo","title":"old.jpg","mimeType":"application/octet-stream","primary":true},
				{"id":"` + receipt + `","type":"receipt","title":"shop.pdf","mimeType":"application/pdf"}]}`,
		"/api/v1/entities/" + nas + "/attachments/" + front: png,
		"/api/v1/entities/" + nas + "/attachments/" + small: png,
		"/api/v1/entities/" + nas + "/attachments/" + old:   png,
	},
}

func TestTool(t *testing.T) { inventorytest.Check(t, example) }

func TestItem(t *testing.T) {
	shown := example.Serve(t)
	keys := []string{
		"custom:Ports", "notes", "description", "location", "tags", "assetId", "purchasePrice", "insured", "lifetimeWarranty", "custom:PoE",
		"custom:Since",
	}
	got, err := shown.Item(t.Context(), nas, keys)
	if err != nil {
		t.Fatal(err)
	}
	want := []inventory.Value{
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
	photos := []inventory.Photo{ // the primary one first
		{ID: old, Title: "old.jpg", Original: true, Primary: true},
		{ID: front, Title: "a.png", Thumbnail: true, Original: true},
	}
	if !slices.Equal(got.Photos, photos) {
		t.Errorf("got %+v, want %+v", got.Photos, photos)
	}
	documents := []inventory.Document{ // also the photos that no browser shows
		{ID: heic, Title: "b.heic", Type: "photo"}, {ID: site, Title: "c", Type: "photo"}, {ID: receipt, Title: "shop.pdf", Type: "receipt"},
	}
	if !slices.Equal(got.Documents, documents) {
		t.Errorf("got %+v, want %+v", got.Documents, documents)
	}
	names, err := shown.CustomFields(t.Context())
	if err != nil || !slices.Equal(names, []string{"MAC", "Ports"}) {
		t.Errorf("got the custom fields %q, error %v", names, err)
	}
	found, err := shown.Search(t.Context(), "a&b")
	if err != nil || !slices.Equal(found, []inventory.Found{{ID: nas, Name: "NAS", Location: "Rack"}}) {
		t.Errorf("found %+v, error %v", found, err)
	}
	if _, err = shown.Item(t.Context(), "fields", nil); !errors.Is(err, inventory.ErrNotFound) {
		t.Errorf("another address of the API gave %v", err)
	}
	tool := New("https://box.example", "key")
	if tool.ItemLink(nas) != "https://box.example/item/"+nas ||
		tool.DocumentLink(nas, receipt) != "https://box.example/api/v1/entities/"+nas+"/attachments/"+receipt {
		t.Errorf("got the links %s and %s", tool.ItemLink(nas), tool.DocumentLink(nas, receipt))
	}
}
