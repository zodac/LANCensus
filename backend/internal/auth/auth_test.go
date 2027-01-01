package auth

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"math/big"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/zodac/LANCensus/internal/config"
)

const (
	testClient = "lancensus"
	testSecret = "hunter2"
)

var testKey = func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
}()

// issuer is a small OpenID Connect provider, at which everybody signs in at once.
type issuer struct {
	t         *testing.T
	server    *httptest.Server
	key       *rsa.PrivateKey
	token     map[string]any // more claims for the ID token, or others in place of the usual ones
	info      map[string]any // the user info
	refuse    string         // an error instead of a code
	challenge string
	nonce     string
}

func newIssuer(t *testing.T) *issuer {
	t.Helper()
	i := &issuer{t: t, key: testKey, token: map[string]any{}, info: map[string]any{"sub": "42"}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		address := i.server.URL
		i.write(w, map[string]any{
			"issuer": address, "authorization_endpoint": address + "/authorize", "token_endpoint": address + "/token",
			"jwks_uri": address + "/keys", "userinfo_endpoint": address + "/userinfo", "id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		i.write(w, map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "alg": "RS256", "use": "sig", "kid": "1", "n": encode(testKey.N.Bytes()), "e": encode(big.NewInt(int64(testKey.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("GET /authorize", func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("code_challenge_method") != "S256" || query.Get("client_id") != testClient || !strings.Contains(query.Get("scope"), "openid") {
			t.Errorf("asked to sign in with %v", query)
		}
		i.challenge, i.nonce = query.Get("code_challenge"), query.Get("nonce")
		answer := url.Values{"state": {query.Get("state")}, "code": {"the-code"}}
		if i.refuse != "" {
			answer = url.Values{"state": {query.Get("state")}, "error": {i.refuse}}
		}
		http.Redirect(w, r, query.Get("redirect_uri")+"?"+answer.Encode(), http.StatusFound)
	})
	mux.HandleFunc("POST /token", func(w http.ResponseWriter, r *http.Request) {
		id, secret, _ := r.BasicAuth()
		verifier := sha256.Sum256([]byte(r.FormValue("code_verifier")))
		if id != testClient || secret != testSecret || r.FormValue("code") != "the-code" || encode(verifier[:]) != i.challenge {
			http.Error(w, `{"error":"invalid_grant"}`, http.StatusBadRequest)
			return
		}
		i.write(w, map[string]any{"access_token": "access", "token_type": "Bearer", "id_token": i.idToken()})
	})
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, _ *http.Request) { i.write(w, i.info) })
	i.server = httptest.NewServer(mux)
	t.Cleanup(i.server.Close)
	return i
}

func encode(content []byte) string { return base64.RawURLEncoding.EncodeToString(content) }

func (i *issuer) write(w http.ResponseWriter, content any) {
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(content); err != nil {
		i.t.Error(err)
	}
}

func (i *issuer) idToken() string {
	claims := map[string]any{"iss": i.server.URL, "aud": testClient, "sub": "42", "nonce": i.nonce, "exp": time.Now().Add(time.Minute).Unix()}
	maps.Copy(claims, i.token)
	content, err := json.Marshal(claims)
	if err != nil {
		i.t.Error(err)
	}
	signed := encode([]byte(`{"alg":"RS256","kid":"1"}`)) + "." + encode(content)
	sum := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, i.key, crypto.SHA256, sum[:])
	if err != nil {
		i.t.Error(err)
	}
	return signed + "." + encode(signature)
}

type memory map[string]Session

func (m memory) SaveSession(_ context.Context, id []byte, s Session, _ time.Time) error {
	m[string(id)] = s
	return nil
}

func (m memory) Session(_ context.Context, id []byte, _ string, _ time.Time) (Session, error) {
	if s, ok := m[string(id)]; ok {
		return s, nil
	}
	return Session{}, ErrNoSession
}

func (m memory) DeleteSession(_ context.Context, id []byte) error {
	delete(m, string(id))
	return nil
}

func (memory) APIKeys(context.Context) (map[Access]string, error) {
	return make(map[Access]string), nil
}

type app struct {
	*Auth

	t        *testing.T
	server   *httptest.Server
	browser  *http.Client
	sessions memory
}

func newApp(t *testing.T, issuerURL string, change func(*config.OIDC)) *app {
	t.Helper()
	a := &app{t: t, sessions: memory{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /auth/login", func(w http.ResponseWriter, r *http.Request) { a.Begin(w, r) })
	mux.HandleFunc("GET /auth/callback", func(w http.ResponseWriter, r *http.Request) { a.Finish(w, r) })
	mux.HandleFunc("GET /", func(http.ResponseWriter, *http.Request) {})
	a.server = httptest.NewServer(mux)
	t.Cleanup(a.server.Close)
	settings := config.OIDC{
		IssuerURL: issuerURL, ClientID: testClient, ClientSecret: testSecret, UserGroup: "users", AdminGroup: "admins",
		Scopes: []string{"openid", "profile"}, GroupsClaim: "groups", Enabled: true,
	}
	if change != nil {
		change(&settings)
	}
	a.Auth = New(settings, config.Password{}, a.server.URL, 12*time.Hour, a.sessions)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	a.browser = &http.Client{Jar: jar}
	return a
}

// open follows every redirect, as a browser does, and returns the path it ends at.
func (a *app) open(address string) string {
	a.t.Helper()
	request, err := http.NewRequestWithContext(a.t.Context(), http.MethodGet, address, http.NoBody)
	if err != nil {
		a.t.Fatal(err)
	}
	response, err := a.browser.Do(request)
	if err != nil {
		a.t.Fatal(err)
	}
	if err = response.Body.Close(); err != nil {
		a.t.Fatal(err)
	}
	return response.Request.URL.RequestURI()
}

func (a *app) only() Session {
	a.t.Helper()
	if len(a.sessions) != 1 {
		a.t.Fatalf("%d sessions", len(a.sessions))
	}
	for _, s := range a.sessions {
		return s
	}
	return Session{}
}

func TestSignIn(t *testing.T) {
	i := newIssuer(t)
	i.token["name"] = "Zoë"
	i.info["groups"] = []string{"family", "admins"} // only in the user info, as Authelia does
	a := newApp(t, i.server.URL, nil)
	if got := a.open(a.server.URL + "/auth/login?to=/devices/5"); got != "/devices/5" {
		t.Fatalf("ended at %s", got)
	}
	s := a.only()
	if s.Issuer != i.server.URL || s.Subject != "42" || s.Name != "Zoë" || s.Role != Admin ||
		time.Until(s.ExpiresAt).Round(time.Minute) != 12*time.Hour {
		t.Errorf("got %+v", s)
	}

	// The browser is known by its cookie, and signing in again replaces the session
	address, err := url.Parse(a.server.URL)
	if err != nil {
		t.Fatal(err)
	}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)
	for _, cookie := range a.browser.Jar.Cookies(address) {
		request.AddCookie(cookie)
	}
	if got, err := a.Session(request); err != nil || got.Name != "Zoë" {
		t.Errorf("got %+v, error %v", got, err)
	}
	a.open(a.server.URL + "/auth/login")
	a.only()

	recorder := httptest.NewRecorder()
	if to, err := a.SignOut(recorder, request); err != nil || to != "/?sign-in=out" {
		t.Errorf("got %q, error %v", to, err)
	}
	if got := recorder.Header().Get("Set-Cookie"); !strings.Contains(got, "Max-Age=0") {
		t.Errorf("the cookie stays: %s", got)
	}
	if _, err := a.Session(request); !errors.Is(err, ErrNoSession) {
		t.Errorf("after signing out: got %v", err)
	}
}

func TestRoles(t *testing.T) {
	for _, test := range []struct {
		name, claim string
		token       map[string]any
		want        Role // empty: refused
	}{
		{"viewer", "groups", map[string]any{"groups": []string{"users"}}, Viewer},
		{"both", "groups", map[string]any{"groups": []string{"users", "admins"}}, Admin},
		{"one as text", "groups", map[string]any{"groups": "admins"}, Admin},
		{"Keycloak", "realm_access.roles", map[string]any{"realm_access": map[string]any{"roles": []string{"admins"}}}, Admin},
		{"Auth0", "https://example.com/groups", map[string]any{"https://example.com/groups": []string{"users"}}, Viewer},
		{"neither", "groups", map[string]any{"groups": []string{"Admins", "admins "}}, ""},
		{"no groups", "groups", map[string]any{}, ""},
		{"nonsense", "groups", map[string]any{"groups": map[string]any{"admins": true}}, ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			i := newIssuer(t)
			i.token = test.token
			a := newApp(t, i.server.URL, func(o *config.OIDC) { o.GroupsClaim = test.claim })
			got := a.open(a.server.URL + "/auth/login")
			if test.want == "" {
				if got != "/?sign-in=denied" || len(a.sessions) != 0 {
					t.Errorf("ended at %s with %d sessions", got, len(a.sessions))
				}
				return
			}
			if role := a.only().Role; role != test.want {
				t.Errorf("got %s", role)
			}
		})
	}
	// Without a group for viewers, somebody without groups isn't one
	i := newIssuer(t)
	i.token["groups"] = []string{""}
	a := newApp(t, i.server.URL, func(o *config.OIDC) { o.UserGroup = "" })
	if got := a.open(a.server.URL + "/auth/login"); got != "/?sign-in=denied" {
		t.Errorf("ended at %s", got)
	}
}

func TestBadSignInsAreRefused(t *testing.T) {
	other, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	for name, spoil := range map[string]func(i *issuer){
		"another key":      func(i *issuer) { i.key = other },
		"another client":   func(i *issuer) { i.token["aud"] = "other" },
		"another issuer":   func(i *issuer) { i.token["iss"] = "https://evil.example" },
		"another sign-in":  func(i *issuer) { i.token["nonce"] = "old" },
		"too old":          func(i *issuer) { i.token["exp"] = time.Now().Add(-time.Minute).Unix() },
		"another person":   func(i *issuer) { i.info["sub"] = "43" },
		"refused":          func(i *issuer) { i.refuse = "server_error" },
		"no ID in details": func(i *issuer) { i.info = map[string]any{} },
	} {
		t.Run(name, func(t *testing.T) {
			i := newIssuer(t)
			i.token["groups"] = []string{"admins"}
			spoil(i)
			a := newApp(t, i.server.URL, nil)
			if got := a.open(a.server.URL + "/auth/login"); got != "/?sign-in=failed" || len(a.sessions) != 0 {
				t.Errorf("ended at %s with %d sessions", got, len(a.sessions))
			}
		})
	}
}

func TestProviderCanDenyAccess(t *testing.T) {
	i := newIssuer(t)
	i.refuse = "access_denied"
	a := newApp(t, i.server.URL, nil)
	if got := a.open(a.server.URL + "/auth/login"); got != "/?sign-in=denied" || len(a.sessions) != 0 {
		t.Errorf("ended at %s with %d sessions", got, len(a.sessions))
	}
}

func TestCallbackNeedsTheSameBrowser(t *testing.T) {
	i := newIssuer(t)
	a := newApp(t, i.server.URL, nil)
	if got := a.open(a.server.URL + "/auth/callback?code=the-code&state="); got != "/?sign-in=expired" {
		t.Errorf("ended at %s", got)
	}
}

func TestStrangersCantFillTheLog(t *testing.T) {
	var logged strings.Builder
	before := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logged, nil)))
	defer slog.SetDefault(before)
	a := New(config.OIDC{Enabled: true}, config.Password{}, "http://app.example", time.Hour, memory{})
	long := strings.Repeat("é", 10_000)
	query := url.Values{"state": {"x"}, "error": {long}, "error_description": {long}}
	request := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/auth/callback?"+query.Encode(), http.NoBody)
	request.AddCookie(&http.Cookie{Name: "lancensus-attempt", Value: encode([]byte(`{"state":"x"}`))}) // anybody can write one
	a.Finish(httptest.NewRecorder(), request)
	if got := logged.String(); !strings.Contains(got, "refused a sign-in") || len(got) > 3*longestLogged {
		t.Errorf("logged %d bytes: %.200s", len(got), got)
	}
	for range 100 {
		a.Finish(httptest.NewRecorder(), request)
	}
	if got := strings.Count(logged.String(), "refused a sign-in"); got != failuresLogged || strings.Count(logged.String(), "\n") != failuresLogged+1 {
		t.Errorf("logged %d of 101 failures, in %d lines", got, strings.Count(logged.String(), "\n"))
	}
	a.failures.since = time.Now().Add(-failurePeriod)
	a.Finish(httptest.NewRecorder(), request)
	if got := strings.Count(logged.String(), "refused a sign-in"); got != failuresLogged+1 {
		t.Errorf("a minute later, logged %d failures", got)
	}
}

func TestExchangesAreLimited(t *testing.T) {
	const visitors = exchanges + 3
	arrived, answer := make(chan struct{}, 2*visitors), make(chan struct{})
	var server *httptest.Server
	server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/token" {
			w.Header().Set("Content-Type", "application/json")
			if err := json.NewEncoder(w).Encode(map[string]string{"issuer": server.URL, "token_endpoint": server.URL + "/token"}); err != nil {
				t.Error(err)
			}
			return
		}
		arrived <- struct{}{}
		<-answer
		w.WriteHeader(http.StatusBadRequest)
	}))
	defer server.Close()
	p := newProvider(config.OIDC{IssuerURL: server.URL}, "")
	failures := make(chan error, visitors)
	for range visitors {
		go func() {
			_, err := p.finish(t.Context(), "junk", attempt{})
			failures <- err
		}()
	}
	for range exchanges {
		<-arrived
	}
	time.Sleep(100 * time.Millisecond) // for any others to arrive
	if len(arrived) != 0 {
		t.Errorf("%d more exchanges than allowed", len(arrived))
	}
	close(answer)
	for range visitors { // those that waited get their turn
		if err := <-failures; err == nil || !strings.Contains(err.Error(), "exchange the code") {
			t.Errorf("got %v", err)
		}
	}
}

func TestProviderDown(t *testing.T) {
	i := newIssuer(t)
	i.token["groups"] = []string{"admins"}
	a := newApp(t, "http://127.0.0.1:1", nil)
	a.Check(t.Context())
	if got := a.open(a.server.URL + "/auth/login"); got != "/?sign-in=unreachable" {
		t.Errorf("ended at %s", got)
	}
	a.provider.settings.IssuerURL = i.server.URL // it is back, without a restart
	if got := a.open(a.server.URL + "/auth/login"); got != "/" || len(a.sessions) != 1 {
		t.Errorf("ended at %s with %d sessions", got, len(a.sessions))
	}
}

func TestSignInsShareAnAttempt(t *testing.T) {
	const visitors = 5
	arrived, answer := make(chan struct{}, visitors), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		arrived <- struct{}{}
		<-answer
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer server.Close()
	p := newProvider(config.OIDC{IssuerURL: server.URL}, "")
	failures := make(chan error, visitors)
	discover := func() {
		_, err := p.discover(t.Context())
		failures <- err
	}
	go discover()
	<-arrived
	for range visitors - 1 {
		go discover()
	}
	time.Sleep(50 * time.Millisecond) // for the others to join the first
	close(answer)
	for range visitors {
		if err := <-failures; err == nil {
			t.Error("a provider that is down was accepted")
		}
	}
	if len(arrived) != 0 {
		t.Errorf("the provider was asked %d more times", len(arrived))
	}
}

func TestSignInMovesToAppURL(t *testing.T) {
	i := newIssuer(t)
	i.token["groups"] = []string{"admins"}
	a := newApp(t, i.server.URL, nil)
	byName := strings.Replace(a.server.URL, "127.0.0.1", "localhost", 1)
	if got := a.open(byName + "/auth/login?to=/labels"); got != "/labels" || len(a.sessions) != 1 {
		t.Errorf("ended at %s with %d sessions", got, len(a.sessions))
	}
}

func TestCookies(t *testing.T) {
	for address, want := range map[string]string{
		"https://lan.example": "__Host-lancensus-session=x; Path=/; Max-Age=3600; HttpOnly; Secure; SameSite=Lax",
		"http://lan.example":  "lancensus-session=x; Path=/; Max-Age=3600; HttpOnly; SameSite=Lax",
	} {
		recorder := httptest.NewRecorder()
		New(config.OIDC{}, config.Password{}, address, time.Hour, memory{}).setCookie(recorder, "session", "x", time.Hour)
		if got := recorder.Header().Get("Set-Cookie"); got != want {
			t.Errorf("%s: got %s", address, got)
		}
	}
}

func TestLocalPath(t *testing.T) {
	got := []string{}
	for _, to := range []string{"/devices/5?a=b", "", "devices", "//evil.example", "/\\evil.example", "https://evil.example", "/\t/evil.example"} {
		got = append(got, localPath(to))
	}
	if want := []string{"/devices/5?a=b", "/", "/", "/", "/", "/", "/"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
