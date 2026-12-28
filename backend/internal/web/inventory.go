package web

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/inventory"
	"github.com/zodac/LANCensus/internal/store"
)

const (
	itemFreshFor     = 7 * 24 * time.Hour // then an item is read again when somebody looks at it
	inventoryPause   = time.Minute        // in which photos aren't asked for, after the tool was down
	longestItemQuery = 200
)

var errNoInventory = problem{http.StatusConflict, "INVENTORY_TOOL isn't set"}

// inventoryTool is the tool whose items devices can be linked to.
type inventoryTool struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func (a *API) inventoryTool() *inventoryTool {
	if a.Inventory == nil {
		return nil
	}
	return &inventoryTool{a.Inventory.ID(), a.Inventory.Name()}
}

func (a *API) withInventory(e endpoint) endpoint {
	return func(r *http.Request) (int, any, error) {
		if a.Inventory == nil {
			return 0, nil, errNoInventory
		}
		return e(r)
	}
}

// linkToItem gives a device's item its address, or takes away one of a tool that isn't set up.
func (a *API) linkToItem(device *store.Device) {
	switch {
	case device.InventoryItem == nil:
	case a.Inventory == nil || device.Inventory != a.Inventory.ID():
		device.InventoryItem = nil
	default:
		device.InventoryItem.Link = a.Inventory.Link(device.InventoryItem.ID)
	}
}

// inventoryProblem is what a user is told when the tool can't be read. The details are only for the log.
func (a *API) inventoryProblem(err error) error {
	switch {
	case errors.Is(err, inventory.ErrUnavailable), errors.Is(err, inventory.ErrNotFound):
		return problem{http.StatusBadGateway, a.Inventory.Name() + " is unavailable"}
	case errors.Is(err, inventory.ErrUnexpected):
		return problem{http.StatusBadGateway, a.Inventory.Name() + " response cannot be parsed"}
	default:
		return err
	}
}

func (a *API) failedInventory(r *http.Request, err error) error {
	if r.Context().Err() == nil { // or else only the browser is gone
		a.inventoryOutage.begin(err)
		slog.Warn("The inventory couldn't be read", "tool", a.Inventory.ID(), "error", err)
	}
	return a.inventoryProblem(err)
}

// outage remembers for a short time that the tool is down. A page asks for all of its photos at once, and one failure is enough for them.
type outage struct {
	mu     sync.Mutex
	until  time.Time
	reason error
}

// current returns why the tool is down, or nothing if it is worth asking.
func (o *outage) current() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	if time.Now().Before(o.until) {
		return o.reason
	}
	return nil
}

// begin tells whether this failure is news. One that is only about a single thing always is.
func (o *outage) begin(err error) bool {
	if !inventory.Down(err) {
		return true
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	known := time.Now().Before(o.until)
	if !known {
		o.until, o.reason = time.Now().Add(inventoryPause), err
	}
	return !known
}

func (o *outage) end() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.until = time.Time{}
}

// inventorySettings are the fields that can be shown, and the keys of those that are.
type inventorySettings struct {
	Available []inventory.Field `json:"available"`
	Fields    []string          `json:"fields"`
	Problem   string            `json:"problem"` // why only the chosen custom fields are there, or empty
}

// inventoryFields returns the keys of the fields to show, which are the tool's usual ones until somebody chooses.
func (a *API) inventoryFields(r *http.Request) ([]string, error) {
	fields, err := a.Store.InventoryFields(r.Context(), a.Inventory.ID())
	if fields == nil {
		fields = a.Inventory.UsualFields()
	}
	return fields, err
}

func (a *API) getInventory(r *http.Request) (int, any, error) {
	chosen, err := a.inventoryFields(r)
	if err != nil {
		return 0, nil, err
	}
	answer := inventorySettings{Fields: chosen}
	names, err := a.Inventory.CustomFields(r.Context())
	if err != nil {
		answer.Problem = a.failedInventory(r, err).Error() + ", so some custom fields may be out of date"
	}
	for _, key := range chosen { // also one that no item has any more, so that it can be turned off
		if name := inventory.CustomName(key); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	answer.Available = a.Inventory.Fields(names)
	return http.StatusOK, answer, nil
}

func (a *API) editInventory(r *http.Request) (int, any, error) {
	var body struct {
		Fields []string `json:"fields"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	if body.Fields == nil {
		return 0, nil, problem{http.StatusBadRequest, "name the fields to show"}
	}
	for _, field := range body.Fields {
		if !a.Inventory.ValidKey(field) {
			return 0, nil, problem{http.StatusBadRequest, fmt.Sprintf("there is no field %q", field)}
		}
	}
	if err := a.Store.SetInventoryFields(r.Context(), a.Inventory.ID(), body.Fields); err != nil {
		return 0, nil, err
	}
	logAction(r, "Changed which inventory fields are shown", "fields", strings.Join(body.Fields, ", "))
	return http.StatusNoContent, nil, nil
}

func (a *API) searchInventory(r *http.Request) (int, any, error) {
	text := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(text) > longestItemQuery {
		return 0, nil, problem{http.StatusBadRequest, "the search is too long"}
	}
	found, err := a.Inventory.Search(r.Context(), text)
	if err != nil {
		return 0, nil, a.failedInventory(r, err)
	}
	return http.StatusOK, found, nil
}

// shownItem is a device's item as the interface shows it.
type shownItem struct {
	inventory.Item

	Link      string     `json:"link"`
	FetchedAt *time.Time `json:"fetchedAt"`
	Problem   string     `json:"problem"` // why this is an old copy, or empty
}

// itemAnswer has a null item for a device without one, which isn't an error.
type itemAnswer struct {
	Item *shownItem `json:"item"`
}

func (a *API) shown(r *http.Request, item store.InventoryItem, failure error) (int, any, error) {
	answer := shownItem{Item: item.Item, Link: a.Inventory.Link(item.ID), FetchedAt: item.FetchedAt}
	if a.Auth != nil && !isAdmin(r) {
		answer.Documents = []inventory.Document{} // the name of a receipt can tell enough
	}
	for i := range answer.Documents {
		answer.Documents[i].Link = a.Inventory.DocumentLink(item.ID, answer.Documents[i].ID)
	}
	if failure != nil {
		answer.Problem = failure.Error()
	}
	return http.StatusOK, itemAnswer{&answer}, nil
}

// getItem answers with the copy of a device's item, and reads it again first if that is old. If this fails, the old copy is better than none.
func (a *API) getItem(r *http.Request, id int64) (int, any, error) {
	item, err := a.Store.InventoryItem(r.Context(), a.Inventory.ID(), id)
	if errors.Is(err, store.ErrNotFound) {
		return http.StatusOK, itemAnswer{}, nil
	}
	if err != nil {
		return 0, nil, err
	}
	if item.FetchedAt != nil && time.Since(*item.FetchedAt) < itemFreshFor {
		return a.shown(r, item, nil)
	}
	fresh, err := a.readItem(r, item.ID)
	if err != nil {
		return a.shown(r, item, a.failedInventory(r, err))
	}
	if err = a.Store.RefreshInventory(r.Context(), a.Inventory.ID(), id, fresh); err != nil {
		return 0, nil, err
	}
	return a.shown(r, fresh, nil)
}

func (a *API) readItem(r *http.Request, itemID string) (store.InventoryItem, error) {
	fields, err := a.inventoryFields(r)
	if err != nil {
		return store.InventoryItem{}, err
	}
	item, err := a.Inventory.Item(r.Context(), itemID, fields)
	if err == nil {
		a.inventoryOutage.end()
	}
	now := time.Now()
	return store.InventoryItem{Item: item, ID: itemID, FetchedAt: &now, Fields: fields}, err
}

func (a *API) refreshItem(r *http.Request, id int64) (int, any, error) {
	item, err := a.Store.InventoryItem(r.Context(), a.Inventory.ID(), id)
	if err != nil {
		return 0, nil, err
	}
	fresh, err := a.readItem(r, item.ID)
	if err != nil {
		return 0, nil, a.failedInventory(r, err)
	}
	if err = a.Store.RefreshInventory(r.Context(), a.Inventory.ID(), id, fresh); err != nil {
		return 0, nil, err
	}
	return a.shown(r, fresh, nil)
}

func (a *API) linkItem(r *http.Request, id int64) (int, any, error) {
	var body struct {
		Item string `json:"item"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	if !inventory.ValidID(body.Item) {
		return 0, nil, problem{http.StatusBadRequest, "that isn't the ID of an item"}
	}
	item, err := a.readItem(r, body.Item)
	if err != nil {
		return 0, nil, a.failedInventory(r, err)
	}
	if err = a.Store.LinkInventory(r.Context(), a.Inventory.ID(), id, item); err != nil {
		return 0, nil, err
	}
	logAction(r, "Linked a device to an inventory item", "tool", a.Inventory.ID(), "id", id, "item", item.Name)
	return a.shown(r, item, nil)
}

func (a *API) unlinkItem(r *http.Request, id int64) (int, any, error) {
	if err := a.Store.UnlinkInventory(r.Context(), a.Inventory.ID(), id); err != nil {
		return 0, nil, err
	}
	logAction(r, "Unlinked a device from its inventory item", "id", id)
	return http.StatusNoContent, nil, nil
}

func (a *API) thumbnail(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if a.Inventory == nil {
		err = errNoInventory
	}
	var content []byte
	if err == nil {
		content, err = a.Store.InventoryThumbnail(r.Context(), a.Inventory.ID(), id, r.PathValue("photo"))
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", inventory.PictureType(content))
	w.Header().Set("Cache-Control", "no-store")
	if _, err = w.Write(content); err != nil {
		slog.Debug("A thumbnail wasn't fully sent", "error", err)
	}
}

// photo hands on a photo from the tool. It must be one of the device's item, so that nobody reaches a receipt or another item this way.
func (a *API) photo(w http.ResponseWriter, r *http.Request) {
	kind, content, err := a.openPhoto(r)
	if err != nil {
		writeError(w, r, err)
		return
	}
	defer func() { _ = content.Close() }()
	w.Header().Set("Content-Type", kind)
	w.Header().Set("Cache-Control", "no-store")
	if _, err = io.Copy(w, content); err != nil {
		slog.Debug("A photo wasn't fully sent", "error", err)
	}
}

func (a *API) openPhoto(r *http.Request) (string, io.ReadCloser, error) {
	if a.Inventory == nil {
		return "", nil, errNoInventory
	}
	id, err := pathID(r)
	if err != nil {
		return "", nil, err
	}
	item, err := a.Store.InventoryItem(r.Context(), a.Inventory.ID(), id)
	if err != nil {
		return "", nil, err
	}
	photo := r.PathValue("photo")
	if !slices.ContainsFunc(item.Photos, func(p inventory.Photo) bool { return p.ID == photo && p.Original }) {
		return "", nil, store.ErrNotFound
	}
	if err = a.inventoryOutage.current(); err != nil {
		return "", nil, a.inventoryProblem(err)
	}
	kind, content, err := a.Inventory.Picture(r.Context(), item.ID, photo)
	if err != nil {
		// Others can have been on their way already
		if r.Context().Err() == nil && a.inventoryOutage.begin(err) {
			slog.Warn("A photo couldn't be read from the inventory", "tool", a.Inventory.ID(), "error", err)
		}
		return "", nil, a.inventoryProblem(err)
	}
	return kind, content, nil
}
