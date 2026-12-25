package update

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCheck(t *testing.T) {
	for name, test := range map[string]struct {
		running, answer, want string
		status                int
	}{
		"newer":                     {"0.8.2", `[{"tag_name":"0.8.3"},{"tag_name":"0.8.2"}]`, "0.8.3", 200},
		"numbers, not text":         {"0.9.0", `[{"tag_name":"0.10.0"}]`, "0.10.0", 200},
		"with a v":                  {"0.8.2", `[{"tag_name":"v1.0.0"}]`, "v1.0.0", 200},
		"the highest, in any order": {"0.8.2", `[{"tag_name":"0.8.4"},{"tag_name":"0.9.1"},{"tag_name":"0.8.5"}]`, "0.9.1", 200},
		"files of a release":        {"0.8.2", `[{"tag_name":"readme-assets"},{"tag_name":"0.8.3"}]`, "0.8.3", 200},
		"only files":                {"0.8.2", `[{"tag_name":"readme-assets"},{"tag_name":"9.9.9/../x"}]`, "", 200},
		"the same":                  {"0.8.2", `[{"tag_name":"0.8.2"},{"tag_name":"0.8.1"}]`, "", 200},
		"older":                     {"0.8.3", `[{"tag_name":"0.8.2"}]`, "", 200},
		"development":               {"0.8.2-development", `[{"tag_name":"0.8.2"}]`, "", 200},
		"no releases":               {"0.8.2", `[]`, "", 200},
		"refused":                   {"0.8.2", `{"message":"rate limit"}`, "", 403},
		"nonsense":                  {"0.8.2", `<html>`, "", 200},
	} {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.UserAgent() != "lancensus-update-check" {
					t.Errorf("it calls itself %q", r.UserAgent())
				}
				w.WriteHeader(test.status)
				_, _ = w.Write([]byte(test.answer))
			}))
			defer server.Close()
			c := New()
			c.address = server.URL
			if got := c.Newer(); got != "" {
				t.Errorf("found %q before the check", got)
			}
			c.Check(t.Context(), test.running)
			if got := c.Newer(); got != test.want {
				t.Errorf("found %q, want %q", got, test.want)
			}
		})
	}
}
