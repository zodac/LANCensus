package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/zodac/LANCensus/internal/config"
)

func TestInterface(t *testing.T) {
	files := fstest.MapFS{
		"index.html":            {Data: []byte("<!doctype html>the page")},
		"logo.svg":              {Data: []byte("<svg/>")},
		"assets/index-abc.js":   {Data: []byte("script")},
		"assets/tags-abc.js.gz": {Data: compressed(t, "words")},
		"assets/text-a.woff2":   {Data: []byte("wOF2 letters")},
		".gitkeep":              {},
	}
	handler := Handler(fakeDatabase{}, &API{}, files)
	for _, test := range []struct {
		path, content, kind, cache string
		status                     int
	}{
		{"/", "the page", "text/html", "no-cache", 200},
		{"/devices/12", "the page", "text/html", "no-cache", 200},
		{"/labels", "the page", "text/html", "no-cache", 200},
		{"/settings", "the page", "text/html", "no-cache", 200},
		{"/about", "the page", "text/html", "no-cache", 200},
		{"/logo", "<svg/>", "image/svg+xml", "no-cache", 200},
		{"/favicon", "<svg/>", "image/svg+xml", "no-cache", 200},
		{"/assets/index-abc.js", "script", "text/javascript", "public, max-age=31536000, immutable", 200},
		{"/assets/tags-abc.js", string(compressed(t, "words")), "text/javascript", "public, max-age=31536000, immutable", 200},
		{"/assets/text-a.woff2", "letters", "font/woff2", "public, max-age=31536000, immutable", 200},
		{"/assets/old.js", "not found", "application/json", "no-store", 404},
		{"/assets/..%2Findex.html", "not found", "application/json", "no-store", 404},
		{"/assets/", "", "", "", 404},
		{"/.gitkeep", "", "", "", 404},
		{"/api/nonsense", "", "", "", 404},
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, http.NoBody))
		header := recorder.Header()
		if recorder.Code != test.status || !strings.Contains(recorder.Body.String(), test.content) {
			t.Errorf("%s: got %d %q, want %d %q", test.path, recorder.Code, recorder.Body, test.status, test.content)
		}
		if !strings.HasPrefix(header.Get("Content-Type"), test.kind) || (test.cache != "" && header.Get("Cache-Control") != test.cache) {
			t.Errorf("%s: got type %q and caching %q", test.path, header.Get("Content-Type"), header.Get("Cache-Control"))
		}
		if encoding := header.Get("Content-Encoding"); (encoding == "gzip") != (test.path == "/assets/tags-abc.js") {
			t.Errorf("%s: got encoding %q", test.path, encoding)
		}
		if policy := header.Get("Content-Security-Policy"); !strings.Contains(policy, "default-src 'none'") || strings.Contains(policy, "unsafe") {
			t.Errorf("%s: the content security policy is %q", test.path, policy)
		}
	}
}

func TestBrand(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("<head>" + builtInTitle + "</head>")}, "logo.svg": {Data: []byte("<svg/>")}}
	logo, icon := &config.Image{Type: "image/png", Content: []byte("logo")}, &config.Image{Type: "image/x-icon", Content: []byte("icon")}
	for _, test := range []struct {
		brand               Brand
		path, content, kind string
	}{
		{Brand{}, "/", "<head><title>LANCensus</title></head>", "text/html; charset=utf-8"},
		{Brand{Title: "Tom & </title><b>"}, "/about", "<head><title>Tom &amp; &lt;/title&gt;&lt;b&gt;</title></head>", "text/html; charset=utf-8"},
		{Brand{Logo: logo}, "/logo", "logo", "image/png"},
		{Brand{Logo: logo}, "/favicon", "logo", "image/png"},
		{Brand{Logo: logo, Favicon: icon}, "/favicon", "icon", "image/x-icon"},
		{Brand{Favicon: icon}, "/logo", "<svg/>", "image/svg+xml"},
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, http.NoBody)
		Handler(fakeDatabase{}, &API{Brand: test.brand}, files).ServeHTTP(recorder, request)
		if recorder.Body.String() != test.content || recorder.Header().Get("Content-Type") != test.kind {
			t.Errorf("%s: got %q %q", test.path, recorder.Header().Get("Content-Type"), recorder.Body)
		}
	}
}

func TestInterfaceNotBuilt(t *testing.T) {
	files, err := EmbeddedUI()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = files.Open("index.html"); err == nil {
		t.Skip("a built interface is embedded")
	}
	recorder := httptest.NewRecorder()
	Handler(fakeDatabase{}, &API{}, files).ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody))
	if recorder.Code != http.StatusNotFound {
		t.Errorf("got %d", recorder.Code)
	}
}
