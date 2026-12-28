// Package homebox reads items from Homebox, an inventory of things at home. It only ever reads: the key that it is given can also write, as
// Homebox has no keys that can't. So nothing here may send any other method than GET, which one function sees to.
package homebox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	connectTimeout   = 3 * time.Second
	itemTimeout      = 20 * time.Second // for an item with all of its thumbnails
	pictureTimeout   = 2 * time.Minute
	largestAnswer    = 4 << 20
	largestThumbnail = 1 << 20
	largestPicture   = 50 << 20
	mostPhotos       = 50
	mostDocuments    = 100
	mostFound        = 25
	mostFields       = 100      // custom names to choose from, and values of an item
	mostThumbnails   = 16 << 20 // bytes of all of an item's
	longestText      = 10_000
	longestExcerpt   = 300 // of a failure, for the log
	sniffed          = 512 // what http.DetectContentType looks at
	customPrefix     = "custom:"
)

// Why something couldn't be read. The details of each are for the log.
var (
	ErrUnavailable = errors.New("homebox is unavailable")           // it didn't answer, or with a redirect or a 4xx
	ErrNotFound    = errors.New("homebox doesn't have this")        // or the key's user may not see it
	ErrUnexpected  = errors.New("homebox's answer can't be parsed") // a 5xx, or something else than was asked for
)

var (
	currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)
	itemID       = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
)

// ValidID tells whether this can be the ID of an item or an attachment. Only such an ID may become a part of an address.
func ValidID(id string) bool { return itemID.MatchString(id) }

// identifier is an ID in an answer. It is empty if it isn't one, so that nothing else can become a part of an address.
type identifier string

func (i *identifier) UnmarshalJSON(content []byte) error {
	var id string
	if err := json.Unmarshal(content, &id); err != nil {
		return err
	}
	if *i = ""; ValidID(id) {
		*i = identifier(id)
	}
	return nil
}

// Field is a detail of an item that can be shown.
type Field struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

var builtIn = []Field{
	{"description", "Description"},
	{"location", "Location"},
	{"tags", "Tags"},
	{"quantity", "Quantity"},
	{"assetId", "Asset ID"},
	{"manufacturer", "Manufacturer"},
	{"modelNumber", "Model number"},
	{"serialNumber", "Serial number"},
	{"purchaseDate", "Purchase date"},
	{"purchaseFrom", "Purchased from"},
	{"purchasePrice", "Purchase price"},
	{"warrantyExpires", "Warranty expires"},
	{"warrantyDetails", "Warranty details"},
	{"lifetimeWarranty", "Lifetime warranty"},
	{"insured", "Insured"},
	{"notes", "Notes"},
}

// Fields returns the fields that every item has, and the custom ones with these names.
func Fields(custom []string) []Field {
	fields := slices.Clone(builtIn)
	for _, name := range custom {
		fields = append(fields, Field{customPrefix + name, name})
	}
	return fields
}

// CustomName returns the name of a custom field from its key, or nothing.
func CustomName(key string) string {
	name, custom := strings.CutPrefix(key, customPrefix)
	if !custom {
		return ""
	}
	return name
}

// ValidKey tells whether a key can be a field's. A custom one needn't exist.
func ValidKey(key string) bool {
	return CustomName(key) != "" || slices.ContainsFunc(builtIn, func(f Field) bool { return f.Key == key })
}

// Item is what is kept of an item in Homebox.
type Item struct {
	Name      string     `json:"name"`
	Values    []Value    `json:"values"`
	Photos    []Photo    `json:"photos"`
	Documents []Document `json:"documents"`

	Thumbnails map[string][]byte `json:"-"` // by the photo's ID

	thumbnailBytes int
}

// Value is a chosen field of an item that isn't empty.
type Value struct {
	Key      string `json:"key"`
	Name     string `json:"name"`
	Value    string `json:"value"`
	Currency string `json:"currency"` // the code of a price's, such as NZD, or empty
}

// Photo is one that a browser can show, as a thumbnail or as it is.
type Photo struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Thumbnail bool   `json:"thumbnail"`
	Original  bool   `json:"original"`
	Primary   bool   `json:"primary"` // the one that Homebox shows for the item
}

// Document is any other attachment, such as a manual or a receipt. Only its name is read.
type Document struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
	Link  string `json:"link"` // only in an answer, as Homebox can move
}

// Found is an item that a search found.
type Found struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

// Client reads from one Homebox.
type Client struct {
	address, key string
	http         *http.Client
}

// New returns a client for the Homebox at an address, which has no slash at its end.
func New(address, key string) *Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: connectTimeout}).DialContext,
		TLSHandshakeTimeout: connectTimeout, ResponseHeaderTimeout: itemTimeout, IdleConnTimeout: time.Minute, ForceAttemptHTTP2: true,
	}
	return &Client{address: address, key: key, http: &http.Client{
		Transport: transport,
		// An attachment can be a link to any address, which nobody may make this machine visit
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Link returns the page of an item in Homebox.
func (c *Client) Link(id string) string { return c.address + "/item/" + id }

// DocumentLink returns the address of an attachment, which Homebox opens for whoever is signed in to it. A copy from before the IDs were kept has the
// item's page instead.
func (c *Client) DocumentLink(item, id string) string {
	if !ValidID(id) {
		return c.Link(item)
	}
	return c.address + "/api/v1/entities/" + item + "/attachments/" + id
}

// Search returns the first items that match a text, as Homebox's own search does.
func (c *Client) Search(ctx context.Context, text string) ([]Found, error) {
	ctx, cancel := context.WithTimeout(ctx, itemTimeout)
	defer cancel()
	var answer struct {
		Items []struct {
			ID     identifier     `json:"id"`
			Name   untrusted.Text `json:"name"`
			Parent *named         `json:"parent"`
		} `json:"items"`
	}
	query := url.Values{"q": {text}, "page": {"1"}, "pageSize": {strconv.Itoa(mostFound)}}
	if err := c.read(ctx, "/entities", query, &answer); err != nil {
		return nil, err
	}
	found := []Found{}
	for _, item := range answer.Items {
		if item.ID != "" && len(found) < mostFound {
			found = append(found, Found{ID: string(item.ID), Name: item.Name.Line(), Location: item.Parent.text()})
		}
	}
	return found, nil
}

// CustomFields returns the names of the custom fields that any item has.
func (c *Client) CustomFields(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, itemTimeout)
	defer cancel()
	var answer []untrusted.Text
	if err := c.read(ctx, "/entities/fields", nil, &answer); err != nil {
		return nil, err
	}
	names := []string{}
	for _, text := range answer {
		if name := text.Line(); name != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return names[:min(len(names), mostFields)], nil
}

// Item reads an item, with only the chosen fields, and its thumbnails.
func (c *Client) Item(ctx context.Context, id string, keys []string) (Item, error) {
	ctx, cancel := context.WithTimeout(ctx, itemTimeout)
	defer cancel()
	if !ValidID(id) {
		return Item{}, ErrNotFound
	}
	var answer entity
	if err := c.read(ctx, "/entities/"+id, nil, &answer); err != nil {
		return Item{}, err
	}
	currency := ""
	if answer.PurchasePrice != 0 && slices.Contains(keys, "purchasePrice") {
		var err error
		if currency, err = c.currency(ctx); err != nil {
			return Item{}, err
		}
	}
	item := Item{
		Name: answer.Name.Line(), Values: answer.chosen(keys, currency),
		Photos: []Photo{}, Documents: []Document{}, Thumbnails: map[string][]byte{},
	}
	slices.SortStableFunc(answer.Attachments, func(a, b attachment) int { return b.rank() - a.rank() })
	for _, a := range answer.Attachments {
		if a.isPhoto() {
			if err := c.addPhoto(ctx, id, a, &item); err != nil {
				return Item{}, err
			}
		} else {
			item.addDocument(a)
		}
	}
	return item, nil
}

// Picture opens a photo as it was uploaded, and returns its type. Whoever calls it has to close it.
func (c *Client) Picture(ctx context.Context, item, id string) (string, io.ReadCloser, error) {
	if !ValidID(item) || !ValidID(id) {
		return "", nil, ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, pictureTimeout)
	body, err := c.get(ctx, "/entities/"+item+"/attachments/"+id, nil)
	if err != nil {
		cancel()
		return "", nil, err
	}
	opened := &picture{body: body, cancel: cancel}
	start, err := io.ReadAll(io.LimitReader(body, sniffed))
	kind := PictureType(start)
	if err != nil || kind == "" {
		_ = opened.Close()
		return "", nil, errors.Join(ErrUnexpected, err)
	}
	opened.Reader = io.LimitReader(io.MultiReader(bytes.NewReader(start), body), largestPicture)
	return kind, opened, nil
}

// get is the only function that asks Homebox anything, and it can only read.
func (c *Client) get(ctx context.Context, path string, query url.Values) (io.ReadCloser, error) {
	address := c.address + "/api/v1" + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("ask Homebox: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+c.key)
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response.Body, nil
	}
	defer func() { _ = response.Body.Close() }()
	return nil, failure(response)
}

// errGateway is a proxy's answer for a Homebox that is down.
var errGateway = fmt.Errorf("%w", ErrUnexpected)

// Down tells whether an error is about all of Homebox, so that asking for something else would fail too.
func Down(err error) bool { return errors.Is(err, ErrUnavailable) || errors.Is(err, errGateway) }

// failure describes an answer that isn't a success, for the log. A proxy in front of Homebox can also have sent it, such as a redirect to a status
// page.
func failure(response *http.Response) error {
	reason := ErrUnavailable
	switch {
	case response.StatusCode == http.StatusNotFound:
		reason = ErrNotFound
	case response.StatusCode >= http.StatusBadGateway && response.StatusCode <= http.StatusGatewayTimeout:
		reason = errGateway
	case response.StatusCode >= http.StatusInternalServerError:
		reason = ErrUnexpected
	}
	details := fmt.Sprintf("GET %s gave %d %s", response.Request.URL.Path, response.StatusCode, http.StatusText(response.StatusCode))
	if to, err := response.Location(); err == nil {
		details += ", a redirect to " + line(to.Scheme+"://"+to.Host+to.Path) // the rest could hold a secret
	}
	if hint := hints[response.StatusCode]; hint != "" {
		details += " (" + hint + ")"
	}
	start, _ := io.ReadAll(io.LimitReader(response.Body, longestExcerpt))
	if text := line(string(start)); text != "" {
		details += ": " + text
	}
	return fmt.Errorf("%w: %s", reason, details)
}

var hints = map[int]string{
	http.StatusUnauthorized: "is HOMEBOX_API_KEY right, and not expired?",
	http.StatusForbidden:    "may the user of HOMEBOX_API_KEY see this?",
	http.StatusNotFound:     "was it deleted, or is HOMEBOX_URL wrong?",
}

func (c *Client) read(ctx context.Context, path string, query url.Values, into any) error {
	body, err := c.get(ctx, path, query)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	if err = json.NewDecoder(io.LimitReader(body, largestAnswer)).Decode(into); err != nil {
		return fmt.Errorf("%w: GET /api/v1%s isn't the JSON of Homebox: %w", ErrUnexpected, path, err)
	}
	return nil
}

// serious returns only an error that would also fail the rest of an item. The item is worth showing without a detail that had another one.
func serious(err error) error {
	if Down(err) {
		return err
	}
	return nil
}

// currency returns the code of the one that the prices are in, or nothing if Homebox doesn't tell. It is the same for a whole collection.
func (c *Client) currency(ctx context.Context) (string, error) {
	var group struct {
		Currency untrusted.Text `json:"currency"`
	}
	if err := c.read(ctx, "/groups", nil, &group); err != nil {
		return "", serious(err)
	}
	if code := strings.ToUpper(group.Currency.Line()); currencyCode.MatchString(code) {
		return code, nil
	}
	return "", nil
}

func (i *Item) addDocument(a attachment) {
	if len(i.Documents) < mostDocuments {
		i.Documents = append(i.Documents, Document{ID: string(a.ID), Title: a.Title.Line(), Type: a.Type.Line()})
	}
}

// addPhoto adds a photo to an item, with its thumbnail. One that no browser can show is a document, so that it isn't missed.
func (c *Client) addPhoto(ctx context.Context, id string, a attachment, item *Item) error {
	if a.ID == "" || len(item.Photos) == mostPhotos {
		return nil
	}
	original, err := c.showable(ctx, id, a)
	if err != nil {
		return err
	}
	photo := Photo{ID: string(a.ID), Title: a.Title.Line(), Original: original, Primary: a.Primary}
	if a.Thumbnail != nil && item.thumbnailBytes < mostThumbnails {
		content, err := c.thumbnail(ctx, id, string(a.Thumbnail.ID))
		if err != nil {
			return err
		}
		if content != nil {
			photo.Thumbnail, item.Thumbnails[photo.ID] = true, content
			item.thumbnailBytes += len(content)
		}
	}
	if photo.Thumbnail || photo.Original {
		item.Photos = append(item.Photos, photo)
	} else {
		item.addDocument(a)
	}
	return nil
}

// showable tells whether a browser can show a photo as it was uploaded. Homebox only knows the type of those that were uploaded since v0.20, and
// calls older ones application/octet-stream. So the start of such a photo is read.
func (c *Client) showable(ctx context.Context, item string, a attachment) (bool, error) {
	kind := a.MimeType.Line()
	if kind == "image/jpg" || slices.Contains(pictureTypes, kind) {
		return true, nil
	}
	if kind == "link/url" { // it redirects to another site
		return false, nil
	}
	_, content, err := c.Picture(ctx, item, string(a.ID))
	if err != nil {
		return false, serious(err)
	}
	_ = content.Close()
	return true, nil
}

// thumbnail returns nothing for one that is missing, or that a browser can't show.
func (c *Client) thumbnail(ctx context.Context, item, id string) ([]byte, error) {
	if !ValidID(id) {
		return nil, nil
	}
	body, err := c.get(ctx, "/entities/"+item+"/attachments/"+id, nil)
	if err != nil {
		return nil, serious(err)
	}
	defer func() { _ = body.Close() }()
	content, err := io.ReadAll(io.LimitReader(body, largestThumbnail+1))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(content) > largestThumbnail || PictureType(content) == "" {
		return nil, nil
	}
	return content, nil
}

type picture struct {
	io.Reader

	body   io.Closer
	cancel context.CancelFunc
}

func (p *picture) Close() error {
	defer p.cancel()
	return p.body.Close()
}

var pictureTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp", "image/bmp"}

// PictureType returns the type of a picture from its content, whatever Homebox calls it, or nothing if it isn't one that is safe to show. So a page
// or an SVG, which can hold scripts, is never handed on.
func PictureType(content []byte) string {
	if kind := http.DetectContentType(content); slices.Contains(pictureTypes, kind) {
		return kind
	}
	return ""
}

// entity is an item as Homebox answers with it. All of its text is untrusted, as somebody else can have taken over Homebox.
type entity struct {
	Name             untrusted.Text `json:"name"`
	Description      untrusted.Text `json:"description"`
	Location         *named         `json:"location"`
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

func (n *named) text() string {
	if n == nil {
		return ""
	}
	return n.Name.Line()
}

type custom struct {
	Type    untrusted.Text `json:"type"`
	Name    untrusted.Text `json:"name"`
	Text    untrusted.Text `json:"textValue"`
	Number  float64        `json:"numberValue"`
	Boolean bool           `json:"booleanValue"`
}

type attachment struct {
	ID        identifier     `json:"id"`
	Type      untrusted.Text `json:"type"`
	Title     untrusted.Text `json:"title"`
	MimeType  untrusted.Text `json:"mimeType"`
	Primary   bool           `json:"primary"`
	Thumbnail *struct {
		ID identifier `json:"id"`
	} `json:"thumbnail"`
}

func (a attachment) isPhoto() bool { return a.Type.Line() == "photo" }

// rank puts the primary photo before all others.
func (a attachment) rank() int {
	if a.Primary && a.isPhoto() {
		return 1
	}
	return 0
}

// chosen returns the fields with these keys that aren't empty, in the order of the keys.
func (e *entity) chosen(keys []string, currency string) []Value {
	tags := make([]string, len(e.Tags))
	for i := range e.Tags {
		tags[i] = e.Tags[i].text()
	}
	texts := map[string]string{
		"description": long(e.Description), "location": e.Location.text(), "tags": strings.Join(tags, ", "), "quantity": number(e.Quantity),
		"assetId": long(e.AssetID), "manufacturer": long(e.Manufacturer), "modelNumber": long(e.ModelNumber), "serialNumber": long(e.SerialNumber),
		"purchaseDate": long(e.PurchaseDate), "purchaseFrom": long(e.PurchaseFrom), "purchasePrice": number(e.PurchasePrice),
		"warrantyExpires": long(e.WarrantyExpires), "warrantyDetails": long(e.WarrantyDetails), "lifetimeWarranty": yes[e.LifetimeWarranty],
		"insured": yes[e.Insured], "notes": long(e.Notes),
	}
	found := map[string][]Value{} // more than one custom field can have the same name
	for _, field := range builtIn {
		found[field.Key] = []Value{{Key: field.Key, Name: field.Name, Value: texts[field.Key]}}
	}
	found["purchasePrice"][0].Currency = currency
	for _, field := range e.Fields {
		name := field.Name.Line()
		found[customPrefix+name] = append(found[customPrefix+name], Value{Key: customPrefix + name, Name: name, Value: field.value()})
	}
	values := []Value{}
	for _, key := range keys {
		for _, value := range found[key] {
			if value.Value = untrusted.New(value.Value).Lines(longestText); value.Value != "" && len(values) < mostFields {
				values = append(values, value)
			}
		}
	}
	return values
}

func (c custom) value() string {
	switch c.Type.Line() {
	case "text":
		return long(c.Text)
	case "number":
		return strconv.FormatFloat(c.Number, 'f', -1, 64)
	case "boolean":
		if c.Boolean {
			return "Yes"
		}
		return "No"
	default: // Homebox doesn't answer with the value of a time
		return ""
	}
}

// number is nothing for 0, which is what Homebox has for a price that nobody typed.
func number(value float64) string {
	if value == 0 {
		return ""
	}
	return strconv.FormatFloat(value, 'f', -1, 64)
}

// yes is nothing for false, as that is also what nobody filled in.
var yes = map[bool]string{true: "Yes"}

func long(text untrusted.Text) string { return text.Lines(longestText) }

func line(text string) string { return untrusted.New(text).Line() }
