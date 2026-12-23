package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestInterface(t *testing.T) {
	files := fstest.MapFS{
		"index.html":          {Data: []byte("<!doctype html>the page")},
		"logo.svg":            {Data: []byte("<svg/>")},
		"assets/index-abc.js": {Data: []byte("script")},
		".gitkeep":            {},
	}
	handler := Handler(fakeDatabase{}, &API{}, files)
	for _, test := range []struct {
		path, content, kind, cache string
		status                     int
	}{
		{"/", "the page", "text/html", "no-cache", 200},
		{"/devices/12", "the page", "text/html", "no-cache", 200},
		{"/labels", "the page", "text/html", "no-cache", 200},
		{"/about", "the page", "text/html", "no-cache", 200},
		{"/logo.svg", "<svg/>", "image/svg+xml", "no-cache", 200},
		{"/assets/index-abc.js", "script", "text/javascript", "public, max-age=31536000, immutable", 200},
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
		if policy := header.Get("Content-Security-Policy"); !strings.Contains(policy, "default-src 'none'") || strings.Contains(policy, "unsafe") {
			t.Errorf("%s: the content security policy is %q", test.path, policy)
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
