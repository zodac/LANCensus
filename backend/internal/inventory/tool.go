// Package inventory shows what an inventory of the things at home has about a device. Each supported one is a Tool, in a package of its own below
// this one. A tool only knows how to ask its server: this package chooses, cleans and limits what comes back, the same for all of them.
//
// CONTRIBUTING.md describes how to add a tool.
package inventory

import (
	"context"
	"encoding/json"
	"io"
	"regexp"

	"github.com/zodac/LANCensus/internal/untrusted"
)

// Tool is one kind of inventory. It must only ever read, which it does through a Client.
//
// Each error should be the Client's, as it is, since it decides what a user is told.
type Tool interface {
	// ID is what INVENTORY_TOOL is set to, in lower case. It is stored with each link, so it can't change.
	ID() string
	// Name is what users call it.
	Name() string
	// Fields are those that each item can have, in the order to offer them. A user picks from these and the custom ones.
	Fields() []Field
	// CustomFields returns the names of the fields that users made themselves, or nothing if the tool has no such thing.
	CustomFields(ctx context.Context) ([]untrusted.Text, error)
	// Search returns the first items that match a text, at most so many. An empty text matches all.
	Search(ctx context.Context, text string, most int) ([]Match, error)
	// Read returns an item. The keys are those of the fields that will be shown, so that nothing has to be asked for the others. It may return more.
	Read(ctx context.Context, item string, keys []string) (Entry, error)
	// Open returns the content of an attachment, or of a thumbnail. Whoever calls it has to close it.
	Open(ctx context.Context, item, attachment string) (io.ReadCloser, error)
	// ItemLink is the page of an item, for the user's browser.
	ItemLink(item string) string
	// DocumentLink is the address of an attachment, for the user's browser. The tool's own sign-in decides who may open it.
	DocumentLink(item, attachment string) string
}

// The interface gives these keys more room, if a tool has such fields.
const (
	KeyDescription = "description"
	KeyNotes       = "notes"
)

// Field is a detail of an item that can be shown.
type Field struct {
	Key   string `json:"key"`
	Name  string `json:"name"`
	Usual bool   `json:"-"` // it is shown until an administrator chooses others
}

// Match is an item that a search found.
type Match struct {
	ID       ID
	Name     untrusted.Text
	Location untrusted.Text
}

// Entry is an item as a tool answered with it.
type Entry struct {
	Name        untrusted.Text
	Details     []Detail
	Attachments []Attachment
}

// Detail is the value of a field. An empty one isn't shown.
type Detail struct {
	Key      string         // of one of the tool's Fields, or empty for a custom one
	Name     untrusted.Text // of a custom one
	Value    untrusted.Text
	Currency untrusted.Text // the code of a price's, such as NZD. The value is then a plain number
}

// Attachment is a file of an item. A photo is shown, and any other is a link.
type Attachment struct {
	ID        ID
	Title     untrusted.Text
	Kind      untrusted.Text // such as receipt
	MimeType  untrusted.Text // if the tool knows it
	Photo     bool
	Primary   bool // the photo to show first
	Elsewhere bool // it is only a link to another site, which is never asked for it
	Thumbnail ID   // to Open instead for a small photo, or empty
}

var (
	validID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,99}$`)
	digits  = regexp.MustCompile(`^\d+$`)
)

// ValidID tells whether this can be the ID of an item or an attachment. It can't change the meaning of an address that it becomes a part of.
func ValidID(id string) bool { return validID.MatchString(id) }

// ID is one in an answer, written as a text or a number. It is empty if it isn't valid.
type ID string

// UnmarshalJSON reads an ID, or nothing.
func (i *ID) UnmarshalJSON(content []byte) error {
	id := string(content)
	if !digits.MatchString(id) {
		if id = ""; len(content) > 0 && content[0] == '"' {
			if err := json.Unmarshal(content, &id); err != nil {
				return err
			}
		}
	}
	if *i = ""; ValidID(id) {
		*i = ID(id)
	}
	return nil
}
