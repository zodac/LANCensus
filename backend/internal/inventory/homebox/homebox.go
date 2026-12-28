// Package homebox reads from Homebox (https://github.com/sysadminsmedia/homebox), v0.27.0 or later. It was written for v0.27.1.
//
// Homebox has no keys that can only read yet, so INVENTORY_API_KEY can also write there.
package homebox

import (
	"context"
	"io"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/untrusted"
)

// ID is what INVENTORY_TOOL is set to.
const ID = "homebox"

const (
	api           = "/api/v1"
	purchasePrice = "purchasePrice"
)

// Every ID in Homebox is one. Others, such as "fields", would be another address of its API.
var uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}(-[0-9a-fA-F]{4}){3}-[0-9a-fA-F]{12}$`)

var fields = []inventory.Field{
	{Key: inventory.KeyDescription, Name: "Description", Usual: true},
	{Key: "location", Name: "Location", Usual: true},
	{Key: "tags", Name: "Tags"},
	{Key: "quantity", Name: "Quantity"},
	{Key: "assetId", Name: "Asset ID"},
	{Key: "manufacturer", Name: "Manufacturer", Usual: true},
	{Key: "modelNumber", Name: "Model number", Usual: true},
	{Key: "serialNumber", Name: "Serial number"},
	{Key: "purchaseDate", Name: "Purchase date"},
	{Key: "purchaseFrom", Name: "Purchased from"},
	{Key: purchasePrice, Name: "Purchase price"},
	{Key: "warrantyExpires", Name: "Warranty expires"},
	{Key: "warrantyDetails", Name: "Warranty details"},
	{Key: "lifetimeWarranty", Name: "Lifetime warranty"},
	{Key: "insured", Name: "Insured"},
	{Key: inventory.KeyNotes, Name: "Notes", Usual: true},
}

// Tool is one Homebox.
type Tool struct {
	client *inventory.Client
}

// New returns the Homebox at an address.
func New(address, key string) *Tool {
	return &Tool{inventory.NewClient(address, "Bearer "+key)}
}

// ID implements inventory.Tool.
func (*Tool) ID() string { return ID }

// Name implements inventory.Tool.
func (*Tool) Name() string { return "Homebox" }

// Fields implements inventory.Tool.
func (*Tool) Fields() []inventory.Field { return fields }

// ItemLink implements inventory.Tool.
func (t *Tool) ItemLink(item string) string { return t.client.Address("/item/" + item) }

// DocumentLink implements inventory.Tool. Homebox knows the user's browser by its cookie.
func (t *Tool) DocumentLink(item, attachment string) string {
	return t.client.Address(attachmentPath(item, attachment))
}

// Open implements inventory.Tool. A thumbnail is an attachment too.
func (t *Tool) Open(ctx context.Context, item, attachment string) (io.ReadCloser, error) {
	if !uuid.MatchString(item) || !uuid.MatchString(attachment) {
		return nil, inventory.ErrNotFound
	}
	return t.client.Open(ctx, attachmentPath(item, attachment), nil)
}

func attachmentPath(item, attachment string) string {
	return api + "/entities/" + item + "/attachments/" + attachment
}

// CustomFields implements inventory.Tool.
func (t *Tool) CustomFields(ctx context.Context) ([]untrusted.Text, error) {
	var names []untrusted.Text
	err := t.client.Read(ctx, api+"/entities/fields", nil, &names)
	return names, err
}

// Search implements inventory.Tool, with Homebox's own search.
func (t *Tool) Search(ctx context.Context, text string, most int) ([]inventory.Match, error) {
	var answer struct {
		Items []struct {
			ID     inventory.ID   `json:"id"`
			Name   untrusted.Text `json:"name"`
			Parent named          `json:"parent"`
		} `json:"items"`
	}
	query := url.Values{"q": {text}, "page": {"1"}, "pageSize": {strconv.Itoa(most)}}
	if err := t.client.Read(ctx, api+"/entities", query, &answer); err != nil {
		return nil, err
	}
	matches := make([]inventory.Match, 0, len(answer.Items))
	for _, item := range answer.Items {
		matches = append(matches, inventory.Match{ID: item.ID, Name: item.Name, Location: item.Parent.Name})
	}
	return matches, nil
}

// Read implements inventory.Tool.
func (t *Tool) Read(ctx context.Context, item string, keys []string) (inventory.Entry, error) {
	if !uuid.MatchString(item) {
		return inventory.Entry{}, inventory.ErrNotFound
	}
	var answer entity
	if err := t.client.Read(ctx, api+"/entities/"+item, nil, &answer); err != nil {
		return inventory.Entry{}, err
	}
	entry := inventory.Entry{Name: answer.Name, Details: answer.details()}
	if answer.PurchasePrice != 0 {
		price := inventory.Detail{Key: purchasePrice, Value: number(answer.PurchasePrice)}
		if slices.Contains(keys, purchasePrice) {
			var err error
			if price.Currency, err = t.currency(ctx); err != nil {
				return inventory.Entry{}, err
			}
		}
		entry.Details = append(entry.Details, price)
	}
	for _, a := range answer.Attachments {
		entry.Attachments = append(entry.Attachments, inventory.Attachment{
			ID: a.ID, Title: a.Title, Kind: a.Type, MimeType: a.MimeType, Photo: a.Type.Line() == "photo", Primary: a.Primary,
			Elsewhere: a.MimeType.Line() == "link/url", Thumbnail: a.Thumbnail.ID,
		})
	}
	return entry, nil
}

// currency returns the code of the one that the prices are in, or nothing if Homebox doesn't tell. It is the same for a whole collection.
func (t *Tool) currency(ctx context.Context) (untrusted.Text, error) {
	var group struct {
		Currency untrusted.Text `json:"currency"`
	}
	err := t.client.Read(ctx, api+"/groups", nil, &group)
	return group.Currency, inventory.Serious(err)
}

// entity is an item as Homebox answers with it.
type entity struct {
	Name             untrusted.Text `json:"name"`
	Description      untrusted.Text `json:"description"`
	Location         named          `json:"location"`
	Tags             []named        `json:"tags"`
	Quantity         float64        `json:"quantity"`
	AssetID          untrusted.Text `json:"assetId"`
	Manufacturer     untrusted.Text `json:"manufacturer"`
	ModelNumber      untrusted.Text `json:"modelNumber"`
	SerialNumber     untrusted.Text `json:"serialNumber"`
	PurchaseDate     untrusted.Text `json:"purchaseDate"`
	PurchaseFrom     untrusted.Text `json:"purchaseFrom"`
	PurchasePrice    float64        `json:"purchasePrice"`
	WarrantyExpires  untrusted.Text `json:"warrantyExpires"`
	WarrantyDetails  untrusted.Text `json:"warrantyDetails"`
	LifetimeWarranty bool           `json:"lifetimeWarranty"`
	Insured          bool           `json:"insured"`
	Notes            untrusted.Text `json:"notes"`
	Fields           []custom       `json:"fields"`
	Attachments      []attachment   `json:"attachments"`
}

type named struct {
	Name untrusted.Text `json:"name"`
}

type custom struct {
	Type    untrusted.Text `json:"type"`
	Name    untrusted.Text `json:"name"`
	Text    untrusted.Text `json:"textValue"`
	Number  float64        `json:"numberValue"`
	Boolean bool           `json:"booleanValue"`
}

type attachment struct {
	ID        inventory.ID   `json:"id"`
	Type      untrusted.Text `json:"type"` // Homebox's kind, such as photo or receipt
	Title     untrusted.Text `json:"title"`
	MimeType  untrusted.Text `json:"mimeType"` // application/octet-stream for one from before v0.20
	Primary   bool           `json:"primary"`
	Thumbnail struct {
		ID inventory.ID `json:"id"`
	} `json:"thumbnail"`
}

// details returns all fields but the price.
func (e *entity) details() []inventory.Detail {
	tags := make([]string, len(e.Tags))
	for i, tag := range e.Tags {
		tags[i] = tag.Name.Line()
	}
	details := make([]inventory.Detail, 0, 15+len(e.Fields))
	details = append(details, []inventory.Detail{
		{Key: inventory.KeyDescription, Value: e.Description},
		{Key: "location", Value: e.Location.Name},
		{Key: "tags", Value: inventory.Plain(strings.Join(tags, ", "))},
		{Key: "quantity", Value: number(e.Quantity)},
		{Key: "assetId", Value: e.AssetID},
		{Key: "manufacturer", Value: e.Manufacturer},
		{Key: "modelNumber", Value: e.ModelNumber},
		{Key: "serialNumber", Value: e.SerialNumber},
		{Key: "purchaseDate", Value: e.PurchaseDate},
		{Key: "purchaseFrom", Value: e.PurchaseFrom},
		{Key: "warrantyExpires", Value: e.WarrantyExpires},
		{Key: "warrantyDetails", Value: e.WarrantyDetails},
		{Key: "lifetimeWarranty", Value: yes[e.LifetimeWarranty]},
		{Key: "insured", Value: yes[e.Insured]},
		{Key: inventory.KeyNotes, Value: e.Notes},
	}...)
	for _, field := range e.Fields {
		details = append(details, inventory.Detail{Name: field.Name, Value: field.value()})
	}
	return details
}

func (c custom) value() untrusted.Text {
	switch c.Type.Line() {
	case "text":
		return c.Text
	case "number":
		return inventory.Plain(strconv.FormatFloat(c.Number, 'f', -1, 64))
	case "boolean":
		return yesOrNo[c.Boolean]
	default: // Homebox doesn't answer with the value of a time
		return untrusted.Text{}
	}
}

// number is nothing for 0, which is what Homebox has for a price that nobody typed.
func number(value float64) untrusted.Text {
	if value == 0 {
		return untrusted.Text{}
	}
	return inventory.Plain(strconv.FormatFloat(value, 'f', -1, 64))
}

var (
	yesOrNo = map[bool]untrusted.Text{true: inventory.Plain("Yes"), false: inventory.Plain("No")}
	yes     = map[bool]untrusted.Text{true: inventory.Plain("Yes")} // nothing for false, as that is also what nobody filled in
)
