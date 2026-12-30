package web

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

// manifest is what a phone reads when somebody adds the app to its home screen. It doesn't ask for a window of its own ("display"), so the
// app opens in the browser as before.
func (b Brand) manifest() http.HandlerFunc {
	type icon struct {
		Source string `json:"src"`
		Type   string `json:"type"`
		Sizes  string `json:"sizes"`
	}
	icons := []icon{{"/favicon", "image/svg+xml", "any"}, {touchIcon, "image/png", "512x512"}}
	if own := cmp.Or(b.Favicon, b.Logo); own != nil {
		icons = []icon{{"/favicon", own.Type, "any"}}
	}
	title := cmp.Or(b.Title, "LANCensus")
	content, err := json.Marshal(map[string]any{"name": title, "short_name": title, "start_url": "/", "icons": icons})
	if err != nil {
		return notFound
	}
	return serveContent("application/manifest+json", content)
}

// touchIcon is where an iPhone looks for the icon of the home screen, also without the page's link.
const touchIcon = "/apple-touch-icon.png"

// serveTouchIcon serves the favicon or logo to iPhones, which take no SVG or ICO. If the owner has only those there is none, rather than the
// built-in one, which would be another app's to them.
func (b Brand) serveTouchIcon(files fs.FS) http.HandlerFunc {
	for _, own := range []*config.Image{b.Favicon, b.Logo} {
		if own != nil && own.Type != "image/svg+xml" && own.Type != "image/x-icon" {
			return serveContent(own.Type, own.Content)
		}
	}
	logo, err := fs.ReadFile(files, "logo.png")
	if err != nil || b.Favicon != nil || b.Logo != nil {
		return notFound
	}
	return serveContent("image/png", logo)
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
