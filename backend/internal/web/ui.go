package web

import (
	"cmp"
	"embed"
	"errors"
	"io/fs"
	"mime"
	"net/http"
	"path"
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
	"manifest-src 'self'; base-uri 'none'; form-action 'self'; frame-src 'self'; frame-ancestors 'none'"

// swaggerPolicy is for Swagger UI's page alone, which the interface shows in a frame. Its style sheet has pictures inside it.
const swaggerPolicy = "default-src 'none'; script-src 'self'; style-src 'self'; img-src 'self' data:; font-src 'self'; connect-src 'self'; " +
	"base-uri 'none'; form-action 'none'; frame-ancestors 'self'"

// registerUI serves the interface's files, and its one page at each address that it has a view for (frontend/src/app.tsx).
func registerUI(mux *routes, files fs.FS, brand Brand, icons Icons) {
	page := http.HandlerFunc(notFound)
	if content := brand.page(files); content != nil {
		page = serveContent("text/html; charset=utf-8", content)
	}
	for _, pattern := range []string{"GET /{$}", "GET /devices/{id}", "GET /labels", "GET /settings", "GET /api-docs"} {
		mux.HandleFunc(pattern, page)
	}
	mux.HandleFunc("GET /swagger-ui", serveSwagger(files))
	mux.HandleFunc("GET /logo", serveImage(files, brand.Logo))
	favicon := serveImage(files, cmp.Or(brand.Favicon, brand.Logo))
	mux.HandleFunc("GET /favicon", favicon)
	mux.HandleFunc("GET /favicon.ico", favicon) // where browsers look when an answer isn't a page, such as /healthz
	mux.HandleFunc("GET "+touchIcon, brand.serveTouchIcon(files))
	mux.HandleFunc("GET /manifest.webmanifest", brand.manifest())
	mux.HandleFunc("GET /icons/{name}", icons.serve)
	mux.HandleFunc("GET /assets/{name}", func(w http.ResponseWriter, r *http.Request) {
		serveAsset(w, r, files, "assets/"+r.PathValue("name"))
	})
}

// serveSwagger serves the page that the interface shows in a frame (frontend/src/pages/api-docs.tsx).
func serveSwagger(files fs.FS) http.HandlerFunc {
	content, err := fs.ReadFile(files, "swagger-ui.html")
	if err != nil {
		return notFound
	}
	page := serveContent("text/html; charset=utf-8", content)
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", swaggerPolicy)
		page(w, r)
	}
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
		notFound(w, r)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable") // the name changes with the content
	http.ServeFileFS(w, r, files, name)                                    // #nosec G703 -- an fs.FS refuses paths that leave it
}
