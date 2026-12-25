// Package update asks GitHub once whether there is a newer release.
package update

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	repository = "https://github.com/zodac/LANCensus"
	// The list, as /releases/latest leaves out pre-releases
	releases      = "https://api.github.com/repos/zodac/LANCensus/releases?per_page=30"
	timeout       = 10 * time.Second
	largestAnswer = 4 << 20
)

// A tag of anything else, such as readme-assets, isn't a version.
var versionTag = regexp.MustCompile(`^v?([0-9]{1,6})\.([0-9]{1,6})\.([0-9]{1,6})$`)

// Checker knows the newer release that Check found.
type Checker struct {
	address string
	newer   atomic.Pointer[string]
}

// New returns a checker that has found nothing yet.
func New() *Checker {
	return &Checker{address: releases}
}

// Newer returns the tag of the newer release, or nothing.
func (c *Checker) Newer() string {
	if found := c.newer.Load(); found != nil {
		return *found
	}
	return ""
}

// Check asks once, and logs the outcome. A failure only means that nothing is shown.
func (c *Checker) Check(ctx context.Context, running string) {
	latest, err := c.latest(ctx)
	switch {
	case ctx.Err() != nil: // the app is stopping
	case err != nil:
		slog.Warn("Couldn't check for a newer version", "error", err)
	case slices.Compare(parse(latest), parse(withoutSuffix(running))) > 0:
		c.newer.Store(&latest)
		slog.Info("A newer version is available", "version", latest, "running", running, "address", repository+"/releases/tag/"+latest)
	default:
		slog.Debug("There is no newer version", "latest", latest, "running", running)
	}
}

// latest returns the tag of the highest version among the newest releases, or nothing if none has one.
func (c *Checker) latest(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.address, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("ask GitHub: %w", err)
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "lancensus-update-check") // GitHub refuses a request without one
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return "", fmt.Errorf("ask GitHub: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return "", fmt.Errorf("GitHub answered %s", response.Status)
	}
	var found []struct {
		Tag string `json:"tag_name"`
	}
	if err = json.NewDecoder(io.LimitReader(response.Body, largestAnswer)).Decode(&found); err != nil {
		return "", fmt.Errorf("read GitHub's answer: %w", err)
	}
	highest := ""
	for _, release := range found {
		if slices.Compare(parse(release.Tag), parse(highest)) > 0 {
			highest = release.Tag
		}
	}
	return highest, nil
}

// withoutSuffix makes 1.2.3 of 1.2.3-development.
func withoutSuffix(version string) string {
	core, _, _ := strings.Cut(version, "-")
	return core
}

// parse returns the three numbers of a version, or none, which is lower than any version.
func parse(version string) []int {
	parts := versionTag.FindStringSubmatch(version)
	if parts == nil {
		return nil
	}
	numbers := make([]int, 0, len(parts)-1)
	for _, part := range parts[1:] {
		number, _ := strconv.Atoi(part) // at most six digits
		numbers = append(numbers, number)
	}
	return numbers
}
