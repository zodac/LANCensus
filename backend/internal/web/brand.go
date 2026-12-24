package web

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"html"
	"io/fs"
	"net/http"
	"time"

	"github.com/zodac/LANCensus/internal/config"
)

// builtInTitle is how the frontend's page has it (frontend/index.html). The interface takes its title from the page, so
// changing it there is enough.
const builtInTitle = "<title>LANCensus</title>"

// Brand is what the owner can change about how the app looks. Anything empty is as built in.
type Brand struct {
	Title   string
	Logo    *config.Image
	Favicon *config.Image // nil: the logo
}

// page returns the interface's only page, with the title. Nil: the interface wasn't built in.
func (b Brand) page(files fs.FS) []byte {
	content, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil
	}
	if b.Title != "" {
		content = bytes.Replace(content, []byte(builtInTitle), []byte("<title>"+html.EscapeString(b.Title)+"</title>"), 1)
	}
	return content
}

// serveImage serves an image of the owner's, or the built-in logo. An SVG can hold a script, which the content policy stops.
func serveImage(files fs.FS, image *config.Image) http.HandlerFunc {
	if image != nil {
		return serveContent(image.Type, image.Content)
	}
	logo, err := fs.ReadFile(files, "logo.svg")
	if err != nil {
		return notFound
	}
	return serveContent("image/svg+xml", logo)
}

// serveContent serves what can change with an update or a setting. A browser asks each time whether its copy is still right.
func serveContent(kind string, content []byte) http.HandlerFunc {
	sum := sha256.Sum256(content)
	tag := `"` + hex.EncodeToString(sum[:16]) + `"`
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("Content-Type", kind)
		w.Header().Set("ETag", tag)
		http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(content))
	}
}

func notFound(w http.ResponseWriter, r *http.Request) {
	writeError(w, r, problem{http.StatusNotFound, "not found"})
}
