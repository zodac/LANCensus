// Package auth signs people in with an OpenID Connect provider, a password, or either. Of OpenID Connect it uses only what the
// standard has, so any provider will do.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"

	"github.com/zodac/LANCensus/internal/config"
)

// Role is what somebody may do.
type Role string

// The roles. An admin may do everything, and a viewer only look.
const (
	Viewer Role = "viewer"
	Admin  Role = "admin"
)

// Session is somebody who is signed in. The issuer and subject identify them, and the name is only to show.
type Session struct {
	Issuer    string
	Subject   string
	Name      string
	Role      Role
	ExpiresAt time.Time
}

// ErrNoSession means that nobody is signed in, or no longer.
var ErrNoSession = errors.New("not signed in")

// Sessions stores the sessions. An ID is the hash of a cookie. Session returns ErrNoSession if there is none.
type Sessions interface {
	SaveSession(ctx context.Context, id []byte, session Session, now time.Time) error
	Session(ctx context.Context, id []byte, issuer string, now time.Time) (Session, error)
	DeleteSession(ctx context.Context, id []byte) error
	APIKeys(ctx context.Context) (map[Access]string, error) // only those that were made
}

const (
	attemptLength = 10 * time.Minute // to sign in at the provider
	longestReturn = 500
	longestLogged = 500 // of a text from outside, as anybody could otherwise fill the log

	callbackPath = "/auth/callback"
	accessDenied = "access_denied" // OAuth's error for a user whom the provider doesn't let in, such as by a rule about groups
)

// Why signing in failed, for the sign-in page (frontend/src/pages/sign-in.tsx). The log has the details.
const (
	failed      = "failed"
	denied      = "denied" // in neither group, or refused by the provider's own rules
	unreachable = "unreachable"
	expired     = "expired" // took too long, or came from another browser
	signedOut   = "out"     // not a failure, but it stops the page from going straight back to the provider
)

// Auth signs people in and out, and knows who they are.
type Auth struct {
	provider  *provider // nil: off
	sessions  Sessions
	appURL    string
	name      string
	logoutURL string
	length    time.Duration // of a session
	secure    bool          // the app is reached over https
	password  *password     // nil: off
	failures  failureLog
}

// New returns an Auth for the settings, which must have at least one way to sign in enabled.
func New(settings config.OIDC, admin config.Password, appURL string, length time.Duration, sessions Sessions) *Auth {
	a := &Auth{
		sessions:  sessions,
		appURL:    appURL,
		name:      settings.ProviderName,
		logoutURL: settings.LogoutURL,
		length:    length,
		secure:    strings.HasPrefix(strings.ToLower(appURL), "https://"),
		password:  newPassword(admin),
	}
	if settings.Enabled {
		a.provider = newProvider(settings, appURL+callbackPath)
	}
	return a
}

// HasProvider tells whether people can sign in with an OIDC provider.
func (a *Auth) HasProvider() bool { return a.provider != nil }

// ProviderName is the provider's name for people, or empty.
func (a *Auth) ProviderName() string { return a.name }

// Check logs whether the provider can be reached. The app starts either way, as the provider may only be starting too.
func (a *Auth) Check(ctx context.Context) {
	if _, err := a.provider.discover(ctx); err != nil {
		slog.Error("Nobody can sign in with the OIDC provider, as it can't be used. It is tried again at each sign-in", "error", err)
		return
	}
	slog.Info("The OIDC provider is ready", "issuer", a.provider.settings.IssuerURL)
}

// Session returns who sent a request, or ErrNoSession if they aren't signed in.
func (a *Auth) Session(r *http.Request) (Session, error) {
	if session, err := a.keySession(r); !errors.Is(err, ErrNoSession) {
		return session, err
	}
	if cookie, err := r.Cookie(a.cookieName("session")); err == nil && a.provider != nil {
		session, err := a.sessions.Session(r.Context(), hash(cookie.Value), a.provider.settings.IssuerURL, time.Now())
		if !errors.Is(err, ErrNoSession) {
			return session, err
		}
	}
	return a.passwordSession(r)
}

// attempt is a sign-in that has begun. The browser keeps it, which also proves that the same browser finishes it.
type attempt struct {
	State    string `json:"state"`
	Nonce    string `json:"nonce"`
	Verifier string `json:"verifier"`
	Return   string `json:"return"`
}

// Begin sends the browser to the provider. The page to return to is in the parameter "to".
func (a *Auth) Begin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	query := r.URL.Query()
	to := localPath(query.Get("to"))
	// The provider returns to APP_URL, where a cookie set at another address, such as the machine's IP, would be missing. Only
	// once, as a reverse proxy may hide the address that the browser used
	if app, err := url.Parse(a.appURL); err == nil && !strings.EqualFold(app.Host, r.Host) && !query.Has("moved") {
		http.Redirect(w, r, a.appURL+"/auth/login?moved=1&to="+url.QueryEscape(to), http.StatusSeeOther)
		return
	}
	begun := attempt{State: rand.Text(), Nonce: rand.Text(), Verifier: oauth2.GenerateVerifier(), Return: to}
	address, err := a.provider.signInURL(r.Context(), begun)
	if err != nil {
		a.failures.log(r.Context(), slog.LevelError, "The OIDC provider can't be used", "error", err)
		a.giveUp(w, r, unreachable)
		return
	}
	content, err := json.Marshal(begun)
	if err != nil {
		slog.Error("A sign-in couldn't begin", "error", err)
		a.giveUp(w, r, failed)
		return
	}
	a.setCookie(w, "attempt", base64.RawURLEncoding.EncodeToString(content), attemptLength)
	http.Redirect(w, r, address, http.StatusSeeOther)
}

// Finish handles the browser's return from the provider.
func (a *Auth) Finish(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	begun, ok := a.readAttempt(r)
	a.setCookie(w, "attempt", "", -1)
	query := r.URL.Query()
	if !ok || subtle.ConstantTimeCompare([]byte(begun.State), []byte(query.Get("state"))) != 1 {
		a.failures.log(r.Context(), slog.LevelInfo, "A sign-in took too long, or was begun in another browser")
		a.giveUp(w, r, expired)
		return
	}
	if code := query.Get("error"); code != "" {
		a.failures.log(r.Context(), slog.LevelWarn, "The OIDC provider refused a sign-in",
			"error", shorten(code), "description", shorten(query.Get("error_description")))
		why := failed
		if code == accessDenied {
			why = denied
		}
		a.giveUp(w, r, why)
		return
	}
	session, err := a.provider.finish(r.Context(), query.Get("code"), begun)
	if errors.Is(err, errDenied) {
		slog.Warn("Somebody signed in who is in neither group", "name", session.Name, "subject", session.Subject)
		a.giveUp(w, r, denied)
		return
	}
	if err == nil {
		err = a.start(w, r, session)
	}
	if err != nil {
		a.failures.log(r.Context(), slog.LevelError, "A sign-in failed", "error", shorten(err.Error())) // it can have the provider's whole answer
		a.giveUp(w, r, failed)
		return
	}
	slog.Info("Signed in", "name", session.Name, "subject", session.Subject, "role", session.Role)
	http.Redirect(w, r, begun.Return, http.StatusSeeOther)
}

// SignOut ends the session, and returns where the browser should go.
func (a *Auth) SignOut(w http.ResponseWriter, r *http.Request) (string, error) {
	session, err := a.Session(r)
	if err != nil && !errors.Is(err, ErrNoSession) {
		return "", err
	}
	for _, name := range []string{a.cookieName("session"), passwordCookie} {
		if failure := a.forget(r, name); failure != nil {
			return "", failure
		}
	}
	a.setCookie(w, "session", "", -1)
	setPasswordCookie(w, r, "", -1)
	if err == nil {
		slog.Info("Signed out", "name", session.Name)
	}
	// The provider knows nothing of a sign-in with a password
	withPassword := err == nil && a.password != nil && session.Issuer == a.password.issuer
	if a.provider != nil && a.logoutURL != "" && !withPassword {
		return a.logoutURL, nil
	}
	return "/?sign-in=" + signedOut, nil
}

func (a *Auth) start(w http.ResponseWriter, r *http.Request, session Session) error {
	if err := a.forget(r, a.cookieName("session")); err != nil {
		return err
	}
	now, value := time.Now(), rand.Text()
	session.ExpiresAt = now.Add(a.length)
	if err := a.sessions.SaveSession(r.Context(), hash(value), session, now); err != nil {
		return err
	}
	a.setCookie(w, "session", value, a.length)
	return nil
}

func (a *Auth) forget(r *http.Request, name string) error {
	cookie, err := r.Cookie(name)
	if errors.Is(err, http.ErrNoCookie) {
		return nil
	}
	if err != nil {
		return err
	}
	return a.sessions.DeleteSession(r.Context(), hash(cookie.Value))
}

func (*Auth) giveUp(w http.ResponseWriter, r *http.Request, why string) {
	http.Redirect(w, r, "/?sign-in="+why, http.StatusSeeOther)
}

func (a *Auth) readAttempt(r *http.Request) (attempt, bool) {
	var begun attempt
	cookie, err := r.Cookie(a.cookieName("attempt"))
	if err != nil {
		return begun, false
	}
	content, err := base64.RawURLEncoding.DecodeString(cookie.Value)
	if err != nil || json.Unmarshal(content, &begun) != nil || begun.State == "" {
		return begun, false
	}
	begun.Return = localPath(begun.Return)
	return begun, true
}

// cookieName uses the prefix that makes browsers refuse such a cookie from another subdomain, or over http.
func (a *Auth) cookieName(name string) string {
	if a.secure {
		return "__Host-lancensus-" + name
	}
	return "lancensus-" + name
}

// setCookie stores a cookie, or deletes it if its length is negative.
func (a *Auth) setCookie(w http.ResponseWriter, name, value string, length time.Duration) {
	http.SetCookie(w, newCookie(a.cookieName(name), value, length, a.secure))
}

// newCookie returns a cookie that only this app's own pages send, or one that deletes it if its length is negative.
func newCookie(name, value string, length time.Duration, secure bool) *http.Cookie {
	seconds := int(length.Seconds())
	if length < 0 {
		seconds = -1
	}
	// #nosec G124 -- Secure can't be set where the app is used over http
	return &http.Cookie{
		Name: name, Value: value, Path: "/", MaxAge: seconds, HttpOnly: true, Secure: secure, SameSite: http.SameSiteLaxMode,
	}
}

func hash(value string) []byte {
	sum := sha256.Sum256([]byte(value))
	return sum[:]
}

// localPath lets a link return only to a page of this app, and never to another site.
func localPath(to string) string {
	parsed, err := url.Parse(to)
	if err != nil || len(to) > longestReturn || parsed.IsAbs() || parsed.Host != "" || !strings.HasPrefix(to, "/") ||
		strings.HasPrefix(to, "//") || strings.ContainsAny(to, "\\\r\n\t") {
		return "/"
	}
	return to
}

// shorten limits what the log gets of a text from outside.
func shorten(text string) string {
	if len(text) <= longestLogged {
		return text
	}
	return strings.ToValidUTF8(text[:longestLogged], "") + "…"
}

var errDenied = errors.New("in neither group")
