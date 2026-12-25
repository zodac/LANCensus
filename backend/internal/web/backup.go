package web

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/zodac/LANCensus/internal/store"
)

const largestBackup = 32 << 20

// backup answers with a file to keep. It is indented, so that people can read it too.
func (a *API) backup(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	backup, err := a.Store.Backup(r.Context(), now)
	if err != nil {
		writeError(w, r, err)
		return
	}
	logAction(r, "Sending a backup")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Content-Disposition", now.Format(`attachment; filename="lancensus-2006-01-02.json"`))
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err = encoder.Encode(backup); err != nil {
		slog.Debug("A backup wasn't fully sent", "error", err)
	}
}

func (a *API) restore(r *http.Request) (int, any, error) {
	content, err := readBody(r, largestBackup)
	if err != nil {
		return 0, nil, err
	}
	// First only what kind of file it is, as a newer backup can have fields that would be refused with a less helpful error
	var kind struct {
		Format  string `json:"format"`
		Version int    `json:"version"`
	}
	if json.Unmarshal(content, &kind) != nil {
		kind.Format = ""
	}
	if err = store.CheckBackup(kind.Format, kind.Version); err != nil {
		return 0, nil, err
	}
	var backup store.Backup
	if err = parseJSON(content, &backup); err != nil {
		return 0, nil, err
	}
	done, err := a.Store.Restore(r.Context(), backup, time.Now())
	if err == nil {
		logAction(r, "Restored a backup", "from", backup.CreatedAt, "added", done.Added, "updated", done.Updated)
	}
	return http.StatusOK, done, err
}
