package web

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/zodac/LANCensus/internal/auth"
	"github.com/zodac/LANCensus/internal/config"
)

type object = map[string]any

func described(t *testing.T) object {
	t.Helper()
	return decode[object](t, string(description))
}

// at follows keys into the description, and references. Nil: there is nothing.
func at(document object, from any, keys ...string) any {
	for _, key := range append(keys, "") {
		value, _ := from.(object)
		if reference, ok := value["$ref"].(string); ok {
			from = at(document, document, strings.Split(strings.TrimPrefix(reference, "#/"), "/")...)
			value, _ = from.(object)
		}
		if key != "" {
			from = value[key]
		}
	}
	return from
}

// TestEveryRouteIsDescribed compares the description with the routes, both ways.
func TestEveryRouteIsDescribed(t *testing.T) {
	document := described(t)
	want := []string{}
	for path, item := range document["paths"].(object) {
		for method := range item.(object) {
			if method != "parameters" {
				want = append(want, strings.ToUpper(method)+" "+path)
			}
		}
	}
	api := &API{Auth: auth.New(config.OIDC{Enabled: true, IssuerURL: testIssuer}, boss, "https://app.example", time.Hour, nil)}
	_, mux := newHandler(fakeDatabase{}, api, fstest.MapFS{})
	got := slices.DeleteFunc(slices.Clone(mux.patterns), func(pattern string) bool {
		_, path, _ := strings.Cut(pattern, " ")
		isPage := pattern == "GET /auth/login" || pattern == "GET /auth/callback" // only for a browser to go to
		return isPage || (!strings.HasPrefix(path, "/api/") && !strings.HasPrefix(path, "/auth/") && path != "/healthz")
	})
	slices.Sort(want)
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("the routes are\n%s\nand openapi.json has\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// TestDescriptionSaysWhatNeedsALogin compares it with what the server really lets through.
func TestDescriptionSaysWhatNeedsALogin(t *testing.T) {
	document := described(t)
	for path, item := range document["paths"].(object) {
		for method, operation := range item.(object) {
			if method == "parameters" {
				continue
			}
			needs, itself := operation.(object)["security"].([]any)
			if !itself {
				needs, _ = document["security"].([]any)
			}
			if pattern := strings.ToUpper(method) + " " + path; (len(needs) == 0) != open[pattern] {
				t.Errorf("%s: open is %t, and openapi.json has %v", pattern, open[pattern], needs)
			}
		}
	}
}

func TestDescriptionIsOfThisApp(t *testing.T) {
	for _, test := range []struct {
		auth  *auth.Auth
		needs int
	}{{nil, 0}, {auth.New(config.OIDC{}, boss, "", time.Hour, nil), 2}} {
		_, content, err := (&API{Version: "1.2.3", Auth: test.auth}).describe(nil)
		if err != nil {
			t.Fatal(err)
		}
		got := decode[struct {
			Info     struct{ Version string }
			Security []any
		}](t, string(content.(json.RawMessage)))
		if got.Info.Version != "1.2.3" || len(got.Security) != test.needs {
			t.Errorf("got %+v, want %d ways to sign in", got, test.needs)
		}
	}
	newSite(t).ask("GET", "/api/openapi.json", "", 200)
}

var (
	photoInPath = regexp.MustCompile(`/photos/[0-9a-f-]+`)
	keyInPath   = regexp.MustCompile(`/api-keys/[a-z-]+`)
	idInPath    = regexp.MustCompile(`/\d+`)
)

// checkDescribed compares a request that worked, and any answer, with the description.
func checkDescribed(t *testing.T, method, path, body string, response *http.Response, answer []byte) {
	t.Helper()
	document := described(t)
	path, _, _ = strings.Cut(path, "?")
	path = keyInPath.ReplaceAllString(path, "/api-keys/{access}")
	path = idInPath.ReplaceAllString(photoInPath.ReplaceAllString(path, "/photos/{photo}"), "/{id}")
	operation := at(document, document, "paths", path, strings.ToLower(method))
	if operation == nil {
		if response.StatusCode < 400 {
			t.Errorf("%s %s isn't in openapi.json", method, path)
		}
		return
	}
	if response.StatusCode < 400 && body != "" {
		schema := at(document, operation, "requestBody", "content", "application/json", "schema")
		check(t, document, schema, []byte(body), method+" "+path+" asks")
	}
	where := fmt.Sprintf("%s %s answers %d", method, path, response.StatusCode)
	described := at(document, operation, "responses", strconv.Itoa(response.StatusCode))
	if described == nil && response.StatusCode >= 400 {
		described = at(document, operation, "responses", "default")
	}
	if described == nil {
		t.Errorf("%s, which isn't in openapi.json", where)
		return
	}
	kind, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	schema := at(document, described, "content", kind, "schema")
	if (schema == nil) != (len(answer) == 0) {
		t.Errorf("%s with %q and %d bytes, unlike in openapi.json", where, kind, len(answer))
	} else if schema != nil && !strings.HasPrefix(kind, "image/") {
		check(t, document, schema, answer, where)
	}
}

// check compares each JSON value of a text with a schema.
func check(t *testing.T, document object, schema any, text []byte, where string) {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(text))
	for decoder.More() {
		var value any
		if err := decoder.Decode(&value); err != nil {
			t.Fatalf("%s: %v", where, err)
		}
		for _, problem := range mismatches(document, schema, value, "") {
			t.Errorf("%s, unlike in openapi.json: %s", where, problem)
		}
	}
}

// mismatches knows only what openapi.json uses. A field that a schema doesn't have is a mismatch too.
func mismatches(document object, schema, value any, where string) []string {
	resolved, ok := at(document, schema).(object)
	if !ok {
		return []string{where + " has no schema"}
	}
	kinds, several := resolved["type"].([]any)
	if !several {
		kinds = []any{resolved["type"]}
	}
	kind := "null"
	switch v := value.(type) {
	case string:
		kind = "string"
	case bool:
		kind = "boolean"
	case float64:
		kind = "number"
		if v == float64(int64(v)) && slices.Contains(kinds, any("integer")) {
			kind = "integer"
		}
	case []any:
		kind = "array"
	case object:
		kind = "object"
	}
	if !slices.Contains(kinds, any(kind)) {
		return []string{fmt.Sprintf("%s is %v, not %v", where, value, kinds)}
	}
	if allowed, ok := resolved["enum"].([]any); ok && !slices.Contains(allowed, value) {
		return []string{fmt.Sprintf("%s is %v, not one of %v", where, value, allowed)}
	}
	found := []string{}
	switch v := value.(type) {
	case []any:
		for i, item := range v {
			found = append(found, mismatches(document, resolved["items"], item, fmt.Sprintf("%s[%d]", where, i))...)
		}
	case object:
		properties, ok := resolved["properties"].(object)
		if !ok {
			break // any object
		}
		required, _ := resolved["required"].([]any)
		for _, name := range required {
			if _, ok := v[name.(string)]; !ok {
				found = append(found, fmt.Sprintf("%s.%s is missing", where, name))
			}
		}
		for _, name := range slices.Sorted(maps.Keys(v)) {
			found = append(found, mismatches(document, properties[name], v[name], where+"."+name)...)
		}
	}
	return found
}
