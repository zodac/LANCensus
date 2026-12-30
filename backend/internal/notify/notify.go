// Package notify sends messages through the owner's own Apprise API server.
package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/zodac/LANCensus/internal/config"
)

const timeout = 30 * time.Second // Apprise answers only after passing the message on

// errMaybeSent means that Apprise has the message, and that at least one of its services may have passed it on. Sending it again could repeat it.
var errMaybeSent = errors.New("the message may have been passed on in part, so it isn't sent again")

// A redirect could lead to any address, and not only to an Apprise server's.
var client = &http.Client{
	Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// send sends a message once. The address can hold a password, so no error or log line repeats it.
func send(ctx context.Context, to config.Notifications, m Message, appURL string) error {
	message := map[string]string{"title": plain(m.Title, longestTitle), "body": m.body(appURL), "type": string(m.Kind), "format": "markdown"}
	if to.Tag != "" {
		message["tag"] = to.Tag
	}
	content, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("write the message: %w", err)
	}
	var written atomic.Bool
	ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{
		WroteRequest: func(info httptrace.WroteRequestInfo) { written.Store(info.Err == nil) },
	})
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, to.URL, bytes.NewReader(content))
	if err != nil {
		return errors.New("the Apprise address can't be used")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := client.Do(request)
	if err != nil {
		// Its text starts with the address
		withAddress, ok := errors.AsType[*url.Error](err)
		if ok {
			err = withAddress.Err
		}
		if ok && withAddress.Timeout() && written.Load() {
			return fmt.Errorf("apprise took too long to answer: %w", errMaybeSent)
		}
		return fmt.Errorf("can't reach Apprise: %w", err)
	}
	if err = response.Body.Close(); err != nil {
		return fmt.Errorf("read Apprise's answer: %w", err)
	}
	switch response.StatusCode {
	case http.StatusOK:
		slog.Debug("Sent a notification", "title", m.Title)
		return nil
	case http.StatusNoContent: // before Apprise API 2
		return errors.New("apprise has no services saved under the key in its address")
	case http.StatusNotFound: // since Apprise API 2, but also any wrong path
		return errors.New("apprise found nothing at this address: check it, and that services are saved under its key")
	case http.StatusFailedDependency:
		return fmt.Errorf("apprise couldn't pass the message on to every service: check them, and that the tag matches one: %w", errMaybeSent)
	default:
		return fmt.Errorf("apprise answered %s", response.Status)
	}
}
