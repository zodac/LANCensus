package auth

import (
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/zodac/LANCensus/internal/config"
)

const (
	passwordCookie = "lancensus-password"

	guesses     = 10 // wrong ones allowed in each guessPeriod, by everybody together
	guessPeriod = time.Minute

	keyRounds = 600_000 // makes guessing the password from a copy of the database slow
	keyLength = 32
)

// Why signing in with a password was refused.
var (
	ErrWrong   = errors.New("wrong username or password")
	ErrTooMany = errors.New("too many wrong attempts")
)

// password is the account that needs no provider.
type password struct {
	account []byte // hash of the username and password
	issuer  string // of its sessions. It changes with the username and password, which ends the sessions of the old ones

	lock  sync.Mutex
	wrong int
	since time.Time
}

func newPassword(settings config.Password) *password {
	if !settings.Enabled {
		return nil
	}
	key, err := pbkdf2.Key(sha256.New, settings.Password, []byte("LANCensus session of "+settings.Username), keyRounds, keyLength)
	if err != nil { // only where the machine's rules forbid it. Sessions then end at a restart
		key = []byte(rand.Text())
	}
	return &password{account: accountHash(settings.Username, settings.Password), issuer: "password:" + hex.EncodeToString(key)}
}

// accountHash makes both of one length, so that comparing them takes the same time whatever was typed.
func accountHash(username, secret string) []byte {
	return append(hash(username), hash(secret)...)
}

func (p *password) check(username, secret string, now time.Time) error {
	p.lock.Lock()
	defer p.lock.Unlock()
	if now.Sub(p.since) >= guessPeriod {
		p.wrong, p.since = 0, now
	}
	if p.wrong >= guesses {
		return ErrTooMany
	}
	if subtle.ConstantTimeCompare(accountHash(username, secret), p.account) != 1 {
		p.wrong++
		if p.wrong == guesses { // once, as somebody who goes on guessing could otherwise fill the log
			slog.Warn("Too many wrong passwords: every sign-in with a password is refused for now", "until", p.since.Add(guessPeriod))
		}
		return ErrWrong
	}
	return nil
}

// HasPassword tells whether people can sign in with a password.
func (a *Auth) HasPassword() bool { return a.password != nil }

// WithPassword signs in the administrator from the settings, without the provider.
func (a *Auth) WithPassword(w http.ResponseWriter, r *http.Request, username, secret string) error {
	now := time.Now()
	if err := a.password.check(username, secret, now); err != nil {
		if !errors.Is(err, ErrTooMany) {
			slog.Warn("A sign-in with a password was refused", "from", r.RemoteAddr, "reason", err)
		}
		return err
	}
	if err := a.forget(r, passwordCookie); err != nil {
		return err
	}
	value := rand.Text()
	session := Session{Issuer: a.password.issuer, Subject: username, Name: username, Role: Admin, ExpiresAt: now.Add(a.length)}
	if err := a.sessions.SaveSession(r.Context(), hash(value), session, now); err != nil {
		return err
	}
	setPasswordCookie(w, r, value, a.length)
	slog.Info("Signed in with the password", "name", username, "from", r.RemoteAddr)
	return nil
}

func (a *Auth) passwordSession(r *http.Request) (Session, error) {
	cookie, err := r.Cookie(passwordCookie)
	if err != nil || a.password == nil {
		return Session{}, ErrNoSession
	}
	return a.sessions.Session(r.Context(), hash(cookie.Value), a.password.issuer, time.Now())
}

// setPasswordCookie goes by how the browser reached the app this time, and not by APP_URL, which may not be set. It also lets
// somebody in at the machine's own address when the reverse proxy is down.
func setPasswordCookie(w http.ResponseWriter, r *http.Request, value string, length time.Duration) {
	seconds := int(length.Seconds())
	if length < 0 {
		seconds = -1
	}
	// #nosec G124 -- see above
	http.SetCookie(w, &http.Cookie{
		Name: passwordCookie, Value: value, Path: "/", MaxAge: seconds,
		HttpOnly: true, Secure: strings.HasPrefix(r.Header.Get("Origin"), "https://"), SameSite: http.SameSiteLaxMode,
	})
}
