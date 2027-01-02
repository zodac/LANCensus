package inventory

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	itemTimeout      = 20 * time.Second // for an item with all of its thumbnails
	pictureTimeout   = 2 * time.Minute
	largestThumbnail = 1 << 20
	largestPicture   = 50 << 20
	largestFile      = 5 << 20  // that is handed to an AI agent, as all of it is in memory, more than once
	mostThumbnails   = 16 << 20 // bytes of all of an item's
	mostPhotos       = 50
	photosAtOnce     = 6 // to ask for, so that many of them fit in the time for an item
	mostDocuments    = 100
	mostFound        = 25
	mostNames        = 500 // custom fields to choose from
	longestText      = 10_000
	sniffed          = 512 // what http.DetectContentType looks at
)

const (
	// MostFields is how many fields can be chosen, and how many values of an item are kept.
	MostFields = 100
	// CustomPrefix is what the key of a custom field starts with, before its name.
	CustomPrefix = "custom:"
)

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

// The types that File returns, besides those of pictures.
const (
	TypePDF  = "application/pdf"
	TypeText = "text/plain; charset=utf-8"
)

// Why File doesn't hand on a file that the tool has.
var (
	ErrTooLarge  = errors.New("the file is larger than 5 MB")
	ErrOtherType = errors.New("the file isn't a picture, a PDF or plain text")
)

// Item is what is kept of an item, clean and limited.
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
	Primary   bool   `json:"primary"` // the one that the tool shows for the item
}

// Document is any other attachment, such as a manual or a receipt. Only its name is read.
type Document struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Type  string `json:"type"`
	Link  string `json:"link"` // only in an answer, as the tool can move
}

// Found is an item that a search found.
type Found struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Location string `json:"location"`
}

// Inventory reads from a tool, and trusts nothing of what it answers.
type Inventory struct {
	tool Tool
}

// New returns the inventory of a tool.
func New(tool Tool) *Inventory { return &Inventory{tool} }

// ID returns that of the tool.
func (i *Inventory) ID() string { return i.tool.ID() }

// Name returns that of the tool, as users call it.
func (i *Inventory) Name() string { return i.tool.Name() }

// Link returns the page of an item.
func (i *Inventory) Link(item string) string { return i.tool.ItemLink(item) }

// DocumentLink returns the address of an attachment. A copy from before its ID was kept has the item's page instead.
func (i *Inventory) DocumentLink(item, id string) string {
	if !ValidID(id) {
		return i.Link(item)
	}
	return i.tool.DocumentLink(item, id)
}

// Fields returns the tool's own fields, and the custom ones with these names.
func (i *Inventory) Fields(custom []string) []Field {
	fields := slices.Clone(i.tool.Fields())
	for _, name := range custom {
		fields = append(fields, Field{Key: CustomPrefix + name, Name: name})
	}
	return fields
}

// UsualFields returns the keys of the fields to show until an administrator chooses others.
func (i *Inventory) UsualFields() []string {
	keys := []string{}
	for _, field := range i.tool.Fields() {
		if field.Usual {
			keys = append(keys, field.Key)
		}
	}
	return keys
}

// CustomName returns the name of a custom field from its key, or nothing.
func CustomName(key string) string {
	name, custom := strings.CutPrefix(key, CustomPrefix)
	if !custom {
		return ""
	}
	return name
}

// ValidKey tells whether a key can be a field's. A custom one needn't exist.
func (i *Inventory) ValidKey(key string) bool {
	return CustomName(key) != "" || slices.ContainsFunc(i.tool.Fields(), func(f Field) bool { return f.Key == key })
}

// CustomFields returns the names of the fields that users of the tool made themselves.
func (i *Inventory) CustomFields(ctx context.Context) ([]string, error) {
	ctx, cancel := context.WithTimeout(ctx, itemTimeout)
	defer cancel()
	texts, err := i.tool.CustomFields(ctx)
	if err != nil {
		return nil, err
	}
	names := []string{}
	for _, text := range texts {
		if name := text.Line(); name != "" {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	names = slices.Compact(names)
	return names[:min(len(names), mostNames)], nil
}

// Search returns the first items that match a text.
func (i *Inventory) Search(ctx context.Context, text string) ([]Found, error) {
	ctx, cancel := context.WithTimeout(ctx, itemTimeout)
	defer cancel()
	matches, err := i.tool.Search(ctx, text, mostFound)
	if err != nil {
		return nil, err
	}
	found := []Found{}
	for _, match := range matches {
		if ValidID(string(match.ID)) && len(found) < mostFound {
			found = append(found, Found{ID: string(match.ID), Name: match.Name.Line(), Location: match.Location.Line()})
		}
	}
	return found, nil
}

// Item reads an item, with only the chosen fields, and its thumbnails.
func (i *Inventory) Item(ctx context.Context, id string, keys []string) (Item, error) {
	ctx, cancel := context.WithTimeout(ctx, itemTimeout)
	defer cancel()
	if !ValidID(id) {
		return Item{}, ErrNotFound
	}
	entry, err := i.tool.Read(ctx, id, keys)
	if err != nil {
		return Item{}, err
	}
	item := Item{
		Name: entry.Name.Line(), Values: i.chosen(entry.Details, keys),
		Photos: []Photo{}, Documents: []Document{}, Thumbnails: map[string][]byte{},
	}
	slices.SortStableFunc(entry.Attachments, func(a, b Attachment) int { return b.rank() - a.rank() })
	for some := range slices.Chunk(entry.Attachments, photosAtOnce) {
		for n, read := range i.readPhotos(ctx, id, some, &item) {
			if read.err != nil {
				return Item{}, read.err
			}
			if some[n].Photo {
				item.addPhoto(some[n], read)
			} else {
				item.addDocument(some[n])
			}
		}
	}
	return item, nil
}

// Picture opens a photo as it was uploaded, and returns its type. Whoever calls it has to close it.
func (i *Inventory) Picture(ctx context.Context, item, id string) (string, io.ReadCloser, error) {
	if !ValidID(item) || !ValidID(id) {
		return "", nil, ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, pictureTimeout)
	body, err := i.tool.Open(ctx, item, id)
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

// File reads a photo or a document whole, for an AI agent, and returns its type. It is only ever a picture, a PDF or plain text, by what it holds.
func (i *Inventory) File(ctx context.Context, item, id string) (string, []byte, error) {
	if !ValidID(item) || !ValidID(id) {
		return "", nil, ErrNotFound
	}
	ctx, cancel := context.WithTimeout(ctx, itemTimeout)
	defer cancel()
	body, err := i.tool.Open(ctx, item, id)
	if err != nil {
		return "", nil, err
	}
	defer func() { _ = body.Close() }()
	content, err := io.ReadAll(io.LimitReader(body, largestFile+1))
	if err != nil {
		return "", nil, errors.Join(ErrUnavailable, err)
	}
	if len(content) > largestFile {
		return "", nil, ErrTooLarge
	}
	kind := http.DetectContentType(content)
	if PictureType(content) == "" && kind != TypePDF && kind != TypeText {
		return "", nil, ErrOtherType
	}
	return kind, content, nil
}

// rank puts the primary photo before all others.
func (a Attachment) rank() int {
	if a.Primary && a.Photo {
		return 1
	}
	return 0
}

// chosen returns the fields with these keys that aren't empty, in the order of the keys.
func (i *Inventory) chosen(details []Detail, keys []string) []Value {
	names := map[string]string{}
	for _, field := range i.tool.Fields() {
		names[field.Key] = field.Name
	}
	found := map[string][]Value{} // more than one custom field can have the same name
	for _, detail := range details {
		value := Value{Key: detail.Key, Name: names[detail.Key], Value: detail.Value.Lines(longestText)}
		if detail.Key == "" {
			value.Name = detail.Name.Line()
			value.Key = CustomPrefix + value.Name
		}
		if code := strings.ToUpper(detail.Currency.Line()); currencyCode.MatchString(code) {
			value.Currency = code
		}
		if value.Name != "" && value.Value != "" {
			found[value.Key] = append(found[value.Key], value)
		}
	}
	values := []Value{}
	for _, key := range keys {
		values = append(values, found[key]...)
	}
	return values[:min(len(values), MostFields)]
}

func (i *Item) addDocument(a Attachment) {
	if len(i.Documents) < mostDocuments {
		document := Document{Title: a.Title.Line(), Type: a.Kind.Line()}
		if ValidID(string(a.ID)) {
			document.ID = string(a.ID)
		}
		i.Documents = append(i.Documents, document)
	}
}

// photoRead is what the tool answered about a photo.
type photoRead struct {
	original  bool   // a browser can show it as it was uploaded
	thumbnail []byte // or nothing
	err       error
}

// hasRoom tells whether a photo can still be added to an item.
func (i *Item) hasRoom(a Attachment) bool { return ValidID(string(a.ID)) && len(i.Photos) < mostPhotos }

// readPhotos asks for the photos among a few attachments at the same time, if the item so far has room for them. It returns one answer for each
// attachment, which is empty for any other.
func (i *Inventory) readPhotos(ctx context.Context, id string, attachments []Attachment, item *Item) []photoRead {
	photos := make([]photoRead, len(attachments))
	withThumbnails := item.thumbnailBytes < mostThumbnails
	var group sync.WaitGroup
	for n, a := range attachments {
		if !a.Photo || !item.hasRoom(a) {
			continue
		}
		group.Go(func() {
			read := &photos[n]
			read.original, read.err = i.showable(ctx, id, a)
			if read.err == nil && withThumbnails && ValidID(string(a.Thumbnail)) {
				read.thumbnail, read.err = i.thumbnail(ctx, id, string(a.Thumbnail))
			}
		})
	}
	group.Wait()
	return photos
}

// addPhoto adds a photo to an item, with its thumbnail. One that no browser can show is a document, so that it isn't missed.
func (i *Item) addPhoto(a Attachment, read photoRead) {
	if !i.hasRoom(a) {
		return
	}
	photo := Photo{ID: string(a.ID), Title: a.Title.Line(), Original: read.original, Primary: a.Primary}
	if read.thumbnail != nil && i.thumbnailBytes < mostThumbnails {
		photo.Thumbnail, i.Thumbnails[photo.ID] = true, read.thumbnail
		i.thumbnailBytes += len(read.thumbnail)
	}
	if photo.Thumbnail || photo.Original {
		i.Photos = append(i.Photos, photo)
	} else {
		i.addDocument(a)
	}
}

// showable tells whether a browser can show a photo as it was uploaded. If the tool doesn't know its type, the start of it is read.
func (i *Inventory) showable(ctx context.Context, item string, a Attachment) (bool, error) {
	if a.Elsewhere {
		return false, nil
	}
	if kind := a.MimeType.Line(); kind == "image/jpg" || slices.Contains(pictureTypes, kind) {
		return true, nil
	}
	_, content, err := i.Picture(ctx, item, string(a.ID))
	if err != nil {
		return false, Serious(err)
	}
	_ = content.Close()
	return true, nil
}

// thumbnail returns nothing for one that is missing, or that a browser can't show.
func (i *Inventory) thumbnail(ctx context.Context, item, id string) ([]byte, error) {
	body, err := i.tool.Open(ctx, item, id)
	if err != nil {
		return nil, Serious(err)
	}
	defer func() { _ = body.Close() }()
	content, err := io.ReadAll(io.LimitReader(body, largestThumbnail+1))
	if err != nil {
		return nil, errors.Join(ErrUnavailable, err)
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

// PictureType returns the type of a picture from its content, whatever the tool calls it, or nothing if it isn't one that is safe to show. So a page
// or an SVG, which can hold scripts, is never handed on.
func PictureType(content []byte) string {
	if kind := http.DetectContentType(content); slices.Contains(pictureTypes, kind) {
		return kind
	}
	return ""
}

// Plain marks a text that a tool made itself, such as a number that it wrote out.
func Plain(text string) untrusted.Text { return untrusted.New(text) }
