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
	"net/url"
	"time"
)

const timeout = 30 * time.Second // Apprise answers only after passing the message on

// Apprise sends to one notify address. That address can hold a password, so no error or log line repeats it.
type Apprise struct {
	address string
	tag     string
	waits   []time.Duration // before each further attempt
	client  *http.Client
}

// New returns a sender for a full notify address, such as http://127.0.0.1:8000/notify/lancensus.
func New(address, tag string) *Apprise {
	return &Apprise{
		address: address, tag: tag,
		waits:  []time.Duration{5 * time.Second, 30 * time.Second, 2 * time.Minute},
		client: &http.Client{Timeout: timeout},
	}
}

// Send sends a message once.
func (a *Apprise) Send(ctx context.Context, title, body string) error {
	message := map[string]string{"title": title, "body": body, "type": "info", "format": "text"}
	if a.tag != "" {
		message["tag"] = a.tag
	}
	content, err := json.Marshal(message)
	if err != nil {
		return fmt.Errorf("write the message: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, a.address, bytes.NewReader(content))
	if err != nil {
		return errors.New("the address in APPRISE_URL can't be used")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	response, err := a.client.Do(request)
	if err != nil {
		// Its text starts with the address
		if withAddress, ok := errors.AsType[*url.Error](err); ok {
			err = withAddress.Err
		}
		return fmt.Errorf("can't reach Apprise: %w", err)
	}
	if err = response.Body.Close(); err != nil {
		return fmt.Errorf("read Apprise's answer: %w", err)
	}
	switch response.StatusCode {
	case http.StatusOK:
		slog.Debug("Sent a notification", "title", title)
		return nil
	case http.StatusNoContent:
		return errors.New("apprise has no services saved under the key in APPRISE_URL")
	case http.StatusFailedDependency:
		return errors.New("apprise couldn't pass the message on: check its services, and that APPRISE_TAG matches one")
	default:
		return fmt.Errorf("apprise answered %s", response.Status)
	}
}

// SendWithRetries tries a few times, and logs a final failure, as nobody is waiting for the result.
func (a *Apprise) SendWithRetries(ctx context.Context, title, body string) {
	for attempt := 0; ; attempt++ {
		err := a.Send(ctx, title, body)
		if err == nil {
			return
		}
		if attempt == len(a.waits) || ctx.Err() != nil {
			slog.Error("A notification wasn't sent", "title", title, "error", err)
			return
		}
		slog.Warn("A notification failed, trying again", "wait", a.waits[attempt], "error", err)
		select {
		case <-ctx.Done():
		case <-time.After(a.waits[attempt]):
		}
	}
}
