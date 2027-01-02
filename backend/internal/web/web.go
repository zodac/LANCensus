// Package web is the HTTP server.
package web

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

const (
	healthTimeout   = 3 * time.Second
	shutdownTimeout = 5 * time.Second
	bodyTimeout     = time.Minute // for a whole request, of which a backup is the largest
	largestHeader   = 32 << 10    // Go's own limit is 1 MB, which anybody could make it hold for each connection
)

// Pinger is the part of the database that the health check needs.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Handler returns every route. Requests that change something are refused if another site's page made them.
func Handler(database Pinger, api *API, ui fs.FS) http.Handler {
	handler, _ := newHandler(database, api, ui)
	return handler
}

func newHandler(database Pinger, api *API, ui fs.FS) (http.Handler, *routes) {
	mux := &routes{ServeMux: http.NewServeMux()}
	mux.HandleFunc("GET /healthz", checkDatabase(database))
	api.register(mux)
	registerUI(mux, ui, api.Brand, api.Icons)
	api.registerSignIn(mux)
	api.registerMCP(mux)
	protection := http.NewCrossOriginProtection()
	protection.SetDenyHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeError(w, r, problem{http.StatusForbidden, "requests from other sites are refused"})
	}))
	protected := protection.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if api.Auth == nil && r.URL.Path != "/healthz" && !localHost(r.Host, api.AppURL) {
			writeError(w, r, problem{http.StatusForbidden, "this address isn't known: set APP_URL to it, or turn on a way to sign in"})
			return
		}
		if api.Auth != nil {
			var ok bool
			if r, ok = allowed(w, r, api.Auth, mux); !ok {
				return
			}
		}
		mux.ServeHTTP(w, r)
	}))
	// Outside the protection, so that its refusals have them too
	return limitBody(bodyTimeout, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", contentPolicy)
		w.Header().Set("Cross-Origin-Resource-Policy", "same-origin")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		protected.ServeHTTP(w, r)
	})), mux
}

// checkDatabase answers the health check. It logs when the database stops answering and when it answers again, and not each time.
func checkDatabase(database Pinger) http.HandlerFunc {
	var failing atomic.Bool
	return func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		err := database.Ping(ctx)
		switch {
		case r.Context().Err() != nil: // whoever asked has gone, which says nothing about the database
		case err == nil && failing.Swap(false):
			slog.Info("The health check works again")
		case err != nil && !failing.Swap(true):
			slog.Error("The health check failed", "error", err)
		}
		if err != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		writeJSON(w, r, http.StatusOK, map[string]string{"status": "OK"})
	}
}

// localHost tells whether a request's Host is an IP address, a name that only a local network can have, or APP_URL's. Any
// other could be a website whose name was pointed at this machine (DNS rebinding), which browsers then take for the app itself.
// With a sign-in that is harmless, as the browser has no session for that name.
func localHost(host, appURL string) bool {
	parsed, err := url.Parse("//" + host)
	if err != nil {
		return false
	}
	name := strings.ToLower(strings.TrimSuffix(parsed.Hostname(), "."))
	if name == "" {
		return false
	}
	if app, err := url.Parse(appURL); err == nil && strings.EqualFold(app.Hostname(), name) {
		return true
	}
	if _, err := netip.ParseAddr(name); err == nil || !strings.Contains(name, ".") {
		return true
	}
	return slices.ContainsFunc(localDomains, func(domain string) bool { return strings.HasSuffix(name, domain) })
}

// localDomains can't be registered on the internet.
var localDomains = []string{".home", ".home.arpa", ".internal", ".lan", ".local", ".localdomain", ".localhost"}

// limitBody ends a request whose body doesn't arrive in time, whether or not its handler reads the body. The server's own
// ReadTimeout would also end a long answer, such as a backup's.
func limitBody(timeout time.Duration, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength != 0 { // -1: not known yet
			controller := http.NewResponseController(w)
			// The only error is that a test's recorder has no connection
			_ = controller.SetReadDeadline(time.Now().Add(timeout))
			r.Body = &timedBody{ReadCloser: r.Body, arrived: func() { _ = controller.SetReadDeadline(time.Time{}) }}
		}
		next.ServeHTTP(w, r)
	})
}

// timedBody tells when all of a body has arrived.
type timedBody struct {
	io.ReadCloser

	arrived func()
}

func (b *timedBody) Read(into []byte) (int, error) {
	n, err := b.ReadCloser.Read(into)
	if errors.Is(err, io.EOF) {
		b.arrived()
	}
	return n, err
}

// Serve answers requests until the context ends, then lets the ones in progress finish. It logs how long the app took to get here
// since it started, and how long it ran. Once it can be reached, it calls ready, which mustn't block.
func Serve(ctx context.Context, address string, handler http.Handler, started time.Time, ready func()) error {
	listener, err := (&net.ListenConfig{}).Listen(ctx, "tcp", address)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", address, err)
	}
	server := &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       2 * time.Minute,
		MaxHeaderBytes:    largestHeader,
		ErrorLog:          slog.NewLogLogger(slog.Default().Handler(), slog.LevelWarn),
	}

	failed := make(chan error, 1)
	go func() { failed <- server.Serve(limitConnections(listener, mostConnections, stalledAfter)) }()
	slog.Info("Started LANCensus", "address", listener.Addr().String(), "took", time.Since(started).Round(time.Millisecond))
	ready()
	select {
	case err = <-failed:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	slog.Info("Shutting down", "uptime", uptimeText(time.Since(started)))
	return shutDown(context.WithoutCancel(ctx), server, shutdownTimeout)
}

// uptimeText writes a time as "3d 4h 5m 6s", without the units before the first that counts.
func uptimeText(uptime time.Duration) string {
	seconds := int64(uptime / time.Second)
	text := ""
	for _, unit := range []struct {
		name    string
		seconds int64
	}{{"d", 24 * 60 * 60}, {"h", 60 * 60}, {"m", 60}} {
		if count := seconds / unit.seconds; count > 0 || text != "" {
			text += strconv.FormatInt(count, 10) + unit.name + " "
		}
		seconds %= unit.seconds
	}
	return text + strconv.FormatInt(seconds, 10) + "s"
}

// shutDown lets the requests in progress finish, and cuts off those that take too long, as they would keep the database open.
func shutDown(ctx context.Context, server *http.Server, patience time.Duration) error {
	ctx, cancel := context.WithTimeout(ctx, patience)
	defer cancel()
	if err := server.Shutdown(ctx); err != nil {
		return fmt.Errorf("stop: %w", errors.Join(err, server.Close()))
	}
	return nil
}

// CheckHealth asks the server on this machine for /healthz. The image has no shell or curl, so the program does it itself.
func CheckHealth(ctx context.Context, address string) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("address: %w", err)
	}
	if target.Addr().IsUnspecified() {
		loopback := netip.AddrFrom4([4]byte{127, 0, 0, 1})
		if target.Addr().Is6() {
			loopback = netip.IPv6Loopback()
		}
		target = netip.AddrPortFrom(loopback, target.Port())
	}
	ctx, cancel := context.WithTimeout(ctx, healthTimeout+time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+target.String()+"/healthz", http.NoBody)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	// A client of its own, as the default one would go through a proxy set in the environment
	response, err := (&http.Client{Transport: &http.Transport{}}).Do(request)
	if err != nil {
		return fmt.Errorf("ask for /healthz: %w", err)
	}
	if err = response.Body.Close(); err != nil {
		return fmt.Errorf("read the answer: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		return errors.New("/healthz answered " + response.Status)
	}
	return nil
}
