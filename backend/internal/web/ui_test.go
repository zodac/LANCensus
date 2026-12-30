package web

import (
	"compress/gzip"
	"encoding/json"
	"io"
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
		"swagger-ui.html":       {Data: []byte("<!doctype html>the API")},
		"logo.svg":              {Data: []byte("<svg/>")},
		"logo.png":              {Data: []byte("pixels")},
		"assets/index-abc.js":   {Data: []byte("script")},
		"assets/tags-abc.js.gz": {Data: compressed(t, "words")},
		"assets/text-a.woff2":   {Data: []byte("wOF2 letters")},
		".gitkeep":              {},
	}
	handler := Handler(fakeDatabase{}, &API{AppURL: testAppURL}, files)
	for _, test := range []struct {
		path, content, kind, cache string
		status                     int
	}{
		{"/", "the page", "text/html", "no-cache", 200},
		{"/devices/12", "the page", "text/html", "no-cache", 200},
		{"/labels", "the page", "text/html", "no-cache", 200},
		{"/settings", "the page", "text/html", "no-cache", 200},
		{"/api-docs", "the page", "text/html", "no-cache", 200},
		{"/swagger-ui", "the API", "text/html", "no-cache", 200},
		{"/logo", "<svg/>", "image/svg+xml", "no-cache", 200},
		{"/favicon", "<svg/>", "image/svg+xml", "no-cache", 200},
		{"/favicon.ico", "<svg/>", "image/svg+xml", "no-cache", 200},
		{"/apple-touch-icon.png", "pixels", "image/png", "no-cache", 200},
		{"/manifest.webmanifest", `"src":"/apple-touch-icon.png"`, "application/manifest+json", "no-cache", 200},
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
		} else if strings.Contains(policy, "frame-ancestors 'self'") != (test.path == "/swagger-ui") {
			t.Errorf("%s: only Swagger UI may be in a frame, and the policy is %q", test.path, policy)
		}
	}
}

func TestBrand(t *testing.T) {
	files := fstest.MapFS{
		"index.html": {Data: []byte("<head>" + builtInTitle + "</head>")},
		"logo.svg":   {Data: []byte("<svg/>")},
		"logo.png":   {Data: []byte("pixels")},
	}
	logo, icon := &config.Image{Type: "image/png", Content: []byte("logo")}, &config.Image{Type: "image/x-icon", Content: []byte("icon")}
	for _, test := range []struct {
		brand               Brand
		path, content, kind string
	}{
		{Brand{}, "/", "<head><title>LANCensus</title></head>", "text/html; charset=utf-8"},
		{Brand{Title: "Tom & </title><b>"}, "/labels", "<head><title>Tom &amp; &lt;/title&gt;&lt;b&gt;</title></head>", "text/html; charset=utf-8"},
		{Brand{Logo: logo}, "/logo", "logo", "image/png"},
		{Brand{Logo: logo}, "/favicon", "logo", "image/png"},
		{Brand{Logo: logo, Favicon: icon}, "/favicon", "icon", "image/x-icon"},
		{Brand{Logo: logo, Favicon: icon}, "/favicon.ico", "icon", "image/x-icon"},
		{Brand{Favicon: icon}, "/logo", "<svg/>", "image/svg+xml"},
		{Brand{Logo: logo, Favicon: icon}, touchIcon, "logo", "image/png"},
		{Brand{Favicon: icon}, touchIcon, "{\"error\":\"not found\"}\n", "application/json"},
		{
			Brand{Title: "Home", Logo: logo},
			"/manifest.webmanifest",
			`{"icons":[{"src":"/favicon","type":"image/png","sizes":"any"}],"name":"Home","short_name":"Home","start_url":"/"}`,
			"application/manifest+json",
		},
	} {
		recorder := httptest.NewRecorder()
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, test.path, http.NoBody)
		Handler(fakeDatabase{}, &API{AppURL: testAppURL, Brand: test.brand}, files).ServeHTTP(recorder, request)
		if recorder.Body.String() != test.content || recorder.Header().Get("Content-Type") != test.kind {
			t.Errorf("%s: got %q %q", test.path, recorder.Header().Get("Content-Type"), recorder.Body)
		}
	}
}

func TestUnchangedFilesArentSentAgain(t *testing.T) {
	files := fstest.MapFS{"index.html": {Data: []byte("the page")}, "logo.svg": {Data: []byte("<svg/>")}}
	icon := &config.Image{Type: "image/png", Content: []byte("icon")}
	handler := Handler(fakeDatabase{}, &API{AppURL: testAppURL, Brand: Brand{Favicon: icon}}, files)
	get := func(path, tag string) *httptest.ResponseRecorder {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody)
		request.Header.Set("If-None-Match", tag)
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		return recorder
	}
	tags := map[string]bool{}
	for _, path := range []string{"/", "/logo", "/favicon"} {
		tag := get(path, `"another"`).Header().Get("ETag")
		tags[tag] = true
		if again := get(path, tag); tag == "" || again.Code != http.StatusNotModified || again.Body.Len() != 0 {
			t.Errorf("%s: got %d %q with the tag %q", path, again.Code, again.Body, tag)
		}
	}
	if len(tags) != 3 {
		t.Errorf("the tags are %v", tags)
	}
}

func TestLongAnswersAreCompressed(t *testing.T) {
	for _, test := range []struct {
		content, accepts, encoding string
	}{
		{strings.Repeat("word ", 1000), "br, gzip", "gzip"},
		{strings.Repeat("word ", 1000), "", ""},
		{"word", "gzip", ""},
	} {
		request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
		request.Header.Set("Accept-Encoding", test.accepts)
		recorder := httptest.NewRecorder()
		writeJSON(recorder, request, http.StatusCreated, test.content)
		var body io.Reader = recorder.Body
		if test.encoding != "" {
			unpacked, err := gzip.NewReader(body)
			if err != nil {
				t.Fatal(err)
			}
			body = unpacked
		}
		var got string
		if err := json.NewDecoder(body).Decode(&got); err != nil || got != test.content {
			t.Errorf("%q: got %q, error %v", test.accepts, got, err)
		}
		if encoding := recorder.Header().Get("Content-Encoding"); recorder.Code != http.StatusCreated || encoding != test.encoding {
			t.Errorf("%q: got %d with encoding %q", test.accepts, recorder.Code, encoding)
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
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	Handler(fakeDatabase{}, &API{AppURL: testAppURL}, files).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusNotFound {
		t.Errorf("got %d", recorder.Code)
	}
}
