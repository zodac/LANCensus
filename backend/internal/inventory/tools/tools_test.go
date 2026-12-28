package tools

import (
	"regexp"
	"strings"
	"testing"
)

func TestTools(t *testing.T) {
	for id := range all {
		tool, err := New(id, "http://inventory.example", "key")
		if err != nil || tool.ID() != id || tool.Name() == "" || !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(id) {
			t.Errorf("%q isn't set up right: %v", id, err)
		}
	}
	_, err := New("other", "http://inventory.example", "secret")
	if err == nil || !strings.Contains(err.Error(), "homebox") || strings.Contains(err.Error(), "secret") {
		t.Errorf("an unknown tool gave %v", err)
	}
}
