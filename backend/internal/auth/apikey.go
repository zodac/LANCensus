package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"
)

// keyIssuer marks the session of a request with the API key, which exists only for that request.
const keyIssuer = "api-key"

// NewAPIKey returns a key that can't be guessed.
func NewAPIKey() string { return rand.Text() }

// WithAPIKey tells whether a script sent the request, and not a person who signed in.
func (s Session) WithAPIKey() bool { return s.Issuer == keyIssuer }

// keySession accepts "Authorization: Bearer <the API key>". Anything else there is ignored, as a reverse proxy may use that
// header for its own sign-in.
func (a *Auth) keySession(r *http.Request) (Session, error) {
	scheme, sent, _ := strings.Cut(r.Header.Get("Authorization"), " ")
	if !strings.EqualFold(scheme, "Bearer") || sent == "" {
		return Session{}, ErrNoSession
	}
	key, err := a.sessions.APIKey(r.Context())
	if err != nil {
		return Session{}, err
	}
	if key == "" || subtle.ConstantTimeCompare(hash(sent), hash(key)) != 1 {
		return Session{}, ErrNoSession
	}
	return Session{Issuer: keyIssuer, Subject: keyIssuer, Name: "API key", Role: Admin, ExpiresAt: time.Now().Add(a.length)}, nil
}
