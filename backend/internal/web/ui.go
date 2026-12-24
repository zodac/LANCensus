package web

import (
	"cmp"
	"embed"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
)

// The Dockerfile puts the built frontend in ui/. Without it, as in the tests, the program has only the API.
//
//go:embed all:ui
var embedded embed.FS

// EmbeddedUI returns the interface that was built into the program.
func EmbeddedUI() (fs.FS, error) {
	return fs.Sub(embedded, "ui")
}

// contentPolicy lets a page use nothing but the app's own files, whatever a device's name or vendor holds.
const contentPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self'; font-src 'self'; connect-src 'self'; " +
	"base-uri 'none'; form-action 'self'; frame-ancestors 'none'"

// registerUI serves the interface's files, and its one page at each address that it has a view for (frontend/src/app.tsx).
func registerUI(mux *routes, files fs.FS, brand Brand, icons Icons) {
	content := brand.page(files)
	page := func(w http.ResponseWriter, r *http.Request) {
		if content == nil {
			writeError(w, r, problem{http.StatusNotFound, "not found"})
			return
		}
		serveContent(w, r, "text/html; charset=utf-8", content)
	}
	for _, pattern := range []string{"GET /{$}", "GET /devices/{id}", "GET /labels", "GET /settings", "GET /about"} {
		mux.HandleFunc(pattern, page)
	}
	mux.HandleFunc("GET /logo", serveImage(files, brand.Logo))
	mux.HandleFunc("GET /favicon", serveImage(files, cmp.Or(brand.Favicon, brand.Logo)))
	mux.HandleFunc("GET /icons/{name}", icons.serve)
	mux.HandleFunc("GET /assets/{name}", func(w http.ResponseWriter, r *http.Request) {
		serveAsset(w, r, files, "assets/"+r.PathValue("name"))
	})
}

// serveAsset sends a script or style as the build compressed it. There is no other copy, as every browser takes gzip.
func serveAsset(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
	if info, err := fs.Stat(files, name+".gz"); err == nil && info.Mode().IsRegular() {
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Set("Content-Type", mime.TypeByExtension(path.Ext(name)))
		name += ".gz"
	}
	serveFile(w, r, files, name)
}

func serveFile(w http.ResponseWriter, r *http.Request, files fs.FS, name string) {
	info, err := fs.Stat(files, name)
	if err != nil || !info.Mode().IsRegular() {
		if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, fs.ErrInvalid) {
			writeError(w, r, err)
			return
		}
		writeError(w, r, problem{http.StatusNotFound, "not found"})
		return
	}
	cache := "no-cache"
	if strings.HasPrefix(name, "assets/") {
		cache = "public, max-age=31536000, immutable" // the name changes with the content
	}
	w.Header().Set("Cache-Control", cache)
	http.ServeFileFS(w, r, files, name) // #nosec G703 -- an fs.FS refuses paths that leave it
}
