package web

import (
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/homebox"
	"github.com/zodac/LANCensus/internal/store"
)

const (
	homeboxFreshFor     = 7 * 24 * time.Hour // then an item is read again when somebody looks at it
	homeboxPause        = time.Minute        // in which photos aren't asked for, after Homebox was down
	longestHomeboxQuery = 200
)

var errNoHomebox = problem{http.StatusConflict, "HOMEBOX_URL isn't set"}

func (a *API) withHomebox(e endpoint) endpoint {
	return func(r *http.Request) (int, any, error) {
		if a.Homebox == nil {
			return 0, nil, errNoHomebox
		}
		return e(r)
	}
}

// homeboxProblem is what a user is told when Homebox can't be read. The details are only for the log.
func homeboxProblem(err error) error {
	switch {
	case errors.Is(err, homebox.ErrUnavailable), errors.Is(err, homebox.ErrNotFound):
		return problem{http.StatusBadGateway, "Homebox is unavailable"}
	case errors.Is(err, homebox.ErrUnexpected):
		return problem{http.StatusBadGateway, "Homebox response cannot be parsed"}
	default:
		return err
	}
}

func (a *API) failedHomebox(r *http.Request, err error) error {
	if r.Context().Err() == nil { // or else only the browser is gone
		a.homeboxOutage.begin(err)
		slog.Warn("Homebox couldn't be read", "error", err)
	}
	return homeboxProblem(err)
}

// outage remembers for a short time that Homebox is down. A page asks for all of its photos at once, and one failure is enough for them.
type outage struct {
	mu     sync.Mutex
	until  time.Time
	reason error
}

// current returns why Homebox is down, or nothing if it is worth asking.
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
	if !homebox.Down(err) {
		return true
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	known := time.Now().Before(o.until)
	if !known {
		o.until, o.reason = time.Now().Add(homeboxPause), err
	}
	return !known
}

func (o *outage) end() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.until = time.Time{}
}

// homeboxSettings are the fields that can be shown, and the keys of those that are.
type homeboxSettings struct {
	Available []homebox.Field `json:"available"`
	Fields    []string        `json:"fields"`
	Problem   string          `json:"problem"` // why only the chosen custom fields are there, or empty
}

func (a *API) getHomebox(r *http.Request) (int, any, error) {
	chosen, err := a.Store.HomeboxFields(r.Context())
	if err != nil {
		return 0, nil, err
	}
	answer := homeboxSettings{Fields: chosen}
	names, err := a.Homebox.CustomFields(r.Context())
	if err != nil {
		answer.Problem = a.failedHomebox(r, err).Error()
	}
	for _, key := range chosen { // also one that no item has any more, so that it can be turned off
		if name := homebox.CustomName(key); name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	answer.Available = homebox.Fields(names)
	return http.StatusOK, answer, nil
}

func (a *API) editHomebox(r *http.Request) (int, any, error) {
	var body struct {
		Fields []string `json:"fields"`
	}
	if err := readJSON(r, &body); err != nil {
		return 0, nil, err
	}
	if body.Fields == nil {
		return 0, nil, problem{http.StatusBadRequest, "name the fields to show"}
	}
	if err := a.Store.SetHomeboxFields(r.Context(), body.Fields); err != nil {
		return 0, nil, err
	}
	logAction(r, "Changed which Homebox fields are shown", "fields", strings.Join(body.Fields, ", "))
	return http.StatusNoContent, nil, nil
}

func (a *API) searchHomebox(r *http.Request) (int, any, error) {
	text := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(text) > longestHomeboxQuery {
		return 0, nil, problem{http.StatusBadRequest, "the search is too long"}
	}
	found, err := a.Homebox.Search(r.Context(), text)
	if err != nil {
		return 0, nil, a.failedHomebox(r, err)
	}
	return http.StatusOK, found, nil
}

// shownItem is a device's item as the interface shows it.
type shownItem struct {
	homebox.Item

	Link      string     `json:"link"`
	FetchedAt *time.Time `json:"fetchedAt"`
	Problem   string     `json:"problem"` // why this is an old copy, or empty
}

// itemAnswer has a null item for a device without one, which isn't an error.
type itemAnswer struct {
	Item *shownItem `json:"item"`
}

func (a *API) shown(r *http.Request, item store.HomeboxItem, failure error) (int, any, error) {
	answer := shownItem{Item: item.Item, Link: a.Homebox.Link(item.ID), FetchedAt: item.FetchedAt}
	if a.Auth != nil && !isAdmin(r) {
		answer.Documents = []homebox.Document{} // the name of a receipt can tell enough
	}
	for i := range answer.Documents {
		answer.Documents[i].Link = a.Homebox.DocumentLink(item.ID, answer.Documents[i].ID)
	}
	if failure != nil {
		answer.Problem = failure.Error()
	}
	return http.StatusOK, itemAnswer{&answer}, nil
}

// getItem answers with the copy of a device's item, and reads it again first if that is old. If this fails, the old copy is better than none.
func (a *API) getItem(r *http.Request, id int64) (int, any, error) {
	item, err := a.Store.HomeboxItem(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		return http.StatusOK, itemAnswer{}, nil
	}
	if err != nil {
		return 0, nil, err
	}
	if item.FetchedAt != nil && time.Since(*item.FetchedAt) < homeboxFreshFor {
		return a.shown(r, item, nil)
	}
	fresh, err := a.readItem(r, item.ID)
	if err != nil {
		return a.shown(r, item, a.failedHomebox(r, err))
	}
	if err = a.Store.RefreshHomebox(r.Context(), id, fresh); err != nil {
		return 0, nil, err
	}
	return a.shown(r, fresh, nil)
}

func (a *API) readItem(r *http.Request, itemID string) (store.HomeboxItem, error) {
	fields, err := a.Store.HomeboxFields(r.Context())
	if err != nil {
		return store.HomeboxItem{}, err
	}
	item, err := a.Homebox.Item(r.Context(), itemID, fields)
	if err == nil {
		a.homeboxOutage.end()
	}
	now := time.Now()
	return store.HomeboxItem{Item: item, ID: itemID, FetchedAt: &now}, err
}

func (a *API) refreshItem(r *http.Request, id int64) (int, any, error) {
	item, err := a.Store.HomeboxItem(r.Context(), id)
	if err != nil {
		return 0, nil, err
	}
	fresh, err := a.readItem(r, item.ID)
	if err != nil {
		return 0, nil, a.failedHomebox(r, err)
	}
	if err = a.Store.RefreshHomebox(r.Context(), id, fresh); err != nil {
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
	if !homebox.ValidID(body.Item) {
		return 0, nil, problem{http.StatusBadRequest, "that isn't the ID of an item in Homebox"}
	}
	item, err := a.readItem(r, body.Item)
	if err != nil {
		return 0, nil, a.failedHomebox(r, err)
	}
	if err = a.Store.LinkHomebox(r.Context(), id, item); err != nil {
		return 0, nil, err
	}
	logAction(r, "Linked a device to Homebox", "id", id, "item", item.Name)
	return a.shown(r, item, nil)
}

func (a *API) unlinkItem(r *http.Request, id int64) (int, any, error) {
	if err := a.Store.UnlinkHomebox(r.Context(), id); err != nil {
		return 0, nil, err
	}
	logAction(r, "Unlinked a device from Homebox", "id", id)
	return http.StatusNoContent, nil, nil
}

func (a *API) thumbnail(w http.ResponseWriter, r *http.Request) {
	id, err := pathID(r)
	if a.Homebox == nil {
		err = errNoHomebox
	}
	var content []byte
	if err == nil {
		content, err = a.Store.HomeboxThumbnail(r.Context(), id, r.PathValue("photo"))
	}
	if err != nil {
		writeError(w, r, err)
		return
	}
	w.Header().Set("Content-Type", homebox.PictureType(content))
	w.Header().Set("Cache-Control", "no-store")
	if _, err = w.Write(content); err != nil {
		slog.Debug("A thumbnail wasn't fully sent", "error", err)
	}
}

// photo hands on a photo from Homebox. It must be one of the device's item, so that nobody reaches a receipt or another item this way.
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
	if a.Homebox == nil {
		return "", nil, errNoHomebox
	}
	id, err := pathID(r)
	if err != nil {
		return "", nil, err
	}
	item, err := a.Store.HomeboxItem(r.Context(), id)
	if err != nil {
		return "", nil, err
	}
	photo := r.PathValue("photo")
	if !slices.ContainsFunc(item.Photos, func(p homebox.Photo) bool { return p.ID == photo && p.Original }) {
		return "", nil, store.ErrNotFound
	}
	if err = a.homeboxOutage.current(); err != nil {
		return "", nil, homeboxProblem(err)
	}
	kind, content, err := a.Homebox.Picture(r.Context(), item.ID, photo)
	if err != nil {
		// Others can have been on their way already
		if r.Context().Err() == nil && a.homeboxOutage.begin(err) {
			slog.Warn("A photo couldn't be read from Homebox", "error", err)
		}
		return "", nil, homeboxProblem(err)
	}
	return kind, content, nil
}
