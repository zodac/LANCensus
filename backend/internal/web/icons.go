package web

import (
	"bytes"
	"compress/gzip"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"strings"
)

// defaultIcon is drawn for a name that isn't an icon's.
const defaultIcon = "cpu"

// Icons holds what is drawn for each of Lucide's icons, by name. The frontend's build collects them (frontend/vite.config.ts).
type Icons map[string]string

// LoadIcons reads the icons from the interface's files. There are none if it wasn't built in.
func LoadIcons(files fs.FS) (Icons, error) {
	content, err := fs.ReadFile(files, "icons.json.gz")
	if errors.Is(err, fs.ErrNotExist) {
		return Icons{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the icons: %w", err)
	}
	unpacked, err := gzip.NewReader(bytes.NewReader(content))
	if err != nil {
		return nil, fmt.Errorf("unpack the icons: %w", err)
	}
	icons := Icons{}
	if err = json.NewDecoder(unpacked).Decode(&icons); err != nil {
		return nil, fmt.Errorf("read the icons: %w", err)
	}
	return icons, nil
}

// serve answers with one icon, so that a browser fetches only those it draws.
func (i Icons) serve(w http.ResponseWriter, r *http.Request) {
	drawing, ok := i[strings.TrimSuffix(r.PathValue("name"), ".svg")]
	if !ok {
		drawing = i[defaultIcon]
	}
	w.Header().Set("Cache-Control", "public, max-age=86400, stale-while-revalidate=2592000") // an update can redraw one
	w.Header().Set("Content-Type", "image/svg+xml")
	_, _ = fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24" fill="none" stroke="#000" stroke-width="2" `+
		`stroke-linecap="round" stroke-linejoin="round">%s</svg>`, drawing) // #nosec G705 -- built in, and never what was asked for
}
