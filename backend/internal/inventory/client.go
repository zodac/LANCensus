package inventory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/zodac/LANCensus/internal/untrusted"
)

const (
	connectTimeout = 3 * time.Second
	largestAnswer  = 4 << 20
	longestExcerpt = 300 // of a failure, for the log
)

// Why something couldn't be read. The details of each are for the log.
var (
	ErrUnavailable = errors.New("the inventory is unavailable")           // it didn't answer, or with a redirect or a 4xx
	ErrNotFound    = errors.New("the inventory doesn't have this")        // or the key's user may not see it
	ErrUnexpected  = errors.New("the inventory's answer can't be parsed") // a 5xx, or something else than was asked for

	errGateway = fmt.Errorf("%w", ErrUnexpected) // a proxy's answer for a server that is down
)

// Down tells whether an error is about the whole server, so that asking for something else would fail too.
func Down(err error) bool { return errors.Is(err, ErrUnavailable) || errors.Is(err, errGateway) }

// Serious returns only an error that would also fail the rest of an item. The item is worth showing without a detail that had another one.
func Serious(err error) error {
	if Down(err) {
		return err
	}
	return nil
}

// Client is the only way for a tool to ask its server. The key that it is given can often write too, so nothing here can send any other method than
// GET, and nothing is ever sent to another address.
type Client struct {
	address, authorization string
	http                   *http.Client
}

// NewClient returns a client for the server at an address, which has no slash at its end. Each request has this Authorization header.
func NewClient(address, authorization string) *Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment, DialContext: (&net.Dialer{Timeout: connectTimeout}).DialContext,
		TLSHandshakeTimeout: connectTimeout, ResponseHeaderTimeout: itemTimeout, IdleConnTimeout: time.Minute, ForceAttemptHTTP2: true,
		MaxIdleConnsPerHost: photosAtOnce, // or most of the connections would close after each photo
	}
	return &Client{address: address, authorization: authorization, http: &http.Client{
		Transport: transport,
		// An attachment can be a link to any address, which nobody may make this machine visit
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Address returns the address of a path, for a link.
func (c *Client) Address(path string) string { return c.address + path }

// Open asks for a path, and returns the content of a good answer. Whoever calls it has to close that.
func (c *Client) Open(ctx context.Context, path string, query url.Values) (io.ReadCloser, error) {
	address := c.address + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, http.NoBody)
	if err != nil {
		return nil, fmt.Errorf("ask the inventory: %w", err)
	}
	request.Header.Set("Authorization", c.authorization)
	request.Header.Set("Accept", "application/json, */*;q=0.5")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response.Body, nil
	}
	defer func() { _ = response.Body.Close() }()
	return nil, failure(response)
}

// Read asks for a path, and reads the JSON of the answer. Its texts should be of the type untrusted.Text, and its IDs of the type ID.
func (c *Client) Read(ctx context.Context, path string, query url.Values, into any) error {
	body, err := c.Open(ctx, path, query)
	if err != nil {
		return err
	}
	defer func() { _ = body.Close() }()
	if err = json.NewDecoder(io.LimitReader(body, largestAnswer)).Decode(into); err != nil {
		return fmt.Errorf("%w: GET %s isn't the expected JSON: %w", ErrUnexpected, path, err)
	}
	return nil
}

// failure describes an answer that isn't a success, for the log. A proxy in front of the server can also have sent it, such as a redirect to a status
// page.
func failure(response *http.Response) error {
	reason := ErrUnavailable
	switch {
	case response.StatusCode == http.StatusNotFound:
		reason = ErrNotFound
	case response.StatusCode >= http.StatusBadGateway && response.StatusCode <= http.StatusGatewayTimeout:
		reason = errGateway
	case response.StatusCode >= http.StatusInternalServerError:
		reason = ErrUnexpected
	}
	details := fmt.Sprintf("GET %s gave %d %s", response.Request.URL.Path, response.StatusCode, http.StatusText(response.StatusCode))
	if to, err := response.Location(); err == nil {
		details += ", a redirect to " + line(to.Scheme+"://"+to.Host+to.Path) // the rest could hold a secret
	}
	if hint := hints[response.StatusCode]; hint != "" {
		details += " (" + hint + ")"
	}
	start, _ := io.ReadAll(io.LimitReader(response.Body, longestExcerpt))
	if text := line(string(start)); text != "" {
		details += ": " + text
	}
	return fmt.Errorf("%w: %s", reason, details)
}

var hints = map[int]string{
	http.StatusUnauthorized: "is INVENTORY_API_KEY right, and not expired?",
	http.StatusForbidden:    "may the user of INVENTORY_API_KEY see this?",
	http.StatusNotFound:     "was it deleted, or is INVENTORY_URL wrong?",
}

func line(text string) string { return untrusted.New(text).Line() }
