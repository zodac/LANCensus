package web

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func compressed(t *testing.T, text string) []byte {
	t.Helper()
	var packed bytes.Buffer
	writer := gzip.NewWriter(&packed)
	if _, err := writer.Write([]byte(text)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return packed.Bytes()
}

func TestIcons(t *testing.T) {
	icons, err := LoadIcons(fstest.MapFS{
		"icons.json.gz": {Data: compressed(t, `{"cpu":"<path d=\"cpu\"/>","tv":"<path d=\"tv\"/>"}`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	handler := Handler(fakeDatabase{}, &API{AppURL: testAppURL, Icons: icons}, fstest.MapFS{})
	for path, want := range map[string]string{
		"/icons/tv.svg": `<path d="tv"/></svg>`, "/icons/nonsense.svg": `<path d="cpu"/></svg>`, "/icons/%3Cscript%3E": `<path d="cpu"/></svg>`,
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, http.NoBody))
		if !strings.HasSuffix(recorder.Body.String(), want) || recorder.Header().Get("Content-Type") != "image/svg+xml" {
			t.Errorf("%s: got %q %q", path, recorder.Header().Get("Content-Type"), recorder.Body)
		}
	}
}

func TestIconFiles(t *testing.T) {
	if icons, err := LoadIcons(fstest.MapFS{}); err != nil || len(icons) != 0 {
		t.Errorf("without the interface: got %v, error %v", icons, err)
	}
	for what, content := range map[string][]byte{"not compressed": []byte("{}"), "not JSON": compressed(t, "{")} {
		if _, err := LoadIcons(fstest.MapFS{"icons.json.gz": {Data: content}}); err == nil {
			t.Errorf("a file that is %s was accepted", what)
		}
	}
}
